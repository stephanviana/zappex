import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFlowPayload, type FlowRpcRequest } from '../src/index.js';

const request: FlowRpcRequest = {
  rpcId: 'Zzl0ze',
  mediaKind: 'assets',
  projectId: 'project',
  payload: [],
};
const photo = [
  'photo',
  'project',
  'op',
  null,
  null,
  [],
  [
    null,
    [
      null,
      null,
      null,
      'https://flow-content.google/image/file?signature=PRIVATE',
      0,
    ],
    [10, 20],
  ],
];
const clip = [
  'clip',
  'project',
  'video-op',
  null,
  null,
  [],
  null,
  [[...Array<null>(8).fill(null), 'https://flow-content.google/video/movie']],
];
function header(id: string, op: string, title: string): unknown[] {
  return [op, null, null, [title, null, null, null, id], 'project'];
}

test('RPC project listing joins headers by both IDs and omits URLs, other projects, posters and duplicates', () => {
  const headers = [
    header('clip', 'video-op', 'Same'),
    header('photo', 'op', 'Same'),
    header('photo', 'other', 'Wrong'),
  ];
  const foreign = [...photo];
  foreign[1] = 'foreign';
  const payload = [
    null,
    headers,
    [photo, clip, foreign, photo, null],
    [[photo]],
  ];
  assert.deepEqual(readFlowPayload(request, payload), {
    ok: true,
    value: {
      projectAssets: {
        assets: [
          { mediaId: 'photo', operationId: 'op', kind: 'image', title: 'Same' },
          {
            mediaId: 'clip',
            operationId: 'video-op',
            kind: 'video',
            title: 'Same',
          },
        ],
        skipped: true,
      },
    },
  });
});
test('RPC listing rejects ambiguous media IDs and malformed envelopes and never returns signed URLs as titles', () => {
  const conflict = [...clip];
  conflict[0] = 'photo';
  for (const payload of [[null, [], [photo, conflict]], [], [null, [], null]]) {
    assert.equal(readFlowPayload(request, payload).ok, false);
  }
  const reply = readFlowPayload(request, [
    null,
    [header('photo', 'op', 'https://example.org/?signature=PRIVATE')],
    [photo],
  ]);
  assert.equal(reply.ok, true);
  assert.doesNotMatch(JSON.stringify(reply), /https:|PRIVATE/);
});
