import type * as React from 'react';
import type { ModelOption } from '../lib/backend';
import type { DraftProduct } from '../lib/order-draft';
import type { OrderDraftController } from './useOrderDraft';
import { Input } from './ui/input';
import { Textarea } from './ui/textarea';
import { ProductFormats } from './ProductFormats';
import { ProductMaterials } from './ProductMaterials';
export function ProductDraft({
  product,
  draft,
  cloneModes,
}: {
  product: DraftProduct;
  draft: OrderDraftController;
  cloneModes: ModelOption[];
}): React.JSX.Element {
  return (
    <div
      role="tabpanel"
      id={`product-${product.id}`}
      aria-labelledby={`tab-${product.id}`}
      className="product-editor"
    >
      <div className="product-fields">
        <div className="space-y-3.5">
          <label className="block text-[13px] font-medium">
            Nome do produto
            <Input
              className="mt-1.5"
              required
              maxLength={120}
              disabled={draft.submitting}
              value={product.name}
              onChange={(event) =>
                draft.updateProduct(product.id, (item) => ({
                  ...item,
                  name: event.target.value,
                }))
              }
              placeholder="Ex.: Mini ar-condicionado"
            />
          </label>
          <label className="block text-[13px] font-medium">
            Informações e orientações
            <Textarea
              className="mt-1.5 min-h-[100px]"
              maxLength={8000}
              disabled={draft.submitting}
              value={product.information}
              onChange={(event) =>
                draft.updateProduct(product.id, (item) => ({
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
      <ProductFormats product={product} draft={draft} cloneModes={cloneModes} />
    </div>
  );
}
