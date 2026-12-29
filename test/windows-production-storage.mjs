import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFile, stat } from 'node:fs/promises';
import { DatabaseSync } from 'node:sqlite';

function open(session, readOnly = true) {
  const database = new DatabaseSync(session.environment.DATABASE_PATH, {
    readOnly,
  });
  database.exec('PRAGMA busy_timeout=5000');
  return database;
}

// Only an empty isolated test database may receive a synthetic confirmed project.
// The home UI has separate coverage; this fixture never contacts Google.
export function seedConfirmedProject(session, clientId, projectId) {
  assert.equal(session.isolated, true);
  const database = open(session, false);
  try {
    assert.equal(
      database.prepare('SELECT count(*) AS n FROM queue_tasks').get().n,
      0,
    );
    const dispatches = database
      .prepare('SELECT body FROM dispatch_commands WHERE client_id=?')
      .all(clientId);
    assert.equal(dispatches.length, 1);
    const manifest = JSON.parse(dispatches[0].body).manifest;
    const hash = createHash('sha256')
      .update(JSON.stringify(['flow-dispatch-v1', clientId, manifest.id]))
      .digest('hex');
    const batchId = `${hash.slice(0, 8)}-${hash.slice(8, 12)}-8${hash.slice(13, 16)}-8${hash.slice(17, 20)}-${hash.slice(20, 32)}`;
    database
      .prepare(
        "INSERT INTO flow_batches(id,client_id,name,mode,status,project_id,revision,created_at,updated_at) VALUES(?,?,'native-fixture','new-project','ready',?,1,1,1)",
      )
      .run(batchId, clientId, projectId);
  } finally {
    database.close();
  }
}

export function storageSnapshot(session) {
  const database = open(session);
  try {
    return JSON.parse(
      JSON.stringify({
        orders: database
          .prepare(
            'SELECT id,body,body_hash,preparation,preparation_hash FROM production_orders ORDER BY id',
          )
          .all(),
        tasks: database
          .prepare(
            'SELECT id,input,input_hash,result,attempt_count FROM queue_tasks ORDER BY id',
          )
          .all(),
        attempts: database
          .prepare('SELECT * FROM queue_attempts ORDER BY id')
          .all(),
        checkpoints: database
          .prepare('SELECT * FROM queue_checkpoints ORDER BY sequence')
          .all(),
        controls: database
          .prepare('SELECT * FROM queue_controls ORDER BY client_id')
          .all(),
      }),
    );
  } finally {
    database.close();
  }
}

export function assertDownloadIntervals(session) {
  const database = open(session);
  try {
    const attempts = database
      .prepare(
        'SELECT started_at,finished_at FROM queue_attempts ORDER BY started_at',
      )
      .all();
    assert.equal(attempts.length, 3);
    for (let index = 1; index < attempts.length; index++)
      assert.ok(
        attempts[index].started_at - attempts[index - 1].finished_at >= 90000,
        'Missing minimum 90 second download interval',
      );
    const stages = database
      .prepare(
        'SELECT stage,COUNT(*) AS n FROM queue_checkpoints GROUP BY stage',
      )
      .all();
    assert.equal(stages.find((row) => row.stage === 'image_generated').n, 1);
    assert.equal(stages.find((row) => row.stage === 'image_reused').n, 2);
    assert.equal(stages.find((row) => row.stage === 'download_started').n, 3);
  } finally {
    database.close();
  }
}

export async function assertVideoFiles(files) {
  assert.equal(files.length, 3);
  assert.equal(new Set(files.map((file) => file.filePath)).size, 3);
  for (const file of files) {
    assert.equal((await stat(file.filePath)).size, file.fileSize);
    const bytes = await readFile(file.filePath);
    assert.equal(bytes.subarray(4, 8).toString(), 'ftyp');
  }
}
