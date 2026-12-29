import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { readFile, writeFile, mkdir } from 'node:fs/promises';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { Buffer } from 'node:buffer';
import { chromium } from 'playwright-core';
import { storageSnapshot } from './windows-production-storage.mjs';
const [stage, receiptFile] = process.argv.slice(2);
const session = JSON.parse(await readFile(receiptFile, 'utf8'));
assert.equal(process.platform, 'win32');
assert.equal(session.isolated, true);
const home = session.environment.ZAPPEX_HOME;
const proofFile = join(home, 'interface-proof.json');
const browser = await chromium.connectOverCDP(
  `http://127.0.0.1:${session.debugPort}`,
);
const page = browser
  .contexts()
  .flatMap((context) => context.pages())
  .find(
    (candidate) =>
      new URL(candidate.url()).port === new URL(session.frontend).port,
  );
assert.ok(page, 'The isolated Zappex WebView was not found.');
async function binding(method, ...args) {
  return page.evaluate(
    async ({ method, args }) => {
      const backend = await import('/src/lib/backend.ts');
      return backend.callService(method, ...args);
    },
    { method, args },
  );
}
async function showOrderForm() {
  await page.getByRole('button', { name: 'Pedidos', exact: true }).click();
  const name = page.getByLabel('Nome do pedido', { exact: true });
  if (!(await name.isVisible())) await page.locator('.orders-toggle').click();
  await name.waitFor();
}
async function assertRestoredDraft() {
  await showOrderForm();
  await page
    .getByText('Rascunho salvo neste dispositivo', { exact: true })
    .waitFor({ state: 'attached' });
  assert.equal(
    await page.getByLabel('Nome do pedido', { exact: true }).inputValue(),
    'Rascunho Windows Zappex',
  );
  assert.equal(
    await page.getByLabel('Nome do produto', { exact: true }).inputValue(),
    'Produto sintético',
  );
  assert.equal(
    await page
      .getByRole('list', { name: 'Materiais do produto' })
      .getByRole('listitem')
      .count(),
    1,
  );
  assert.equal(
    await page
      .getByRole('radio', {
        name: 'Principal no Flow: native-ui.png',
        exact: true,
      })
      .isChecked(),
    true,
  );
}
try {
  await page.getByRole('button', { name: 'Pedidos', exact: true }).waitFor();
  assert.equal(await page.title(), 'Zappex');
  const report = await binding('Diagnostics');
  assert.equal(report.platform, 'windows/amd64');
  assert.equal(
    report.checks.find((check) => check.id === 'webview').state,
    'ok',
  );
  assert.equal(
    report.checks.find((check) => check.id === 'database').state,
    'ok',
  );
  if (stage === 'prepare') {
    const snapshot = storageSnapshot(session);
    const work = join(home, 'ui-' + randomUUID());
    await mkdir(join(work, 'formatos'), { recursive: true });
    await writeFile(
      join(work, 'manifest.json'),
      JSON.stringify({ version: '9.0.0' }),
    );
    await writeFile(
      join(work, 'base.md'),
      'Regras sintéticas para validação nativa.',
    );
    await writeFile(
      join(work, 'formatos/native.md'),
      '# Nativo sintético\nUma única cena sem fala.',
    );
    const archive = join(work, 'rules.zip');
    await promisify(execFile)(
      session.path,
      ['--library', 'package', '--directory', work, '--file', archive],
      { env: { ...process.env, ...session.environment }, windowsHide: true },
    );
    await page.getByRole('button', { name: 'Biblioteca', exact: true }).click();
    await page
      .getByRole('button', { name: 'Pacote Creative Rules', exact: true })
      .click();
    const manager = page.getByRole('dialog', {
      name: 'Pacote Creative Rules',
      exact: true,
    });
    await page.waitForFunction(
      () =>
        !document.querySelector('dialog[open] input[type="file"]')?.disabled,
    );
    await manager
      .getByLabel('Arquivo do pacote Creative Rules')
      .setInputFiles(archive);
    await manager
      .getByRole('heading', { name: '9.0.0', exact: true })
      .waitFor();
    await manager
      .getByRole('button', { name: 'Instalar pacote', exact: true })
      .click();
    await manager.getByText('9.0.0 · 1 formato', { exact: true }).waitFor();
    await manager
      .getByRole('button', { name: 'Fechar pacote Creative Rules' })
      .click();
    const installed = await binding('CreativeRulesPackage');
    assert.equal(installed.version, '9.0.0');
    assert.equal(installed.managed, true);
    const photo = join(work, 'native-ui.png');
    await writeFile(
      photo,
      Buffer.from(
        'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a8bQAAAAASUVORK5CYII=',
        'base64',
      ),
    );
    await showOrderForm();
    await page
      .getByLabel('Nome do pedido', { exact: true })
      .fill('Rascunho Windows Zappex');
    await page
      .getByLabel('Nome do produto', { exact: true })
      .fill('Produto sintético');
    await page
      .getByLabel('Informações e orientações')
      .fill('Rascunho sintético sem execução.');
    await page
      .getByRole('combobox', { name: 'Formato', exact: true })
      .first()
      .selectOption('official/native');
    await page.getByLabel('Imagens e arquivos do produto').setInputFiles(photo);
    await page
      .getByText('Rascunho salvo neste dispositivo', { exact: true })
      .waitFor();
    await page.reload();
    await assertRestoredDraft();
    assert.deepEqual(
      storageSnapshot(session),
      snapshot,
      'Interface validation changed production records.',
    );
    await writeFile(
      proofFile,
      JSON.stringify({ snapshot, packageHash: installed.hash }),
    );
    console.log(
      'Native WebView2 ZIP installation, CLI package export, diagnostics and draft reload passed. Production records stayed unchanged.',
    );
  } else if (stage === 'verify') {
    const proof = JSON.parse(await readFile(proofFile, 'utf8'));
    await assertRestoredDraft();
    assert.equal(
      (await binding('CreativeRulesPackage')).hash,
      proof.packageHash,
    );
    assert.deepEqual(storageSnapshot(session), proof.snapshot);
    await page
      .getByRole('button', { name: 'Configurações', exact: true })
      .click();
    await page
      .getByRole('button', { name: 'Primeiros passos', exact: true })
      .click();
    const guide = page.getByRole('dialog', {
      name: 'Primeiros passos no Zappex',
      exact: true,
    });
    await guide
      .getByRole('button', { name: 'Continuar depois', exact: true })
      .click();
    await showOrderForm();
    await page.screenshot({
      path: join(home, 'native-interface.png'),
      fullPage: true,
    });
    console.log(
      'Native restart preserved the selected package, draft files, production records and pause. Startup guide reopened successfully.',
    );
  } else throw Error('Use prepare or verify.');
} finally {
  await browser.close();
}
