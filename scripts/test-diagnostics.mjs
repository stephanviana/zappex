import assert from 'node:assert/strict';
import test from 'node:test';
import { exportDiagnostics } from '../frontend/src/lib/environment-diagnostics.ts';
import { connectionDiagnostics } from '../frontend/src/lib/diagnostics.ts';

test('Shared diagnostics omit pairing secrets and private task contents', () => {
  const sensitive = 'PRIVATE-CONTENT-SENTINEL';
  const report = connectionDiagnostics(
    {
      apiListening: true,
      apiBaseUrl: sensitive,
      apiError: sensitive,
      agents: [
        {
          id: sensitive,
          name: 'Codex',
          version: '1',
          lastSeen: 42,
          futureSecret: sensitive,
        },
      ],
      clients: [
        {
          id: sensitive,
          extensionId: sensitive,
          fingerprint: sensitive,
          authorizedAt: 10,
          revokedAt: null,
          connected: true,
          publicKey: sensitive,
        },
      ],
      pairingRequests: [
        {
          id: sensitive,
          clientId: sensitive,
          code: sensitive,
          extensionId: sensitive,
          fingerprint: sensitive,
          state: 'pending',
          expiresAt: 100,
        },
      ],
      activeClientId: sensitive,
      queue: {
        running: false,
        operatorPaused: true,
        blockedByReview: true,
        counts: { uncertain: 1 },
        tasks: [{ lastError: { message: sensitive }, input: sensitive }],
      },
      futureSecret: sensitive,
    },
    123,
  );
  assert.equal(report.includes(sensitive), false);
  const parsed = JSON.parse(report);
  assert.deepEqual(parsed.clients, {
    authorized: 1,
    connected: 1,
    pendingPairings: 1,
  });
  assert.equal(parsed.queue.operatorPaused, true);
  assert.equal(parsed.queue.counts.uncertain, 1);
});

test('Unavailable status is represented without inventing a connection', () => {
  const parsed = JSON.parse(connectionDiagnostics(null, null));
  assert.equal(parsed.available, false);
  assert.equal(parsed.apiListening, false);
  assert.equal(parsed.queue, null);
});

test('Environment diagnostics export excludes unknown fields and internal actions', () => {
  globalThis.__APP_VERSION__ = '0.1.0';
  const privateContent = 'PRIVATE-ENVIRONMENT-SENTINEL';
  const report = exportDiagnostics({
    checkedAt: 123,
    platform: 'windows/amd64',
    path: privateContent,
    token: privateContent,
    checks: [
      {
        id: 'api',
        label: 'API',
        state: 'ok',
        summary: 'Ativa',
        detail: 'Serviço local disponível.',
        action: 'connections',
        code: privateContent,
        path: privateContent,
      },
    ],
  });
  assert.equal(report.includes(privateContent), false);
  assert.equal(report.includes('connections'), false);
  assert.equal(JSON.parse(report).version, '0.1.0');
});
