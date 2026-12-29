import { execFile } from 'node:child_process';
import { readFile, writeFile } from 'node:fs/promises';
import { promisify } from 'node:util';
import { randomUUID } from 'node:crypto';
import { resolve } from 'node:path';
import { projectRoot } from './build-windows.mjs';

const execute = promisify(execFile);
const source = resolve(projectRoot, 'frontend/src/App.tsx');
const original = await readFile(source, 'utf8');
const token = randomUUID();
async function inspect(heading, action) {
  const result = await execute(
    process.execPath,
    [resolve(projectRoot, 'scripts/check-windows.mjs')],
    {
      env: {
        ...process.env,
        ZAPPEX_DEV_EXPECT_HEADING: heading,
        ZAPPEX_DEV_HMR_TOKEN: token,
        ZAPPEX_DEV_HMR_ACTION: action,
      },
    },
  );
  console.log(result.stdout.trim());
}
await inspect('Pedidos', 'set');
const modified = original.replace(
  'title="Pedidos"',
  'title="Pedidos · HMR confirmado"',
);
if (modified === original)
  throw Error('The expected Orders heading was not found.');
let restoreConflict = false;
try {
  await writeFile(source, modified);
  await inspect('Pedidos · HMR confirmado', 'verify');
} finally {
  const current = await readFile(source, 'utf8');
  if (current !== modified) {
    restoreConflict = true;
    console.error(
      'The source changed during HMR validation and was preserved.',
    );
  } else await writeFile(source, original);
}
if (restoreConflict)
  throw Error(
    'Review the concurrent source change before rerunning HMR validation.',
  );
await inspect('Pedidos', 'verify');
console.log(
  'Windows WebView2 HMR updated and restored React while preserving the document and the Go binding.',
);
