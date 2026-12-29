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
    <div
      className="product-materials"
      onDragOver={(event) => {
        if (!draft.submitting) event.preventDefault();
      }}
      onDrop={(event) => {
        event.preventDefault();
        if (!draft.submitting)
          draft.addMaterials(product.id, event.dataTransfer.files);
      }}
    >
      <div className="flex flex-wrap justify-between gap-2 text-xs">
        <strong>Materiais · {materials.length}</strong>
        <span className="text-muted-foreground">
          Até {MATERIAL_LIMIT / 1048576} MB por arquivo
        </span>
      </div>
      {materials.length > 0 && (
        <ul aria-label="Materiais do produto" className="material-list">
          {materials.map((selection) => (
            <li key={selection.key}>
              <div className="material-thumbnail">
                {selection.previewUrl ? (
                  <img
                    src={selection.previewUrl}
                    alt={`Referência: ${selection.file.name}`}
                  />
                ) : (
                  <Icon name="file" />
                )}
              </div>
              <div className="min-w-0 flex-1">
                <p
                  className="truncate text-[13px] font-semibold"
                  title={selection.file.name}
                >
                  {selection.file.name}
                </p>
                {selection.isImage ? (
                  <label className="material-primary">
                    <input
                      type="radio"
                      name={`ref-${product.id}`}
                      checked={product.primaryKey === selection.key}
                      disabled={draft.submitting}
                      aria-label={`Principal no Flow: ${selection.file.name}`}
                      onChange={() =>
                        draft.updateProduct(product.id, (item) => ({
                          ...item,
                          primaryKey: selection.key,
                        }))
                      }
                    />
                    <span>
                      {product.primaryKey === selection.key
                        ? 'Imagem principal'
                        : 'Usar como principal'}
                    </span>
                  </label>
                ) : (
                  <p className="mt-1 text-xs text-muted-foreground">
                    Documento · {(selection.file.size / 1048576).toFixed(2)} MB
                  </p>
                )}
              </div>
              <Button
                size="icon"
                variant="ghost"
                className="h-7 w-7 text-muted-foreground"
                disabled={draft.submitting}
                aria-label={`Remover material: ${selection.file.name}`}
                onClick={() => draft.removeMaterial(product.id, selection.key)}
              >
                <Icon name="close" className="h-3.5 w-3.5" />
              </Button>
            </li>
          ))}
        </ul>
      )}
      <label className={`material-dropzone ${materials.length ? '' : 'empty'}`}>
        <Icon name="upload" />
        <span>
          {materials.length
            ? 'Adicionar ou soltar arquivos'
            : 'Adicionar imagens ou arquivos'}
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
      {!materials.length && (
        <p className="text-xs leading-relaxed text-muted-foreground">
          PNG, JPEG, WebP, PDF, TXT, MD ou JSON. Uma imagem principal para o
          Flow.
        </p>
      )}
    </div>
  );
}
