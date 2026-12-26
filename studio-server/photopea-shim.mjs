import { execFileSync, spawn } from 'node:child_process';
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
    // ignore
  }
  for (const dir of candidates) {
    if (dir && fs.existsSync(path.join(dir, 'dist', 'index.js'))) {
      return dir;
    }
  }
  throw new Error('photopea-mcp-server not found');
}

function getDaemonBaseUrl() {
  const localAppData = process.env.LOCALAPPDATA;
  if (localAppData) {
    const infoPath = path.join(localAppData, 'short-flow', 'photopea-daemon.json');
    try {
      const raw = fs.readFileSync(infoPath, 'utf-8');
      const parsed = JSON.parse(raw);
      if (parsed?.url) return String(parsed.url).replace(/\/+$/, '');
      if (parsed?.port) return `http://127.0.0.1:${parsed.port}`;
    } catch {
      // ignore missing/stale file
    }
  }
  return 'http://127.0.0.1:4117';
}

async function isDaemonHealthy(baseUrl) {
  try {
    const resp = await fetch(`${baseUrl}/health`, {
      signal: AbortSignal.timeout(400),
    });
    if (!resp.ok) return false;
    const data = await resp.json();
    return Boolean(data?.ok);
  } catch {
    return false;
  }
}

const pkgDir = resolvePhotopeaPkgDir();
const baseUrl = getDaemonBaseUrl();

if (await isDaemonHealthy(baseUrl)) {
  const sdkBase = path.join(pkgDir, 'node_modules', '@modelcontextprotocol', 'sdk', 'dist', 'esm');
  const [{ StdioServerTransport }, { StreamableHTTPClientTransport }] = await Promise.all([
    import(pathToFileURL(path.join(sdkBase, 'server', 'stdio.js')).href),
    import(pathToFileURL(path.join(sdkBase, 'client', 'streamableHttp.js')).href),
  ]);

  const stdio = new StdioServerTransport();
  const http = new StreamableHTTPClientTransport(new URL('/mcp', baseUrl));

  stdio.onmessage = (msg) => {
    // Some MCP clients (including agy) send pre-initialize probes such as
    // `server/discover` and `notifications/roots/list_changed` before `initialize`.
    // Streamable HTTP `/mcp` rejects non-initialize requests without a session ID,
    // which would otherwise leave `agy` waiting forever for a JSON-RPC reply.
    if (!http.sessionId && msg?.method !== 'initialize') {
      if (msg?.id !== undefined && msg?.id !== null) {
        stdio.send({
          jsonrpc: '2.0',
          id: msg.id,
          error: { code: -32601, message: 'Method not found' },
        }).catch((err) => {
          console.error('photopea-shim pre-init error reply failed:', err?.message || err);
        });
      }
      return;
    }
    http.send(msg).catch((err) => {
      console.error('photopea-shim stdio->http error:', err?.message || err);
      if (msg?.id !== undefined && msg?.id !== null) {
        stdio.send({
          jsonrpc: '2.0',
          id: msg.id,
          error: { code: -32603, message: err?.message || 'MCP transport error' },
        }).catch(() => {});
      }
    });
  };
  http.onmessage = (msg) => {
    stdio.send(msg).catch((err) => {
      console.error('photopea-shim http->stdio error:', err?.message || err);
    });
  };
  stdio.onclose = () => {
    http.close().catch(() => {}).finally(() => process.exit(0));
  };
  http.onclose = () => {
    stdio.close().catch(() => {}).finally(() => process.exit(0));
  };

  await http.start();
  await stdio.start();
} else {
  // ShortFlow daemon is not running; fall back seamlessly to standalone photopea-mcp-server.
  const child = spawn(process.execPath, [path.join(pkgDir, 'dist', 'index.js')], {
    stdio: 'inherit',
    windowsHide: true,
  });
  child.on('exit', (code, signal) => {
    if (signal) process.kill(process.pid, signal);
    process.exit(code ?? 0);
  });
}
