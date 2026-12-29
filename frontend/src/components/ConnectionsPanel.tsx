import type * as React from 'react';
import type { ConnectionOverview } from '../lib/backend';
import type { DiagnosticAction } from '../lib/environment-diagnostics';
import { DiagnosticsDialog } from './DiagnosticsDialog';
import { connectionDiagnostics } from '../lib/diagnostics';
import { McpAgentsPanel } from './McpAgentsPanel';
import { BrowserPanel } from './BrowserPanel';
import { AuthorizedClients } from './AuthorizedClients';
import { ScreenHeader } from './ScreenHeader';
import { Icon } from './icons';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card } from './ui/card';
interface Props {
  status: ConnectionOverview | null;
  loading: boolean;
  checkedAt: number | null;
  refresh: () => Promise<void>;
  onError: (message: string) => void;
  onNotice: (message: string) => void;
  onQueue: () => void;
  onNavigate: (action: DiagnosticAction) => void;
}
export function ConnectionsPanel({
  status,
  loading,
  checkedAt,
  refresh,
  onError,
  onNotice,
  onQueue,
  onNavigate,
}: Props): React.JSX.Element {
  const connected =
    status?.clients.some((client) => client.connected && !client.revokedAt) ??
    false;
  async function copyDiagnostics(): Promise<void> {
    try {
      await navigator.clipboard.writeText(
        connectionDiagnostics(status, checkedAt),
      );
      onNotice('Diagnóstico copiado.');
    } catch {
      onError('Não foi possível copiar o diagnóstico.');
    }
  }
  return (
    <section className="screen" aria-label="Conexões">
      <ScreenHeader title="Conexões">
        <DiagnosticsDialog navigate={onNavigate} onNotice={onNotice} />
        <Button
          variant="outline"
          disabled={loading}
          onClick={() => void refresh()}
        >
          <Icon name="refresh" />
          Atualizar diagnóstico
        </Button>
      </ScreenHeader>
      <div className="page-content connections-grid">
        <BrowserPanel
          onError={onError}
          onNotice={onNotice}
          connected={connected}
          refresh={refresh}
        />
        <Card className="connection-card mcp-card">
          <McpAgentsPanel
            agents={status?.agents ?? []}
            onError={onError}
            onNotice={onNotice}
          />
        </Card>
        <AuthorizedClients
          status={status}
          refresh={refresh}
          onError={onError}
          onNotice={onNotice}
        />
        <Card className="connection-card">
          <header className="panel-heading">
            <h2 className="flex items-center gap-2">
              <Icon name="activity" className="h-5 w-5 text-[var(--link)]" />
              Serviço local
            </h2>
            <Badge variant={status?.apiListening ? 'success' : 'secondary'}>
              {status?.apiListening ? 'API ativa' : 'API inativa'}
            </Badge>
          </header>
          <dl className="connection-facts">
            <div>
              <dt>Endereço</dt>
              <dd>{status?.apiBaseUrl || 'Indisponível'}</dd>
            </div>
            <div>
              <dt>Última consulta</dt>
              <dd>
                {checkedAt
                  ? new Date(checkedAt).toLocaleTimeString('pt-BR', {
                      hour: '2-digit',
                      minute: '2-digit',
                    })
                  : 'Aguardando'}
              </dd>
            </div>
          </dl>
          {status?.apiError && (
            <p className="notice warning mt-4">{status.apiError}</p>
          )}
          <div className="mt-6 border-t pt-6">
            <h3 className="text-sm font-semibold">
              {status?.queue?.blockedByReview
                ? 'Há uma pendência para revisar na fila'
                : status?.queue?.running
                  ? 'A fila está em execução'
                  : 'A fila aguarda sua decisão para retomar'}
            </h3>
            <p className="mt-2 text-xs text-muted-foreground">
              {connected
                ? 'O Flow permanece conectado.'
                : 'Conecte o executor para operar o Flow.'}
            </p>
          </div>
          <div className="mt-auto pt-6 flex flex-wrap items-center justify-between gap-3">
            <Button variant="outline" onClick={() => void copyDiagnostics()}>
              <Icon name="copy" />
              Copiar diagnóstico
            </Button>
            <button type="button" className="link-button" onClick={onQueue}>
              Ver fila <Icon name="chevron" />
            </button>
          </div>
        </Card>
      </div>
    </section>
  );
}
