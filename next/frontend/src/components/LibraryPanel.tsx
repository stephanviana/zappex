import * as React from 'react';
import {
  exportLibraryBackup,
  getCleanupCandidates,
  importLibraryBackup,
  openFolder,
  publishLibrary,
  readLibraryFile,
  saveLibraryFile,
  cleanupMaterials,
  type CleanupSnapshot,
  type FormatCatalogueEntry,
  type LibraryStatus,
} from '../lib/backend';
import { Icon } from './icons';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card } from './ui/card';
import { Select } from './ui/select';
import { Textarea } from './ui/textarea';

export interface LibraryPanelProps {
  libraryDir: string;
  formats: FormatCatalogueEntry[];
  status: LibraryStatus | null;
  onRefresh: () => Promise<void>;
  onError: (message: string) => void;
  onNotice: (message: string) => void;
}

export function LibraryPanel({
  libraryDir,
  formats,
  status,
  onRefresh,
  onError,
  onNotice,
}: LibraryPanelProps): React.JSX.Element {
  const [selectedPath, setSelectedPath] = React.useState('');
  const [editorText, setEditorText] = React.useState('');
  const [dirty, setDirty] = React.useState(false);
  const [busy, setBusy] = React.useState(false);
  const [cleanup, setCleanup] = React.useState<CleanupSnapshot>({
    materials: [],
    bytes: 0,
  });

  const files = status?.files ?? [];

  React.useEffect(() => {
    if (!selectedPath && files.length > 0) {
      const preferred = files.includes('base.md') ? 'base.md' : files[0];
      setSelectedPath(preferred);
    }
  }, [files, selectedPath]);

  const loadFile = React.useCallback(
    async (path: string): Promise<void> => {
      if (!path) return;
      try {
        const result = await readLibraryFile(path);
        setEditorText(result.text);
        setDirty(false);
      } catch (error) {
        onError(
          error instanceof Error ? error.message : 'Erro ao ler arquivo.',
        );
      }
    },
    [onError],
  );

  React.useEffect(() => {
    if (selectedPath) void loadFile(selectedPath);
  }, [selectedPath, loadFile]);

  const refreshCleanup = React.useCallback(async (): Promise<void> => {
    try {
      setCleanup(await getCleanupCandidates());
    } catch {
      // Optional storage cleanup list stays empty if DB does not exist yet.
    }
  }, []);

  React.useEffect(() => {
    void refreshCleanup();
  }, [refreshCleanup]);

  async function handleSave(): Promise<void> {
    if (!status || !selectedPath) return;
    setBusy(true);
    onError('');
    try {
      await saveLibraryFile(selectedPath, editorText, status.draftHash);
      setDirty(false);
      await onRefresh();
      onNotice(`Arquivo ${selectedPath} salvo na biblioteca local.`);
    } catch (error) {
      onError(
        error instanceof Error ? error.message : 'Erro ao salvar arquivo.',
      );
    } finally {
      setBusy(false);
    }
  }

  async function handlePublish(): Promise<void> {
    if (!status) return;
    setBusy(true);
    onError('');
    try {
      const rev = await publishLibrary(
        status.draftHash,
        'Captura manual pelo painel Wails',
      );
      await onRefresh();
      onNotice(`Revisão ${rev.revision.slice(0, 12)} registrada.`);
    } catch (error) {
      onError(
        error instanceof Error ? error.message : 'Erro ao publicar revisão.',
      );
    } finally {
      setBusy(false);
    }
  }

  async function handleExport(): Promise<void> {
    setBusy(true);
    onError('');
    try {
      const raw = await exportLibraryBackup();
      const blob = new Blob([raw], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement('a');
      anchor.href = url;
      anchor.download = 'flow-instrucoes.json';
      anchor.click();
      URL.revokeObjectURL(url);
      onNotice('Backup da biblioteca exportado.');
    } catch (error) {
      onError(
        error instanceof Error ? error.message : 'Erro ao exportar backup.',
      );
    } finally {
      setBusy(false);
    }
  }

  async function handleImport(file: File | undefined): Promise<void> {
    if (!file || !status) return;
    setBusy(true);
    onError('');
    try {
      const raw = await file.text();
      await importLibraryBackup(raw, status.draftHash);
      await onRefresh();
      if (selectedPath) await loadFile(selectedPath);
      onNotice('Backup da biblioteca importado com sucesso.');
    } catch (error) {
      onError(
        error instanceof Error ? error.message : 'Erro ao importar backup.',
      );
    } finally {
      setBusy(false);
    }
  }

  async function handleCleanup(): Promise<void> {
    if (cleanup.materials.length === 0) return;
    setBusy(true);
    onError('');
    try {
      const result = await cleanupMaterials(
        cleanup.materials.map((item) => item.id),
      );
      await refreshCleanup();
      onNotice(
        `${result.removed} material(is) removido(s) (${(result.bytes / 1024 / 1024).toFixed(2)} MB liberados).`,
      );
    } catch (error) {
      onError(
        error instanceof Error ? error.message : 'Erro ao limpar materiais.',
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <Card className="p-5 md:p-6">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-xl font-bold tracking-tight">
                Biblioteca criativa
              </h2>
              <Badge variant={status?.configured ? 'success' : 'warning'}>
                {status?.configured ? 'Configurada' : 'Incompleta'}
              </Badge>
              {status && <Badge>{status.format}</Badge>}
            </div>
            <p className="mt-1 break-all text-xs text-muted-foreground">
              Pasta ativa: {libraryDir}
            </p>
            {status?.revision && (
              <p className="mt-0.5 text-xs text-muted-foreground">
                Última captura: {status.revision.slice(0, 12)}
                {status.changed ? ' (alterações no rascunho)' : ''}
              </p>
            )}
            {status?.problem && (
              <p className="mt-2 text-xs text-warning">{status.problem}</p>
            )}
          </div>
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              variant="secondary"
              disabled={busy}
              onClick={() => void onRefresh()}
            >
              <Icon name="refresh" />
              Atualizar
            </Button>
            <Button
              size="sm"
              variant="secondary"
              disabled={busy}
              onClick={() => void openFolder('library')}
            >
              <Icon name="folder" />
              Abrir pasta
            </Button>
            <Button
              size="sm"
              variant="secondary"
              disabled={busy || !status?.configured}
              onClick={() => void handlePublish()}
            >
              <Icon name="check" />
              Capturar revisão
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={busy}
              onClick={() => void handleExport()}
            >
              <Icon name="download" />
              Exportar JSON
            </Button>
            <label className="inline-flex h-8 cursor-pointer items-center gap-2 rounded-md border border-input bg-surface-raised px-3 text-xs font-semibold hover:bg-[#253443]">
              <Icon name="upload" />
              Importar JSON
              <input
                type="file"
                accept=".json"
                className="sr-only"
                disabled={busy}
                onChange={(event) => {
                  void handleImport(event.target.files?.[0]);
                  event.currentTarget.value = '';
                }}
              />
            </label>
          </div>
        </div>
      </Card>

      <div className="grid gap-6 lg:grid-cols-[1fr_1.4fr]">
        <div className="space-y-6">
          <Card className="p-5">
            <h3 className="text-base font-bold">
              Catálogo de formatos ({formats.length})
            </h3>
            <p className="mt-1 text-xs text-muted-foreground">
              Definidos em formatos/*.json e formatos/*.md na pasta local.
            </p>
            <div className="mt-4 space-y-2.5">
              {formats.map((entry) => (
                <div
                  key={entry.id}
                  className="rounded-lg border border-border bg-surface-inset/75 p-3 text-xs"
                >
                  <div className="flex items-center justify-between gap-2">
                    <strong className="text-sm">{entry.name}</strong>
                    <Badge>{entry.id}</Badge>
                  </div>
                  <p className="mt-1 text-muted-foreground">
                    {entry.images} imagem(ns) · {entry.videos} vídeos ·{' '}
                    {entry.imageSources.hook} / {entry.imageSources.body} /{' '}
                    {entry.imageSources.cta}
                  </p>
                  <p className="mt-0.5 text-muted-foreground">
                    Arquivo: {entry.path}
                  </p>
                </div>
              ))}
              {formats.length === 0 && (
                <p className="rounded-lg border border-dashed p-4 text-center text-xs text-muted-foreground">
                  Nenhum formato ativo encontrado nesta biblioteca.
                </p>
              )}
            </div>
          </Card>

          <Card className="p-5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h3 className="text-base font-bold">
                  Limpeza de materiais antigos
                </h3>
                <p className="mt-1 text-xs text-muted-foreground">
                  {cleanup.materials.length} arquivo(s) elegível(is) ·{' '}
                  {(cleanup.bytes / 1024 / 1024).toFixed(2)} MB
                </p>
              </div>
              <Button
                size="sm"
                variant="secondary"
                disabled={busy || cleanup.materials.length === 0}
                onClick={() => void handleCleanup()}
              >
                <Icon name="trash" />
                Limpar materiais
              </Button>
            </div>
          </Card>
        </div>

        <Card className="p-5">
          <div className="mb-3 flex flex-wrap items-end justify-between gap-3">
            <label className="min-w-0 flex-1 text-xs font-semibold">
              Arquivo de instruções
              <Select
                className="mt-1"
                value={selectedPath}
                disabled={busy || files.length === 0}
                onChange={(event) => setSelectedPath(event.target.value)}
              >
                {files.map((path) => (
                  <option key={path} value={path}>
                    {path}
                  </option>
                ))}
              </Select>
            </label>
            <Button
              size="sm"
              disabled={busy || !dirty || !selectedPath}
              onClick={() => void handleSave()}
            >
              <Icon name="check" />
              Salvar arquivo
            </Button>
          </div>
          <Textarea
            aria-label="Conteúdo do arquivo da biblioteca"
            className="min-h-[420px] font-mono text-xs leading-relaxed"
            disabled={busy || !selectedPath}
            value={editorText}
            onChange={(event) => {
              setEditorText(event.target.value);
              setDirty(true);
            }}
          />
        </Card>
      </div>
    </div>
  );
}
