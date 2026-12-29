import * as React from 'react';
import { callService } from '../lib/backend';
import { Button } from './ui/button';
import { Select } from './ui/select';
import { Icon } from './icons';
import { MarkdownPreview } from './MarkdownPreview';
interface Rules {
  official: string;
  personal: string;
  text: string;
  mode: 'official' | 'complementary' | 'personal';
  hash: string;
}
export function GeneralRulesEditor({
  onSaved,
  onError,
}: {
  onSaved: () => Promise<void>;
  onError: (message: string) => void;
}): React.JSX.Element {
  const dialog = React.useRef<HTMLDialogElement>(null);
  const [rules, setRules] = React.useState<Rules>();
  const [mode, setMode] = React.useState<Rules['mode']>('official');
  const [text, setText] = React.useState('');
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState('');
  const [discard, setDiscard] = React.useState(false);
  const dirty = rules && (text !== rules.personal || mode !== rules.mode);
  async function open(): Promise<void> {
    setBusy(true);
    setError('');
    setRules(undefined);
    setDiscard(false);
    dialog.current?.showModal();
    try {
      const result = await callService<Rules>('ReadGeneralRules');
      setRules(result);
      setMode(result.mode);
      setText(result.personal);
    } catch (caught) {
      setError(
        caught instanceof Error
          ? caught.message
          : 'Não foi possível ler as regras gerais.',
      );
    } finally {
      setBusy(false);
    }
  }
  function close(): void {
    if (busy) return;
    if (dirty) setDiscard(true);
    else dialog.current?.close();
  }
  async function save(): Promise<void> {
    if (!rules || busy) return;
    setBusy(true);
    setError('');
    try {
      const result = await callService<Rules>(
        'SaveGeneralRules',
        mode,
        text,
        rules.hash,
      );
      setRules(result);
      setMode(result.mode);
      setText(result.personal);
      await onSaved();
      dialog.current?.close();
    } catch (caught) {
      const message =
        caught instanceof Error
          ? caught.message
          : 'Não foi possível salvar as regras gerais.';
      setError(message);
      onError(message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <Button variant="outline" onClick={() => void open()}>
        <Icon name="book" />
        Regras gerais
      </Button>
      <dialog
        ref={dialog}
        className="document-dialog"
        aria-label="Regras gerais"
        onCancel={(event) => {
          event.preventDefault();
          close();
        }}
      >
        <header className="panel-heading">
          <h2>Regras gerais</h2>
          <Button
            variant="ghost"
            size="icon"
            aria-label="Fechar regras gerais"
            disabled={busy}
            onClick={close}
          >
            <Icon name="close" />
          </Button>
        </header>
        <div className="scroll-area space-y-4">
          {error && (
            <p role="alert" className="notice warning">
              {error}
            </p>
          )}
          {rules && (
            <>
              <label className="block">
                Como aplicar as regras
                <Select
                  aria-label="Modo das regras gerais"
                  value={mode}
                  disabled={busy}
                  onChange={(event) =>
                    setMode(event.target.value as Rules['mode'])
                  }
                >
                  <option value="official">Oficial</option>
                  <option value="complementary">Complementar</option>
                  <option value="personal">Personalizado</option>
                </Select>
              </label>
              <p className="text-sm text-muted-foreground">
                {mode === 'official'
                  ? 'Use as regras oficiais do pacote instalado.'
                  : mode === 'complementary'
                    ? 'Acrescente suas instruções às regras oficiais. Em conflitos criativos, suas instruções complementares prevalecem.'
                    : 'Use exclusivamente as suas instruções gerais.'}{' '}
                As produções já reservadas mantêm sua captura.
              </p>
              {mode !== 'personal' && (
                <details>
                  <summary>Consultar regras oficiais</summary>
                  <MarkdownPreview
                    text={rules.official || 'Nenhum pacote oficial disponível.'}
                  />
                </details>
              )}
              <label className="block">
                Instruções pessoais
                <textarea
                  aria-label="Instruções gerais pessoais"
                  className="mt-2 w-full min-h-64 rounded-lg border p-3 font-mono text-sm"
                  value={text}
                  disabled={busy}
                  onChange={(event) => setText(event.target.value)}
                />
              </label>
              {mode === 'official' && (
                <p className="text-xs text-muted-foreground">
                  Seu texto pessoal é preservado para os modos Complementar e
                  Personalizado.
                </p>
              )}
            </>
          )}
        </div>
        <footer className="panel-heading mt-4 border-t pt-4">
          {discard ? (
            <>
              <p>Descartar alterações não salvas?</p>
              <Button variant="outline" onClick={() => setDiscard(false)}>
                Continuar editando
              </Button>
              <Button
                variant="destructive"
                onClick={() => dialog.current?.close()}
              >
                Descartar alterações
              </Button>
            </>
          ) : (
            <>
              <Button variant="outline" disabled={busy} onClick={close}>
                Cancelar
              </Button>
              <Button disabled={busy || !dirty} onClick={() => void save()}>
                Salvar regras gerais
              </Button>
            </>
          )}
        </footer>
      </dialog>
    </>
  );
}
