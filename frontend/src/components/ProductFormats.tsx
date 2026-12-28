import * as React from 'react';
import { ORDER_GROUP_LIMIT, type ModelOption } from '../lib/backend';
import { type DraftProduct, createDraftGroup } from '../lib/order-draft';
import { type OrderDraftController } from './useOrderDraft';
import { Icon } from './icons';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Input } from './ui/input';
import { Select } from './ui/select';
import { FormatEditor } from './FormatEditor';
import { CloneVideoPicker } from './CloneVideoPicker';
export function ProductFormats({
  product,
  draft,
  cloneModes,
}: {
  product: DraftProduct;
  draft: OrderDraftController;
  cloneModes: ModelOption[];
}): React.JSX.Element {
  const {
    submitting,
    firstStandardId,
    standardFormats,
    hasCloneFormat,
    updateProduct,
    switchGroupMode,
  } = draft;
  const videos = product.additional.filter((selection) => selection.isVideo);
  return (
    <div className="border-t pt-4">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div>
          <h4 className="text-sm font-bold">Criação dos vídeos</h4>
          <p className="text-xs text-muted-foreground">
            As cenas e a fala seguem as instruções do formato. O total de takes
            será definido no preparo.
          </p>
        </div>
        <Button
          size="sm"
          variant="ghost"
          disabled={submitting || product.groups.length >= ORDER_GROUP_LIMIT}
          onClick={() =>
            updateProduct(product.id, (item) => ({
              ...item,
              groups: [...item.groups, createDraftGroup(firstStandardId)],
            }))
          }
        >
          <Icon name="plus" />
          Adicionar formato
        </Button>
      </div>

      {product.groups.some((group) => group.mode === 'clone') && (
        <div className="mb-3">
          <CloneVideoPicker product={product} draft={draft} />
        </div>
      )}

      <div className="space-y-3">
        {product.groups.map((group) => {
          const selected = standardFormats.find(
            (entry) => entry.id === group.format,
          );
          const selectFormat = (format: string): void =>
            updateProduct(product.id, (item) => ({
              ...item,
              groups: item.groups.map((g) =>
                g.id === group.id ? { ...g, format } : g,
              ),
            }));
          return (
            <div
              key={group.id}
              className="rounded-lg border border-border bg-card/80 p-3 space-y-3"
            >
              <div className="grid gap-2 sm:grid-cols-2">
                <label
                  className={`flex cursor-pointer items-center gap-3 rounded-lg border px-3 py-2 text-xs font-semibold ${
                    group.mode === 'standard'
                      ? 'border-primary bg-[#154c44]/60'
                      : 'border-[#3e5461] bg-surface-raised/60'
                  }`}
                >
                  <input
                    type="radio"
                    name={`mode-${group.id}`}
                    checked={group.mode === 'standard'}
                    disabled={submitting}
                    onChange={() =>
                      switchGroupMode(product.id, group.id, 'standard')
                    }
                  />
                  <span>Formatos padrão</span>
                </label>
                <label
                  className={`flex cursor-pointer items-center gap-3 rounded-lg border px-3 py-2 text-xs font-semibold ${
                    group.mode === 'clone'
                      ? 'border-primary bg-[#154c44]/60'
                      : 'border-[#3e5461] bg-surface-raised/60'
                  }`}
                >
                  <input
                    type="radio"
                    name={`mode-${group.id}`}
                    checked={group.mode === 'clone'}
                    disabled={submitting || !hasCloneFormat}
                    onChange={() =>
                      switchGroupMode(product.id, group.id, 'clone')
                    }
                  />
                  <span>Clonar vídeo</span>
                </label>
              </div>

              <div className="grid gap-3 sm:grid-cols-[1fr_110px_auto] sm:items-end">
                {group.mode === 'standard' ? (
                  <label className="block text-xs font-semibold">
                    Formato
                    <Select
                      className="mt-1"
                      aria-label="Formato"
                      disabled={submitting}
                      value={group.format}
                      onChange={(event) => selectFormat(event.target.value)}
                    >
                      {!selected && group.format && (
                        <option disabled value={group.format}>
                          Indisponível · {group.format}
                        </option>
                      )}
                      {standardFormats.length === 0 && (
                        <option value="">Nenhum formato disponível</option>
                      )}
                      {(['personal', 'official'] as const).map((source) => {
                        const choices = standardFormats.filter(
                          (entry) => entry.source === source,
                        );
                        return (
                          choices.length > 0 && (
                            <optgroup
                              key={source}
                              label={
                                source === 'personal' ? 'Pessoais' : 'Oficiais'
                              }
                            >
                              {choices.map((entry) => (
                                <option key={entry.id} value={entry.id}>
                                  {entry.name}
                                  {standardFormats.some(
                                    (other) =>
                                      other.id !== entry.id &&
                                      other.name === entry.name,
                                  )
                                    ? ' · ' + entry.id
                                    : ''}
                                </option>
                              ))}
                            </optgroup>
                          )
                        );
                      })}
                    </Select>
                  </label>
                ) : (
                  <label className="block text-xs font-semibold">
                    Modo de clonagem
                    <Select
                      className="mt-1"
                      aria-label="Modo de clonagem"
                      disabled={submitting}
                      value={group.cloneMode}
                      onChange={(event) => {
                        const cloneMode = event.target.value;
                        updateProduct(product.id, (item) => ({
                          ...item,
                          groups: item.groups.map((g) =>
                            g.id === group.id ? { ...g, cloneMode } : g,
                          ),
                        }));
                      }}
                    >
                      {cloneModes.map((mode) => (
                        <option key={mode.id} value={mode.id}>
                          {mode.label}
                        </option>
                      ))}
                    </Select>
                  </label>
                )}

                <label className="block text-xs font-semibold">
                  Variações
                  <Input
                    className="mt-1"
                    type="number"
                    min={1}
                    max={20}
                    required
                    disabled={submitting}
                    value={group.count}
                    onChange={(event) => {
                      const count = Number(event.target.value);
                      updateProduct(product.id, (item) => ({
                        ...item,
                        groups: item.groups.map((g) =>
                          g.id === group.id ? { ...g, count } : g,
                        ),
                      }));
                    }}
                  />
                </label>

                <Button
                  variant="secondary"
                  size="icon"
                  disabled={submitting || product.groups.length <= 1}
                  aria-label="Remover formato"
                  onClick={() =>
                    updateProduct(product.id, (item) => ({
                      ...item,
                      groups: item.groups.filter((g) => g.id !== group.id),
                    }))
                  }
                >
                  <Icon name="trash" />
                </Button>
              </div>

              {group.mode === 'standard' && selected && (
                <FormatEditor
                  key={selected.id}
                  entry={selected}
                  disabled={submitting}
                  onSaved={async (id) => {
                    await draft.onRefreshFormats();
                    selectFormat(id);
                  }}
                />
              )}
              {group.mode === 'clone' && (
                <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                  <Badge>
                    {videos.length === 1
                      ? `Vídeo: ${videos[0].file.name}`
                      : 'Selecione o MP4 de clonagem'}
                  </Badge>
                  <span>
                    {group.cloneMode === 'preserve-copy'
                      ? 'Preserva falas originais; varia cenário e avatar.'
                      : 'Adapta a estrutura do vídeo para nova copy do produto.'}
                  </span>
                </div>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}
