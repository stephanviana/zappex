import * as React from 'react';
import { callService } from '../lib/backend';
import {
  exportDiagnostics,
  type DiagnosticReport,
  type DiagnosticAction,
} from '../lib/environment-diagnostics';
import { Button } from './ui/button';
import { Badge } from './ui/badge';
import { Icon } from './icons';

export function DiagnosticsDialog({
  navigate,
  onNotice,
}: {
  navigate: (action: DiagnosticAction) => void;
  onNotice: (message: string) => void;
}): React.JSX.Element {
  const dialog = React.useRef<HTMLDialogElement>(null);
  const [report, setReport] = React.useState<DiagnosticReport>();
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState('');
  async function refresh(): Promise<void> {
    setBusy(true);
    setError('');
    try {
      setReport(await callService<DiagnosticReport>('Diagnostics'));
    } catch (caught) {
      setError(
        caught instanceof Error
          ? caught.message
          : 'Não foi possível verificar o ambiente.',
      );
    } finally {
      setBusy(false);
    }
  }
  async function open(): Promise<void> {
    setReport(undefined);
    dialog.current?.showModal();
    await refresh();
  }
  async function copy(): Promise<void> {
    if (!report) return;
    try {
      await navigator.clipboard.writeText(exportDiagnostics(report));
      onNotice('Diagnóstico do ambiente copiado.');
    } catch {
      setError('Não foi possível copiar o diagnóstico.');
    }
  }
  return (
    <>
      <Button variant="outline" onClick={() => void open()}>
        <Icon name="activity" />
        Verificar ambiente
      </Button>
      <dialog
        ref={dialog}
        className="document-dialog"
        aria-label="Diagnóstico do ambiente"
      >
        <header className="panel-heading">
          <h2>Diagnóstico do ambiente</h2>
          <Button
            variant="ghost"
            size="icon"
            aria-label="Fechar diagnóstico do ambiente"
            onClick={() => dialog.current?.close()}
          >
            <Icon name="close" />
          </Button>
        </header>
        {error && (
          <p role="alert" className="notice warning">
            {error}
          </p>
        )}
        <div className="scroll-area space-y-3" aria-busy={busy}>
          {busy && (
            <p role="status">Conferindo ambiente e arquivos instalados…</p>
          )}
          {report?.checks.map((check) => (
            <section key={check.id} className="rounded-lg border p-3 space-y-2">
              <div className="panel-heading flex-wrap">
                <h3 className="font-semibold">{check.label}</h3>
                <Badge
                  variant={
                    check.state === 'ok'
                      ? 'success'
                      : check.state === 'warning'
                        ? 'warning'
                        : check.state === 'error'
                          ? 'destructive'
                          : 'secondary'
                  }
                >
                  {check.state === 'ok'
                    ? 'Disponível'
                    : check.state === 'info'
                      ? 'Informação'
                      : 'Atenção'}
                </Badge>
              </div>
              <p className="text-sm">{check.summary}</p>
              <p className="text-xs text-muted-foreground">{check.detail}</p>
              {check.action && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    dialog.current?.close();
                    navigate(check.action!);
                  }}
                >
                  Abrir{' '}
                  {check.action === 'library'
                    ? 'Biblioteca'
                    : check.action === 'settings'
                      ? 'Configurações'
                      : 'Conexões'}
                </Button>
              )}
            </section>
          ))}
        </div>
        <footer className="panel-heading flex-wrap mt-4 border-t pt-4">
          <Button
            variant="outline"
            disabled={busy}
            onClick={() => void refresh()}
          >
            Verificar novamente
          </Button>
          <Button disabled={busy || !report} onClick={() => void copy()}>
            Copiar relatório
          </Button>
        </footer>
      </dialog>
    </>
  );
}
