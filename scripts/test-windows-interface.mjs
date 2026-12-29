import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { resolve } from 'node:path';
import { prepareWindowsTools } from './prepare-windows-tools.mjs';
import { projectRoot } from './build-windows.mjs';
import {
  windowsCommand,
  windowsLiteral,
  windowsPath,
} from './windows-process.mjs';
if (!process.argv[2]) throw Error('Informe uma sessão isolada ativa.');
const receipt = resolve(process.argv[2]);
const session = JSON.parse(await readFile(receipt, 'utf8'));
assert.equal(session.isolated, true);
const tools = await prepareWindowsTools(
  ['windows-interface-native.mjs', 'windows-production-storage.mjs'].map(
    (name) => resolve(projectRoot, 'test', name),
  ),
);
const driver = await windowsPath(
  resolve(tools, 'windows-interface-native.mjs'),
);
const nativeReceipt = await windowsPath(receipt);
async function stage(name) {
  console.log(
    await windowsCommand(
      `$node=(Get-Command node.exe -ErrorAction Stop).Source; & $node ${windowsLiteral(driver)} ${windowsLiteral(name)} ${windowsLiteral(nativeReceipt)}; if($LASTEXITCODE -ne 0){throw 'Native interface validation failed'}`,
    ),
  );
}
if (process.argv[3] !== '--verify-only') {
  await stage('prepare');
  const restarted = await promisify(execFile)(
    process.execPath,
    [resolve(projectRoot, 'scripts/test-windows-restart.mjs')],
    {
      env: { ...process.env, ZAPPEX_DEV_SESSION: receipt },
      timeout: 180000,
    },
  );
  console.log(restarted.stdout.trim());
}
await stage('verify');
const destination = await windowsPath(
  resolve(projectRoot, '.cache/zappex-native-interface.png'),
);
console.log(
  await windowsCommand(
    `Copy-Item -LiteralPath ${windowsLiteral(session.environment.ZAPPEX_HOME + '\\native-interface.png')} -Destination ${windowsLiteral(destination)}; 'Native screenshot saved in .cache/zappex-native-interface.png'`,
  ),
);
