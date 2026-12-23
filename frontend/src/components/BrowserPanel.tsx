import * as React from 'react';
import { callService } from '../lib/backend';
import { Button } from './ui/button';
import { BrowserProfiles } from './BrowserProfiles';
import { Card } from './ui/card';

interface Overview {
  session: { state: string; projectId?: string };
  worker: { running: boolean; clientId?: string; error?: string };
}
interface BrowserPanelProps {
  onError: (message: string) => void;
  onNotice: (message: string) => void;
}

export function BrowserPanel({
  onError,
  onNotice,
}: BrowserPanelProps): React.JSX.Element {
  const [overview, setOverview] = React.useState<Overview>();
  const [busy, setBusy] = React.useState(false);
  async function perform(action: string): Promise<void> {
    setBusy(true);
    onError('');
    try {
      if (action === 'BrowserPair') {
        const receipt = await callService<{ code: string }>('BrowserPair');
        onNotice(
          `Código de pareamento ${receipt.code}. Confirme a solicitação na seção de conexões.`,
        );
      } else if (action === 'BrowserLogin') {
        await callService('BrowserLogin');
        onNotice(
          'Conclua o login no Chrome e feche a janela antes de conectar.',
        );
      } else {
        setOverview(await callService<Overview>(action));
      }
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
    <Card className="mb-6 p-5">
      <h2 className="text-lg font-semibold">Google Flow</h2>
      <p className="my-3 text-sm text-muted-foreground">
        Chrome dedicado e executor local. O pareamento exige confirmação e a
        conexão preserva a pausa da fila.
      </p>
      <BrowserProfiles onError={onError} onNotice={onNotice} />
      <div className="flex flex-wrap gap-2">
        <Button
          disabled={busy}
          variant="outline"
          onClick={() => void perform('BrowserStatus')}
        >
          Consultar sessão
        </Button>
        <Button
          disabled={busy}
          variant="outline"
          onClick={() => void perform('BrowserLogin')}
        >
          Abrir login
        </Button>
        <Button
          disabled={busy}
          variant="outline"
          onClick={() => void perform('BrowserPair')}
        >
          Solicitar pareamento
        </Button>
        <Button disabled={busy} onClick={() => void perform('BrowserConnect')}>
          Conectar Flow
        </Button>
      </div>
      {overview && (
        <p role="status" className="mt-3 text-sm">
          Sessão {overview.session.state} · Executor{' '}
          {overview.worker.running ? 'conectado' : 'desconectado'}
          {overview.worker.error ? ` · ${overview.worker.error}` : ''}
        </p>
      )}
    </Card>
  );
}
