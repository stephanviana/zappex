import { createHash } from 'node:crypto';
import {
  cp,
  mkdir,
  mkdtemp,
  readFile,
  readdir,
  stat,
  writeFile,
} from 'node:fs/promises';
import { resolve } from 'node:path';
import { projectRoot } from './build-windows.mjs';
import { prepareInstallerTools } from './prepare-installer-tools.mjs';
import {
  windowsCommand,
  windowsLiteral,
  windowsPath,
} from './windows-process.mjs';

const metadata = JSON.parse(
  await readFile(resolve(projectRoot, 'package.json'), 'utf8'),
);
if (!/^\d+\.\d+\.\d+$/.test(metadata.version))
  throw Error('The Windows installer requires a three-part numeric version.');

const stageRoot = resolve(projectRoot, '.cache/installer-stage');
await mkdir(stageRoot, { recursive: true });
const stage = await mkdtemp(resolve(stageRoot, `${metadata.version}-`));
const release = resolve(projectRoot, 'release');
await mkdir(stage, { recursive: true });
await mkdir(release, { recursive: true });

const iconBytes = await readFile(
  resolve(projectRoot, 'branding/flashflow.ico'),
);
const iconHash = createHash('sha256').update(iconBytes).digest('hex');
const iconFilename = `flashflow-icon-${iconHash.slice(0, 12)}.ico`;
const files = ['flashflow.exe', 'THIRD_PARTY_NOTICES.md', iconFilename];
await cp(resolve(projectRoot, 'bin/flashflow.exe'), resolve(stage, files[0]));
await cp(resolve(projectRoot, files[1]), resolve(stage, files[1]));
await cp(
  resolve(projectRoot, 'branding/flashflow.ico'),
  resolve(stage, files[2]),
);
const rules = ['base.md', 'README.md', 'manifest.json'];
for (const item of await readdir(
  resolve(projectRoot, 'creative-rules/formatos'),
))
  if (/^[a-z0-9-]+\.md$/.test(item)) rules.push(`formatos/${item}`);
for (const relative of rules) {
  const target = resolve(stage, 'creative-rules', relative);
  await mkdir(resolve(target, '..'), { recursive: true });
  await cp(resolve(projectRoot, 'creative-rules', relative), target);
  files.push(`creative-rules/${relative}`);
}
const payload = {};
for (const relative of files)
  payload[relative] = createHash('sha256')
    .update(await readFile(resolve(stage, relative)))
    .digest('hex');
await writeFile(
  resolve(stage, 'install-manifest.json'),
  JSON.stringify(
    { product: 'FlashFlow', version: metadata.version, payload },
    null,
    2,
  ) + '\n',
);
await writeFile(
  resolve(stage, 'uninstall-rules.nsh'),
  rules
    .map(
      (relative) =>
        `Delete "$INSTDIR\\creative-rules\\${relative.replaceAll('/', '\\')}"`,
    )
    .join('\n') + '\n',
);

const tools = await prepareInstallerTools();
const filename = `FlashFlow-Setup-${metadata.version}.exe`;
const output = resolve(release, filename);
const script = resolve(projectRoot, 'scripts/installer/flashflow.nsi');
const argumentsList = [
  '/V2',
  '/NOCD',
  `/DVERSION=${metadata.version}`,
  `/DICON_FILE=${iconFilename}`,
  `/DSTAGE=${await windowsPath(stage)}`,
  `/DOUTPUT=${await windowsPath(output)}`,
  await windowsPath(script),
];
const started = Date.now();
const compilerOutput = await windowsCommand(
  `& ${windowsLiteral(await windowsPath(tools.compiler))} ${argumentsList.map(windowsLiteral).join(' ')}; if ($LASTEXITCODE -ne 0) { throw 'NSIS compilation failed' }`,
);
if (compilerOutput) console.log(compilerOutput);
const artifact = await stat(output);
if (artifact.size < 100_000 || artifact.mtimeMs < started - 2_000)
  throw Error('NSIS did not produce a new, complete installer.');
const digest = createHash('sha256')
  .update(await readFile(output))
  .digest('hex');
await writeFile(`${output}.sha256`, `${digest}  ${filename}\n`);
await writeFile(
  `${output}.json`,
  JSON.stringify(
    {
      product: 'FlashFlow',
      version: metadata.version,
      bytes: artifact.size,
      sha256: digest,
      nsis: tools,
      payload,
    },
    null,
    2,
  ) + '\n',
);
console.log(
  JSON.stringify({ installer: output, bytes: artifact.size, sha256: digest }),
);
