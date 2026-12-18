import {
  setTimeout,
  clearTimeout,
  setInterval,
  clearInterval,
} from 'node:timers';
import { watch } from 'node:fs';
import { mkdir, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { randomUUID } from 'node:crypto';
import { createServer } from 'vite';
import { buildWindows, projectRoot } from './build-windows.mjs';
import {
  windowsCommand,
  windowsLiteral,
  launchWindows,
  stopWindows,
  isWindowsRunning,
} from './windows-process.mjs';

const frontendPort = Number(process.env.FLASHFLOW_NEXT_VITE_PORT ?? 5177);
const debugPort = Number(process.env.FLASHFLOW_NEXT_DEBUG_PORT ?? 9338);
const session = resolve(projectRoot, '.cache', `dev-${randomUUID()}`);
const frontend = `http://127.0.0.1:${frontendPort}`;
let nativeProcess;
let server;
const watchers = [];
let closed = false;
let rebuilding = false;
let pending = false;
let timer;
let generation = 0;

async function saveState() {
  await writeFile(
    resolve(session, 'session.json'),
    JSON.stringify({ frontend, debugPort, ...nativeProcess }, null, 2),
  );
  console.log(
    `Windows app ${nativeProcess.pid} · ${frontend} · CDP 127.0.0.1:${debugPort}`,
  );
}

async function restart() {
  if (rebuilding) {
    pending = true;
    return;
  }
  rebuilding = true;
  try {
    const binary = await buildWindows(
      resolve(session, `flashflow-${++generation}.exe`),
      { development: true },
    );
    if (closed) return;
    if (nativeProcess) await stopWindows(nativeProcess);
    nativeProcess = await launchWindows(binary, session, frontend, debugPort);
    if (closed) {
      await stopWindows(nativeProcess);
      nativeProcess = undefined;
      return;
    }
    await saveState();
  } catch (error) {
    console.error(error.message);
  } finally {
    rebuilding = false;
    if (pending && !closed) {
      pending = false;
      void restart();
    }
  }
}

async function shutdown() {
  if (closed) return;
  closed = true;
  clearTimeout(timer);
  for (const watcher of watchers) watcher.close();
  if (nativeProcess) await stopWindows(nativeProcess);
  await server?.close();
}

for (const signal of ['SIGINT', 'SIGTERM'])
  process.once(signal, () => void shutdown());

try {
  for (const port of [frontendPort, debugPort]) {
    if (!Number.isInteger(port) || port < 1024 || port > 65535)
      throw Error('Use a port between 1024 and 65535');
    const busy = await windowsCommand(
      `$client=New-Object Net.Sockets.TcpClient; try { $task=$client.ConnectAsync('127.0.0.1',${port}); if ($task.Wait(300) -and $client.Connected) { 'busy' } } catch {} finally { $client.Dispose() }`,
    );
    if (busy === 'busy') throw Error(`Windows port ${port} is in use`);
  }
  await mkdir(session, { recursive: true });
  server = await createServer({
    configFile: resolve(projectRoot, 'frontend/vite.config.ts'),
    root: resolve(projectRoot, 'frontend'),
    server: { host: '127.0.0.1', port: frontendPort, strictPort: true },
  });
  await server.listen();
  const reachable = await windowsCommand(
    `(Invoke-WebRequest -UseBasicParsing -TimeoutSec 5 -Uri ${windowsLiteral(frontend)}).StatusCode`,
  );
  if (reachable !== '200')
    throw Error('Windows cannot reach the Vite server through localhost');
  await restart();
  if (!nativeProcess)
    throw Error('The Windows development process did not start');
  console.log(`Dev session ${session}`);
  console.log(
    'React/CSS update through HMR. Go changes rebuild and restart this app. Ctrl+C closes the dev session.',
  );
  const changed = (_event, path) => {
    if (
      !path ||
      path.startsWith('frontend/') ||
      path.startsWith('.cache/') ||
      path.startsWith('bin/')
    )
      return;
    if (!path.endsWith('.go') && !['go.mod', 'go.sum'].includes(path)) return;
    clearTimeout(timer);
    timer = setTimeout(() => void restart(), 500);
  };
  watchers.push(watch(projectRoot, changed));
  watchers.push(
    watch(resolve(projectRoot, 'internal'), { recursive: true }, changed),
  );
  const monitor = setInterval(() => {
    if (!rebuilding && nativeProcess)
      void isWindowsRunning(nativeProcess)
        .then((running) => {
          if (!running) void shutdown();
        })
        .catch((error) => console.error(error.message));
    if (closed) clearInterval(monitor);
  }, 3000);
} catch (error) {
  await shutdown();
  console.error(error.message);
  process.exitCode = 1;
}
