import { QueueReview } from './QueueReview';
import { BrowserPanel } from './BrowserPanel';
import * as React from 'react';
import {
  approvePairing,
  cancelPairing,
  getConnectionStatus,
  installMcp,
  revokeClient,
  seedCreativeRules,
  type ConnectionOverview,
  type QueueTaskSummary,
  type McpInstallResult,
} from '../lib/backend';
import { Icon } from './icons';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card } from './ui/card';
import { Input } from './ui/input';

interface ConnectionsPanelProps {
  onRefreshLibrary: () => Promise<void>;
  onError: (msg: string) => void;
  onNotice: (msg: string) => void;
}

export function ConnectionsPanel({
  onRefreshLibrary,
  onError,
  onNotice,
}: ConnectionsPanelProps): React.JSX.Element {
  const [status, setStatus] = React.useState<ConnectionOverview | null>(null);
  const [loading, setLoading] = React.useState(false);
  const [codes, setCodes] = React.useState<Record<string, string>>({});
  const [workspacePath, setWorkspacePath] = React.useState('');
  const [lastInstall, setLastInstall] = React.useState<McpInstallResult | null>(
    null,
  );

  const load = React.useCallback(async (): Promise<void> => {
    setLoading(true);
    try {
      const next = await getConnectionStatus();
      setStatus(next);
      onError('');
    } catch (err) {
      onError(
        err instanceof Error ? err.message : 'Falha ao consultar conexões.',
      );
    } finally {
      setLoading(false);
    }
  }, [onError]);

  React.useEffect(() => {
    void load();
  }, [load]);

  const handleApprove = async (requestId: string): Promise<void> => {
    const code = (codes[requestId] ?? '').trim();
    if (!code) {
      onError('Informe o código de 6 dígitos mostrado no executor.');
      return;
    }
    try {
      onError('');
      await approvePairing(requestId, code);
      onNotice('Executor pareado e autorizado.');
      await load();
    } catch (err) {
      onError(
        err instanceof Error ? err.message : 'Código incorreto ou expirado.',
      );
    }
  };

  const handleCancelPairing = async (requestId: string): Promise<void> => {
    try {
      onError('');
      await cancelPairing(requestId);
      onNotice('Solicitação cancelada.');
      await load();
    } catch (err) {
      onError(
        err instanceof Error ? err.message : 'Erro ao cancelar pareamento.',
      );
    }
  };

  const handleRevoke = async (clientId: string): Promise<void> => {
    try {
      onError('');
      await revokeClient(clientId);
      onNotice('Acesso do cliente revogado.');
      await load();
    } catch (err) {
      onError(err instanceof Error ? err.message : 'Erro ao revogar cliente.');
    }
  };

  const handleInstallMcp = async (
    client: 'antigravity' | 'codex',
  ): Promise<void> => {
    try {
      onError('');
      const res = await installMcp(client, workspacePath.trim());
      setLastInstall(res);
      onNotice(
        res.updated
          ? `Conector MCP configurado para ${client === 'codex' ? 'Codex' : 'Antigravity'}.`
          : `Configuração ${client === 'codex' ? 'Codex' : 'Antigravity'} já está atualizada.`,
      );
    } catch (err) {
      onError(
        err instanceof Error ? err.message : 'Erro ao instalar conector MCP.',
      );
    }
  };

  const handleSeedRules = async (): Promise<void> => {
    try {
      onError('');
      await seedCreativeRules();
      await onRefreshLibrary();
      onNotice('Regras criativas iniciais gravadas com sucesso.');
    } catch (err) {
      onError(
        err instanceof Error
          ? err.message
          : 'A biblioteca atual foi preservada.',
      );
    }
  };

  const queue = status?.queue;
  const lastAttempt = queue?.tasks.reduce<QueueTaskSummary | undefined>(
    (last, task) => {
      if (task.state === 'queued' || task.state === 'cancelled') return last;
      return !last || task.updatedAt >= last.updatedAt ? task : last;
    },
    undefined,
  );
  const activityWarning =
    queue?.operatorPaused &&
    lastAttempt?.lastError?.code === 'flow_unusual_activity' &&
    lastAttempt;
  const activeClientId = status?.activeClientId ?? '';

  return (
    <div>
      <BrowserPanel onError={onError} onNotice={onNotice} />
      <div className="grid gap-6 lg:grid-cols-2">
        <Card className="min-w-0 p-5">
          <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
            <div className="min-w-0">
              <h2 className="flex items-center gap-2 text-lg font-semibold">
                <Icon name="plug" />
                Conexões e fila local
              </h2>
              <p className="text-sm text-muted-foreground whitespace-normal">
                Pareamento do executor FlashFlow, controle da fila e API local.
              </p>
            </div>
            <Button
              size="sm"
              variant="outline"
              disabled={loading}
              onClick={() => void load()}
            >
              <Icon name="refresh" />
              Atualizar
            </Button>
          </div>
          <div className="space-y-4">
            <div className="flex flex-wrap items-center gap-2 rounded-lg border border-border bg-muted/40 p-3 text-sm">
              <Badge variant={status?.apiListening ? 'default' : 'secondary'}>
                {status?.apiListening ? 'API ativa' : 'API inativa'}
              </Badge>
              <span className="min-w-0 break-all font-mono text-xs text-muted-foreground">
                {status?.apiBaseUrl || status?.apiError || '127.0.0.1:4319'}
              </span>
            </div>

            {queue && activeClientId && (
              <div className="space-y-3 rounded-lg border border-border p-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge variant={queue.running ? 'default' : 'secondary'}>
                      {queue.running ? 'Fila em execução' : 'Fila pausada'}
                    </Badge>
                    {queue.blockedByReview && (
                      <Badge variant="destructive">Revisão necessária</Badge>
                    )}
                  </div>
                </div>
                {activityWarning && (
                  <div
                    role="alert"
                    className="rounded-lg border border-warning/40 bg-warning/10 p-3 text-sm"
                  >
                    <p className="font-semibold text-warning">
                      O Flow sinalizou atividade incomum
                    </p>
                    <p className="mt-1 break-words">
                      {activityWarning.product} · {activityWarning.video} ·{' '}
                      {activityWarning.take}
                    </p>
                    <p className="mt-2 text-xs">
                      Confira a sessão e o resultado no projeto do Flow.{' '}
                      {activityWarning.state === 'uncertain'
                        ? 'O envio ainda precisa de revisão. '
                        : ''}
                      A fila aguarda sua decisão para retomar.
                    </p>
                  </div>
                )}
                <div className="grid grid-cols-2 gap-2 text-xs text-muted-foreground sm:grid-cols-4">
                  <span>Na fila: {queue.counts.queued ?? 0}</span>
                  <span>
                    Ativos:{' '}
                    {(queue.counts.dispatching ?? 0) +
                      (queue.counts.submitted ?? 0) +
                      (queue.counts.generating ?? 0) +
                      (queue.counts.download_pending ?? 0)}
                  </span>
                  <span>Concluídos: {queue.counts.completed ?? 0}</span>
                  <span>
                    Incertos/Falhas:{' '}
                    {(queue.counts.uncertain ?? 0) + (queue.counts.failed ?? 0)}
                  </span>
                </div>
                <QueueReview
                  clientId={activeClientId}
                  queue={queue}
                  reload={load}
                  onNotice={onNotice}
                  onError={onError}
                />
              </div>
            )}

            <div className="space-y-2">
              <h2 className="text-sm font-medium">
                Solicitações de pareamento
              </h2>
              {!status?.pairingRequests.length ? (
                <p className="text-sm text-muted-foreground">
                  Nenhuma solicitação pendente no momento.
                </p>
              ) : (
                status.pairingRequests.map((req) => (
                  <div
                    key={req.id}
                    className="space-y-2 rounded-lg border border-border p-3"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                      <span className="font-mono font-medium">
                        {req.extensionId}
                      </span>
                      <span className="font-mono text-muted-foreground">
                        {req.fingerprint.slice(0, 12)}
                      </span>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                      <Input
                        value={codes[req.id] ?? ''}
                        onChange={(e) =>
                          setCodes((prev) => ({
                            ...prev,
                            [req.id]: e.target.value,
                          }))
                        }
                        placeholder="Código 6 dígitos"
                        aria-label={`Código para ${req.id}`}
                        className="w-40 font-mono"
                      />
                      <Button
                        size="sm"
                        onClick={() => void handleApprove(req.id)}
                      >
                        Aprovar
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => void handleCancelPairing(req.id)}
                      >
                        Cancelar
                      </Button>
                    </div>
                  </div>
                ))
              )}
            </div>

            <div className="space-y-2">
              <h2 className="text-sm font-medium">Clientes autorizados</h2>
              {!status?.clients.length ? (
                <p className="text-sm text-muted-foreground">
                  Nenhum executor pareado ainda.
                </p>
              ) : (
                status.clients.map((client) => (
                  <div
                    key={client.id}
                    className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border p-3 text-sm"
                  >
                    <div className="min-w-0 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-mono text-xs font-medium">
                          {client.extensionId}
                        </span>
                        <Badge
                          variant={
                            client.revokedAt
                              ? 'secondary'
                              : client.connected
                                ? 'success'
                                : 'default'
                          }
                        >
                          {client.revokedAt
                            ? 'Revogado'
                            : client.connected
                              ? 'Conectado'
                              : 'Autorizado'}
                        </Badge>
                      </div>
                      <p className="break-all font-mono text-xs text-muted-foreground">
                        {client.id}
                      </p>
                    </div>
                    {!client.revokedAt && client.authorizedAt && (
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => void handleRevoke(client.id)}
                      >
                        Revogar
                      </Button>
                    )}
                  </div>
                ))
              )}
            </div>
          </div>
        </Card>

        <Card className="min-w-0 p-5">
          <div className="mb-4">
            <h2 className="flex items-center gap-2 text-lg font-semibold">
              <Icon name="terminal" />
              Conectores MCP e Biblioteca Inicial
            </h2>
            <p className="text-sm text-muted-foreground whitespace-normal">
              Configure o servidor MCP embutido no FlashFlow (`--mcp`) para
              Antigravity ou Codex sem alterar demais servidores nem apagar
              arquivos existentes.
            </p>
          </div>
          <div className="space-y-4">
            <div className="space-y-2">
              <label
                htmlFor="mcp-workspace"
                className="text-xs font-medium text-muted-foreground"
              >
                Workspace de checkout (opcional)
              </label>
              <Input
                id="mcp-workspace"
                value={workspacePath}
                onChange={(e) => setWorkspacePath(e.target.value)}
                placeholder="Padrão: ~/.flashflow/pedidos"
              />
            </div>
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                onClick={() => void handleInstallMcp('antigravity')}
              >
                Instalar MCP no Antigravity
              </Button>
              <Button
                size="sm"
                variant="outline"
                onClick={() => void handleInstallMcp('codex')}
              >
                Instalar MCP no Codex
              </Button>
            </div>
            {lastInstall && (
              <div className="space-y-1 rounded-lg border border-border bg-muted/40 p-3 text-xs">
                <p className="font-medium">Última configuração aplicada:</p>
                <p className="break-all font-mono">{lastInstall.configFile}</p>
                <p className="break-all font-mono text-muted-foreground">
                  Binário: {lastInstall.commandPath}
                </p>
                {lastInstall.backupFile && (
                  <p className="break-all font-mono text-muted-foreground">
                    Backup: {lastInstall.backupFile}
                  </p>
                )}
              </div>
            )}

            <div className="border-t border-border pt-4">
              <h2 className="mb-2 text-sm font-medium">Biblioteca pessoal</h2>
              <p className="mb-3 text-xs text-muted-foreground whitespace-normal">
                Os formatos oficiais já aparecem no cadastro quando o pacote
                está instalado. Copiar tudo para uma pasta pessoal vazia dá
                prioridade a essas cópias nas próximas atualizações.
              </p>
              <Button
                size="sm"
                variant="outline"
                onClick={() => void handleSeedRules()}
              >
                Copiar regras para a pasta pessoal
              </Button>
            </div>
          </div>
        </Card>
      </div>
    </div>
  );
}
