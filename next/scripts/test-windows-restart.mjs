import { readFile, writeFile, readdir, stat } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';
import { dirname, resolve } from 'node:path';
import { randomUUID } from 'node:crypto';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { projectRoot } from './build-windows.mjs';

const execute = promisify(execFile);
const directories = (await readdir(resolve(projectRoot, '.cache'))).filter(
  (name) => name.startsWith('dev-'),
);
const sessions = [];
for (const directory of directories) {
  const path = resolve(projectRoot, '.cache', directory, 'session.json');
  try {
    sessions.push({ path, at: (await stat(path)).mtimeMs });
  } catch {
    /* An incomplete startup may not have a receipt. */
  }
}
sessions.sort((a, b) => b.at - a.at);
if (!sessions.length) throw Error('Start pnpm dev:win before this test');
const path = process.env.FLASHFLOW_NEXT_SESSION ?? sessions[0].path;
const state = async () => JSON.parse(await readFile(path, 'utf8'));
async function waitForNewProcess(previous) {
  let lastError;
  for (let attempt = 0; attempt < 120; attempt++) {
    const current = await state();
    if (current.pid !== previous.pid) {
      try {
        const result = await execute(
          process.execPath,
          [resolve(projectRoot, 'scripts/check-windows.mjs')],
          {
            env: {
              ...process.env,
              FLASHFLOW_NEXT_DEBUG_PORT: String(current.debugPort),
              FLASHFLOW_NEXT_VITE_PORT: new URL(current.frontend).port,
            },
          },
        );
        console.log(result.stdout.trim());
        return current;
      } catch (error) {
        lastError = error;
      }
    }
    await delay(500);
  }
  throw Error(
    'The Windows backend did not become ready after the session restart request',
    { cause: lastError },
  );
}
const before = await state();
if (before.restartControl !== 'restart.request')
  throw Error(
    'Restart this development bridge to enable isolated restart requests',
  );
await writeFile(resolve(dirname(path), before.restartControl), randomUUID());
const restarted = await waitForNewProcess(before);
console.log(
  `Session restart rebuilt only the owned Windows app (${before.pid} -> ${restarted.pid}), without changing shared source files.`,
);
