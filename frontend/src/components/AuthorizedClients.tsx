import * as React from 'react';
import {
  approvePairing,
  cancelPairing,
  revokeClient,
  callService,
  type ConnectionOverview,
} from '../lib/backend';
import { Icon } from './icons';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card } from './ui/card';
import { Input } from './ui/input';
export function AuthorizedClients({
  status,
  refresh,
  onError,
  onNotice,
}: {
  status: ConnectionOverview | null;
  refresh: () => Promise<void>;
  onError: (message: string) => void;
  onNotice: (message: string) => void;
}): React.JSX.Element {
  const activeCount =
    status?.clients.filter((client) => client.authorizedAt && !client.revokedAt)
      .length ?? 0;
  const [codes, setCodes] = React.useState<Record<string, string>>({});
  const [busy, setBusy] = React.useState(false);
  async function perform(
    action: () => Promise<unknown>,
    notice: string,
  ): Promise<void> {
    setBusy(true);
    onError('');
    try {
      const result = await action();
      await refresh();
      onNotice(typeof result === 'string' ? result : notice);
    } catch (error) {
      onError(
        error instanceof Error
          ? error.message
          : 'Não foi possível atualizar o pareamento.',
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <Card className="connection-card">
      <header className="panel-heading">
        <h2 className="flex items-center gap-2">
          <Icon name="shield" className="h-5 w-5 text-[var(--link)]" />
          Clientes autorizados
        </h2>
        <Badge variant="success">
          {activeCount} {activeCount === 1 ? 'ativo' : 'ativos'}
        </Badge>
      </header>
      <div className="space-y-4">
        {status?.clients.length ? (
          status.clients.map((client) => (
            <div key={client.id} className="client-row">
              <span className="icon-tile">
                <Icon name="globe" />
              </span>
              <div className="min-w-0 flex-1">
                <strong>
                  {client.extensionId === 'flow-browser'
                    ? 'Chrome dedicado'
                    : client.extensionId}
                </strong>
                <p
                  className="mt-1 truncate text-xs text-muted-foreground"
                  title={client.id}
                >
                  {client.fingerprint.slice(0, 16)} · Neste computador
                </p>
              </div>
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
              {!client.revokedAt && client.authorizedAt && (
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  onClick={() =>
                    void perform(
                      () => revokeClient(client.id),
                      'Acesso do cliente revogado.',
                    )
                  }
                >
                  Revogar
                </Button>
              )}
            </div>
          ))
        ) : (
          <p className="text-sm text-muted-foreground">
            Nenhum executor pareado ainda.
          </p>
        )}
      </div>
      <div className="my-6 border-t pt-5">
        <h3 className="mb-3 text-sm font-semibold">
          {status?.pairingRequests.length
            ? 'Solicitações de pareamento'
            : 'Nenhuma solicitação pendente'}
        </h3>
        {status?.pairingRequests.map((request) => (
          <div key={request.id} className="mb-4 space-y-2">
            <p className="text-xs text-muted-foreground">
              {request.extensionId} · {request.fingerprint.slice(0, 12)}
            </p>
            <Input
              value={codes[request.id] ?? ''}
              onChange={(event) =>
                setCodes((current) => ({
                  ...current,
                  [request.id]: event.target.value,
                }))
              }
              aria-label={`Código para ${request.id}`}
              placeholder="Código de 6 dígitos"
              maxLength={6}
              inputMode="numeric"
            />
            <div className="flex gap-2">
              <Button
                size="sm"
                disabled={busy || !/^\d{6}$/.test(codes[request.id] ?? '')}
                onClick={() =>
                  void perform(
                    () => approvePairing(request.id, codes[request.id]),
                    'Executor pareado e autorizado.',
                  )
                }
              >
                Aprovar
              </Button>
              <Button
                size="sm"
                variant="ghost"
                disabled={busy}
                onClick={() =>
                  void perform(
                    () => cancelPairing(request.id),
                    'Solicitação cancelada.',
                  )
                }
              >
                Cancelar
              </Button>
            </div>
          </div>
        ))}
        <p className="text-xs leading-relaxed text-muted-foreground">
          Revogue o acesso apenas se quiser desfazer o pareamento.
        </p>
      </div>
      <Button
        className="mt-auto self-start"
        variant="outline"
        disabled={busy}
        onClick={() =>
          void perform(async () => {
            const receipt = await callService<{ code: string }>('BrowserPair');
            return `Código de pareamento ${receipt.code}. Confira e confirme a solicitação abaixo.`;
          }, 'Solicitação criada. Confira o código no executor e confirme o pareamento.')
        }
      >
        <Icon name="plus" />
        Solicitar pareamento
      </Button>
    </Card>
  );
}
