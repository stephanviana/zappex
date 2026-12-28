import assert from 'node:assert/strict';
import { assertAgentSetup } from './scripts/test-mcp-setup.mjs';
import { Buffer } from 'node:buffer';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { chromium } from 'playwright';
import { DatabaseSync } from 'node:sqlite';
import {
  assertOrderMaterialPickers,
  assertSavedOrderMaterials,
} from './scripts/test-order-materials.mjs';

const temporary = await mkdtemp(join(tmpdir(), 'flashflow-browser-'));
await mkdir('.cache', { recursive: true });

async function startServer(port, envOverrides) {
  const child = spawn('go', ['run', '-tags', 'server', '.'], {
    detached: process.platform !== 'win32',
    env: {
      ...process.env,
      CGO_ENABLED: '0',
      WAILS_SERVER_HOST: '127.0.0.1',
      WAILS_SERVER_PORT: String(port),
      ...envOverrides,
    },
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  let output = '';
  child.stdout.on('data', (chunk) => (output += chunk));
  child.stderr.on('data', (chunk) => (output += chunk));
  for (let attempt = 0; attempt < 300; attempt++) {
    if (child.exitCode !== null) throw Error(output.slice(-2000));
    try {
      if ((await fetch(`http://127.0.0.1:${port}`)).ok) return child;
    } catch {
      // The test server may still be starting.
    }
    await delay(100);
  }
  if (process.platform === 'win32') child.kill('SIGTERM');
  else process.kill(-child.pid, 'SIGTERM');
  throw Error(`Timed out waiting for Wails server on ${port}`);
}

async function stopServer(child) {
  if (child && child.exitCode === null) {
    if (process.platform === 'win32') child.kill('SIGTERM');
    else process.kill(-child.pid, 'SIGTERM');
    await once(child, 'exit');
  }
}

async function assertNoOverflow(page) {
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

async function assertInternalOrderScroll(page) {
  for (const width of [320, 768, 1280, 1920]) {
    await page.setViewportSize({ width, height: 850 });
    const result = await page.evaluate(() => {
      const editor = document.querySelector(
        '[aria-label="Cadastro de pedido"]',
      );
      const saved = document.querySelector('[aria-label="Pedidos salvos"]');
      const panes = [...document.querySelectorAll('.order-panel-scroll')];
      return {
        heights: [
          editor.getBoundingClientRect().height,
          saved.getBoundingClientRect().height,
        ],
        panes: panes.map((pane) => {
          pane.scrollTop = 0;
          const before = pane.getBoundingClientRect().top;
          pane.scrollTop = pane.scrollHeight;
          return {
            overflow: globalThis.getComputedStyle(pane).overflowY,
            scrollbarWidth: pane.offsetWidth - pane.clientWidth,
            scrollable: pane.scrollHeight > pane.clientHeight,
            scrolled: pane.scrollTop > 0,
            stayed: Math.abs(before - pane.getBoundingClientRect().top) < 1,
          };
        }),
        overflow: document.documentElement.scrollWidth > globalThis.innerWidth,
      };
    });
    assert.ok(
      Math.abs(result.heights[0] - result.heights[1]) < 1,
      'Order panels have different heights at ' + width,
    );
    assert.equal(result.panes.length, 2);
    for (const pane of result.panes) {
      assert.equal(pane.overflow, 'scroll');
      assert.ok(
        pane.scrollbarWidth >= 10,
        'Scrollbar gutter missing at ' + width,
      );
      assert.ok(
        pane.scrollable && pane.scrolled && pane.stayed,
        'Missing internal scrolling at ' + width + ' ' + JSON.stringify(pane),
      );
    }
    assert.equal(result.overflow, false);
  }
}

let browser;
try {
  browser = await chromium.launch({ headless: true });

  // Phase 1: Preserve existing minimal read-only SQLite contract.
  const dbPath = join(temporary, 'app.sqlite');
  const database = new DatabaseSync(dbPath);
  database.exec(`PRAGMA journal_mode=WAL;
CREATE TABLE application_metadata(key TEXT PRIMARY KEY,value TEXT);
INSERT INTO application_metadata VALUES('orders_cycle','0');
CREATE TABLE production_orders(number INTEGER PRIMARY KEY,id TEXT,public_number INTEGER,number_cycle INTEGER,body TEXT,body_hash TEXT,state TEXT,created_at INTEGER,archived_at INTEGER);`);
  database
    .prepare(
      'INSERT INTO production_orders(id,body,body_hash,state,created_at,public_number,number_cycle) VALUES(?,?,?,?,?,?,?)',
    )
    .run(
      '11111111-1111-4111-8111-111111111111',
      JSON.stringify({
        name: 'Pedido compatível',
        products: [{ name: 'Produto' }],
      }),
      'fixture',
      'prepared',
      1797440000000,
      1,
      0,
    );
  const original = database.prepare('SELECT * FROM production_orders').all();
  const readOnlyChild = await startServer(4399, {
    FLASHFLOW_HOME: join(temporary, 'ro-home'),
    DATABASE_PATH: dbPath,
  });
  try {
    const page = await browser.newPage();
    await page.goto('http://127.0.0.1:4399');
    await page
      .getByRole('heading', { name: 'Pedido compatível', exact: true })
      .waitFor({ timeout: 15000 });
    await page.getByRole('button', { name: 'Atualizar pedidos' }).click();
    await page
      .getByRole('heading', { name: 'Pedido compatível', exact: true })
      .waitFor();
    await page
      .getByRole('textbox', { name: 'Buscar pedido' })
      .fill('inexistente');
    await page
      .getByText('Nenhum pedido encontrado.', { exact: true })
      .waitFor();
    await page.getByRole('textbox', { name: 'Buscar pedido' }).fill('1');
    await page
      .getByRole('heading', { name: 'Pedido compatível', exact: true })
      .waitFor();
    await assertNoOverflow(page);
    assert.equal(await page.getByRole('alert').count(), 0);
    assert.deepEqual(
      database.prepare('SELECT * FROM production_orders').all(),
      original,
    );
    await page.close();
  } finally {
    await stopServer(readOnlyChild);
    database.close();
  }

  // Phase 2: Full order creation, material upload/preview, library editing, and clear flow.
  const writeHome = join(temporary, 'rw-home');
  const libDir = join(writeHome, 'biblioteca');
  await mkdir(join(libDir, 'formatos'), { recursive: true });
  const tpl =
    'Cinematography: Shot {{duracao_segundos}}s.\nDialogue: "{{fala}}"\nVisual exclusions: pure footage.';
  await writeFile(
    join(libDir, 'base.md'),
    `<!-- flow-base:1 -->\n\n# [common] Regras\n\nBase.\n\n# [copy] Copy\n\nCopy.\n\n# [image] Imagem\n\nImg.\n\n# [animation] Anim\n\n## Fábrica — g\n\n\`\`\`text\n${tpl}\n\`\`\`\n\n## Vendedora — v\n\n\`\`\`text\n${tpl}\n\`\`\`\n\n## Clonagem — c\n\n\`\`\`text\nCinematography: Shot {{duracao_segundos}}s.\n{{direcao}}\nDialogue: "{{fala}}"\nVisual exclusions: pure footage.\n\`\`\`\n`,
  );
  await writeFile(join(libDir, 'formatos', 'factory.md'), '# Fábrica Padrão\n');
  await writeFile(
    join(libDir, 'formatos', 'factory.json'),
    JSON.stringify({
      version: 1,
      id: 'factory',
      name: 'Fábrica Padrão',
      images: { hook: 'hook', body: 'body', cta: 'body' },
      templates: {
        hook: { file: 'base.md', heading: 'Fábrica' },
        body: { file: 'base.md', heading: 'Vendedora' },
        cta: { file: 'base.md', heading: 'Vendedora' },
      },
    }),
  );
  await writeFile(join(libDir, 'formatos', 'clone.md'), '# Clonagem\n');
  await writeFile(
    join(libDir, 'formatos', 'clone.json'),
    JSON.stringify({
      version: 1,
      id: 'clone',
      name: 'Clonar formato de vídeo',
      images: { hook: 'hook', body: 'body', cta: 'body' },
      templates: {
        hook: { file: 'base.md', heading: 'Clonagem' },
        body: { file: 'base.md', heading: 'Clonagem' },
        cta: { file: 'base.md', heading: 'Clonagem' },
      },
    }),
  );

  // 1x1 transparent PNG + valid ftyp MP4 header fixture
  const pngFile = join(temporary, 'produto.png');
  await writeFile(
    pngFile,
    Buffer.from(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a8bQAAAAASUVORK5CYII=',
      'base64',
    ),
  );
  const mp4File = join(temporary, 'ref.mp4');
  await writeFile(
    mp4File,
    Buffer.concat([
      Buffer.from([
        0, 0, 0, 24, 0x66, 0x74, 0x79, 0x70, 0x69, 0x73, 0x6f, 0x6d, 0, 0, 2, 0,
        0x69, 0x73, 0x6f, 0x6d, 0x6d, 0x70, 0x34, 0x31,
      ]),
      Buffer.from('mdatpayload'),
    ]),
  );

  const official = join(temporary, 'rules');
  await mkdir(join(official, 'formatos'), { recursive: true });
  await writeFile(join(official, 'base.md'), 'Base externa');
  const originalFormat = join(official, 'formatos', 'modelo.md');
  await writeFile(originalFormat, '# Modelo oficial\nTexto original');
  const rwChild = await startServer(4399, {
    FLASHFLOW_HOME: writeHome,
    FLASHFLOW_RULES_PACKAGE: official,
  });
  try {
    const page = await browser.newPage();
    await page.goto('http://127.0.0.1:4399');
    await page
      .getByRole('heading', { name: 'Seus pedidos', exact: true })
      .waitFor({ timeout: 15000 });

    await page.getByLabel('Nome do pedido').fill('Rascunho preservado');
    const format = page
      .getByRole('combobox', { name: 'Formato', exact: true })
      .first();
    await format.selectOption('modelo');
    await page
      .getByRole('button', { name: 'Personalizar', exact: true })
      .click();
    const dialog = page.getByRole('dialog', { name: 'Formato pessoal' });
    await dialog.getByLabel('Identificador da cópia').fill('modelo-local');
    assert.equal(
      await dialog.getByLabel('Instruções em Markdown').inputValue(),
      await readFile(originalFormat, 'utf8'),
    );
    await dialog
      .getByLabel('Instruções em Markdown')
      .fill('# Modelo pessoal\nInstruções específicas');
    await dialog.getByRole('button', { name: 'Salvar cópia' }).click();
    await page
      .getByRole('button', { name: 'Editar formato' })
      .waitFor({ timeout: 5000 });
    assert.equal(await format.inputValue(), 'modelo-local');
    await page.getByRole('button', { name: 'Editar formato' }).click();
    await dialog
      .getByLabel('Instruções em Markdown')
      .fill('# Modelo pessoal\nEditado');
    await dialog.getByRole('button', { name: 'Salvar alterações' }).click();
    await dialog.waitFor({ state: 'hidden', timeout: 5000 });
    assert.equal(
      await readFile(join(libDir, 'formatos', 'modelo-local.md'), 'utf8'),
      '# Modelo pessoal\nEditado',
    );
    assert.equal(
      await readFile(originalFormat, 'utf8'),
      '# Modelo oficial\nTexto original',
    );
    assert.equal(await page.getByRole('alert').count(), 0);
    await format.selectOption('factory');
    await page.getByRole('button', { name: 'Conexões', exact: true }).click();
    await page.getByLabel('Nome do novo perfil').fill('fixture-profile');
    await page
      .getByRole('button', { name: 'Criar perfil', exact: true })
      .click();
    await page.waitForFunction(
      () =>
        document.querySelector('[aria-label="Perfil ativo"]')?.value ===
        'fixture-profile',
    );
    await page.getByLabel('Perfil ativo').selectOption('chrome-profile');
    await page.waitForFunction(
      () =>
        document.querySelector('[aria-label="Perfil ativo"]')?.value ===
        'chrome-profile',
    );
    await page.getByRole('button', { name: 'Pedidos', exact: true }).click();
    assert.equal(
      await page.getByLabel('Nome do pedido').inputValue(),
      'Rascunho preservado',
    );
    await page.getByRole('button', { name: 'Vídeos', exact: true }).click();
    await page.getByRole('region', { name: 'Vídeos gerados' }).waitFor();
    await page
      .getByText('Os vídeos confirmados aparecerão aqui após a geração.')
      .waitFor();
    const galleryDb = new DatabaseSync(
      join(writeHome, 'data', 'flashflow.sqlite'),
    );
    galleryDb.exec('PRAGMA busy_timeout=5000');
    const galleryClient = '11111111-1111-4111-8111-111111111111';
    galleryDb
      .prepare(
        "INSERT INTO clients(id,extension_id,public_key,fingerprint,authorized_at) VALUES(?,'flow-browser','{}','gallery',1)",
      )
      .run(galleryClient);
    galleryDb
      .prepare(
        "INSERT INTO queue_tasks(id,client_id,task_key,input,input_hash,state,attempt_count,max_attempts,revision,created_at,updated_at,next_attempt_at,result,safe_to_retry) VALUES('gallery-video',?,'gallery-key',?,'fixture','completed',1,1,1,1,2,1,?,0)",
      )
      .run(
        galleryClient,
        JSON.stringify({
          product: 'Vídeo de teste',
          video: 'Produção livre',
          take: 'Cena final',
          original: { videoPrompt: 'Prompt conferido', copy: 'Fala conferida' },
          flow: { videoModel: 'veo_3_1_i2v_lite', aspect: '9:16' },
        }),
        JSON.stringify({ filePath: mp4File, fileSize: 35 }),
      );
    galleryDb.close();
    await page
      .getByRole('button', { name: 'Atualizar vídeos', exact: true })
      .click();
    await page
      .getByRole('heading', { name: 'Vídeo de teste', exact: true })
      .waitFor();
    await page
      .getByRole('button', { name: 'Abrir pasta do vídeo', exact: true })
      .waitFor();
    assert.equal(await page.locator('video').count(), 0);
    await page.getByText('Ver prompt e fala', { exact: true }).click();
    await page.getByText('Prompt conferido', { exact: true }).waitFor();

    // Return to Orders tab and create an order with reference image + MP4 clone group.
    await page.getByRole('button', { name: 'Pedidos' }).click();
    await page.getByLabel('Nome do pedido').fill('Lote E2E FlashFlow');
    await page.getByLabel('Nome do produto').fill('Garrafa Térmica');
    await page.getByLabel('Informações e orientações').fill('Aço inox 500 ml.');
    await assertOrderMaterialPickers(page, temporary, pngFile, mp4File);
    await page.getByRole('button', { name: 'Salvar pedido' }).click();

    await page
      .getByRole('heading', { name: 'Lote E2E FlashFlow', exact: true })
      .waitFor({ timeout: 15000 });
    await page.getByRole('button', { name: 'Detalhes' }).click();
    await page.getByText(/3 × Fábrica Padrão/).waitFor();
    assertSavedOrderMaterials(writeHome);
    const refImg = page.locator('img[alt="Principal: produto.png"]');
    await refImg.waitFor();
    const loadedImg = await refImg.evaluate(
      (el) => el.complete && el.naturalWidth > 0,
    );
    assert.equal(
      loadedImg,
      true,
      'reference image did not load via /local-materials',
    );

    await page.getByRole('button', { name: 'Prévia: ref.mp4' }).click();
    await page
      .locator('video[aria-label="Referência de Garrafa Térmica"]')
      .waitFor();

    await assertInternalOrderScroll(page);
    await assertNoOverflow(page);
    await page.screenshot({
      path: resolve('.cache/wails-ui.png'),
      fullPage: true,
    });

    await page.getByRole('button', { name: /Limpar pedidos/ }).click();
    await page
      .getByText('1 pedido(s) removido(s) da lista. Próximo pedido: #1.')
      .waitFor();
    assert.equal(await page.getByRole('alert').count(), 0);

    const reviewDb = new DatabaseSync(
      join(writeHome, 'data', 'flashflow.sqlite'),
    );
    reviewDb.exec('PRAGMA busy_timeout=5000');
    const taskId = '22222222-2222-4222-8222-222222222222';
    reviewDb
      .prepare(
        'INSERT OR REPLACE INTO queue_controls(client_id,running,operator_paused) VALUES(?,0,1)',
      )
      .run(galleryClient);
    reviewDb
      .prepare(
        "INSERT INTO queue_tasks(id,client_id,task_key,input,input_hash,state,attempt_count,max_attempts,revision,created_at,updated_at,next_attempt_at,last_error) VALUES(?,?,'review-key',?,'fixture','uncertain',1,1,2,1,2,1,?)",
      )
      .run(
        taskId,
        galleryClient,
        JSON.stringify({
          product: 'Produto incerto',
          video: 'Vídeo A',
          take: 'Cena inicial',
          flow: { projectId: 'projeto-teste' },
        }),
        JSON.stringify({ code: 'flow_unusual_activity' }),
      );
    reviewDb
      .prepare(
        "INSERT INTO queue_attempts(id,task_id,number,connection_id,started_at,finished_at,state) VALUES('attempt-test',?,1,'synthetic',1,2,'uncertain')",
      )
      .run(taskId);
    await page.getByRole('button', { name: 'Conexões' }).click();
    await page
      .getByRole('heading', { name: 'Conexões e fila local' })
      .waitFor();
    await page.getByText('API ativa', { exact: true }).waitFor();
    await assertAgentSetup(page);
    const review = page.getByRole('region', { name: 'Revisar take incerto' });
    await review.getByText('Projeto projeto-teste').waitFor({ timeout: 5000 });
    await page.getByText('O Flow sinalizou atividade incomum').waitFor();
    const resume = page.getByRole('button', { name: 'Retomar fila' });
    assert.equal(await resume.isDisabled(), true);
    assert.equal(await review.getByText('Recuperar vídeo').count(), 0);
    await assertNoOverflow(page);
    await review.getByText('Não enviado').click();
    await review.getByText('Voltar').click();
    await review.getByText('Encerrar como falha').click();
    await review.getByText('Confirmar decisão').click();
    await review.waitFor({ state: 'hidden', timeout: 5000 });
    assert.equal(
      reviewDb.prepare('SELECT state FROM queue_tasks WHERE id=?').get(taskId)
        .state,
      'failed',
    );
    assert.equal(
      reviewDb
        .prepare('SELECT operator_paused FROM queue_controls WHERE client_id=?')
        .get(galleryClient).operator_paused,
      1,
    );
    await resume.click();
    await page
      .getByRole('button', { name: 'Pausar fila' })
      .waitFor({ timeout: 5000 });
    assert.equal(
      reviewDb
        .prepare('SELECT COUNT(*) AS n FROM queue_attempts WHERE task_id=?')
        .get(taskId).n,
      1,
    );
    reviewDb.close();
    await assertNoOverflow(page);
    assert.equal(await page.getByRole('alert').count(), 0);
    await page.close();
  } finally {
    await stopServer(rwChild);
  }

  console.log(
    'Wails Go/React binding, read-only SQLite contract, materials upload/preview, external rules, video metadata cards, preserved drafts, order creation, clear cycle and responsive layout passed. Synthetic storage only.',
  );
} finally {
  await browser?.close();
  await rm(temporary, { recursive: true, force: true });
}
