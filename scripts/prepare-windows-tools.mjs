import { cp, mkdir, realpath } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { basename, dirname, resolve } from 'node:path';
import { projectRoot } from './build-windows.mjs';

const require = createRequire(import.meta.url);

export async function prepareWindowsTools(sources) {
  const directory = resolve(projectRoot, '.cache/windows-tools');
  const core = dirname(
    await realpath(require.resolve('playwright-core/package.json')),
  );
  await mkdir(resolve(directory, 'node_modules'), { recursive: true });
  await cp(core, resolve(directory, 'node_modules/playwright-core'), {
    recursive: true,
  });
  for (const source of sources)
    await cp(source, resolve(directory, basename(source)));
  return directory;
}
