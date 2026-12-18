import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { readFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { promisify } from 'node:util';
import { projectRoot } from './build-windows.mjs';
import { prepareWindowsTools } from './prepare-windows-tools.mjs';
import {
  windowsCommand,
  windowsLiteral,
  windowsPath,
} from './windows-process.mjs';

if (!process.argv[2])
  throw Error('Pass the session.json from pnpm dev:win --isolated');
const receipt = resolve(process.argv[2]);
const session = JSON.parse(await readFile(receipt, 'utf8'));
assert.equal(
  session.isolated,
  true,
  'Only isolated development sessions can run this test',
);
assert.equal(
  session.restartControl,
  'restart.request',
  'Restart the development bridge before running this test',
);
const tools = await prepareWindowsTools(
  [
    'windows-production-native.mjs',
    'windows-production-storage.mjs',
    'embedded-mcp-client.mjs',
    'flow-fixture.mjs',
  ].map((name) => resolve(projectRoot, 'test', name)),
);
const driver = await windowsPath(
  resolve(tools, 'windows-production-native.mjs'),
);
const nativeReceipt = await windowsPath(receipt);
const rules = await windowsPath(resolve(projectRoot, '../creative-rules'));

async function runStage(stage) {
  await windowsCommand(
    [
      '$node=(Get-Command node.exe -ErrorAction Stop).Source',
      `& $node ${windowsLiteral(driver)} ${windowsLiteral(stage)} ${windowsLiteral(nativeReceipt)} ${windowsLiteral(rules)}`,
      'if($LASTEXITCODE -ne 0){throw "Native production validation failed"}',
    ].join('; '),
    { onStdout: (chunk) => process.stdout.write(chunk) },
  );
}

await runStage('run');
const result = await promisify(execFile)(
  process.execPath,
  [resolve(projectRoot, 'scripts/test-windows-restart.mjs')],
  {
    env: {
      ...process.env,
      FLASHFLOW_NEXT_SESSION: receipt,
      FLASHFLOW_NEXT_DEBUG_PORT: String(session.debugPort),
      FLASHFLOW_NEXT_VITE_PORT: new URL(session.frontend).port,
    },
    timeout: 180000,
  },
);
console.log(result.stdout.trim());
await runStage('verify');
console.log(
  'Same executable, two synthetic local MCP clients, Windows desktop pipeline and restart validated. Real Codex/Antigravity sessions remain separate acceptance checks.',
);
