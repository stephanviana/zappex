import * as React from 'react';
import { ORDER_GROUP_LIMIT, type ModelOption } from '../lib/backend';
import { type DraftProduct, createDraftGroup } from '../lib/order-draft';
import type { OrderDraftController } from './useOrderDraft';
import { Icon } from './icons';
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
    cloneFormats,
    updateProduct,
    switchGroupMode,
  } = draft;
  const [editingGroupId, setEditingGroupId] = React.useState('');
  const editingGroup =
    product.groups.find(
      (group) => group.id === editingGroupId && group.mode === 'standard',
    ) ?? product.groups.find((group) => group.mode === 'standard');
  const editingFormat = standardFormats.find(
    (entry) =>
      entry.id === editingGroup?.format ||
      entry.legacyId === editingGroup?.format,
  );
  const variations = product.groups.reduce(
    (total, group) => total + group.count,
    0,
  );
  return (
    <div className="product-formats">
      <header className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-[17px] font-bold tracking-tight">
          Formatos e variações
        </h3>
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
      </header>
      <div className="mt-2 space-y-2.5">
        {product.groups.map((group) => {
          const selected = standardFormats.find(
            (entry) =>
              entry.id === group.format || entry.legacyId === group.format,
          );
          const selectedClone = cloneFormats.find(
            (entry) =>
              entry.id === group.format || entry.legacyId === group.format,
          );
          const update = (change: Partial<typeof group>): void =>
            updateProduct(product.id, (item) => ({
              ...item,
              groups: item.groups.map((entry) =>
                entry.id === group.id ? { ...entry, ...change } : entry,
              ),
            }));
          return (
            <div
              key={group.id}
              className="format-group"
              onFocusCapture={() => setEditingGroupId(group.id)}
              onClick={() => setEditingGroupId(group.id)}
            >
              <div className="format-group-controls">
                <div
                  className="mode-selector"
                  role="group"
                  aria-label="Tipo do formato"
                >
                  {(['standard', 'clone'] as const).map((mode) => (
                    <label key={mode} data-selected={group.mode === mode}>
                      <input
                        className="absolute inset-0 m-0 h-full w-full cursor-pointer opacity-0 disabled:cursor-not-allowed"
                        type="radio"
                        name={`mode-${group.id}`}
                        aria-label={
                          mode === 'standard'
                            ? 'Formatos padrão'
                            : 'Clonar vídeo'
                        }
                        checked={group.mode === mode}
                        disabled={
                          submitting || (mode === 'clone' && !hasCloneFormat)
                        }
                        onChange={() =>
                          switchGroupMode(product.id, group.id, mode)
                        }
                      />
                      <span>
                        {mode === 'standard' ? 'Padrão' : 'Clonar vídeo'}
                      </span>
                    </label>
                  ))}
                </div>
                {group.mode === 'standard' ? (
                  <Select
                    aria-label="Formato"
                    disabled={submitting}
                    value={selected?.id ?? group.format}
                    onChange={(event) => update({ format: event.target.value })}
                  >
                    {!selected && (
                      <option value={group.format} disabled>
                        {group.format
                          ? `Indisponível · ${group.format}`
                          : 'Nenhum formato disponível'}
                      </option>
                    )}
                    {(['personal', 'official'] as const).map((source) => (
                      <optgroup
                        key={source}
                        label={source === 'personal' ? 'Pessoais' : 'Oficiais'}
                      >
                        {standardFormats
                          .filter((entry) => entry.source === source)
                          .map((entry) => (
                            <option key={entry.id} value={entry.id}>
                              {entry.name}
                              {standardFormats.some(
                                (other) =>
                                  other.id !== entry.id &&
                                  other.name === entry.name,
                              )
                                ? ` · ${entry.id}`
                                : ''}
                            </option>
                          ))}
                      </optgroup>
                    ))}
                  </Select>
                ) : (
                  <div className="clone-rule-fields">
                    {(cloneFormats.length > 1 || !selectedClone) && (
                      <Select
                        aria-label="Instruções de clonagem"
                        disabled={submitting}
                        value={selectedClone?.id ?? group.format}
                        onChange={(event) =>
                          update({ format: event.target.value })
                        }
                      >
                        {!selectedClone && (
                          <option value={group.format} disabled>
                            Indisponível · {group.format}
                          </option>
                        )}
                        {cloneFormats.map((entry) => (
                          <option key={entry.id} value={entry.id}>
                            {entry.name} ·{' '}
                            {entry.source === 'official'
                              ? 'Oficial'
                              : 'Pessoal'}
                          </option>
                        ))}
                      </Select>
                    )}
                    <Select
                      aria-label="Modo de clonagem"
                      disabled={submitting}
                      value={group.cloneMode}
                      onChange={(event) =>
                        update({ cloneMode: event.target.value })
                      }
                    >
                      {cloneModes.map((mode) => (
                        <option key={mode.id} value={mode.id}>
                          {mode.label}
                        </option>
                      ))}
                    </Select>
                  </div>
                )}
                <div className="count-stepper">
                  <button
                    type="button"
                    aria-label="Diminuir variações"
                    disabled={submitting || group.count <= 1}
                    onClick={() =>
                      update({ count: Math.max(1, group.count - 1) })
                    }
                  >
                    <Icon name="minus" />
                  </button>
                  <Input
                    type="number"
                    aria-label="Variações"
                    min={1}
                    max={20}
                    required
                    disabled={submitting}
                    value={group.count}
                    onChange={(event) =>
                      update({ count: Number(event.target.value) })
                    }
                  />
                  <button
                    type="button"
                    aria-label="Aumentar variações"
                    disabled={submitting || group.count >= 20}
                    onClick={() =>
                      update({ count: Math.min(20, group.count + 1) })
                    }
                  >
                    <Icon name="plus" />
                  </button>
                </div>
                <Button
                  variant="ghost"
                  size="icon"
                  className="text-muted-foreground"
                  disabled={submitting || product.groups.length <= 1}
                  aria-label="Remover formato"
                  onClick={() =>
                    updateProduct(product.id, (item) => ({
                      ...item,
                      groups: item.groups.filter(
                        (entry) => entry.id !== group.id,
                      ),
                    }))
                  }
                >
                  <Icon name="trash" />
                </Button>
              </div>
            </div>
          );
        })}
      </div>
      {product.groups.some((group) => group.mode === 'clone') && (
        <CloneVideoPicker product={product} draft={draft} />
      )}
      <div className="format-summary">
        <p className="text-[13px] text-muted-foreground">
          {variations} {variations === 1 ? 'variação' : 'variações'} neste
          produto · Takes definidos no preparo.
        </p>
        {editingFormat && editingGroup && (
          <FormatEditor
            key={editingFormat.id}
            entry={editingFormat}
            existingIds={standardFormats.map((entry) => entry.id)}
            disabled={submitting}
            triggerLabel={
              editingFormat.source === 'official'
                ? 'Personalizar formato'
                : 'Editar formato'
            }
            triggerVariant="ghost"
            onSaved={async (id) => {
              await draft.onRefreshFormats();
              updateProduct(product.id, (item) => ({
                ...item,
                groups: item.groups.map((group) =>
                  group.id === editingGroup.id
                    ? { ...group, format: id }
                    : group,
                ),
              }));
            }}
          />
        )}
      </div>
    </div>
  );
}
