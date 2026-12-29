import * as React from 'react';
import {
  callService,
  openFolder,
  seedCreativeRules,
  type FormatCatalogueEntry,
  type LibraryStatus,
} from '../lib/backend';
import { ScreenHeader } from './ScreenHeader';
import { MarkdownPreview } from './MarkdownPreview';
import { FormatEditor } from './FormatEditor';
import { GeneralRulesEditor } from './GeneralRulesEditor';
import { RulesPackageManager } from './RulesPackageManager';
import { Icon } from './icons';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card } from './ui/card';
import { Input } from './ui/input';
export function LibraryPanel({
  formats,
  status,
  loading,
  refresh,
  onError,
  onNotice,
}: {
  formats: FormatCatalogueEntry[];
  status: LibraryStatus | null;
  loading: boolean;
  refresh: () => Promise<void>;
  onError: (message: string) => void;
  onNotice: (message: string) => void;
}): React.JSX.Element {
  const [search, setSearch] = React.useState('');
  const [source, setSource] = React.useState('all');
  const [selectedId, setSelectedId] = React.useState('');
  const [document, setDocument] = React.useState('');
  const [reading, setReading] = React.useState(false);
  const [readError, setReadError] = React.useState('');
  const visible = formats.filter(
    (entry) =>
      (source === 'all' || entry.source === source) &&
      `${entry.name} ${entry.id}`
        .toLocaleLowerCase()
        .includes(search.toLocaleLowerCase()),
  );
  const selected =
    visible.find((entry) => entry.id === selectedId) ?? visible[0];
  React.useEffect(() => {
    let current = true;
    setDocument('');
    setReadError('');
    if (!selected) return;
    setReading(true);
    void callService<{ text: string }>('ReadFormat', selected.id)
      .then((result) => {
        if (current) setDocument(result.text);
      })
      .catch((error: unknown) => {
        if (current)
          setReadError(
            error instanceof Error
              ? error.message
              : 'Não foi possível ler o formato.',
          );
      })
      .finally(() => {
        if (current) setReading(false);
      });
    return (): void => {
      current = false;
    };
  }, [selected?.id, status?.draftHash]);
  async function perform(action: () => Promise<unknown>): Promise<void> {
    try {
      await action();
    } catch (error) {
      onError(
        error instanceof Error
          ? error.message
          : 'Não foi possível concluir a operação.',
      );
    }
  }
  async function saved(id: string): Promise<void> {
    await refresh();
    setSelectedId(id);
    setSource('all');
    setSearch('');
    onNotice('Formato pessoal salvo.');
  }
  return (
    <section className="screen" aria-label="Biblioteca criativa">
      <ScreenHeader
        title="Biblioteca"
        badge={<Badge>{formats.length} formatos</Badge>}
      >
        <Button
          variant="outline"
          disabled={loading}
          onClick={() => void refresh()}
        >
          <Icon name="refresh" />
          Atualizar
        </Button>
        <FormatEditor
          existingIds={formats.map((entry) => entry.id)}
          onSaved={saved}
          triggerLabel="Novo formato"
        />
        <RulesPackageManager refresh={refresh} onNotice={onNotice} />
        <details className="library-maintenance">
          <summary
            aria-label="Opções da biblioteca"
            title="Opções da biblioteca"
          >
            <Icon name="more" />
          </summary>
          <div>
            <strong>Instalação opcional de regras pessoais</strong>
            <p className="my-3">
              Copia o pacote somente para uma pasta pessoal nova ou vazia. As
              cópias ficam disponíveis junto dos formatos oficiais.
            </p>
            <Button
              variant="outline"
              size="sm"
              onClick={() =>
                void perform(async () => {
                  await seedCreativeRules();
                  await refresh();
                  onNotice('Regras copiadas para a pasta pessoal.');
                })
              }
            >
              Copiar regras para a pasta pessoal
            </Button>
          </div>
        </details>
      </ScreenHeader>
      <div className="page-content library-workspace">
        <div className="page-toolbar">
          <div className="search-field">
            <Icon name="search" />
            <Input
              aria-label="Buscar formato"
              placeholder="Buscar por nome ou identificador"
              value={search}
              onChange={(event) => setSearch(event.target.value)}
            />
          </div>
          <GeneralRulesEditor onSaved={refresh} onError={onError} />
          <Button
            variant="outline"
            onClick={() => void perform(() => openFolder('library'))}
          >
            <Icon name="folder" />
            Abrir pasta pessoal
          </Button>
        </div>
        {(!status?.configured || status.problem) && (
          <p className="notice warning mb-4">
            {status?.problem ??
              'Configure o pacote Creative Rules ou a biblioteca pessoal para preparar pedidos.'}
          </p>
        )}
        <div className="detail-grid library-grid">
          <Card className="library-list">
            <div
              role="group"
              aria-label="Origem dos formatos"
              className="library-filters"
            >
              {[
                { id: 'all', label: 'Todos' },
                { id: 'official', label: 'Oficiais' },
                { id: 'personal', label: 'Pessoais' },
              ].map((filter) => (
                <button
                  type="button"
                  aria-pressed={source === filter.id}
                  key={filter.id}
                  onClick={() => setSource(filter.id)}
                >
                  {filter.label}{' '}
                  <span>
                    {filter.id === 'all'
                      ? formats.length
                      : formats.filter((entry) => entry.source === filter.id)
                          .length}
                  </span>
                </button>
              ))}
            </div>
            <div
              className="scroll-area"
              role="list"
              aria-label="Formatos criativos"
            >
              {visible.map((entry) => (
                <button
                  type="button"
                  role="listitem"
                  aria-current={selected?.id === entry.id ? 'true' : undefined}
                  key={entry.id}
                  className="library-row data-row"
                  onClick={() => setSelectedId(entry.id)}
                >
                  <Icon name={entry.source === 'personal' ? 'edit' : 'file'} />
                  <strong>{entry.name}</strong>
                  <span className="format-id">{entry.id}</span>
                  <Badge
                    variant={
                      entry.source === 'personal' ? 'default' : 'secondary'
                    }
                  >
                    {entry.source === 'personal' ? 'Pessoal' : 'Oficial'}
                  </Badge>
                  <Icon name="chevron" className="h-3.5 w-3.5" />
                </button>
              ))}
              {!visible.length && (
                <div className="empty-state">
                  <Icon name="book" />
                  <p>Nenhum formato encontrado.</p>
                </div>
              )}
            </div>
          </Card>
          <Card className="library-preview">
            <div className="panel-heading">
              <h2>Prévia do formato</h2>
              {selected && (
                <Badge>
                  {selected.source === 'official' ? 'Oficial' : 'Pessoal'}
                </Badge>
              )}
            </div>
            {selected ? (
              <>
                <h3 className="text-xl font-semibold tracking-tight">
                  {selected.name}
                </h3>
                <p className="mt-1 mb-4 break-all text-xs text-muted-foreground">
                  {selected.path}
                </p>
                <div className="scroll-area flex-1 border-t pt-4">
                  {reading ? (
                    <p role="status">Lendo formato…</p>
                  ) : readError ? (
                    <p role="alert" className="text-destructive">
                      {readError}
                    </p>
                  ) : (
                    <MarkdownPreview text={document} omitTitle />
                  )}
                </div>
                <footer className="border-t pt-4 mt-5">
                  {selected.origin && (
                    <p
                      className="mb-3 text-xs text-muted-foreground"
                      aria-label="Origem da personalização"
                    >
                      Personalizado de{' '}
                      {formats.find(
                        (entry) => entry.id === selected.origin?.sourceId,
                      )?.name ?? selected.origin.sourceId}{' '}
                      · Creative Rules {selected.origin.packageVersion}
                    </p>
                  )}
                  <p className="mb-4 text-[13px] leading-relaxed text-muted-foreground">
                    {selected.source === 'official'
                      ? 'Ao personalizar, você cria uma cópia editável na biblioteca pessoal. O original continua disponível.'
                      : 'As edições valem para os próximos preparos. Pedidos reservados mantêm sua captura.'}
                  </p>
                  <FormatEditor
                    key={selected.id}
                    entry={selected}
                    existingIds={formats.map((entry) => entry.id)}
                    onSaved={saved}
                    triggerLabel={
                      selected.source === 'official'
                        ? 'Personalizar formato'
                        : 'Editar formato'
                    }
                  />
                </footer>
              </>
            ) : (
              <div className="empty-state">Selecione um formato.</div>
            )}
          </Card>
        </div>
      </div>
    </section>
  );
}
