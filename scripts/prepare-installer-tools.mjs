import { Buffer } from 'node:buffer';
import { createHash } from 'node:crypto';
import { mkdir, readFile, stat, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { projectRoot } from './build-windows.mjs';
import {
  windowsCommand,
  windowsLiteral,
  windowsPath,
} from './windows-process.mjs';

const version = '3.12';
const checksum =
  '56581f90db321581c5381193d796fffcf2d24b2f8fed2160a6c6a3baa67f2c4f';
const source = `https://downloads.sourceforge.net/project/nsis/NSIS%203/${version}/nsis-${version}.zip`;

export async function prepareInstallerTools() {
  const directory = resolve(projectRoot, '.cache/installer-tools', version);
  const archive = resolve(directory, `nsis-${version}.zip`);
  const compiler = resolve(directory, `nsis-${version}/makensis.exe`);
  await mkdir(directory, { recursive: true });
  let bytes;
  try {
    bytes = await readFile(archive);
  } catch (error) {
    if (error.code !== 'ENOENT') throw error;
    const response = await fetch(source, {
      signal: AbortSignal.timeout(120_000),
    });
    if (!response.ok)
      throw Error(`NSIS download failed: ${response.status}`, { cause: error });
    bytes = Buffer.from(await response.arrayBuffer());
  }
  if (createHash('sha256').update(bytes).digest('hex') !== checksum)
    throw Error('The NSIS archive does not match its pinned SHA-256.');
  await writeFile(archive, bytes);
  if (!(await stat(compiler).catch(() => null))) {
    await windowsCommand(
      `Expand-Archive -LiteralPath ${windowsLiteral(await windowsPath(archive))} -DestinationPath ${windowsLiteral(await windowsPath(directory))} -Force`,
    );
  }
  const reported = await windowsCommand(
    `& ${windowsLiteral(await windowsPath(compiler))} '/VERSION'; if ($LASTEXITCODE -ne 0) { throw 'NSIS version check failed' }`,
  );
  if (reported.trim() !== `v${version}`)
    throw Error(`Unexpected NSIS compiler version: ${reported}`);
  return { compiler, version, checksum, source };
}
