import * as React from 'react';
import { getConnectionStatus, type ConnectionOverview } from './backend';
export function useConnections(onError: (message: string) => void): {
  status: ConnectionOverview | null;
  loading: boolean;
  refresh: (quiet?: boolean) => Promise<void>;
  checkedAt: number | null;
} {
  const [status, setStatus] = React.useState<ConnectionOverview | null>(null);
  const [loading, setLoading] = React.useState(false);
  const [checkedAt, setCheckedAt] = React.useState<number | null>(null);
  const refresh = React.useCallback(
    async (quiet = false): Promise<void> => {
      if (!quiet) setLoading(true);
      try {
        setStatus(await getConnectionStatus());
        setCheckedAt(Date.now());
      } catch (error) {
        setStatus(null);
        if (!quiet)
          onError(
            error instanceof Error
              ? error.message
              : 'Não foi possível consultar as conexões.',
          );
      } finally {
        if (!quiet) setLoading(false);
      }
    },
    [onError],
  );
  React.useEffect(() => {
    void refresh(true);
    const timer = window.setInterval(() => void refresh(true), 10000);
    return (): void => window.clearInterval(timer);
  }, [refresh]);
  return { status, loading, refresh, checkedAt };
}
