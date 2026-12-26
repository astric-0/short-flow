import { randomUUID } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

function resolvePhotopeaPkgDir() {
  const candidates = [];
  if (process.env.PHOTOPEA_MCP_SERVER_DIR) {
    candidates.push(process.env.PHOTOPEA_MCP_SERVER_DIR);
  }
  if (process.env.APPDATA) {
    candidates.push(path.join(process.env.APPDATA, 'npm', 'node_modules', 'photopea-mcp-server'));
  }
  try {
    const globalRoot = execFileSync('npm', ['root', '-g'], {
      encoding: 'utf-8',
      stdio: ['ignore', 'pipe', 'ignore'],
      windowsHide: true,
    }).trim();
    if (globalRoot) {
      candidates.push(path.join(globalRoot, 'photopea-mcp-server'));
    }
  } catch {
    // ignore npm root fallback failure
  }
  for (const dir of candidates) {
    if (dir && fs.existsSync(path.join(dir, 'dist', 'server.js'))) {
      return dir;
    }
  }
  throw new Error('photopea-mcp-server not found. Install it globally via `npm install -g photopea-mcp-server`.');
}

const pkgDir = resolvePhotopeaPkgDir();
const sdkServerBase = path.join(pkgDir, 'node_modules', '@modelcontextprotocol', 'sdk', 'dist', 'esm');

const [{ PhotopeaBridge }, { createServer }, { findAvailablePort }, { StreamableHTTPServerTransport }, { isInitializeRequest }] =
  await Promise.all([
    import(pathToFileURL(path.join(pkgDir, 'dist', 'bridge', 'websocket-server.js')).href),
    import(pathToFileURL(path.join(pkgDir, 'dist', 'server.js')).href),
    import(pathToFileURL(path.join(pkgDir, 'dist', 'utils', 'platform.js')).href),
    import(pathToFileURL(path.join(sdkServerBase, 'server', 'streamableHttp.js')).href),
    import(pathToFileURL(path.join(sdkServerBase, 'types.js')).href),
  ]);

const rawPort = Number(process.env.PHOTOPEA_PORT);
const preferredPort = Number.isFinite(rawPort) && rawPort > 0 ? rawPort : 4117;
const embeddedMode = process.env.PHOTOPEA_EMBEDDED_MODE === '1';
const candidatePort = process.env.PHOTOPEA_PORT === '0' ? 0 : await findAvailablePort(preferredPort);

const bridge = new PhotopeaBridge(candidatePort);
let port = candidatePort;

// Allow Wails webview origin alongside localhost/127.0.0.1 for direct <StudioPhotopeaHost /> WS relay.
const staticAllowedOrigins = new Set([
  'http://wails.localhost',
  'https://wails.localhost',
  'http://wails.localhost:34115',
  'http://localhost:34115',
  'http://127.0.0.1:34115',
]);
function isAllowedOrigin(origin) {
  if (!origin) return true;
  if (staticAllowedOrigins.has(origin)) return true;
  return origin === `http://127.0.0.1:${port}` || origin === `http://localhost:${port}`;
}
if (bridge.wss && bridge.wss.options) {
  bridge.wss.options.verifyClient = ({ origin }) => isAllowedOrigin(origin);
}

// Keepalive ping every 25s to prevent idle WebSocket drops in WebView2/Chromium.
const pingTimer = setInterval(() => {
  if (!bridge.wss) return;
  for (const ws of bridge.wss.clients) {
    if (ws.readyState === 1) {
      try {
        ws.ping();
      } catch {
        // ignore
      }
    }
  }
}, 25_000);
pingTimer.unref?.();

// Activity telemetry ring buffer + WS broadcast.
const recentActivity = [];
let activeOp = null;

function broadcastWs(payload) {
  if (!bridge.wss) return;
  const raw = JSON.stringify(payload);
  for (const ws of bridge.wss.clients) {
    if (ws.readyState === 1) {
      try {
        ws.send(raw);
      } catch {
        // ignore
      }
    }
  }
}

function recordActivityStart(op, detail) {
  const entry = {
    id: randomUUID(),
    op,
    detail: String(detail || '').slice(0, 140),
    status: 'running',
    startedAt: new Date().toISOString(),
    durationMs: 0,
  };
  activeOp = entry;
  recentActivity.push(entry);
  if (recentActivity.length > 40) {
    recentActivity.shift();
  }
  broadcastWs({ type: 'activity', entry });
  return entry;
}

function recordActivityFinish(entry, startMs, res, err) {
  entry.durationMs = Math.max(0, Date.now() - startMs);
  if (err || (res && res.success === false)) {
    entry.status = 'error';
    entry.error = String(err?.message || res?.error || 'Failed').slice(0, 160);
  } else {
    entry.status = 'done';
  }
  if (activeOp && activeOp.id === entry.id) {
    activeOp = null;
  }
  broadcastWs({ type: 'activity', entry });
}

let lastWakeEmitMs = 0;
const origWaitForReady = bridge.waitForReady.bind(bridge);
bridge.waitForReady = async function wrappedWaitForReady() {
  if (bridge.isReady()) return;
  if (!embeddedMode) {
    return origWaitForReady();
  }
  const now = Date.now();
  if (now - lastWakeEmitMs > 1500) {
    lastWakeEmitMs = now;
    process.stdout.write(`PHOTOPEA_EVENT:${JSON.stringify({ type: 'wake_canvas' })}\n`);
  }
  const deadline = Date.now() + 30_000;
  while (Date.now() < deadline) {
    if (bridge.isReady()) return;
    await new Promise((r) => setTimeout(r, 150));
  }
  throw new Error('Embedded Photopea canvas did not connect within 30s. Open the Photopea tab in ShortFlow and wait for it to load.');
};

const origExecuteScript = bridge.executeScript.bind(bridge);
bridge.executeScript = async function wrappedExecuteScript(script, expectFiles = false, previewMaxSize) {
  const op = expectFiles ? 'export_image' : 'execute_script';
  const firstLine = String(script || '').split('\n').find((l) => l.trim() && !l.trim().startsWith('//')) || op;
  const entry = recordActivityStart(op, firstLine.trim());
  const startMs = Date.now();
  try {
    const res = await origExecuteScript(script, expectFiles, previewMaxSize);
    recordActivityFinish(entry, startMs, res, null);
    return res;
  } catch (err) {
    recordActivityFinish(entry, startMs, null, err);
    throw err;
  }
};

const origLoadFile = bridge.loadFile.bind(bridge);
bridge.loadFile = async function wrappedLoadFile(data, filename) {
  const entry = recordActivityStart('load_file', filename || 'file');
  const startMs = Date.now();
  try {
    const res = await origLoadFile(data, filename);
    recordActivityFinish(entry, startMs, res, null);
    return res;
  } catch (err) {
    recordActivityFinish(entry, startMs, null, err);
    throw err;
  }
};

const frontendHtmlPath = path.join(pkgDir, 'src', 'frontend', 'index.html');
const frontendHtml = fs.existsSync(frontendHtmlPath) ? fs.readFileSync(frontendHtmlPath, 'utf-8') : '';

// Per-session stateful Streamable HTTP MCP transports (never reuse a single McpServer across turns).
const mcpSessions = new Map();

function readJsonBody(req) {
  return new Promise((resolve, reject) => {
    const chunks = [];
    req.on('data', (c) => chunks.push(c));
    req.on('end', () => {
      const raw = Buffer.concat(chunks).toString('utf-8').trim();
      if (!raw) return resolve(undefined);
      try {
        resolve(JSON.parse(raw));
      } catch (err) {
        reject(err);
      }
    });
    req.on('error', reject);
  });
}

function setCorsHeaders(req, res) {
  const origin = req.headers.origin;
  if (origin && (isAllowedOrigin(origin) || origin.startsWith('http://127.0.0.1:') || origin.startsWith('http://localhost:'))) {
    res.setHeader('Access-Control-Allow-Origin', origin);
  } else {
    res.setHeader('Access-Control-Allow-Origin', 'http://wails.localhost');
  }
  res.setHeader('Access-Control-Allow-Methods', 'GET, POST, DELETE, OPTIONS');
  res.setHeader('Access-Control-Allow-Headers', 'Content-Type, Mcp-Session-Id');
}

const httpServer = bridge.getHttpServer();
httpServer.on('request', async (req, res) => {
  try {
    const url = new URL(req.url || '/', `http://127.0.0.1:${port}`);
    setCorsHeaders(req, res);

    if (req.method === 'OPTIONS') {
      res.writeHead(204);
      res.end();
      return;
    }

    if (req.method === 'GET' && url.pathname === '/health') {
      res.writeHead(200, { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' });
      res.end(
        JSON.stringify({
          ok: true,
          ready: bridge.isReady(),
          wsConnected: Boolean(bridge.client),
          wsClients: bridge.wss ? bridge.wss.clients.size : 0,
          port,
          activeOp,
          recentActivity: recentActivity.slice(-20),
        })
      );
      return;
    }

    if (url.pathname === '/mcp') {
      const sessionId = req.headers['mcp-session-id'];
      if (req.method === 'POST') {
        const body = await readJsonBody(req);
        if (sessionId && mcpSessions.has(sessionId)) {
          const entry = mcpSessions.get(sessionId);
          await entry.transport.handleRequest(req, res, body);
          return;
        }
        if (!sessionId && isInitializeRequest(body)) {
          const server = createServer(bridge);
          const transport = new StreamableHTTPServerTransport({
            sessionIdGenerator: () => randomUUID(),
            onsessioninitialized: (sid) => {
              mcpSessions.set(sid, { server, transport });
            },
          });
          transport.onclose = () => {
            const sid = transport.sessionId;
            if (sid) mcpSessions.delete(sid);
            server.close?.().catch?.(() => {});
          };
          await server.connect(transport);
          await transport.handleRequest(req, res, body);
          return;
        }
        res.writeHead(400, { 'Content-Type': 'application/json' });
        res.end(JSON.stringify({ jsonrpc: '2.0', error: { code: -32000, message: 'Bad Request: No valid session ID' }, id: null }));
        return;
      }

      if (req.method === 'GET' || req.method === 'DELETE') {
        if (!sessionId || !mcpSessions.has(sessionId)) {
          res.writeHead(400, { 'Content-Type': 'application/json' });
          res.end(JSON.stringify({ jsonrpc: '2.0', error: { code: -32000, message: 'Invalid or missing Mcp-Session-Id' }, id: null }));
          return;
        }
        const entry = mcpSessions.get(sessionId);
        await entry.transport.handleRequest(req, res);
        return;
      }
    }

    if (req.method === 'GET' && (url.pathname === '/' || url.pathname === '/index.html')) {
      res.writeHead(200, {
        'Content-Type': 'text/html',
        'Content-Security-Policy': "frame-ancestors 'self' http://wails.localhost https://wails.localhost",
      });
      res.end(frontendHtml);
      return;
    }

    res.writeHead(404);
    res.end();
  } catch (err) {
    if (!res.headersSent) {
      res.writeHead(500, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ error: err?.message || 'Internal error' }));
    }
  }
});

await bridge.start();
const addr = bridge.getHttpServer().address();
if (addr && typeof addr === 'object' && addr.port) {
  port = addr.port;
}
process.stdout.write(`PHOTOPEA_STUDIO_PORT=${port}\n`);

async function shutdown() {
  clearInterval(pingTimer);
  for (const { transport, server } of mcpSessions.values()) {
    try {
      await transport.close();
      await server.close?.();
    } catch {
      // ignore
    }
  }
  mcpSessions.clear();
  try {
    await bridge.stop();
  } catch {
    // ignore
  }
  process.exit(0);
}

process.on('SIGTERM', shutdown);
process.on('SIGINT', shutdown);
