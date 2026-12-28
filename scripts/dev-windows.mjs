import {
  setTimeout,
  clearTimeout,
  setInterval,
  clearInterval,
} from 'node:timers';
import { watch } from 'node:fs';
import { mkdir, readFile, rename, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { randomUUID } from 'node:crypto';
import { createServer } from 'vite';
import { buildWindows, projectRoot } from './build-windows.mjs';
import {
  windowsCommand,
  windowsPath,
  windowsLiteral,
  launchWindows,
  stopWindows,
  isWindowsRunning,
} from './windows-process.mjs';

const frontendPort = Number(process.env.FLASHFLOW_DEV_VITE_PORT ?? 5177);
const debugPort = Number(process.env.FLASHFLOW_DEV_DEBUG_PORT ?? 9338);
const apiPort = Number(process.env.FLASHFLOW_DEV_API_PORT ?? 4319);
const session = resolve(projectRoot, '.cache', `dev-${randomUUID()}`);
const frontend = `http://127.0.0.1:${frontendPort}`;
const isolated = process.argv.includes('--isolated');
let environment = { FLASHFLOW_API_ADDR: `127.0.0.1:${apiPort}` };
let nativeProcess;
let server;
const watchers = [];
let closed = false;
let rebuilding = false;
let pending = false;
let timer;
let generation = 0;
let lastRestartRequest = '';

async function saveState() {
  await writeFile(
    resolve(session, 'session.json.tmp'),
    JSON.stringify(
      {
        frontend,
        debugPort,
        apiURL: `http://127.0.0.1:${apiPort}`,
        restartControl: 'restart.request',
        isolated,
        environment,
        ...nativeProcess,
      },
      null,
      2,
    ),
  );
  await rename(
    resolve(session, 'session.json.tmp'),
    resolve(session, 'session.json'),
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
    nativeProcess = await launchWindows(
      binary,
      session,
      frontend,
      debugPort,
      environment,
    );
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

async function controlledRestart() {
  try {
    const token = (
      await readFile(resolve(session, 'restart.request'), 'utf8')
    ).trim();
    if (!/^[0-9a-f-]{36}$/.test(token) || token === lastRestartRequest) return;
    lastRestartRequest = token;
    await restart();
  } catch (error) {
    console.error(`Session restart request failed: ${error.message}`);
  }
}

for (const signal of ['SIGINT', 'SIGTERM'])
  process.once(signal, () => void shutdown());

try {
  if (new Set([frontendPort, debugPort, apiPort]).size !== 3)
    throw Error('Frontend, debug and API ports must be distinct');
  for (const port of [frontendPort, debugPort, apiPort]) {
    if (!Number.isInteger(port) || port < 1024 || port > 65535)
      throw Error('Use a port between 1024 and 65535');
    const busy = await windowsCommand(
      `$client=New-Object Net.Sockets.TcpClient; try { $task=$client.ConnectAsync('127.0.0.1',${port}); if ($task.Wait(300) -and $client.Connected) { 'busy' } } catch {} finally { $client.Dispose() }`,
    );
    if (busy === 'busy') throw Error(`Windows port ${port} is in use`);
  }
  await mkdir(session, { recursive: true });
  watchers.push(
    watch(session, (_event, path) => {
      if (path === 'restart.request') void controlledRestart();
    }),
  );
  const rulesPackage =
    process.env.FLASHFLOW_RULES_PACKAGE ||
    resolve(projectRoot, 'creative-rules');
  environment.FLASHFLOW_RULES_PACKAGE = /^[a-z]:[\\/]|^\\\\/i.test(rulesPackage)
    ? rulesPackage
    : await windowsPath(resolve(rulesPackage));
  if (isolated) {
    const nativeRoot = await windowsCommand(
      `Join-Path $env:TEMP ${windowsLiteral('flashflow-validation-' + randomUUID())}`,
    );
    environment = {
      ...environment,
      FLASHFLOW_HOME: nativeRoot,
      DATABASE_PATH: nativeRoot + '\\data\\flashflow.sqlite',
      MATERIALS_DIR: nativeRoot + '\\data\\materials',
      FLASHFLOW_LIBRARY_DIR: nativeRoot + '\\library',
      FLASHFLOW_BROWSER_HOME: nativeRoot + '\\browser',
      FLASHFLOW_DOWNLOADS_DIR: nativeRoot + '\\downloads',
    };
  }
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
