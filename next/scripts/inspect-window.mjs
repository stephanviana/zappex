import { chromium } from 'playwright-core';

const port = Number(process.env.FLASHFLOW_NEXT_DEBUG_PORT ?? 9338);
const browser = await chromium.connectOverCDP(`http://127.0.0.1:${port}`);
try {
  const page = browser
    .contexts()
    .flatMap((context) => context.pages())
    .find((candidate) =>
      candidate
        .url()
        .includes(`:${process.env.FLASHFLOW_NEXT_VITE_PORT ?? 5177}`),
    );
  if (!page) throw Error('Windows dev page was not found');
  await page.getByRole('button', { name: 'Pedidos', exact: true }).click();
  await page
    .getByRole('heading', {
      name: process.env.FLASHFLOW_NEXT_EXPECT_HEADING ?? 'Seus pedidos',
      exact: true,
    })
    .waitFor({ timeout: 15000 });
  await page
    .getByRole('button', { name: 'Atualizar pedidos', exact: true })
    .waitFor();
  await page.waitForTimeout(500);
  if (process.env.FLASHFLOW_NEXT_HMR_TOKEN) {
    const preserved = await page.evaluate(
      (input) => {
        if (input.action === 'set') globalThis.__flowHmrToken = input.token;
        return globalThis.__flowHmrToken === input.token;
      },
      {
        action: process.env.FLASHFLOW_NEXT_HMR_ACTION,
        token: process.env.FLASHFLOW_NEXT_HMR_TOKEN,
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
  if (process.env.FLASHFLOW_NEXT_SCREENSHOT)
    await page.screenshot({
      path: process.env.FLASHFLOW_NEXT_SCREENSHOT,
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
