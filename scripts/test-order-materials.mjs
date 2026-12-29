import assert from 'node:assert/strict';
import { readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { DatabaseSync } from 'node:sqlite';

async function selectProductMaterials(page, temporary, pngFile, mp4File) {
  const documentFile = join(temporary, 'orientacoes.txt');
  const extraImage = join(temporary, 'outra-foto.PNG');
  await writeFile(documentFile, 'Informações conferidas do produto.');
  await writeFile(extraImage, await readFile(pngFile));
  const picker = page.getByLabel('Imagens e arquivos do produto');
  assert.equal(await page.locator('input[type="file"]').count(), 1);
  assert.equal(await picker.getAttribute('multiple'), '');
  assert.ok(!(await picker.getAttribute('accept')).includes('.mp4'));
  await picker.setInputFiles([pngFile, documentFile]);
  await picker.setInputFiles(extraImage);
  const materials = page.getByRole('list', { name: 'Materiais do produto' });
  assert.equal(await materials.getByRole('listitem').count(), 3);
  const primary = page.getByRole('radio', {
    name: 'Principal no Flow: produto.png',
    exact: true,
  });
  assert.equal(await primary.isChecked(), true);
  await page
    .getByRole('radio', {
      name: 'Principal no Flow: outra-foto.PNG',
      exact: true,
    })
    .check();
  assert.equal(await primary.isChecked(), false);
  await page
    .getByRole('button', {
      name: 'Remover material: outra-foto.PNG',
      exact: true,
    })
    .click();
  assert.equal(await primary.isChecked(), true);
  await picker.setInputFiles(extraImage);
  await picker.setInputFiles(mp4File);
  await page
    .getByRole('alert')
    .filter({ hasText: 'ref.mp4: use imagens ou documentos' })
    .waitFor();
  assert.equal(await materials.getByRole('listitem').count(), 3);
}

async function selectCloningVideo(page, pngFile, mp4File) {
  await page.getByRole('button', { name: 'Adicionar formato' }).click();
  const cloneRadio = page.getByRole('radio', { name: 'Clonar vídeo' }).nth(1);
  await cloneRadio.check();
  const cloneRules = page.getByRole('combobox', {
    name: 'Instruções de clonagem',
    exact: true,
  });
  if (await cloneRules.count()) {
    await cloneRules.selectOption('official/clone');
    await cloneRules.selectOption('personal/clone');
  }
  const picker = page.getByLabel('Vídeo MP4 para clonagem');
  assert.equal(await picker.getAttribute('accept'), '.mp4');
  assert.equal(await picker.getAttribute('multiple'), null);
  assert.equal(await page.locator('input[type="file"]').count(), 2);
  await page.getByRole('button', { name: 'Salvar pedido' }).click();
  await page
    .getByRole('alert')
    .filter({ hasText: 'Selecione um vídeo MP4 no campo Vídeo para clonagem.' })
    .waitFor();
  await picker.setInputFiles(pngFile);
  await page
    .getByRole('alert')
    .filter({ hasText: 'produto.png: use um vídeo MP4' })
    .waitFor();
  assert.equal(await page.locator('video').count(), 0);
  await picker.setInputFiles(mp4File);
  await picker.setInputFiles({
    name: 'outro.mp4',
    mimeType: 'video/mp4',
    buffer: await readFile(mp4File),
  });
  assert.equal(
    await page.locator('video[aria-label="Prévia de ref.mp4"]').count(),
    0,
  );
  assert.equal(
    await page.locator('video[aria-label="Prévia de outro.mp4"]').count(),
    1,
  );
  await page.getByRole('button', { name: 'Remover vídeo de clonagem' }).click();
  assert.equal(await page.locator('video').count(), 0);
  await picker.setInputFiles(mp4File);
  await page.getByRole('radio', { name: 'Formatos padrão' }).nth(1).check();
  assert.equal(await picker.count(), 0);
  await cloneRadio.check();
  if (await cloneRules.count()) {
    await cloneRules.selectOption('official/clone');
    await cloneRules.selectOption('personal/clone');
  }
  assert.equal(
    await page.locator('video[aria-label="Prévia de ref.mp4"]').count(),
    1,
  );
}

export async function assertOrderMaterialPickers(
  page,
  temporary,
  pngFile,
  mp4File,
) {
  await selectProductMaterials(page, temporary, pngFile, mp4File);
  await selectCloningVideo(page, pngFile, mp4File);
  await page
    .getByText('Rascunho salvo neste dispositivo', { exact: true })
    .waitFor();
  await page.reload();
  await page
    .getByText('Rascunho salvo neste dispositivo', { exact: true })
    .waitFor();
  assert.equal(
    await page.getByLabel('Nome do produto').inputValue(),
    'Garrafa Térmica',
  );
  assert.equal(
    await page.getByLabel('Nome do pedido').inputValue(),
    'Lote E2E Zappex',
  );
  assert.equal(
    await page
      .getByRole('list', { name: 'Materiais do produto' })
      .getByRole('listitem')
      .count(),
    3,
  );
  assert.equal(
    await page.locator('video[aria-label="Prévia de ref.mp4"]').count(),
    1,
  );
  await page
    .getByRole('button', { name: 'Vídeos gerados', exact: true })
    .click();
  await page.getByRole('button', { name: 'Pedidos', exact: true }).click();
  assert.equal(
    await page
      .getByRole('list', { name: 'Materiais do produto' })
      .getByRole('listitem')
      .count(),
    3,
  );
  assert.equal(
    await page
      .getByRole('radio', {
        name: 'Principal no Flow: produto.png',
        exact: true,
      })
      .isChecked(),
    true,
  );
  assert.equal(
    await page.locator('video[aria-label="Prévia de ref.mp4"]').count(),
    1,
  );
  assert.equal(await page.getByRole('alert').count(), 0);
}

export function assertSavedOrderMaterials(home) {
  const database = new DatabaseSync(join(home, 'data', 'zappex.sqlite'), {
    readOnly: true,
  });
  try {
    const rows = database
      .prepare('SELECT body FROM production_orders WHERE archived_at IS NULL')
      .all();
    assert.equal(rows.length, 1);
    const product = JSON.parse(rows[0].body).products[0];
    const materials = database
      .prepare('SELECT id, name, mime FROM materials')
      .all();
    assert.equal(
      materials.length,
      3,
      'Repeated images must keep material deduplication',
    );
    assert.deepEqual(
      new Set(product.materials),
      new Set(materials.map((material) => material.id)),
    );
    assert.equal(
      materials.find((material) => material.id === product.referenceId).name,
      'produto.png',
    );
    assert.ok(
      materials.some((material) => material.name === 'orientacoes.txt'),
    );
    const video = materials.find((material) => material.mime === 'video/mp4');
    assert.equal(video.name, 'ref.mp4');
    assert.equal(
      product.groups.find((group) => group.format === 'personal/clone')
        .videoReferenceId,
      video.id,
    );
    assert.equal(
      product.groups.find((group) => group.format === 'personal/factory')
        .videoReferenceId,
      undefined,
    );
  } finally {
    database.close();
  }
}
