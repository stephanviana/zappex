import { readFile, writeFile, readdir, stat } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';
import { resolve } from 'node:path';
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
const path = sessions[0].path;
const state = async () => JSON.parse(await readFile(path, 'utf8'));
async function waitForNewProcess(previous) {
  for (let attempt = 0; attempt < 120; attempt++) {
    const current = await state();
    if (current.pid !== previous.pid) {
      await delay(2000);
      const result = await execute(process.execPath, [
        resolve(projectRoot, 'scripts/check-windows.mjs'),
      ]);
      console.log(result.stdout.trim());
      return current;
    }
    await delay(500);
  }
  throw Error('The Windows backend did not restart after a Go source change');
}
const source = resolve(projectRoot, 'internal/desktop/service.go');
const original = await readFile(source, 'utf8');
const before = await state();
let changed;
try {
  await writeFile(
    source,
    original + '\n// Temporary development restart verification.\n',
  );
  changed = await waitForNewProcess(before);
} finally {
  await writeFile(source, original);
}
const restored = await waitForNewProcess(changed ?? before);
console.log(
  `Go service change and restoration restarted the owned Windows app (${before.pid} -> ${changed.pid} -> ${restored.pid}).`,
);
