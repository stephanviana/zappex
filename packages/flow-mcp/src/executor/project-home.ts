import type { Locator, Page } from 'playwright-core';
import { hasPromptDraft } from '../composer.js';
import { inspectSession } from '../session.js';
import { ExecutionError } from './errors.js';
import { FLOW_ACTION_TIMEOUT_MS } from './timing.js';

async function requireEmptyHome(page: Page): Promise<void> {
  const status = await inspectSession(page);
  if (
    status.phase !== 'project-required' ||
    new URL(page.url()).pathname !== '/'
  )
    throw new ExecutionError('project_not_ready', status.message, true);
  if (await hasPromptDraft(page))
    throw new ExecutionError(
      'composer_not_empty',
      'Preserve o texto no compositor da página inicial antes de criar o projeto.',
      true,
    );
}

// The walkthrough can arrive after the tab is visible and intercept clicks.
// Only dismiss the home tour, never a generic dialog or a consent prompt.
async function waitForControl(
  page: Page,
  control: Locator,
  signal: AbortSignal,
): Promise<void> {
  const tour = page.locator('flow-home-walkthrough-card').getByRole('button', {
    name: /^(skip|pular)$/i,
  });
  const deadline = Date.now() + FLOW_ACTION_TIMEOUT_MS;
  while (Date.now() < deadline) {
    signal.throwIfAborted();
    if (await tour.isVisible()) {
      await tour.click({ timeout: 3000 });
      await tour.waitFor({ state: 'hidden', timeout: 5000 });
    }
    if ((await control.count()) > 1)
      throw new ExecutionError(
        'project_control_ambiguous',
        'Há vários controles de projeto na página inicial.',
        true,
      );
    try {
      await control.click({ trial: true, timeout: 600 });
      return;
    } catch {
      if (page.isClosed() || new URL(page.url()).pathname !== '/') break;
    }
  }
  throw new ExecutionError(
    'project_control_missing',
    'A página inicial não liberou o acesso a Novo projeto.',
    true,
  );
}

export async function prepareProjectCreation(
  page: Page,
  signal: AbortSignal,
): Promise<Locator> {
  signal.throwIfAborted();
  if (new URL(page.url()).pathname !== '/')
    await page.goto('https://flow.google.com/?hl=en', {
      waitUntil: 'domcontentloaded',
      timeout: 20000,
    });
  const create = page.getByRole('button', {
    name: /^(?:add\s*|\+\s*)?(?:new project|novo projeto)$/i,
  });
  const projects = page.getByRole('tab', { name: /^(?:projects|projetos)$/i });
  await create
    .or(projects)
    .first()
    .waitFor({ state: 'visible', timeout: FLOW_ACTION_TIMEOUT_MS });
  await requireEmptyHome(page);
  if (!(await create.count())) {
    await waitForControl(page, projects, signal);
    if ((await projects.getAttribute('aria-selected')) !== 'true') {
      signal.throwIfAborted();
      await projects.click({ timeout: 5000 });
    }
  }
  await waitForControl(page, create, signal);
  await requireEmptyHome(page);
  signal.throwIfAborted();
  return create;
}
