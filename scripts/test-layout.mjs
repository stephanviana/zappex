import assert from 'node:assert/strict';

export async function assertNoOverflow(page) {
  for (const width of [320, 768, 1280]) {
    await page.setViewportSize({ width, height: 850 });
    assert.equal(
      await page.evaluate(
        () => document.documentElement.scrollWidth > globalThis.innerWidth,
      ),
      false,
      `overflow at ${width}`,
    );
  }
}

export async function assertInternalOrderScroll(page) {
  for (const width of [1366, 320, 760, 768, 1080, 1280, 1920]) {
    await page.setViewportSize({ width, height: width === 1366 ? 697 : 850 });
    const editor = page.getByRole('region', { name: 'Cadastro de pedido' });
    const saved = page.getByRole('region', { name: 'Pedidos salvos' });
    if (!(await editor.isVisible()))
      await page
        .getByRole('button', { name: 'Novo pedido', exact: true })
        .click();
    const overflow = await editor
      .locator('.order-panel-scroll')
      .evaluate((pane) => pane.scrollWidth - pane.clientWidth);
    assert.equal(
      overflow,
      0,
      `Horizontal scroll inside Novo pedido at ${width}px`,
    );
    if (width < 1280) {
      assert.equal(await editor.isVisible(), true);
      assert.equal(await saved.isVisible(), false);
      await page.getByRole('button', { name: /Pedidos salvos ·/ }).click();
      assert.equal(await saved.isVisible(), true);
      assert.equal(await editor.isVisible(), false);
    } else {
      const panes = await page
        .locator('.order-panel-scroll')
        .evaluateAll((items) =>
          items.map((pane) => {
            pane.scrollTop = 0;
            const before = pane.getBoundingClientRect().top;
            pane.scrollTop = pane.scrollHeight;
            return {
              overflow: globalThis.getComputedStyle(pane).overflowY,
              scrollable: pane.scrollHeight > pane.clientHeight,
              scrolled: pane.scrollTop > 0,
              stayed: Math.abs(before - pane.getBoundingClientRect().top) < 1,
            };
          }),
        );
      assert.equal(panes.length, 2);
      for (const pane of panes) {
        assert.equal(pane.overflow, 'auto');
        assert.equal(pane.scrolled, pane.scrollable);
        assert.equal(pane.stayed, true);
      }
      const heights = await page
        .locator('.order-panel')
        .evaluateAll((items) =>
          items.map((item) => item.getBoundingClientRect().height),
        );
      assert.ok(Math.abs(heights[0] - heights[1]) < 1);
    }
    assert.equal(
      await page.evaluate(
        () => document.documentElement.scrollWidth > globalThis.innerWidth,
      ),
      false,
      'Overflow at ' + width,
    );
  }
}
