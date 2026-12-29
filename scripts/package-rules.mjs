import { mkdir, readFile } from 'node:fs/promises';
import { spawn } from 'node:child_process';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
const root = fileURLToPath(new URL('..', import.meta.url));
const source = resolve(root, process.argv[2] ?? 'creative-rules');
const metadata = JSON.parse(
  await readFile(resolve(source, 'manifest.json'), 'utf8'),
);
if (!/^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$/.test(metadata.version)) {
  throw Error('O pacote precisa de uma versão válida no manifest.json.');
}
const output = resolve(
  root,
  'release',
  `Creative-Rules-${metadata.version}.zip`,
);
await mkdir(resolve(root, 'release'), { recursive: true });
const child = spawn(
  'go',
  ['run', './cmd/package-rules', '--directory', source, '--file', output],
  {
    cwd: root,
    env: { ...process.env, CGO_ENABLED: '0' },
    stdio: 'inherit',
  },
);
await new Promise((resolveRun, reject) => {
  child.once('error', reject);
  child.once('exit', (code) =>
    code === 0
      ? resolveRun()
      : reject(Error(`Falha no empacotamento (${code}).`)),
  );
});
