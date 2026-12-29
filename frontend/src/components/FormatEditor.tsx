import * as React from 'react';
import { createPortal } from 'react-dom';
import { callService, type FormatCatalogueEntry } from '../lib/backend';
import { Icon } from './icons';
import { Button } from './ui/button';
import { Badge } from './ui/badge';
import { Input } from './ui/input';
interface Document {
  text: string;
  hash: string;
}
interface Props {
  entry?: FormatCatalogueEntry;
  disabled?: boolean;
  triggerLabel?: string;
  triggerVariant?: 'default' | 'ghost';
  existingIds?: string[];
  onSaved: (id: string) => Promise<void>;
}
export function FormatEditor({
  entry,
  disabled = false,
  triggerLabel,
  triggerVariant,
  existingIds = [],
  onSaved,
}: Props): React.JSX.Element {
  const dialog = React.useRef<HTMLDialogElement>(null);
  const editor = React.useRef<HTMLTextAreaElement>(null);
  const highlighted = React.useRef<HTMLPreElement>(null);
  const gutter = React.useRef<HTMLDivElement>(null);
  const [documentData, setDocumentData] = React.useState<Document>();
  const [id, setId] = React.useState('');
  const [text, setText] = React.useState('');
  const [initialText, setInitialText] = React.useState('');
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState('');
  const [activeLine, setActiveLine] = React.useState(0);
  const [discard, setDiscard] = React.useState(false);
  const create = !entry || entry.source === 'official';
  const cloneFormat = entry?.id.split('/').at(-1) === 'clone';
  const cloneCopyExists =
    cloneFormat && create && existingIds.includes('personal/clone');
  const dirty = text !== initialText || (create && id.length > 0);
  const lines = text.split('\n');
  const headings = lines.flatMap((line, index) =>
    /^#{1,6}\s+/.test(line)
      ? [{ label: line.replace(/^#+\s+/, ''), line: index }]
      : [],
  );
  const sections = headings.filter(
    ({ line }, index) => index !== 0 || !lines[line].startsWith('# '),
  );
  const currentSection = sections.findLast(({ line }) => line <= activeLine);
  const title = headings[0]?.label ?? 'Novo formato';
  const validId =
    /^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$/.test(id) &&
    id.length <= 168 &&
    (cloneFormat ? id === 'clone' : id !== 'clone');
  const duplicate = create && existingIds.includes('personal/' + id);
  async function open(): Promise<void> {
    setError('');
    setDiscard(false);
    setBusy(true);
    setDocumentData(undefined);
    setText('');
    setActiveLine(0);
    setId('');
    dialog.current?.showModal();
    try {
      const doc = entry
        ? await callService<Document>('ReadFormat', entry.id)
        : await callService<Document>('ReadCreativeRules');
      const content = entry
        ? doc.text
        : '# Novo formato\n\n## Objetivo\nDescreva a proposta do formato.\n\n## Cenas\nDefina a quantidade, a ordem, as imagens e a presença de fala.\n';
      setId(
        cloneFormat
          ? 'clone'
          : create
            ? ''
            : (entry?.id.replace(/^personal\//, '') ?? ''),
      );
      setText(content);
      setInitialText(content);
      setDocumentData(doc);
    } catch (caught) {
      setError(
        caught instanceof Error
          ? caught.message
          : 'Não foi possível ler o formato.',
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
  async function save(event: React.FormEvent): Promise<void> {
    event.preventDefault();
    event.stopPropagation();
    if (!documentData || busy || !validId || duplicate) return;
    setBusy(true);
    setError('');
    try {
      if (create && entry?.source === 'official') {
        await callService<void>(
          'CreatePersonalFormatCopy',
          id,
          text,
          documentData.hash,
          entry.id,
        );
      } else {
        await callService<void>(
          'SavePersonalFormat',
          id,
          text,
          documentData.hash,
          create,
        );
      }
      await onSaved('personal/' + id);
      dialog.current?.close();
    } catch (caught) {
      setError(
        caught instanceof Error
          ? caught.message
          : 'Não foi possível salvar o formato.',
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="format-editor-trigger">
      <Button
        size={triggerLabel ? 'default' : 'sm'}
        variant={triggerVariant ?? (triggerLabel ? 'default' : 'ghost')}
        disabled={disabled || busy || cloneCopyExists}
        title={
          cloneCopyExists
            ? 'Selecione a cópia pessoal na Biblioteca para editá-la.'
            : undefined
        }
        onClick={() => void open()}
      >
        <Icon name={!entry ? 'plus' : create ? 'copy' : 'edit'} />
        {cloneCopyExists
          ? 'Cópia pessoal disponível'
          : (triggerLabel ?? (create ? 'Personalizar' : 'Editar formato'))}
      </Button>
      {createPortal(
        <dialog
          ref={dialog}
          aria-label="Formato pessoal"
          className="format-editor-dialog"
          onCancel={(event) => {
            event.preventDefault();
            close();
          }}
        >
          <form
            onSubmit={(event) => void save(event)}
            className="format-editor-form"
            onKeyDown={(event) => {
              if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') {
                event.preventDefault();
                event.currentTarget.requestSubmit();
              }
            }}
          >
            <header className="format-editor-header">
              <span className="icon-tile">
                <Icon name="edit" />
              </span>
              <div>
                <h2>
                  {create ? 'Personalizar formato' : 'Editar formato pessoal'}
                </h2>
                <p>
                  {entry
                    ? `${create ? 'Cópia de' : 'Editando'} ${entry.name}`
                    : 'Criar um formato na biblioteca pessoal'}
                </p>
              </div>
              {dirty && <Badge variant="warning">Alterações não salvas</Badge>}
              <Button
                variant="ghost"
                size="icon"
                aria-label="Fechar editor"
                disabled={busy}
                onClick={close}
              >
                <Icon name="close" />
              </Button>
            </header>
            <div className="format-editor-body">
              <div className="format-editor-main">
                {create && (
                  <label className="mb-4 block text-[13px] font-medium">
                    Identificador da cópia
                    <span className="editor-identifier">
                      <Icon name="file" />
                      <Input
                        required
                        value={id}
                        readOnly={cloneFormat}
                        onChange={(event) => setId(event.target.value)}
                        disabled={busy}
                        maxLength={168}
                        pattern="[a-z][a-z0-9]*(?:-[a-z0-9]+)*"
                        placeholder="meu-formato"
                        title="Use letras minúsculas, números e hífens. Comece com uma letra."
                      />
                      <span aria-hidden="true">.md</span>
                    </span>
                  </label>
                )}
                <div className="markdown-editor">
                  <div
                    className="editor-gutter"
                    ref={gutter}
                    aria-hidden="true"
                  >
                    {lines.map((_, index) => (
                      <div key={index} data-active={activeLine === index}>
                        {index + 1}
                      </div>
                    ))}
                  </div>
                  <div className="editor-code">
                    <pre ref={highlighted} aria-hidden="true">
                      {lines.map((line, index) => (
                        <div
                          key={index}
                          data-active={activeLine === index}
                          className={
                            line.startsWith('# ')
                              ? 'code-title'
                              : line.startsWith('#')
                                ? 'code-heading'
                                : ''
                          }
                        >
                          {line || ' '}
                        </div>
                      ))}
                    </pre>
                    <textarea
                      ref={editor}
                      aria-label="Instruções em Markdown"
                      required
                      disabled={busy || !documentData}
                      spellCheck={false}
                      wrap="off"
                      value={text}
                      onChange={(event) => setText(event.target.value)}
                      onSelect={(event) => {
                        const { value, selectionStart } = event.currentTarget;
                        setActiveLine(
                          value.slice(0, selectionStart).split('\n').length - 1,
                        );
                      }}
                      onScroll={(event) => {
                        if (highlighted.current) {
                          highlighted.current.scrollTop =
                            event.currentTarget.scrollTop;
                          highlighted.current.scrollLeft =
                            event.currentTarget.scrollLeft;
                        }
                        if (gutter.current)
                          gutter.current.scrollTop =
                            event.currentTarget.scrollTop;
                      }}
                    />
                  </div>
                  <footer>
                    <span>Markdown</span>
                    <span>{lines.length} linhas · UTF-8</span>
                  </footer>
                </div>
              </div>
              <aside className="format-editor-aside">
                <div className="editor-info-card">
                  <p className="eyebrow">No catálogo</p>
                  <h3>
                    <Icon name="edit" />
                    {title}
                  </h3>
                  <div className="mt-3 flex flex-wrap items-center gap-2">
                    <Badge variant="default">Pessoal</Badge>
                    <span className="text-xs text-muted-foreground break-all">
                      {id || 'meu-formato'}
                    </span>
                  </div>
                  <p className="mt-4 border-t pt-3 text-xs leading-relaxed text-muted-foreground">
                    O primeiro título do documento define o nome exibido no
                    catálogo.
                  </p>
                </div>
                <div className="editor-info-card">
                  <p className="eyebrow mb-3">Neste documento</p>
                  {sections.map((heading) => (
                    <button
                      type="button"
                      key={heading.line}
                      aria-current={
                        currentSection?.line === heading.line
                          ? 'location'
                          : undefined
                      }
                      onClick={() => {
                        const offset = lines
                          .slice(0, heading.line)
                          .reduce((total, line) => total + line.length + 1, 0);
                        editor.current?.focus();
                        editor.current?.setSelectionRange(offset, offset);
                        setActiveLine(heading.line);
                        if (editor.current)
                          editor.current.scrollTop = Math.max(
                            0,
                            heading.line * 26 - 30,
                          );
                      }}
                      className="editor-outline-item"
                    >
                      <span>#</span>
                      {heading.label}
                      <small>{heading.line + 1}</small>
                    </button>
                  ))}
                </div>
                <p
                  className={`text-xs ${validId && !duplicate ? 'text-success' : 'text-muted-foreground'}`}
                >
                  {duplicate
                    ? 'Esse identificador já existe. Escolha outro.'
                    : validId
                      ? 'Identificador disponível no catálogo atual.'
                      : 'Defina um identificador para o formato pessoal.'}
                </p>
                <p className="text-xs leading-relaxed text-muted-foreground">
                  {entry
                    ? 'A cópia fica selecionada no grupo atual. Pedidos já reservados mantêm a versão anterior.'
                    : 'O formato ficará disponível para os próximos pedidos.'}
                </p>
              </aside>
            </div>
            {error && (
              <p role="alert" className="notice error mx-6">
                {error}
              </p>
            )}
            {discard && (
              <div
                role="alertdialog"
                aria-label="Descartar alterações"
                className="notice warning mx-6 flex flex-wrap items-center gap-3"
              >
                <span>Descartar as alterações deste formato?</span>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => setDiscard(false)}
                >
                  Continuar editando
                </Button>
                <Button
                  size="sm"
                  variant="destructive"
                  onClick={() => {
                    setDiscard(false);
                    dialog.current?.close();
                  }}
                >
                  Descartar alterações
                </Button>
              </div>
            )}
            <footer className="format-editor-footer">
              <p>
                {create
                  ? 'O formato oficial permanece intacto.'
                  : 'As capturas dos pedidos permanecem intactas.'}
              </p>
              <span className="text-xs text-muted-foreground">
                Ctrl + Enter
              </span>
              <Button variant="outline" disabled={busy} onClick={close}>
                Cancelar
              </Button>
              <Button
                type="submit"
                disabled={
                  busy || !documentData || !text.trim() || !validId || duplicate
                }
              >
                <Icon name="check" />
                {busy
                  ? 'Aguarde…'
                  : create
                    ? 'Salvar cópia'
                    : 'Salvar alterações'}
              </Button>
            </footer>
          </form>
        </dialog>,
        document.body,
      )}
    </div>
  );
}
