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
        FLASHFLOW_NEXT_EXPECT_HEADING: heading,
        FLASHFLOW_NEXT_HMR_TOKEN: token,
        FLASHFLOW_NEXT_HMR_ACTION: action,
      },
    },
  );
  console.log(result.stdout.trim());
}
await inspect('Seus pedidos', 'set');
try {
  await writeFile(
    source,
    original.replace('Seus pedidos', 'Seus pedidos · HMR confirmado'),
  );
  await inspect('Seus pedidos · HMR confirmado', 'verify');
} finally {
  await writeFile(source, original);
}
await inspect('Seus pedidos', 'verify');
console.log(
  'Windows WebView2 HMR updated and restored React while preserving the document and the Go binding.',
);
