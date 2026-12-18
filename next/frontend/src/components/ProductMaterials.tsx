import type * as React from 'react';
import { MATERIAL_LIMIT } from '../lib/backend';
import { PRODUCT_MATERIAL_ACCEPT, type DraftProduct } from '../lib/order-draft';
import type { OrderDraftController } from './useOrderDraft';
import { Icon } from './icons';
import { Button } from './ui/button';

export function ProductMaterials({
  product,
  draft,
}: {
  product: DraftProduct;
  draft: OrderDraftController;
}): React.JSX.Element {
  const materials = [
    ...product.references,
    ...product.additional.filter((selection) => !selection.isVideo),
  ];
  return (
    <>
      <div className="flex min-w-0 flex-col">
        <span className="block text-sm font-semibold">Imagens e arquivos</span>
        <label className="mt-1.5 flex min-h-40 flex-1 cursor-pointer flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-[#7796a9] bg-surface-inset/70 p-3 text-center hover:border-primary hover:bg-accent focus-within:ring-2 focus-within:ring-ring">
          <Icon name="paperclip" className="h-6 w-6 text-muted-foreground" />
          <span className="min-w-0">
            <strong className="block text-xs font-semibold">
              Adicionar imagens ou arquivos
            </strong>
            <span className="block text-xs text-muted-foreground">
              PNG, JPEG, WebP, PDF, TXT, MD ou JSON · até{' '}
              {MATERIAL_LIMIT / 1024 / 1024} MB por arquivo
            </span>
          </span>
          <span className="text-xs text-muted-foreground">
            Marque abaixo a imagem principal para o Flow.
          </span>
          <input
            type="file"
            className="sr-only"
            accept={PRODUCT_MATERIAL_ACCEPT}
            multiple
            disabled={draft.submitting}
            aria-label="Imagens e arquivos do produto"
            onChange={(event) => {
              draft.addMaterials(product.id, event.target.files);
              event.currentTarget.value = '';
            }}
          />
        </label>
      </div>
      {materials.length > 0 && (
        <ul
          aria-label="Materiais do produto"
          className="space-y-2 lg:col-span-2"
        >
          {materials.map((selection) => (
            <li
              key={selection.key}
              className="rounded-lg border border-border bg-card p-2.5 text-xs"
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                {selection.isImage && (
                  <label className="flex cursor-pointer items-center gap-2 font-semibold text-primary">
                    <input
                      type="radio"
                      name={`ref-${product.id}`}
                      checked={product.primaryKey === selection.key}
                      disabled={draft.submitting}
                      aria-label={`Principal no Flow: ${selection.file.name}`}
                      onChange={() =>
                        draft.updateProduct(product.id, (current) => ({
                          ...current,
                          primaryKey: selection.key,
                        }))
                      }
                    />
                    Principal no Flow
                  </label>
                )}
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={draft.submitting}
                  aria-label={`Remover material: ${selection.file.name}`}
                  onClick={() =>
                    draft.removeMaterial(product.id, selection.key)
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
    </>
  );
}
