import assert from 'node:assert/strict';
export async function dismissInitialGuide(page) {
  const guide = page.getByRole('dialog', {
    name: 'Primeiros passos no Zappex',
    exact: true,
  });
  await guide.waitFor();
  await page.setViewportSize({ width: 320, height: 640 });
  assert.equal(
    await guide.evaluate((node) => node.scrollWidth > node.clientWidth),
    false,
  );
  await page.setViewportSize({ width: 1440, height: 900 });
  await guide
    .getByRole('button', { name: 'Continuar depois', exact: true })
    .click();
  await guide.waitFor({ state: 'hidden' });
}
export async function assertEnvironmentDiagnostics(page) {
  await page
    .getByRole('button', { name: 'Verificar ambiente', exact: true })
    .click();
  const dialog = page.getByRole('dialog', {
    name: 'Diagnóstico do ambiente',
    exact: true,
  });
  const copy = dialog.getByRole('button', {
    name: 'Copiar relatório',
    exact: true,
  });
  await page.waitForFunction(
    () =>
      !Array.from(document.querySelectorAll('dialog[open] button')).find(
        (button) => button.textContent === 'Copiar relatório',
      )?.disabled,
  );
  assert.equal(await copy.isDisabled(), false);
  for (const label of [
    'Google Chrome',
    'WebView2',
    'Interface desktop',
    'Biblioteca criativa',
    'Banco de dados',
    'Integridade da instalação',
  ]) {
    if (label === 'WebView2') continue;
    await dialog.getByRole('heading', { name: label, exact: true }).waitFor();
  }
  await page.setViewportSize({ width: 320, height: 640 });
  assert.equal(
    await dialog.evaluate((node) => node.scrollWidth > node.clientWidth),
    false,
  );
  await page.setViewportSize({ width: 1440, height: 900 });
  await dialog
    .getByRole('button', { name: 'Fechar diagnóstico do ambiente' })
    .click();
}
export async function assertReopenGuide(page) {
  await page
    .getByRole('button', { name: 'Primeiros passos', exact: true })
    .click();
  const guide = page.getByRole('dialog', {
    name: 'Primeiros passos no Zappex',
    exact: true,
  });
  await guide
    .getByRole('button', { name: 'Criar meu primeiro pedido', exact: true })
    .click();
  await guide.waitFor({ state: 'hidden' });
  await page.reload();
  await page
    .getByRole('heading', { name: 'Pedidos salvos', exact: true })
    .waitFor();
  assert.equal(await guide.isVisible(), false);
}
