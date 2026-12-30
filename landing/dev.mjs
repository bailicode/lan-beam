import http from 'node:http';
import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.dirname(fileURLToPath(import.meta.url));
const host = process.env.HOST || '127.0.0.1';

function parsePort(argv, envPort) {
  const args = argv.slice(2);
  let raw = envPort;
  for (let i = 0; i < args.length; i++) {
    const a = args[i];
    if (a === '--port' || a === '-p') {
      raw = args[++i];
    } else if (a.startsWith('--port=') || a.startsWith('-p=')) {
      raw = a.slice(a.indexOf('=') + 1);
    } else if (/^\d+$/.test(a) && raw === undefined) {
      raw = a;
    }
  }
  if (raw === undefined || raw === '') return 5173;
  const n = Number(raw);
  if (!Number.isInteger(n) || n < 0 || n > 65535) {
    console.error(`Invalid port: ${raw}`);
    process.exit(1);
  }
  return n;
}
let port = parsePort(process.argv, process.env.PORT);

const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.webp': 'image/webp',
  '.ico': 'image/x-icon',
  '.woff': 'font/woff',
  '.woff2': 'font/woff2',
  '.ttf': 'font/ttf',
  '.otf': 'font/otf',
  '.map': 'application/json; charset=utf-8',
  '.txt': 'text/plain; charset=utf-8',
  '.md': 'text/markdown; charset=utf-8'
};

const server = http.createServer(async (req, res) => {
  try {
    const url = new URL(req.url || '/', `http://${host}:${port}`);
    let pathname;
    try {
      pathname = decodeURIComponent(url.pathname);
    } catch {
      res.writeHead(400, { 'Content-Type': 'text/plain; charset=utf-8' });
      res.end('Bad Request');
      return;
    }

    const filePath = path.resolve(root, `.${pathname === '/' ? '/index.html' : pathname}`);
    if (filePath !== root && !filePath.startsWith(root + path.sep)) {
      res.writeHead(403, { 'Content-Type': 'text/plain; charset=utf-8' });
      res.end('Forbidden');
      return;
    }

    let stat;
    try {
      stat = await fs.stat(filePath);
    } catch {
      res.writeHead(404, { 'Content-Type': 'text/plain; charset=utf-8' });
      res.end('Not Found');
      return;
    }

    const target = stat.isDirectory() ? path.join(filePath, 'index.html') : filePath;
    const data = await fs.readFile(target);
    res.writeHead(200, {
      'Content-Type': MIME[path.extname(target).toLowerCase()] || 'application/octet-stream',
      'Cache-Control': 'no-store'
    });
    res.end(req.method === 'HEAD' ? undefined : data);
  } catch (err) {
    res.writeHead(500, { 'Content-Type': 'text/plain; charset=utf-8' });
    res.end(`Internal Server Error: ${err.message}`);
  }
});

function start(candidate) {
  const onListening = () => {
    server.removeListener('error', onStartError);
    server.on('error', (err) => {
      console.error(err.message);
      process.exit(1);
    });
    port = server.address().port;
    console.log(`Landing dev server running at http://localhost:${port}/`);
  };
  const onStartError = (err) => {
    server.removeListener('listening', onListening);
    if (err.code === 'EADDRINUSE') {
      if (candidate >= 65535) {
        console.error('No available port found.');
        process.exit(1);
      }
      console.log(`Port ${candidate} is in use, trying ${candidate + 1}...`);
      start(candidate + 1);
      return;
    }
    console.error(err.message);
    process.exit(1);
  };
  server.once('error', onStartError);
  server.once('listening', onListening);
  server.listen(candidate, host);
}

start(port);
