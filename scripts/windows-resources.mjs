import { Buffer } from 'node:buffer';
import { readFile, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import * as ResEdit from 'resedit';

export async function applyWindowsResources(destination, root) {
  const metadata = JSON.parse(
    await readFile(resolve(root, 'package.json'), 'utf8'),
  );
  if (!/^\d+\.\d+\.\d+$/.test(metadata.version))
    throw Error('Windows resources require a three-part numeric version.');
  const executable = ResEdit.NtExecutable.from(await readFile(destination));
  const resources = ResEdit.NtExecutableResource.from(executable);
  const icon = ResEdit.Data.IconFile.from(
    await readFile(resolve(root, 'branding/flashflow.ico')),
  );
  ResEdit.Resource.IconGroupEntry.replaceIconsForResource(
    resources.entries,
    1,
    1033,
    icon.icons.map((item) => item.data),
  );
  const version = ResEdit.Resource.VersionInfo.createEmpty();
  version.lang = 1033;
  version.setFileVersion(`${metadata.version}.0`, 1033);
  version.setProductVersion(`${metadata.version}.0`, 1033);
  version.setStringValues(
    { lang: 1033, codepage: 1200 },
    {
      FileDescription: 'FlashFlow',
      ProductName: 'FlashFlow',
      OriginalFilename: 'flashflow.exe',
      InternalName: 'flashflow',
    },
  );
  version.outputToResourceEntries(resources.entries);
  resources.outputResource(executable);
  await writeFile(destination, Buffer.from(executable.generate()));
}
