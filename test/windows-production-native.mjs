import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { Buffer } from 'node:buffer';
import { setTimeout as delay } from 'node:timers/promises';
import { promisify } from 'node:util';
import { chromium } from 'playwright-core';
import { EmbeddedMcpClient } from './embedded-mcp-client.mjs';
import { startFlowFixture } from './flow-fixture.mjs';
import {
  assertDownloadIntervals,
  assertVideoFiles,
  seedConfirmedProject,
  storageSnapshot,
} from './windows-production-storage.mjs';

const [stage, receiptFile, rulesPackage] = process.argv.slice(2);
assert.equal(process.platform, 'win32', 'Run this driver in native Windows');
const session = JSON.parse(await readFile(receiptFile, 'utf8'));
assert.equal(
  session.isolated,
  true,
  'Production validation requires --isolated',
);
assert.ok(session.environment.ZAPPEX_HOME.includes('zappex-validation-'));
session.environment.ZAPPEX_AGENT_WORKSPACE = join(
  session.environment.ZAPPEX_HOME,
  'workspace',
);
const proofFile = join(
  session.environment.ZAPPEX_HOME,
  'production-proof.json',
);

async function desktop() {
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
  assert.ok(page, 'The owned Wails WebView2 window was not found');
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
  return { browser, page };
}

async function binding(page, method, ...args) {
  return page.evaluate(
    async ({ method, args }) => {
      const backend = await import('/src/lib/backend.ts');
      return backend.callService(method, ...args);
    },
    { method, args },
  );
}

async function pairExecutor(page, mcp) {
  const paired = await mcp.tool('zappex_browser_pair');
  await page.getByRole('button', { name: 'Conexões', exact: true }).click();
  await page
    .getByRole('button', { name: 'Atualizar diagnóstico', exact: true })
    .click();
  await page
    .getByRole('textbox', {
      name: `Código para ${paired.requestId}`,
      exact: true,
    })
    .fill(paired.code);
  await page.getByRole('button', { name: 'Aprovar', exact: true }).click();
  for (let attempt = 0; attempt < 40; attempt++) {
    const status = await binding(page, 'ConnectionStatus');
    if (
      status.clients.some(
        (client) => client.id === paired.clientId && client.connected,
      )
    )
      return paired.clientId;
    await delay(250);
  }
  throw Error(
    `Desktop executor did not connect: ${await page.getByRole('alert').allTextContents()}`,
  );
}

async function createProduction(mcp, referenceId, scenes, name) {
  const id = randomUUID();
  await mcp.tool('zappex_create_production', {
    production: { id, name, referenceId, scenes },
  });
  return id;
}

async function watchProduction(mcp, observer, order, clientId) {
  const deadline = Date.now() + 8 * 60 * 1000;
  let pauseChecked = false;
  while (Date.now() < deadline) {
    const progress = await observer.tool('zappex_wait_order', {
      order,
      waitSeconds: 30,
    });
    console.log(
      JSON.stringify({
        stage: 'production',
        status: progress.status,
        files: progress.files.length,
      }),
    );
    if (progress.status === 'completed') {
      assert.equal(
        pauseChecked,
        true,
        'Pause between confirmed takes was not checked',
      );
      return progress.files;
    }
    assert.equal(progress.status, 'in_progress', JSON.stringify(progress));
    if (!pauseChecked && progress.files.length === 1) {
      await mcp.tool('zappex_queue_control', {
        action: 'pause',
        clientId,
        userAuthorized: true,
      });
      const paused = await observer.tool('zappex_wait_order', {
        order,
        waitSeconds: 0,
      });
      assert.equal(paused.status, 'paused');
      assert.equal(paused.files.length, 1);
      await mcp.tool('zappex_queue_control', {
        action: 'resume',
        clientId,
        userAuthorized: true,
      });
      pauseChecked = true;
    }
  }
  throw Error(
    'Synthetic Windows production did not finish within four minutes',
  );
}

async function assertGallery(page) {
  await page
    .getByRole('button', { name: 'Vídeos gerados', exact: true })
    .click();
  const cards = page.getByRole('region', { name: 'Vídeos gerados' });
  await cards
    .getByRole('button', { name: 'Atualizar vídeos', exact: true })
    .click();
  await page.waitForFunction(
    () =>
      document.querySelectorAll(
        'table[aria-label="Arquivos de vídeo"] tbody tr',
      ).length === 3,
  );
  assert.equal(await cards.locator('tbody tr').count(), 3);
  await cards.locator('tbody tr').first().click();
  await cards
    .getByRole('button', { name: 'Abrir pasta do vídeo', exact: true })
    .waitFor();
  assert.equal(await page.locator('video').count(), 0);
  assert.equal(await page.getByRole('alert').count(), 0);
}

async function assertRevocation(page, mcp, observer, clientId, referenceId) {
  await mcp.tool('zappex_queue_control', {
    action: 'pause',
    clientId,
    userAuthorized: true,
  });
  const order = await createProduction(
    mcp,
    referenceId,
    [
      {
        id: 'queued',
        name: 'Não executar',
        imagePrompt: 'Synthetic image',
        videoPrompt: 'Synthetic video',
      },
    ],
    'Revogação sintética',
  );
  await mcp.tool('zappex_approve', {
    number: order,
    clientId,
    userAuthorized: true,
  });
  await page.getByRole('button', { name: 'Conexões', exact: true }).click();
  await page
    .getByRole('button', { name: 'Atualizar diagnóstico', exact: true })
    .click();
  await page.getByRole('button', { name: 'Revogar', exact: true }).click();
  await page
    .getByText('Acesso do cliente revogado.', { exact: true })
    .waitFor();
  for (let attempt = 0; attempt < 40; attempt++) {
    if (!(await observer.tool('zappex_browser_executor_status')).running) break;
    await delay(250);
  }
  assert.equal(
    (await observer.tool('zappex_browser_executor_status')).running,
    false,
  );
  const refused = await mcp.request('tools/call', {
    name: 'zappex_browser_start_worker',
    arguments: {},
  });
  assert.equal(refused.isError, true, 'A revoked executor must not reconnect');
}

const syntheticScenes = [
  {
    id: 'hook',
    name: 'Gancho',
    imagePrompt: 'Synthetic image',
    videoPrompt: 'Synthetic hook video',
  },
  {
    id: 'body',
    name: 'Body',
    reuseImageFrom: 'hook',
    videoPrompt: 'Synthetic body video',
  },
  {
    id: 'cta',
    name: 'CTA',
    reuseImageFrom: 'hook',
    videoPrompt: 'Synthetic CTA video',
  },
];

async function prepareRules(mcp) {
  assert.equal(
    storageSnapshot(session).orders.length,
    0,
    'Start a fresh isolated session for each production validation',
  );
  await promisify(execFile)(
    session.path,
    ['--seed', session.environment.ZAPPEX_LIBRARY_DIR],
    {
      env: {
        ...process.env,
        ...session.environment,
        ZAPPEX_RULES_PACKAGE: rulesPackage,
      },
      windowsHide: true,
    },
  );
  const context = await mcp.tool('zappex_creative_context');
  assert.ok(JSON.stringify(context).includes('common'));
}

async function importReference(mcp) {
  const photo = join(session.environment.ZAPPEX_HOME, 'ref.png');
  await writeFile(
    photo,
    Buffer.from(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a8bQAAAAASUVORK5CYII=',
      'base64',
    ),
  );
  return (await mcp.tool('zappex_import_material', { path: photo })).material
    .id;
}

async function preparePausedDispatch(
  mcp,
  observer,
  clientId,
  referenceId,
  projectId,
) {
  const order = await createProduction(
    mcp,
    referenceId,
    syntheticScenes,
    'Validação nativa Windows',
  );
  await mcp.tool('zappex_approve', {
    number: order,
    clientId,
    userAuthorized: true,
  });
  assert.equal(
    (await observer.tool('zappex_wait_order', { order, waitSeconds: 0 }))
      .status,
    'paused',
  );
  seedConfirmedProject(session, clientId, projectId);
  return order;
}

async function checkConfirmedProduction(observer, files, submissions) {
  await assertVideoFiles(files);
  assertDownloadIntervals(session);
  assert.equal(submissions.filter((event) => event.rpc === 'ogiZ0b').length, 1);
  assert.equal(submissions.filter((event) => event.rpc === 'eb1hJf').length, 3);
  assert.equal((await observer.tool('zappex_list_videos')).length, 3);
}

async function runProduction(page, mcp, observer) {
  await prepareRules(mcp);
  const projectId = randomUUID();
  const fixture = await startFlowFixture(
    join(session.environment.ZAPPEX_BROWSER_HOME, 'chrome-profile'),
    projectId,
    { channel: 'chrome' },
  );
  try {
    const clientId = await pairExecutor(page, mcp);
    await mcp.tool('zappex_queue_control', {
      action: 'pause',
      clientId,
      userAuthorized: true,
    });
    const referenceId = await importReference(mcp);
    const order = await preparePausedDispatch(
      mcp,
      observer,
      clientId,
      referenceId,
      projectId,
    );
    assert.equal(fixture.submissions.length, 0);
    await mcp.tool('zappex_queue_control', {
      action: 'resume',
      clientId,
      userAuthorized: true,
    });
    const files = await watchProduction(mcp, observer, order, clientId);
    await checkConfirmedProduction(observer, files, fixture.submissions);
    await mcp.tool('zappex_approve', {
      number: order,
      clientId,
      userAuthorized: true,
    });
    await assertGallery(page);
    await assertRevocation(page, mcp, observer, clientId, referenceId);
    assert.equal(
      fixture.submissions.length,
      4,
      'Pause, idempotency and revocation must not generate extra media',
    );
    await writeFile(
      proofFile,
      JSON.stringify(
        { order, clientId, files, storage: storageSnapshot(session) },
        null,
        2,
      ),
    );
    console.log(
      'Native Windows MCP → API → desktop executor → three Chrome-confirmed MP4s, gallery, pause and revocation passed.',
    );
  } finally {
    await fixture.context.close();
  }
}

async function verifyRestart(page, mcp, observer) {
  const proof = JSON.parse(await readFile(proofFile, 'utf8'));
  assert.deepEqual(storageSnapshot(session), proof.storage);
  await assertVideoFiles(proof.files);
  assert.equal(
    (
      await observer.tool('zappex_wait_order', {
        order: proof.order,
        waitSeconds: 0,
      })
    ).status,
    'completed',
  );
  assert.equal((await mcp.tool('zappex_list_videos')).length, 3);
  assert.equal(
    (await mcp.tool('zappex_browser_executor_status')).running,
    false,
  );
  const denied = await mcp.request('tools/call', {
    name: 'zappex_browser_start_worker',
    arguments: {},
  });
  assert.equal(denied.isError, true);
  const status = await binding(page, 'ConnectionStatus');
  assert.equal(
    storageSnapshot(session).controls.find(
      (control) => control.client_id === proof.clientId,
    ).operator_paused,
    1,
  );
  assert.ok(
    status.clients.find((client) => client.id === proof.clientId).revokedAt,
  );
  await assertGallery(page);
  console.log(
    'Windows restart preserved prompts, references, attempts, checkpoints, MP4s, pause and revocation without duplicate tasks.',
  );
}

const { browser: webview, page } = await desktop();
const mcp = new EmbeddedMcpClient(session, 'synthetic-primary');
const observer = new EmbeddedMcpClient(session, 'synthetic-observer');
try {
  assert.deepEqual(
    await mcp.initialize('2025-11-25'),
    await observer.initialize('2024-11-05'),
  );
  if (stage === 'run') await runProduction(page, mcp, observer);
  else if (stage === 'verify') await verifyRestart(page, mcp, observer);
  else throw Error('Use run or verify');
} finally {
  for (const outcome of await Promise.allSettled([
    mcp.close(),
    observer.close(),
    webview.close(),
  ])) {
    if (outcome.status === 'rejected') {
      console.error(outcome.reason);
      process.exitCode = 1;
    }
  }
}
