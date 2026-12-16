import assert from 'node:assert/strict';
import { test, type TestContext } from 'node:test';
import { chromium, type Page } from 'playwright-core';
import { prepareProjectCreation } from '../src/executor/project-home.js';
import { projectHomeHtml, PROJECT } from './generation-fixture.js';

async function home(t: TestContext, html = projectHomeHtml()): Promise<Page> {
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await browser.newPage();
  await page.route('**/*', (route) =>
    route.fulfill({ contentType: 'text/html', body: html }),
  );
  await page.goto('https://flow.google.com/?hl=en');
  return page;
}

test('home opens Projects behind the tour without creating or generating, then uses the same tab', async (t) => {
  const page = await home(t);
  const errors: Error[] = [];
  page.on('pageerror', (error) => errors.push(error));
  assert.equal(
    await page.getByRole('button', { name: 'New project' }).count(),
    0,
  );
  const create = await prepareProjectCreation(page, AbortSignal.timeout(5000));
  assert.equal(await page.locator('flow-home-walkthrough-card').count(), 0);
  assert.equal(new URL(page.url()).pathname, '/');
  assert.deepEqual(errors, []);
  await create.click();
  await page.waitForURL(`https://flow.google.com/project/${PROJECT}`);
  assert.equal(page.context().pages().length, 1);
});

test('legacy home and Portuguese Projects work without touching unrelated Skip or generation buttons', async (t) => {
  const page = await home(
    t,
    '<button>Skip</button><button>New project</button><button>Start generation</button>',
  );
  await page.evaluate(() =>
    document.addEventListener('click', () => (document.title = 'clicked')),
  );
  const create = await prepareProjectCreation(page, AbortSignal.timeout(5000));
  assert.equal(await create.innerText(), 'New project');
  assert.equal(await page.title(), '');
  await page.setContent(
    projectHomeHtml()
      .replace('Projects', 'Projetos')
      .replace('New project', 'Novo projeto')
      .replace('Skip', 'Pular'),
  );
  const translated = await prepareProjectCreation(
    page,
    AbortSignal.timeout(5000),
  );
  assert.equal(await translated.innerText(), 'Novo projeto');
});

test('home rejects ambiguous creation, draft and cancellation before any submission', async (t) => {
  const page = await home(
    t,
    '<button>New project</button><button>New project</button>',
  );
  await assert.rejects(
    prepareProjectCreation(page, AbortSignal.timeout(5000)),
    { code: 'project_control_ambiguous' },
  );
  await page.setContent(
    '<textarea>preserve</textarea><button>New project</button>',
  );
  await assert.rejects(
    prepareProjectCreation(page, AbortSignal.timeout(5000)),
    { code: 'composer_not_empty' },
  );
  assert.equal(await page.locator('textarea').inputValue(), 'preserve');
  await assert.rejects(prepareProjectCreation(page, AbortSignal.abort()), {
    name: 'AbortError',
  });
});
