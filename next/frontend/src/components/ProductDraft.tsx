import * as React from 'react';
import { type ModelOption } from '../lib/backend';
import { type DraftProduct } from '../lib/order-draft';
import { type OrderDraftController } from './useOrderDraft';
import { Icon } from './icons';
import { Button } from './ui/button';
import { Input } from './ui/input';
import { Textarea } from './ui/textarea';
import { ProductFormats } from './ProductFormats';
import { ProductMaterials } from './ProductMaterials';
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
  const { submitting, products, updateProduct, removeProduct } = draft;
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

            <ProductMaterials product={product} draft={draft} />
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
