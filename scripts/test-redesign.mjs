import assert from 'node:assert/strict';
import {
  assertEnvironmentDiagnostics,
  assertReopenGuide,
} from './test-onboarding.mjs';
import { assertRulesPackages } from './test-rules-packages.mjs';
import {
  assertGeneralRules,
  assertPersonalCloneEditing,
  assertSameIDPersonalCopy,
} from './test-library.mjs';
import { resolve } from 'node:path';
export async function assertB2Frame(page) {
  await page.setViewportSize({ width: 1440, height: 900 });
  const metrics = await page.evaluate(() => {
    const sidebar = document.querySelector('.sidebar').getBoundingClientRect();
    const header = document
      .querySelector('.screen:not([hidden]) > .screen-header')
      .getBoundingClientRect();
    return {
      sidebarWidth: sidebar.width,
      headerTop: header.top,
      headerHeight: header.height,
      fontSize: globalThis.getComputedStyle(document.documentElement).fontSize,
    };
  });
  assert.equal(
    metrics.sidebarWidth,
    223,
    'B2 uses a 222px sidebar and a 1px divider',
  );
  assert.equal(
    metrics.headerTop,
    0,
    'Feedback must not shift the B2 page header',
  );
  assert.equal(
    metrics.headerHeight,
    79,
    'B2 header height must remain consistent',
  );
  assert.equal(
    metrics.fontSize,
    '16px',
    'Tailwind rem sizes must preserve the B2 control scale',
  );
}
export async function assertOrderFrames(page) {
  await assertB2Frame(page);
  const editor = page.locator('.order-editor');
  for (const [width, height, left, suffix] of [
    [1440, 900, 249, 'preenchido'],
    [1080, 768, 99, 'compacto'],
  ]) {
    await page.setViewportSize({ width, height });
    await editor.locator('.order-panel-scroll').evaluate((pane) => {
      pane.scrollTop = 0;
    });
    const box = await editor.boundingBox();
    assert.equal(box.x, left);
    assert.equal(box.y, 103);
    assert.equal(box.y + box.height, height - 24);
    const summary = await editor.locator('.format-summary').boundingBox();
    const scroll = await editor.locator('.order-panel-scroll').boundingBox();
    assert.ok(
      summary.y + summary.height <= scroll.y + scroll.height,
      `MP4 and format actions should fit above the footer at ${width}`,
    );
    await page.screenshot({
      path: resolve(`.cache/redesign-pedido-${suffix}.png`),
      fullPage: true,
    });
  }
  await page.setViewportSize({ width: 1440, height: 900 });
}
async function capture(page, filename) {
  const dismiss = page.getByRole('button', {
    name: 'Fechar aviso',
    exact: true,
  });
  if (await dismiss.isVisible()) await dismiss.click();
  await assertB2Frame(page);
  await page.screenshot({ path: resolve(filename), fullPage: true });
}
export async function assertDraftTabs(page) {
  await page.getByRole('button', { name: 'Adicionar produto' }).click();
  await page
    .getByLabel('Nome do produto', { exact: true })
    .fill('Segundo produto');
  await page.getByRole('tab', { name: /01 Garrafa Térmica/ }).click();
  assert.equal(
    await page.getByLabel('Nome do produto', { exact: true }).inputValue(),
    'Garrafa Térmica',
  );
  await page.getByRole('tab', { name: /02 Segundo produto/ }).click();
  assert.equal(
    await page.getByLabel('Nome do produto', { exact: true }).inputValue(),
    'Segundo produto',
  );
  await page
    .getByRole('button', { name: 'Remover produto', exact: true })
    .click();
  assert.equal(
    await page.getByLabel('Nome do produto', { exact: true }).inputValue(),
    'Garrafa Térmica',
  );
}
export async function assertFormatTarget(page) {
  await page
    .getByRole('radio', { name: 'Formatos padrão', exact: true })
    .nth(1)
    .check();
  await page
    .getByRole('combobox', { name: 'Formato', exact: true })
    .nth(1)
    .selectOption('personal/modelo-local');
  await page
    .getByRole('button', { name: 'Editar formato', exact: true })
    .click();
  const dialog = page.getByRole('dialog', { name: 'Formato pessoal' });
  await dialog.getByText('Editando Modelo pessoal', { exact: true }).waitFor();
  await page.waitForFunction(
    () =>
      document.querySelector('dialog[open] textarea')?.value ===
      '# Modelo pessoal\nEditado',
  );
  assert.equal(
    await dialog.getByLabel('Instruções em Markdown').inputValue(),
    '# Modelo pessoal\nEditado',
  );
  await dialog.getByRole('button', { name: 'Fechar editor' }).click();
  await dialog.waitFor({ state: 'hidden' });
  await page
    .getByRole('radio', { name: 'Clonar vídeo', exact: true })
    .nth(1)
    .check();
  const rules = page.getByRole('combobox', {
    name: 'Instruções de clonagem',
    exact: true,
  });
  assert.equal(await rules.inputValue(), 'official/clone');
  await rules.selectOption('personal/clone');
}
async function responsive(page) {
  for (const width of [320, 768, 1080, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    assert.equal(
      await page.evaluate(
        () => document.documentElement.scrollWidth > globalThis.innerWidth,
      ),
      false,
      `Overflow at ${width}`,
    );
  }
}
export async function assertRedesignScreens(page, temporary) {
  await page.setViewportSize({ width: 1440, height: 900 });
  await capture(page, '.cache/redesign-fila.png');
  await page.getByRole('button', { name: 'Biblioteca', exact: true }).click();
  await page
    .getByRole('heading', { name: 'Biblioteca', exact: true })
    .waitFor();
  await page.getByRole('button', { name: 'Pessoais', exact: false }).click();
  await page
    .getByRole('listitem')
    .filter({ hasText: 'Modelo pessoal' })
    .click();
  assert.match(
    await page.getByLabel('Origem da personalização').innerText(),
    /Personalizado de Modelo oficial · Creative Rules local-[a-f0-9]{12}/,
  );
  await assertGeneralRules(page);
  await assertPersonalCloneEditing(page);
  await assertRulesPackages(page, temporary);
  await assertSameIDPersonalCopy(page);
  await page.getByRole('button', { name: 'Novo formato', exact: true }).click();
  const editor = page.getByRole('dialog', { name: 'Formato pessoal' });
  await editor.getByLabel('Identificador da cópia').fill('modelo-local');
  assert.equal(
    await editor.getByRole('button', { name: 'Salvar cópia' }).isDisabled(),
    true,
  );
  await editor.getByLabel('Identificador da cópia').fill('cinematico');
  await editor
    .getByLabel('Instruções em Markdown')
    .fill('# Cinemático\n\n## Cena\nUma única cena, sem fala.');
  const section = editor
    .locator('.editor-outline-item')
    .filter({ hasText: 'Cena' });
  await section.click();
  assert.equal(await section.getAttribute('aria-current'), 'location');
  assert.equal(
    await editor.locator('.editor-gutter [data-active="true"]').innerText(),
    '3',
  );
  assert.equal((await editor.boundingBox()).width, 1080);
  await page.screenshot({
    path: resolve('.cache/redesign-editor.png'),
    fullPage: true,
  });
  await page.setViewportSize({ width: 320, height: 640 });
  assert.equal(await editor.locator('.format-editor-aside').isVisible(), false);
  assert.ok((await editor.locator('textarea').boundingBox()).width >= 180);
  assert.equal(
    await editor.evaluate((dialog) => dialog.scrollWidth > dialog.clientWidth),
    false,
  );
  await page.setViewportSize({ width: 1440, height: 900 });
  await editor.press('Escape');
  await editor
    .getByRole('alertdialog', { name: 'Descartar alterações' })
    .waitFor();
  await editor.getByRole('button', { name: 'Continuar editando' }).click();
  await editor.getByRole('button', { name: 'Salvar cópia' }).click();
  await editor.waitFor({ state: 'hidden' });
  await page.getByRole('listitem').filter({ hasText: 'Cinemático' }).waitFor();
  await responsive(page);
  await capture(page, '.cache/redesign-biblioteca.png');
  await page
    .getByRole('button', { name: 'Configurações', exact: true })
    .click();
  await page.getByRole('radio', { name: 'Compacta', exact: true }).click();
  await page.getByRole('switch', { name: 'Recolher menu lateral' }).click();
  await page
    .getByRole('button', { name: 'Salvar alterações', exact: true })
    .click();
  await page.waitForFunction(
    () =>
      document.querySelector('.app-shell')?.getAttribute('data-density') ===
      'compact',
  );
  assert.equal(
    await page.locator('.app-shell').getAttribute('data-collapsed'),
    'true',
  );
  await page.getByRole('radio', { name: 'Confortável', exact: true }).click();
  await page.getByRole('switch', { name: 'Recolher menu lateral' }).click();
  await page
    .getByRole('button', { name: 'Salvar alterações', exact: true })
    .click();
  await responsive(page);
  await capture(page, '.cache/redesign-configuracoes.png');
  await page
    .getByRole('button', { name: 'Sobre o Zappex', exact: true })
    .click();
  const about = page.getByRole('dialog', {
    name: 'Sobre o Zappex',
    exact: true,
  });
  await about
    .getByRole('heading', { name: /Zappex · \d+\.\d+\.\d+/ })
    .waitFor();
  await about
    .getByRole('heading', { name: 'Histórico de alterações', exact: true })
    .waitFor();
  await about
    .getByRole('button', { name: 'Fechar histórico de alterações' })
    .click();
  await assertReopenGuide(page);
  await page.getByRole('button', { name: 'Conexões', exact: true }).click();
  await assertEnvironmentDiagnostics(page);
  await responsive(page);
  await capture(page, '.cache/redesign-conexoes.png');
  await page
    .getByRole('button', { name: 'Vídeos gerados', exact: true })
    .click();
  await page
    .getByRole('heading', { name: 'Vídeo de teste', exact: true })
    .waitFor();
  await responsive(page);
  await capture(page, '.cache/redesign-videos.png');
  const state = page.getByRole('cell', { name: 'Confirmado', exact: true });
  assert.equal(await state.isVisible(), true);
  const details = await page.locator('.video-details').boundingBox();
  assert.equal(details.y + details.height, 876);
  assert.ok(Math.abs(details.x - 1010) < 1);
  await page.getByRole('button', { name: 'Pedidos', exact: true }).click();
  await capture(page, '.cache/redesign-pedidos.png');
  await page.reload();
  await page.waitForFunction(
    () =>
      document.querySelector('.app-shell')?.getAttribute('data-density') ===
      'comfortable',
  );
}
