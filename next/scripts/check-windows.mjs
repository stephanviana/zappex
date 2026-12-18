import { cp, mkdir, realpath } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { dirname, resolve } from 'node:path';
import { projectRoot } from './build-windows.mjs';
import {
  windowsPath,
  windowsLiteral,
  windowsCommand,
} from './windows-process.mjs';

const require = createRequire(import.meta.url);
const tools = resolve(projectRoot, '.cache/windows-tools');
const core = dirname(
  await realpath(require.resolve('playwright-core/package.json')),
);
await mkdir(resolve(tools, 'node_modules'), { recursive: true });
await cp(core, resolve(tools, 'node_modules/playwright-core'), {
  recursive: true,
});
await cp(
  resolve(projectRoot, 'scripts/inspect-window.mjs'),
  resolve(tools, 'inspect-window.mjs'),
);
const script = await windowsPath(resolve(tools, 'inspect-window.mjs'));
const variables = [
  'FLASHFLOW_NEXT_DEBUG_PORT',
  'FLASHFLOW_NEXT_VITE_PORT',
  'FLASHFLOW_NEXT_EXPECT_HEADING',
  'FLASHFLOW_NEXT_SCREENSHOT',
  'FLASHFLOW_NEXT_HMR_TOKEN',
  'FLASHFLOW_NEXT_HMR_ACTION',
]
  .filter((name) => process.env[name] !== undefined)
  .map((name) => `$env:${name}=${windowsLiteral(process.env[name])}`);
const result = await windowsCommand(
  [
    ...variables,
    '$node=(Get-Command node.exe -ErrorAction Stop).Source',
    `& $node ${windowsLiteral(script)}`,
    'if($LASTEXITCODE -ne 0){throw "Windows WebView2 verification failed"}',
  ].join('; '),
);
console.log(result);
