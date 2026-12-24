import { serve } from '@hono/node-server';
import { Hono } from 'hono';
import { createStudioApi } from '@hyperframes/studio-server';
import { bundleToSingleHtml } from '@hyperframes/core/compiler';
import path from 'node:path';
import fs from 'node:fs';

const projectDir = process.env.HF_PROJECT_DIR || process.cwd();
const projectId = process.env.HF_PROJECT_ID || path.basename(projectDir) || 'project';
const requestedPort = Number(process.env.HF_PORT || 0);

fs.mkdirSync(projectDir, { recursive: true });

const project = {
  id: projectId,
  name: projectId,
  dir: projectDir,
};

/** @type {import('@hyperframes/studio-server').StudioApiAdapter} */
const adapter = {
  listProjects: async () => [project],
  resolveProject: async (id) => (id === project.id ? project : project),
  // Spread options over defaults so preview's stampHfIds is always preserved for point-and-edit saves.
  bundle: async (dir, options = {}) =>
    bundleToSingleHtml(dir, { runtime: 'inline', ...options }),
  lint: async () => ({ findings: [], errorCount: 0, warningCount: 0 }),
  runtimeUrl: '/api/runtime.js',
  rendersDir: () => path.join(project.dir, 'renders'),
  startRender: async () => {
    throw new Error('Use ShortFlow Render MP4 button to trigger local render');
  },
};

function listProjectFiles(rootDir, baseDir = rootDir) {
  const out = [];
  let entries;
  try {
    entries = fs.readdirSync(baseDir, { withFileTypes: true });
  } catch {
    return out;
  }
  for (const ent of entries) {
    if (ent.name === 'node_modules' || ent.name === '.git' || ent.name === '.hyperframes' || ent.name === '.thumbnails') {
      continue;
    }
    const full = path.join(baseDir, ent.name);
    if (ent.isDirectory()) {
      out.push(...listProjectFiles(rootDir, full));
    } else if (ent.isFile()) {
      out.push(path.relative(rootDir, full).replace(/\\/g, '/'));
    }
  }
  return out;
}

const runtimeBundlePath = path.join(
  path.dirname(new URL(import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')),
  'node_modules',
  '@hyperframes',
  'core',
  'dist',
  'hyperframe.runtime.iife.js'
);
const runtimeJsBytes = fs.existsSync(runtimeBundlePath)
  ? fs.readFileSync(runtimeBundlePath)
  : null;

const app = new Hono();
const debugLogPath = path.join(projectDir, 'studio-http.log');
app.use('*', async (c, next) => {
  const start = Date.now();
  await next();
  try {
    const line = `${new Date().toISOString()} ${c.res.status} ${c.req.method} ${c.req.path} (${Date.now() - start}ms) host=${c.req.header('host') || ''} sfs=${c.req.header('sec-fetch-site') || ''}\n`;
    fs.appendFileSync(debugLogPath, line);
  } catch {
    // ignore log write errors
  }
});
// Serve the bundled HyperFrames runtime IIFE so preview compositions have window.__timelines & the full runtime API.
app.get('/api/runtime.js', (c) => {
  if (!runtimeJsBytes) {
    return c.text('hyperframe.runtime.iife.js not found', 404);
  }
  return c.body(runtimeJsBytes, 200, {
    'Content-Type': 'application/javascript; charset=utf-8',
    'Cache-Control': 'no-store',
  });
});
// Expose bare GET /api/projects/:id/files for HyperFramesSession fileTree/assets discovery
// (studio-server only defines /projects/:id/files/* for reading individual files).
app.get('/api/projects/:id/files', (c) => {
  const files = listProjectFiles(project.dir);
  return c.json({ files });
});
const studioApi = createStudioApi(adapter, {
  allowedHosts: [
    'wails.localhost',
    'wails.localhost:34115',
    'localhost',
    '127.0.0.1',
  ],
});
// Strip the /api prefix before passing to studioApi so Hono's internal frame-token middleware
// sees url.pathname as /projects/:id/preview/~<token> (segments[4] === "~<token>").
app.all('/api/*', (c) => {
  const url = new URL(c.req.url);
  url.pathname = url.pathname.replace(/^\/api/, '') || '/';
  const headers = new Headers(c.req.raw.headers);
  const hasBody = c.req.method !== 'GET' && c.req.method !== 'HEAD';
  const req = new Request(url.toString(), {
    method: c.req.method,
    headers,
    body: hasBody ? c.req.raw.body : undefined,
    duplex: hasBody ? 'half' : undefined,
  });
  return studioApi.fetch(req);
});

const server = serve(
  {
    fetch: app.fetch,
    hostname: '127.0.0.1',
    port: requestedPort,
  },
  (info) => {
    console.log(`HF_STUDIO_PORT=${info.port}`);
  }
);

process.on('SIGTERM', () => {
  server.close(() => process.exit(0));
});
process.on('SIGINT', () => {
  server.close(() => process.exit(0));
});
