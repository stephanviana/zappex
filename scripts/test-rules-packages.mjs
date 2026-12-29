import assert from 'node:assert/strict';
import { Buffer } from 'node:buffer';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { mkdir, writeFile, readFile } from 'node:fs/promises';
import { join } from 'node:path';
const execute = promisify(execFile);

async function archiveFixture(directory, version, extra) {
  const source = join(directory, version);
  await mkdir(join(source, 'formatos'), { recursive: true });
  await writeFile(join(source, 'base.md'), `Base oficial ${version}`);
  await writeFile(join(source, 'manifest.json'), JSON.stringify({ version }));
  await writeFile(
    join(source, 'formatos/modelo.md'),
    `# Modelo oficial\nInstruções ${version}`,
  );
  if (extra)
    await writeFile(
      join(source, 'formatos/adicional.md'),
      '# Formato adicional',
    );
  const archive = join(directory, `${version}.zip`);
  await execute(
    'go',
    ['run', './cmd/package-rules', '--directory', source, '--file', archive],
    { env: { ...process.env, CGO_ENABLED: '0' } },
  );
  return archive;
}

export async function assertRulesPackages(page, temporary) {
  const root = join(temporary, 'package-manager');
  const first = await archiveFixture(root, '2.3.0', true);
  const next = await archiveFixture(root, '2.4.0', false);
  const personal = join(
    temporary,
    'rw-home/biblioteca/formatos/modelo-local.md',
  );
  // Preserve a user-owned document alongside two successive official releases.
  const before = await readFile(personal, 'utf8');
  await page
    .getByRole('button', { name: 'Pacote Creative Rules', exact: true })
    .click();
  const dialog = page.getByRole('dialog', {
    name: 'Pacote Creative Rules',
    exact: true,
  });
  await page.waitForFunction(
    () => !document.querySelector('dialog[open] input[type="file"]')?.disabled,
  );
  const picker = dialog.getByLabel('Arquivo do pacote Creative Rules');
  await picker.setInputFiles(first);
  await dialog.getByRole('heading', { name: '2.3.0', exact: true }).waitFor();
  await page.setViewportSize({ width: 320, height: 640 });
  assert.equal(
    await dialog.evaluate((node) => node.scrollWidth > node.clientWidth),
    false,
  );
  await page.setViewportSize({ width: 1440, height: 900 });
  await dialog
    .getByRole('button', { name: 'Instalar pacote', exact: true })
    .click();
  await dialog.getByText('2.3.0 · 2 formatos', { exact: true }).waitFor();
  await picker.setInputFiles({
    name: 'invalid.zip',
    mimeType: 'application/zip',
    buffer: Buffer.from('invalid'),
  });
  await dialog.getByRole('alert').waitFor();
  assert.equal(
    await dialog
      .getByRole('button', { name: 'Instalar pacote', exact: true })
      .isDisabled(),
    true,
  );
  assert.equal(
    await dialog.getByText('2.3.0 · 2 formatos', { exact: true }).count(),
    1,
  );
  await picker.setInputFiles(next);
  await dialog.getByRole('heading', { name: '2.4.0', exact: true }).waitFor();
  await dialog
    .getByRole('button', { name: 'Instalar pacote', exact: true })
    .click();
  await dialog.getByText('2.4.0 · 1 formato', { exact: true }).waitFor();
  await dialog
    .getByRole('button', { name: 'Fechar pacote Creative Rules' })
    .click();
  await page.getByRole('button', { name: 'Todos', exact: false }).click();
  assert.equal(
    await page
      .getByRole('listitem')
      .filter({ hasText: 'Formato adicional' })
      .count(),
    0,
  );
  assert.equal(
    await page
      .getByRole('listitem')
      .filter({ hasText: 'Modelo pessoal' })
      .count(),
    1,
  );
  assert.equal(await readFile(personal, 'utf8'), before);
  await page
    .getByRole('button', { name: 'Pacote Creative Rules', exact: true })
    .click();
  await dialog.getByText('2.4.0 · 1 formato', { exact: true }).waitFor();
  await dialog
    .getByRole('button', { name: 'Fechar pacote Creative Rules' })
    .click();
}
