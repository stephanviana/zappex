import * as React from 'react';
import { createPortal } from 'react-dom';
import { callService, type FormatCatalogueEntry } from '../lib/backend';
import { Button } from './ui/button';
import { Input } from './ui/input';
import { Textarea } from './ui/textarea';

type Document = { text: string; hash: string };

export function FormatEditor({
  entry,
  disabled,
  onSaved,
}: {
  entry: FormatCatalogueEntry;
  disabled: boolean;
  onSaved: (id: string) => Promise<void>;
}): React.JSX.Element {
  const dialog = React.useRef<HTMLDialogElement>(null);
  const [documentData, setDocumentData] = React.useState<Document>();
  const [id, setId] = React.useState('');
  const [text, setText] = React.useState('');
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState('');
  const create = entry.source === 'official';

  async function open(): Promise<void> {
    setError('');
    setBusy(true);
    setDocumentData(undefined);
    dialog.current?.showModal();
    try {
      const doc = await callService<Document>('ReadFormat', entry.id);
      setId(create ? '' : entry.id);
      setText(doc.text);
      setDocumentData(doc);
    } catch (e) {
      setError(
        e instanceof Error ? e.message : 'Não foi possível ler o formato.',
      );
    } finally {
      setBusy(false);
    }
  }

  async function save(event: React.FormEvent): Promise<void> {
    event.preventDefault();
    event.stopPropagation();
    if (!documentData || busy) return;
    setBusy(true);
    setError('');
    try {
      await callService<void>(
        'SavePersonalFormat',
        id,
        text,
        documentData.hash,
        create,
      );
      await onSaved(id);
      dialog.current?.close();
    } catch (e) {
      setError(
        e instanceof Error ? e.message : 'Não foi possível salvar o formato.',
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
      <span className="truncate">
        {create ? 'Oficial' : 'Pessoal'} · {entry.id}
      </span>
      <Button
        size="sm"
        variant="ghost"
        disabled={disabled || busy}
        onClick={() => void open()}
      >
        {create ? 'Personalizar' : 'Editar formato'}
      </Button>
      {createPortal(
        <dialog
          ref={dialog}
          aria-label="Formato pessoal"
          className="m-auto w-[min(44rem,92vw)] rounded-xl border border-border bg-card p-5 text-foreground backdrop:bg-black/60"
          onCancel={(event) => {
            if (busy) event.preventDefault();
          }}
        >
          <form
            onSubmit={(event) => void save(event)}
            className="flex flex-col gap-4"
          >
            <div>
              <h3 className="text-lg font-bold">
                {create ? 'Criar formato pessoal' : 'Editar formato pessoal'}
              </h3>
              <p className="mt-1 text-sm text-muted-foreground">
                {create
                  ? 'A cópia será selecionada neste grupo. O formato oficial permanece disponível.'
                  : 'A edição vale para os próximos preparos. Pedidos já reservados mantêm a versão anterior.'}
              </p>
            </div>
            {documentData && (
              <>
                {create && (
                  <label className="text-sm font-semibold">
                    Identificador da cópia
                    <Input
                      className="mt-1"
                      required
                      value={id}
                      onChange={(event) => setId(event.target.value)}
                      disabled={busy}
                      maxLength={168}
                      pattern="[a-z][a-z0-9]*(?:-[a-z0-9]+)*"
                      placeholder="meu-formato"
                      title="Use letras minúsculas, números e hífens. Comece com uma letra."
                    />
                  </label>
                )}
                <label className="text-sm font-semibold">
                  Instruções em Markdown
                  <Textarea
                    className="mt-1 h-[40vh] font-mono text-xs font-normal"
                    required
                    disabled={busy}
                    value={text}
                    onChange={(event) => setText(event.target.value)}
                  />
                  <span className="mt-1 block text-xs font-normal text-muted-foreground">
                    O primeiro título com # define o nome na lista.
                  </span>
                </label>
              </>
            )}
            {error && (
              <p role="alert" className="text-sm text-destructive">
                {error}
              </p>
            )}
            <div className="flex justify-end gap-2">
              <Button
                variant="outline"
                disabled={busy}
                onClick={() => dialog.current?.close()}
              >
                Cancelar
              </Button>
              <Button
                type="submit"
                disabled={busy || !documentData || !text.trim()}
              >
                {busy
                  ? 'Aguarde…'
                  : create
                    ? 'Salvar cópia'
                    : 'Salvar alterações'}
              </Button>
            </div>
          </form>
        </dialog>,
        document.body,
      )}
    </div>
  );
}
