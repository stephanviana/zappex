import * as React from 'react';
import { callService } from '../lib/backend';
import { Button } from './ui/button';
import { BrowserProfiles } from './BrowserProfiles';
import { Card } from './ui/card';
import { Badge } from './ui/badge';
import { Icon } from './icons';
interface Overview {
  session: { state: string; projectId?: string };
  worker: { running: boolean; clientId?: string; error?: string };
}
const sessions: Record<string, string> = {
  ready: 'Autenticada',
  busy: 'Em atividade',
  'browser-closed': 'Chrome fechado',
  'manual-login': 'Login em andamento',
  'signed-out': 'Login necessário',
  disconnected: 'Desconectada',
};
export function BrowserPanel({
  onError,
  onNotice,
  connected,
  refresh,
}: {
  onError: (message: string) => void;
  onNotice: (message: string) => void;
  connected: boolean;
  refresh: () => Promise<void>;
}): React.JSX.Element {
  const [overview, setOverview] = React.useState<Overview>();
  const [busy, setBusy] = React.useState(false);
  async function perform(action: string): Promise<void> {
    setBusy(true);
    onError('');
    try {
      if (action === 'BrowserLogin') {
        await callService(action);
        onNotice(
          'Conclua o login no Chrome e feche a janela antes de conectar.',
        );
      } else if (action === 'BrowserStopWorker') {
        await callService(action);
        setOverview(undefined);
        onNotice('Executor desconectado. A pausa foi preservada.');
      } else setOverview(await callService<Overview>(action));
      await refresh();
    } catch (error) {
      onError(
        error instanceof Error
          ? error.message
          : 'Não foi possível concluir a operação no navegador.',
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <Card className="connection-card">
      <header className="connection-card-header">
        <span className="icon-tile">
          <Icon name="globe" />
        </span>
        <div className="section-heading">
          <div>
            <h2>Google Flow</h2>
            <p>Perfil dedicado do Chrome</p>
          </div>
        </div>
        <Badge variant={connected ? 'success' : 'secondary'}>
          {connected ? 'Conectado' : 'Desconectado'}
        </Badge>
      </header>
      <BrowserProfiles
        onError={onError}
        onNotice={onNotice}
        connected={connected}
      />
      <div className="browser-state-grid">
        <div>
          <p>Sessão do Flow</p>
          <strong>
            {overview
              ? (sessions[overview.session.state] ?? overview.session.state)
              : 'Não consultada'}
          </strong>
        </div>
        <div>
          <p>Executor</p>
          <strong className={connected ? 'text-success' : ''}>
            {connected ? 'Ativo' : 'Desconectado'}
          </strong>
        </div>
      </div>
      {overview?.worker.error && (
        <p role="status" className="notice warning mt-3">
          {overview.worker.error}
        </p>
      )}
      <div className="mt-auto flex flex-wrap gap-2 pt-6">
        <Button
          disabled={busy}
          variant="outline"
          onClick={() => void perform('BrowserStatus')}
        >
          <Icon name="refresh" />
          Consultar sessão
        </Button>
        <Button
          disabled={busy || connected}
          variant="outline"
          onClick={() => void perform('BrowserLogin')}
        >
          Abrir login
        </Button>
        <Button
          disabled={busy}
          variant={connected ? 'destructive' : 'default'}
          className="ml-auto"
          aria-label={connected ? 'Desconectar executor' : 'Conectar Flow'}
          onClick={() =>
            void perform(connected ? 'BrowserStopWorker' : 'BrowserConnect')
          }
        >
          <Icon name="plug" />
          {connected ? 'Desconectar' : 'Conectar Flow'}
        </Button>
      </div>
    </Card>
  );
}
