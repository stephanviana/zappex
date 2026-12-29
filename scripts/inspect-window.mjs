import { chromium } from 'playwright-core';

const port = Number(process.env.ZAPPEX_DEV_DEBUG_PORT ?? 9338);
const browser = await chromium.connectOverCDP(`http://127.0.0.1:${port}`);
try {
  const page = browser
    .contexts()
    .flatMap((context) => context.pages())
    .find((candidate) =>
      candidate.url().includes(`:${process.env.ZAPPEX_DEV_VITE_PORT ?? 5177}`),
    );
  if (!page) throw Error('Windows dev page was not found');
  await page.getByRole('button', { name: 'Pedidos', exact: true }).waitFor();
  if (
    await page.evaluate(
      () =>
        globalThis.localStorage.getItem('zappex.startup-guide.v1') !==
        'dismissed',
    )
  ) {
    const guide = page.getByRole('dialog', {
      name: 'Primeiros passos no Zappex',
      exact: true,
    });
    await guide.waitFor();
    await guide
      .getByRole('button', { name: 'Continuar depois', exact: true })
      .click();
  }
  await page.getByRole('button', { name: 'Pedidos', exact: true }).click();
  await page
    .getByRole('heading', {
      name: process.env.ZAPPEX_DEV_EXPECT_HEADING ?? 'Pedidos',
      exact: true,
    })
    .waitFor({ timeout: 15000 });
  const refresh = page.getByRole('button', {
    name: 'Atualizar pedidos',
    exact: true,
  });
  if (!(await refresh.isVisible()))
    await page.getByRole('button', { name: /^Pedidos salvos/ }).click();
  await refresh.waitFor();
  await page.waitForTimeout(500);
  if (process.env.ZAPPEX_DEV_HMR_TOKEN) {
    const preserved = await page.evaluate(
      (input) => {
        if (input.action === 'set') globalThis.__flowHmrToken = input.token;
        return globalThis.__flowHmrToken === input.token;
      },
      {
        action: process.env.ZAPPEX_DEV_HMR_ACTION,
        token: process.env.ZAPPEX_DEV_HMR_TOKEN,
      },
    );
    if (!preserved)
      throw Error('The document reloaded instead of preserving HMR state');
  }
  const snapshot = await page.evaluate(async () => {
    const api = await import('/src/lib/backend.ts');
    const result = await api.listOrders();
    return {
      databaseExists: result.databaseExists,
      orders: result.orders.length,
    };
  });
  if (process.env.ZAPPEX_DEV_SCREENSHOT)
    await page.screenshot({
      path: process.env.ZAPPEX_DEV_SCREENSHOT,
      fullPage: true,
    });
  const failures = await page.getByRole('alert').allTextContents();
  const controls = await page
    .getByRole('textbox', { name: 'Buscar pedido' })
    .count();
  console.log(
    JSON.stringify({
      title: await page.title(),
      heading: await page.locator('h1').innerText(),
      search: controls,
      backend: snapshot,
      failures,
    }),
  );
  if (failures.length) process.exitCode = 1;
} finally {
  await browser.close();
}
