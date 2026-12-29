import * as React from 'react';
import { createPortal } from 'react-dom';
import {
  callService,
  FALLBACK_CLONE_MODES,
  FALLBACK_IMAGE_MODELS,
  FALLBACK_VIDEO_MODELS,
  type FormatCatalogueEntry,
  type LibraryStatus,
  type ModelOption,
  type OrderSummary,
} from '../lib/backend';
import { useOrderDraft } from './useOrderDraft';
import { ProductDraft } from './ProductDraft';
import { Icon } from './icons';
import { Button } from './ui/button';
import { Card } from './ui/card';
import { Input } from './ui/input';
import { Select } from './ui/select';
export interface OrderFormProps {
  formats: FormatCatalogueEntry[];
  libraryStatus: LibraryStatus | null;
  formatsLoading: boolean;
  imageModels?: ModelOption[];
  videoModels?: ModelOption[];
  cloneModes?: ModelOption[];
  toolbar: HTMLElement | null;
  onRefreshFormats: () => Promise<void>;
  onCreated: (order: OrderSummary) => Promise<void>;
  onError: (message: string) => void;
  onNotice: (message: string) => void;
}
export function OrderForm({
  formats,
  libraryStatus,
  formatsLoading,
  imageModels = FALLBACK_IMAGE_MODELS,
  videoModels = FALLBACK_VIDEO_MODELS,
  cloneModes = FALLBACK_CLONE_MODES,
  toolbar,
  onRefreshFormats,
  onCreated,
  onError,
  onNotice,
}: OrderFormProps): React.JSX.Element {
  const draft = useOrderDraft({
    formats,
    onCreated,
    onError,
    onNotice,
    onRefreshFormats,
  });
  const [activeId, setActiveId] = React.useState('');
  const [models, setModels] = React.useState<{
    imageModels: ModelOption[];
    videoModels: ModelOption[];
  }>();
  const [modelsLoading, setModelsLoading] = React.useState(false);
  const activeProduct =
    draft.products.find((product) => product.id === activeId) ??
    draft.products[0];
  const imageOptions = models?.imageModels ?? imageModels;
  const videoOptions = models?.videoModels ?? videoModels;
  const variations = draft.products.reduce(
    (total, product) =>
      total + product.groups.reduce((sum, group) => sum + group.count, 0),
    0,
  );
  async function refreshModels(): Promise<void> {
    setModelsLoading(true);
    onError('');
    try {
      setModels(await callService('ListModels'));
      onNotice('Modelos disponíveis atualizados pela sessão do Flow.');
    } catch (error) {
      onError(
        error instanceof Error
          ? error.message
          : 'Não foi possível consultar os modelos do Flow.',
      );
    } finally {
      setModelsLoading(false);
    }
  }
  const unavailable =
    draft.submitting ||
    formatsLoading ||
    !libraryStatus?.configured ||
    formats.length === 0 ||
    draft.products.some((product) =>
      product.groups.some(
        (group) =>
          !formats.some(
            (entry) =>
              entry.id === group.format || entry.legacyId === group.format,
          ),
      ),
    ) ||
    (models !== undefined &&
      (!imageOptions.some((option) => option.id === draft.imageModel) ||
        !videoOptions.some((option) => option.id === draft.videoModel)));
  return (
    <Card aria-label="Cadastro de pedido" className="order-panel order-editor">
      {toolbar &&
        createPortal(
          <>
            <Button
              variant="secondary"
              size="sm"
              disabled={modelsLoading || draft.submitting}
              onClick={() => void refreshModels()}
            >
              <Icon name="refresh" />
              Atualizar modelos
            </Button>
            <Button
              variant="secondary"
              size="sm"
              disabled={formatsLoading || draft.submitting}
              onClick={() => void onRefreshFormats()}
            >
              <Icon name="book" />
              Atualizar formatos
            </Button>
          </>,
          toolbar,
        )}
      <div className="order-editor-heading">
        <h2>Novo pedido</h2>
        <span className="text-xs text-muted-foreground">
          {draft.draftStorageFailed
            ? 'Rascunho sem salvamento automático'
            : draft.draftSaved
              ? 'Rascunho salvo neste dispositivo'
              : 'Guardando rascunho…'}
        </span>
      </div>
      {libraryStatus && !libraryStatus.configured && (
        <p role="status" className="notice warning mb-3">
          {libraryStatus.problem ??
            'Biblioteca criativa ainda não configurada.'}{' '}
          Confira o pacote Creative Rules ou adicione a base e os formatos na
          pasta pessoal.
        </p>
      )}
      <form
        id="new-order"
        onSubmit={(event) => void draft.handleSubmit(event)}
        aria-label="Conteúdo do cadastro"
        tabIndex={0}
        className="order-panel-scroll"
      >
        <div className="order-model-fields">
          <label>
            Nome do pedido
            <Input
              className="mt-1.5"
              required
              maxLength={120}
              disabled={draft.submitting}
              value={draft.orderName}
              onChange={(event) => draft.setOrderName(event.target.value)}
              placeholder="Ex.: Campanha Verão"
            />
          </label>
          <label>
            Imagem
            <Select
              className="mt-1.5"
              aria-label="Modelo de imagem no Flow"
              disabled={draft.submitting}
              value={draft.imageModel}
              onChange={(event) => draft.setImageModel(event.target.value)}
            >
              {!imageOptions.some(
                (option) => option.id === draft.imageModel,
              ) && (
                <option value={draft.imageModel} disabled>
                  Modelo indisponível
                </option>
              )}
              {imageOptions.map((model) => (
                <option key={model.id} value={model.id}>
                  {model.label}
                </option>
              ))}
            </Select>
          </label>
          <label>
            Vídeo
            <Select
              className="mt-1.5"
              aria-label="Modelo de vídeo no Flow"
              disabled={draft.submitting}
              value={draft.videoModel}
              onChange={(event) => draft.setVideoModel(event.target.value)}
            >
              {!videoOptions.some(
                (option) => option.id === draft.videoModel,
              ) && (
                <option value={draft.videoModel} disabled>
                  Modelo indisponível
                </option>
              )}
              {videoOptions.map((model) => (
                <option key={model.id} value={model.id}>
                  {model.label}
                </option>
              ))}
            </Select>
          </label>
        </div>
        <div
          className="product-tabs"
          role="tablist"
          aria-label="Produtos do pedido"
        >
          {draft.products.map((product, index) => (
            <button
              key={product.id}
              role="tab"
              type="button"
              aria-selected={product.id === activeProduct?.id}
              aria-controls={`product-${product.id}`}
              id={`tab-${product.id}`}
              onClick={() => setActiveId(product.id)}
              onKeyDown={(event) => {
                if (event.key !== 'ArrowRight' && event.key !== 'ArrowLeft')
                  return;
                event.preventDefault();
                const next =
                  draft.products[
                    (index +
                      (event.key === 'ArrowRight' ? 1 : -1) +
                      draft.products.length) %
                      draft.products.length
                  ];
                setActiveId(next.id);
                document.getElementById(`tab-${next.id}`)?.focus();
              }}
              tabIndex={product.id === activeProduct?.id ? 0 : -1}
            >
              {String(index + 1).padStart(2, '0')}
              <span>{product.name.trim() || `Produto ${index + 1}`}</span>
            </button>
          ))}
          <Button
            variant="ghost"
            size="sm"
            disabled={draft.submitting || draft.products.length >= 30}
            aria-label="Adicionar produto"
            onClick={() => {
              setActiveId(draft.addProduct() ?? '');
            }}
          >
            <Icon name="plus" />
            Produto
          </Button>
          {draft.products.length > 1 && activeProduct && (
            <Button
              variant="ghost"
              size="icon"
              className="ml-auto text-muted-foreground"
              disabled={draft.submitting}
              onClick={() => draft.removeProduct(activeProduct.id)}
              aria-label="Remover produto"
              title={`Remover produto ${draft.products.indexOf(activeProduct) + 1}`}
            >
              <Icon name="trash" />
            </Button>
          )}
        </div>
        {activeProduct && (
          <ProductDraft
            product={activeProduct}
            draft={draft}
            cloneModes={cloneModes}
          />
        )}
      </form>
      <footer className="order-editor-footer">
        <div>
          <strong>
            {draft.products.length}{' '}
            {draft.products.length === 1 ? 'produto' : 'produtos'}{' '}
            <span>·</span> {variations}{' '}
            {variations === 1 ? 'variação' : 'variações'}
          </strong>
          <p>O preparo e a execução são solicitados no chat.</p>
        </div>
        <Button type="submit" form="new-order" disabled={unavailable}>
          <Icon name="check" />
          {draft.submitting ? 'Salvando pedido…' : 'Salvar pedido'}
        </Button>
      </footer>
    </Card>
  );
}
