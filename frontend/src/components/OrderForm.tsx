import * as React from 'react';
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
  const {
    orderName,
    setOrderName,
    imageModel,
    setImageModel,
    videoModel,
    setVideoModel,
    products,
    submitting,
    addProduct,
    handleSubmit,
  } = draft;
  const [models, setModels] = React.useState<{
    imageModels: ModelOption[];
    videoModels: ModelOption[];
  }>();
  const [modelsLoading, setModelsLoading] = React.useState(false);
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
  const imageOptions = models?.imageModels ?? imageModels;
  const videoOptions = models?.videoModels ?? videoModels;
  return (
    <Card aria-label="Cadastro de pedido" className="order-panel p-5 md:p-6">
      <div className="mb-4 flex shrink-0 flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-xl font-bold tracking-tight">Novo pedido</h2>
          <p className="mt-1 text-sm text-muted-foreground">
            Reúna produtos, referências e formatos para a próxima produção.
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button
            variant="secondary"
            size="sm"
            disabled={modelsLoading || submitting}
            onClick={() => void refreshModels()}
          >
            Atualizar modelos
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={formatsLoading || submitting}
            onClick={() => void onRefreshFormats()}
          >
            <Icon name="refresh" />
            Atualizar formatos
          </Button>
        </div>
      </div>

      {libraryStatus && !libraryStatus.configured && (
        <div
          role="status"
          className="mb-4 flex shrink-0 flex-wrap items-center justify-between gap-3 rounded-lg border border-[#6d5924] bg-[#2e2611]/60 p-3 text-xs text-warning"
        >
          <span className="min-w-0 flex-1">
            {libraryStatus.problem ??
              'Biblioteca criativa ainda não configurada.'}
          </span>
          <span>
            Confira o pacote Creative Rules ou adicione a base e os formatos na
            pasta pessoal. Depois clique em Atualizar formatos.
          </span>
        </div>
      )}

      <form
        onSubmit={(event) => void handleSubmit(event)}
        aria-label="Conteúdo do cadastro"
        tabIndex={0}
        className="order-panel-scroll space-y-4 pr-2"
      >
        <div className="grid gap-4 sm:grid-cols-2">
          <label className="block text-sm font-semibold sm:col-span-2">
            Nome do pedido
            <Input
              className="mt-1.5"
              required
              maxLength={120}
              disabled={submitting}
              value={orderName}
              onChange={(event) => setOrderName(event.target.value)}
              placeholder="Campanha novembro"
            />
          </label>

          <label className="block text-sm font-semibold">
            Modelo de imagem no Flow
            <Select
              className="mt-1.5"
              aria-label="Modelo de imagem no Flow"
              disabled={submitting}
              value={imageModel}
              onChange={(event) => setImageModel(event.target.value)}
            >
              {!imageOptions.some((option) => option.id === imageModel) && (
                <option value={imageModel} disabled>
                  Modelo selecionado indisponível
                </option>
              )}
              {imageOptions.map((model) => (
                <option key={model.id} value={model.id}>
                  {model.label}
                </option>
              ))}
            </Select>
          </label>

          <label className="block text-sm font-semibold">
            Modelo de vídeo no Flow
            <Select
              className="mt-1.5"
              aria-label="Modelo de vídeo no Flow"
              disabled={submitting}
              value={videoModel}
              onChange={(event) => setVideoModel(event.target.value)}
            >
              {!videoOptions.some((option) => option.id === videoModel) && (
                <option value={videoModel} disabled>
                  Modelo selecionado indisponível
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

        <div className="flex flex-wrap items-center justify-between gap-2 border-t pt-4">
          <div className="flex items-center gap-3">
            <h3 className="text-base font-bold">Produtos</h3>
            <span className="text-xs text-muted-foreground">
              {products.length} {products.length === 1 ? 'produto' : 'produtos'}
            </span>
          </div>
          <Button
            variant="secondary"
            size="sm"
            disabled={submitting || products.length >= 30}
            onClick={addProduct}
          >
            <Icon name="plus" />
            Adicionar produto
          </Button>
        </div>

        <div className="space-y-4">
          {products.map((product, productIndex) => (
            <ProductDraft
              key={product.id}
              product={product}
              productIndex={productIndex}
              draft={draft}
              cloneModes={cloneModes}
            />
          ))}
        </div>

        <footer className="flex flex-wrap items-center justify-between gap-4 border-t pt-4">
          <p className="text-xs leading-relaxed text-muted-foreground">
            O pedido será salvo para o agente preparar pelo MCP. A execução no
            Flow continua exigindo autorização no chat.
          </p>
          <Button
            type="submit"
            disabled={
              submitting ||
              formatsLoading ||
              !libraryStatus?.configured ||
              formats.length === 0 ||
              products.some((product) =>
                product.groups.some(
                  (group) =>
                    !formats.some((entry) => entry.id === group.format),
                ),
              ) ||
              (models !== undefined &&
                (!imageOptions.some((option) => option.id === imageModel) ||
                  !videoOptions.some((option) => option.id === videoModel)))
            }
            className="w-full sm:w-auto sm:min-w-44"
          >
            <Icon name="check" />
            {submitting ? 'Salvando pedido…' : 'Salvar pedido'}
          </Button>
        </footer>
      </form>
    </Card>
  );
}
