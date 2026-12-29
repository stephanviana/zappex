import { createHash } from 'node:crypto';
import { readFile, rename, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

// Only prepares a sidecar archive. No compiler, installer or existing
// installation is run by this function.
export async function stageRulesPackage(projectRoot, stage) {
  const source = resolve(projectRoot, 'creative-rules');
  const metadata = JSON.parse(
    await readFile(resolve(source, 'manifest.json'), 'utf8'),
  );
  if (!/^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$/.test(metadata.version))
    throw Error('Creative Rules version is invalid.');
  const temporary = resolve(stage, 'creative-rules-payload.zip');
  await promisify(execFile)(
    'go',
    ['run', './cmd/package-rules', '--directory', source, '--file', temporary],
    { cwd: projectRoot, env: { ...process.env, CGO_ENABLED: '0' } },
  );
  const digest = createHash('sha256')
    .update(await readFile(temporary))
    .digest('hex');
  const filename = `creative-rules-${metadata.version}-${digest.slice(0, 12)}.zip`;
  await rename(temporary, resolve(stage, filename));
  await writeFile(
    resolve(stage, 'creative-rules-package.json'),
    JSON.stringify({ file: filename }, null, 2) + '\n',
  );
  return {
    version: metadata.version,
    filename,
    files: [filename, 'creative-rules-package.json'],
  };
}
