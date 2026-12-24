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

const app = new Hono();
app.route(
  '/api',
  createStudioApi(adapter, {
    allowedHosts: [
      'wails.localhost',
      'wails.localhost:34115',
      'localhost',
      '127.0.0.1',
    ],
  })
);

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
