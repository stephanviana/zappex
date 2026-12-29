import assert from 'node:assert/strict';

export async function assertGeneralRules(page) {
  await page
    .getByRole('button', { name: 'Regras gerais', exact: true })
    .click();
  const dialog = page.getByRole('dialog', {
    name: 'Regras gerais',
    exact: true,
  });
  const select = dialog.getByLabel('Modo das regras gerais');
  const text = dialog.getByLabel('Instruções gerais pessoais');
  await select.waitFor();
  const initialMode = await select.inputValue();
  const initialText = await text.inputValue();
  await select.selectOption('complementary');
  await text.fill('Prefira um tom acolhedor e preserve os fatos do produto.');
  await dialog
    .getByRole('button', { name: 'Salvar regras gerais', exact: true })
    .click();
  await dialog.waitFor({ state: 'hidden' });
  await page
    .getByRole('button', { name: 'Regras gerais', exact: true })
    .click();
  await select.waitFor();
  assert.equal(await select.inputValue(), 'complementary');
  assert.match(await text.inputValue(), /tom acolhedor/);
  await page.setViewportSize({ width: 320, height: 640 });
  assert.equal(
    await dialog.evaluate((node) => node.scrollWidth > node.clientWidth),
    false,
  );
  await page.setViewportSize({ width: 1440, height: 900 });
  await select.selectOption('personal');
  await dialog
    .getByRole('button', { name: 'Salvar regras gerais', exact: true })
    .click();
  await dialog.waitFor({ state: 'hidden' });
  await page
    .getByRole('button', { name: 'Regras gerais', exact: true })
    .click();
  await select.waitFor();
  assert.equal(await select.inputValue(), 'personal');
  await text.fill('Alteração que será descartada.');
  await dialog.press('Escape');
  await dialog
    .getByText('Descartar alterações não salvas?', { exact: true })
    .waitFor();
  await dialog
    .getByRole('button', { name: 'Continuar editando', exact: true })
    .click();
  await select.selectOption(initialMode);
  await text.fill(initialText);
  await dialog
    .getByRole('button', { name: 'Salvar regras gerais', exact: true })
    .click();
  await dialog.waitFor({ state: 'hidden' });
}

export async function assertSameIDPersonalCopy(page) {
  const create = page.getByRole('button', {
    name: 'Novo formato',
    exact: true,
  });
  await create.click();
  const dialog = page.getByRole('dialog', { name: 'Formato pessoal' });
  await dialog.getByLabel('Identificador da cópia').fill('modelo');
  await dialog
    .getByLabel('Instruções em Markdown')
    .fill('# Modelo oficial\nEsta é a cópia pessoal independente.');
  const save = dialog.getByRole('button', {
    name: 'Salvar cópia',
    exact: true,
  });
  assert.equal(await save.isDisabled(), false);
  await save.click();
  await dialog.waitFor({ state: 'hidden' });
  await page.getByRole('button', { name: 'Todos', exact: false }).click();
  const entries = page
    .getByRole('listitem')
    .filter({ hasText: 'Modelo oficial' });
  assert.equal(await entries.count(), 2);
  assert.equal(await entries.getByText('Oficial', { exact: true }).count(), 1);
  assert.equal(await entries.getByText('Pessoal', { exact: true }).count(), 1);
}

export async function assertPersonalCloneEditing(page) {
  await page.getByRole('button', { name: 'Pessoais', exact: false }).click();
  await page.getByRole('listitem').filter({ hasText: 'Clonagem' }).click();
  await page
    .getByRole('button', { name: 'Editar formato', exact: true })
    .click();
  const editor = page.getByRole('dialog', { name: 'Formato pessoal' });
  await editor
    .getByLabel('Instruções em Markdown')
    .fill('# Clonagem pessoal\nUse o MP4 e preserve a identidade do produto.');
  await editor
    .getByRole('button', { name: 'Salvar alterações', exact: true })
    .click();
  await editor.waitFor({ state: 'hidden' });
  await page
    .getByRole('listitem')
    .filter({ hasText: 'Clonagem pessoal' })
    .waitFor();
}
