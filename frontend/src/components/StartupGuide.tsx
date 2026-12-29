import * as React from 'react';
import { callService } from '../lib/backend';
import type { DiagnosticReport } from '../lib/environment-diagnostics';
import type { Page } from './Sidebar';
import { Button } from './ui/button';
import { Badge } from './ui/badge';
import { Icon } from './icons';
const steps: { id: string; title: string; description: string; page: Page }[] =
  [
    {
      id: 'chrome',
      title: 'Confira o ambiente',
      description:
        'Verifique o Chrome, o armazenamento e a instalação em Conexões.',
      page: 'connections',
    },
    {
      id: 'library',
      title: 'Escolha suas regras criativas',
      description:
        'Use o pacote oficial ou crie seus formatos pessoais na Biblioteca.',
      page: 'library',
    },
    {
      id: 'agent',
      title: 'Conecte seu agente de IA',
      description:
        'Configure seu cliente MCP em Conexões para preparar os pedidos.',
      page: 'connections',
    },
    {
      id: 'flow-session',
      title: 'Faça login no Google Flow',
      description:
        'Abra o login no Chrome, conclua a autenticação e feche essa janela.',
      page: 'connections',
    },
    {
      id: 'executor',
      title: 'Conecte o executor',
      description:
        'Use Conectar Flow. A execução de cada produção exige sua autorização.',
      page: 'connections',
    },
  ];
export function shouldShowStartupGuide(): boolean {
  try {
    return localStorage.getItem('zappex.startup-guide.v1') !== 'dismissed';
  } catch {
    return true;
  }
}
export function StartupGuide({
  open,
  onClose,
  navigate,
}: {
  open: boolean;
  onClose: () => void;
  navigate: (page: Page) => void;
}): React.JSX.Element {
  const dialog = React.useRef<HTMLDialogElement>(null);
  const [report, setReport] = React.useState<DiagnosticReport>();
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState('');
  React.useEffect(() => {
    if (!open) {
      dialog.current?.close();
      return;
    }
    dialog.current?.showModal();
    setBusy(true);
    setError('');
    let active = true;
    void callService<DiagnosticReport>('Diagnostics')
      .then((result) => {
        if (active) setReport(result);
      })
      .catch(() => {
        if (active)
          setError(
            'Não foi possível verificar todos os itens. Você pode conferir o ambiente em Conexões.',
          );
      })
      .finally(() => {
        if (active) setBusy(false);
      });
    return (): void => {
      active = false;
    };
  }, [open]);
  function go(page: Page): void {
    onClose();
    navigate(page);
  }
  return (
    <dialog
      ref={dialog}
      className="document-dialog"
      aria-label="Primeiros passos no Zappex"
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
    >
      <header className="panel-heading">
        <h2>Primeiros passos no Zappex</h2>
        <Button
          variant="ghost"
          size="icon"
          aria-label="Fechar primeiros passos"
          onClick={onClose}
        >
          <Icon name="close" />
        </Button>
      </header>
      <div className="scroll-area space-y-3">
        <p className="text-sm text-muted-foreground">
          Prepare o ambiente uma vez e use seus formatos para criar os próximos
          pedidos. Este guia pode ser reaberto em Configurações.
        </p>
        {busy && <p role="status">Conferindo o ambiente…</p>}
        {error && (
          <p role="alert" className="notice warning">
            {error}
          </p>
        )}
        {steps.map((step, index) => {
          const ready =
            report?.checks.find((check) => check.id === step.id)?.state ===
            'ok';
          return (
            <section className="rounded-lg border p-3 space-y-2" key={step.id}>
              <div className="panel-heading flex-wrap">
                <h3 className="font-semibold">
                  {index + 1}. {step.title}
                </h3>
                <Badge variant={ready ? 'success' : 'secondary'}>
                  {ready ? 'Conferido' : busy ? 'Consultando' : 'Para conferir'}
                </Badge>
              </div>
              <p className="text-sm text-muted-foreground">
                {step.description}
              </p>
              <Button variant="ghost" size="sm" onClick={() => go(step.page)}>
                Abrir {step.page === 'library' ? 'Biblioteca' : 'Conexões'}
              </Button>
            </section>
          );
        })}
      </div>
      <footer className="panel-heading flex-wrap mt-4 border-t pt-4">
        <Button variant="outline" onClick={onClose}>
          Continuar depois
        </Button>
        <Button onClick={() => go('orders')}>Criar meu primeiro pedido</Button>
      </footer>
    </dialog>
  );
}
