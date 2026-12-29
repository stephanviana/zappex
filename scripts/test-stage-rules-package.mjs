import assert from 'node:assert/strict';
import { mkdtemp, readFile, readdir } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { resolve } from 'node:path';
import { createHash } from 'node:crypto';
import { fileURLToPath } from 'node:url';
import { stageRulesPackage } from './stage-rules-package.mjs';
const root = fileURLToPath(new URL('..', import.meta.url));
const stage = await mkdtemp(resolve(tmpdir(), 'zappex-package-stage-'));
const result = await stageRulesPackage(root, stage);
const metadata = JSON.parse(
  await readFile(resolve(root, 'creative-rules/manifest.json'), 'utf8'),
);
assert.equal(result.version, metadata.version);
assert.deepEqual((await readdir(stage)).sort(), result.files.toSorted());
const raw = await readFile(resolve(stage, result.filename));
const digest = createHash('sha256').update(raw).digest('hex');
assert.equal(
  result.filename,
  `creative-rules-${metadata.version}-${digest.slice(0, 12)}.zip`,
);
const pointer = JSON.parse(
  await readFile(resolve(stage, 'creative-rules-package.json'), 'utf8'),
);
assert.equal(pointer.file, result.filename);
console.log(
  'Versioned package and descriptor staged in temporary storage. No installer generated.',
);
