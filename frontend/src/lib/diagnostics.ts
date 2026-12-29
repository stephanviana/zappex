import type { ConnectionOverview } from './backend';

// Allowlist fields so new status fields never enter a shared report implicitly.
export function connectionDiagnostics(
  status: ConnectionOverview | null,
  checkedAt: number | null,
): string {
  return JSON.stringify(
    {
      application: 'Zappex',
      checkedAt,
      available: status !== null,
      apiListening: status?.apiListening ?? false,
      agents:
        status?.agents?.map(({ name, version, lastSeen }) => ({
          name,
          version,
          lastSeen,
        })) ?? [],
      clients: {
        authorized:
          status?.clients.filter(
            (client) => client.authorizedAt && !client.revokedAt,
          ).length ?? 0,
        connected:
          status?.clients.filter(
            (client) => client.connected && !client.revokedAt,
          ).length ?? 0,
        pendingPairings: status?.pairingRequests.length ?? 0,
      },
      queue: status?.queue
        ? {
            running: status.queue.running,
            operatorPaused: status.queue.operatorPaused,
            blockedByReview: status.queue.blockedByReview,
            counts: status.queue.counts,
          }
        : null,
    },
    null,
    2,
  );
}
