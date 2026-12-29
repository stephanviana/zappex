import assert from 'node:assert/strict';

export async function assertPreferencesIdentity(page) {
  const legacy = JSON.stringify({ density: 'compact', collapsed: true });
  await page.evaluate((value) => {
    globalThis.localStorage.removeItem('zappex.interface.v1');
    globalThis.localStorage.setItem('flashflow.interface.v1', value);
  }, legacy);
  await page.reload();
  await page
    .locator('.app-shell[data-density="comfortable"][data-collapsed="false"]')
    .waitFor();
  assert.equal(
    await page.evaluate(() =>
      globalThis.localStorage.getItem('flashflow.interface.v1'),
    ),
    legacy,
    'Ignoring legacy preferences must preserve their stored value',
  );
  await page.evaluate(() =>
    globalThis.localStorage.setItem(
      'zappex.interface.v1',
      JSON.stringify({ density: 'compact', collapsed: true }),
    ),
  );
  await page.reload();
  await page
    .locator('.app-shell[data-density="compact"][data-collapsed="true"]')
    .waitFor();
  await page
    .getByRole('button', { name: 'Expandir menu lateral', exact: true })
    .click();
  assert.equal(
    JSON.parse(
      await page.evaluate(() =>
        globalThis.localStorage.getItem('zappex.interface.v1'),
      ),
    ).collapsed,
    false,
  );
  await page.evaluate(() =>
    globalThis.localStorage.removeItem('zappex.interface.v1'),
  );
  await page.reload();
  await page
    .locator('.app-shell[data-density="comfortable"][data-collapsed="false"]')
    .waitFor();
}
