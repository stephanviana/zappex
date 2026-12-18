import * as React from 'react';
import {
  MATERIAL_LIMIT,
  VIDEO_MATERIAL_LIMIT,
  type ModelOption,
} from '../lib/backend';
import { type DraftProduct } from '../lib/order-draft';
import { type OrderDraftController } from './useOrderDraft';
import { Icon } from './icons';
import { Button } from './ui/button';
import { Input } from './ui/input';
import { Textarea } from './ui/textarea';
import { ProductFormats } from './ProductFormats';
export function ProductDraft({
  product,
  productIndex,
  draft,
  cloneModes,
}: {
  product: DraftProduct;
  productIndex: number;
  draft: OrderDraftController;
  cloneModes: ModelOption[];
}): React.JSX.Element {
  const {
    submitting,
    products,
    updateProduct,
    removeProduct,
    addReferences,
    removeReference,
    addAdditional,
    removeAdditional,
  } = draft;
  const videos = product.additional.filter((selection) => selection.isVideo);
  const hasClone = product.groups.some((group) => group.mode === 'clone');
  return (
    <div
      key={product.id}
      className="overflow-hidden rounded-xl border border-[#374c58] bg-surface-inset/50"
    >
      <div className="flex items-center gap-3 border-b border-[#374c58] bg-gradient-to-r from-[#1d2b35] to-[#18252e] px-4 py-2.5">
        <span className="rounded-md bg-primary px-2.5 py-0.5 text-xs font-bold text-primary-foreground">
          {String(productIndex + 1).padStart(2, '0')}
        </span>
        <span className="min-w-0 flex-1 truncate text-sm font-bold">
          {product.name.trim() || `Produto ${productIndex + 1}`}
        </span>
        <Button
          variant="ghost"
          size="icon"
          aria-label={
            product.expanded ? 'Recolher produto' : 'Expandir produto'
          }
          onClick={() =>
            updateProduct(product.id, (item) => ({
              ...item,
              expanded: !item.expanded,
            }))
          }
        >
          <Icon
            name="down"
            className={`h-4 w-4 transition-transform ${product.expanded ? '' : '-rotate-90'}`}
          />
        </Button>
        <Button
          variant="ghost"
          size="icon"
          disabled={submitting || products.length <= 1}
          aria-label="Remover produto"
          onClick={() => removeProduct(product.id)}
        >
          <Icon name="trash" />
        </Button>
      </div>

      {product.expanded && (
        <div className="space-y-4 p-4">
          <div className="grid gap-4 lg:grid-cols-[1.3fr_1fr]">
            <div className="space-y-3">
              <label className="block text-sm font-semibold">
                Nome do produto
                <Input
                  className="mt-1.5"
                  required
                  maxLength={120}
                  disabled={submitting}
                  value={product.name}
                  onChange={(event) =>
                    updateProduct(product.id, (item) => ({
                      ...item,
                      name: event.target.value,
                    }))
                  }
                  placeholder="Ex.: Mini ar-condicionado"
                />
              </label>
              <label className="block text-sm font-semibold">
                Informações e orientações
                <Textarea
                  className="mt-1.5"
                  maxLength={8000}
                  disabled={submitting}
                  value={product.information}
                  onChange={(event) =>
                    updateProduct(product.id, (item) => ({
                      ...item,
                      information: event.target.value,
                    }))
                  }
                  placeholder="Características confirmadas e direção para o agente."
                />
              </label>
            </div>

            <div className="space-y-3">
              <div>
                <span className="block text-sm font-semibold">
                  Imagens de referência
                </span>
                <label className="mt-1.5 flex cursor-pointer items-center gap-3 rounded-xl border border-dashed border-[#7796a9] bg-surface-inset/70 p-3 hover:border-primary hover:bg-accent">
                  <Icon
                    name="image"
                    className="h-6 w-6 text-muted-foreground"
                  />
                  <span className="min-w-0 flex-1">
                    <strong className="block text-xs font-semibold">
                      Adicionar imagens
                    </strong>
                    <span className="block text-xs text-muted-foreground">
                      PNG, JPEG ou WebP · até {MATERIAL_LIMIT / 1024 / 1024} MB
                    </span>
                  </span>
                  <input
                    type="file"
                    className="sr-only"
                    accept=".png,.jpg,.jpeg,.webp"
                    multiple
                    disabled={submitting}
                    aria-label="Imagens de referência para o Flow"
                    onChange={(event) => {
                      addReferences(product.id, event.target.files);
                      event.currentTarget.value = '';
                    }}
                  />
                </label>
                {product.references.length > 0 && (
                  <ul className="mt-2 space-y-2">
                    {product.references.map((selection) => (
                      <li
                        key={selection.key}
                        className="rounded-lg border border-border bg-card p-2.5 text-xs"
                      >
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <label className="flex cursor-pointer items-center gap-2 font-semibold text-primary">
                            <input
                              type="radio"
                              name={`ref-${product.id}`}
                              checked={product.primaryKey === selection.key}
                              onChange={() =>
                                updateProduct(product.id, (item) => ({
                                  ...item,
                                  primaryKey: selection.key,
                                }))
                              }
                            />
                            Principal no Flow
                          </label>
                          <Button
                            size="sm"
                            variant="secondary"
                            disabled={submitting}
                            onClick={() =>
                              removeReference(product.id, selection.key)
                            }
                          >
                            Remover
                          </Button>
                        </div>
                        <p className="mt-1 truncate text-muted-foreground">
                          {selection.file.name} ·{' '}
                          {(selection.file.size / 1024 / 1024).toFixed(2)} MB
                        </p>
                        {selection.previewUrl && (
                          <img
                            src={selection.previewUrl}
                            alt={`Referência: ${selection.file.name}`}
                            className="mt-2 max-h-36 rounded-md object-contain"
                          />
                        )}
                      </li>
                    ))}
                  </ul>
                )}
              </div>

              <div>
                <span className="block text-sm font-semibold">
                  Materiais adicionais
                </span>
                <label className="mt-1.5 flex cursor-pointer items-center gap-3 rounded-xl border border-dashed border-[#7796a9] bg-surface-inset/70 p-3 hover:border-primary hover:bg-accent">
                  <Icon
                    name="paperclip"
                    className="h-6 w-6 text-muted-foreground"
                  />
                  <span className="min-w-0 flex-1">
                    <strong className="block text-xs font-semibold">
                      Adicionar arquivos
                    </strong>
                    <span className="block text-xs text-muted-foreground">
                      Fotos, documentos ou vídeo MP4 (até{' '}
                      {VIDEO_MATERIAL_LIMIT / 1024 / 1024} MB)
                    </span>
                  </span>
                  <input
                    type="file"
                    className="sr-only"
                    accept=".png,.jpg,.jpeg,.webp,.pdf,.txt,.md,.json,.mp4"
                    multiple
                    disabled={submitting}
                    aria-label="Materiais adicionais (fotos, prints, documentos ou vídeos)"
                    onChange={(event) => {
                      addAdditional(product.id, event.target.files);
                      event.currentTarget.value = '';
                    }}
                  />
                </label>
                {videos.length > 1 && (
                  <p className="mt-1 text-xs text-destructive">
                    Use apenas um vídeo de referência por produto.
                  </p>
                )}
                {hasClone && videos.length === 0 && (
                  <p className="mt-1 text-xs text-warning">
                    Importe um MP4 acima para o modo Clonar vídeo.
                  </p>
                )}
                {product.additional.length > 0 && (
                  <ul className="mt-2 space-y-2">
                    {product.additional.map((selection) => (
                      <li
                        key={selection.key}
                        className="rounded-lg border border-border bg-card p-2.5 text-xs"
                      >
                        <div className="flex items-center justify-between gap-2">
                          <span className="min-w-0 flex-1 truncate text-muted-foreground">
                            {selection.file.name} ·{' '}
                            {(selection.file.size / 1024 / 1024).toFixed(2)} MB
                          </span>
                          <Button
                            size="sm"
                            variant="secondary"
                            disabled={submitting}
                            onClick={() =>
                              removeAdditional(product.id, selection.key)
                            }
                          >
                            Remover
                          </Button>
                        </div>
                        {selection.isVideo && selection.previewUrl && (
                          <video
                            src={selection.previewUrl}
                            controls
                            preload="metadata"
                            playsInline
                            aria-label={`Prévia de ${selection.file.name}`}
                            className="mt-2 max-h-48 w-full rounded-md border bg-surface-inset"
                          />
                        )}
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            </div>
          </div>

          <ProductFormats
            product={product}
            draft={draft}
            cloneModes={cloneModes}
          />
        </div>
      )}
    </div>
  );
}
