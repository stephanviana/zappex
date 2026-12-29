import assert from 'node:assert/strict';
import { cp, mkdir, mkdtemp, readFile, stat } from 'node:fs/promises';
import { resolve } from 'node:path';
import { projectRoot } from './build-windows.mjs';
import { stageRulesPackage } from './stage-rules-package.mjs';
import { prepareInstallerTools } from './prepare-installer-tools.mjs';
import {
  windowsCommand,
  windowsLiteral,
  windowsPath,
} from './windows-process.mjs';
const parent = resolve(projectRoot, '.cache/installer-script');
await mkdir(parent, { recursive: true });
const stage = await mkdtemp(resolve(parent, 'check-'));
const metadata = JSON.parse(
  await readFile(resolve(projectRoot, 'package.json'), 'utf8'),
);
const rules = await stageRulesPackage(projectRoot, stage);
await cp(
  resolve(projectRoot, 'branding/zappex.ico'),
  resolve(stage, 'zappex.ico'),
);
await cp(
  resolve(projectRoot, 'THIRD_PARTY_NOTICES.md'),
  resolve(stage, 'THIRD_PARTY_NOTICES.md'),
);
// The preprocessing mode does not compile File commands or produce an installer.
const tools = await prepareInstallerTools();
const output = resolve(stage, 'must-not-be-generated.exe');
const expanded = resolve(stage, 'preprocessed.nsi');
const args = [
  '/SAFEPPO',
  `/DVERSION=${metadata.version}`,
  '/DICON_FILE=zappex.ico',
  `/DRULES_ARCHIVE=${rules.filename}`,
  `/DSTAGE=${await windowsPath(stage)}`,
  `/DOUTPUT=${await windowsPath(output)}`,
  await windowsPath(resolve(projectRoot, 'scripts/installer/zappex.nsi')),
];
await windowsCommand(
  `& ${windowsLiteral(await windowsPath(tools.compiler))} ${args.map(windowsLiteral).join(' ')} | Set-Content -Encoding UTF8 -LiteralPath ${windowsLiteral(await windowsPath(expanded))}; if($LASTEXITCODE -ne 0){throw 'NSIS preprocessing failed'}`,
);
assert.equal(
  await stat(output).catch(() => null),
  null,
  'Preprocessing generated an executable unexpectedly.',
);
const source = await readFile(expanded, 'utf8');
assert.ok(source.includes('Function CheckExecutableAvailable'));
assert.ok(source.includes('Function un.CheckExecutableAvailable'));
assert.ok(source.includes(rules.filename));
assert.ok(source.includes('SetOverwrite off'));
assert.ok(!source.includes('Delete "$INSTDIR\\creative-rules\\base.md"'));
console.log(
  'Pinned NSIS preprocessing passed. No installer or distribution executable was generated.',
);
