import { spawn } from 'node:child_process';
import { mkdir } from 'node:fs/promises';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { applyWindowsResources } from './windows-resources.mjs';

export const projectRoot = resolve(
  dirname(fileURLToPath(import.meta.url)),
  '..',
);

export async function buildWindows(
  destination = resolve(projectRoot, 'bin/flashflow.exe'),
  { development = false } = {},
) {
  await mkdir(dirname(destination), { recursive: true });
  const args = ['build', '-trimpath'];
  if (!development)
    args.push('-tags', 'production', '-ldflags', '-s -w -H=windowsgui');
  const child = spawn('go', [...args, '-o', destination, '.'], {
    cwd: projectRoot,
    env: { ...process.env, GOOS: 'windows', GOARCH: 'amd64', CGO_ENABLED: '0' },
    stdio: 'inherit',
  });
  await new Promise((resolveBuild, reject) => {
    child.once('error', reject);
    child.once('exit', (code) =>
      code === 0
        ? resolveBuild()
        : reject(Error(`Windows cross compilation failed (${code})`)),
    );
  });
  if (!development) await applyWindowsResources(destination, projectRoot);
  return destination;
}

if (
  process.argv[1] &&
  resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  console.log(await buildWindows());
}
