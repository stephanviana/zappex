import * as React from 'react';
import {
  DEFAULT_CLONE_MODE,
  FALLBACK_CLONE_MODES,
  FALLBACK_IMAGE_MODELS,
  FALLBACK_VIDEO_MODELS,
  type FormatCatalogueEntry,
  type ModelOption,
  type OrderSnapshot,
} from '../lib/backend';
import { STATE_LABELS, stateVariant } from '../lib/order-presentation';
import { OrderDetails } from './OrderDetails';
import { Icon } from './icons';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card } from './ui/card';
import { Input } from './ui/input';
export interface OrdersListProps {
  snapshot: OrderSnapshot | undefined;
  busy: boolean;
  formats: FormatCatalogueEntry[];
  imageModels?: ModelOption[];
  videoModels?: ModelOption[];
  cloneModes?: ModelOption[];
  onRefresh: () => Promise<void>;
  onClear: (ids: string[]) => Promise<void>;
  onCancel: (id: string) => Promise<void>;
  onReview: () => void;
  onVideos: () => void;
}
export function OrdersList({
  snapshot,
  busy,
  formats,
  imageModels = FALLBACK_IMAGE_MODELS,
  videoModels = FALLBACK_VIDEO_MODELS,
  cloneModes = FALLBACK_CLONE_MODES,
  onRefresh,
  onClear,
  onCancel,
  onReview,
  onVideos,
}: OrdersListProps): React.JSX.Element {
  const [search, setSearch] = React.useState('');
  const [expanded, setExpanded] = React.useState<Record<string, boolean>>({});
  const orders = (snapshot?.orders ?? []).filter(
    (order) =>
      order.name.toLocaleLowerCase().includes(search.toLocaleLowerCase()) ||
      String(order.number) === search.trim(),
  );
  const clearable = (snapshot?.orders ?? [])
    .filter((order) => order.clearable)
    .map((order) => order.id);
  function groupLabel(format: string, cloneMode: string | undefined): string {
    if (format.split('/').at(-1) === 'clone')
      return (
        cloneModes.find((item) => item.id === (cloneMode ?? DEFAULT_CLONE_MODE))
          ?.label ?? 'Clonagem'
      );
    return (
      formats.find((item) => item.id === format || item.legacyId === format)
        ?.name ?? format
    );
  }
  return (
    <Card aria-label="Pedidos salvos" className="order-panel saved-orders">
      <div className="panel-heading mb-4">
        <h2>Pedidos salvos</h2>
        <Button
          variant="ghost"
          size="icon"
          aria-label="Atualizar pedidos"
          title="Atualizar pedidos"
          onClick={() => void onRefresh()}
          disabled={busy}
          className="h-7 w-7 text-muted-foreground"
        >
          <Icon name="refresh" />
        </Button>
      </div>
      <div className="search-field mb-3 shrink-0">
        <Icon name="search" />
        <Input
          aria-label="Buscar pedido"
          placeholder="Buscar por nome ou número"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
        />
      </div>
      <div
        aria-live="polite"
        aria-busy={busy}
        aria-label="Lista de pedidos"
        role="region"
        tabIndex={0}
        className="order-panel-scroll space-y-3"
      >
        {orders.map((order) => {
          const review =
            ['uncertain', 'blocked'].includes(order.state) ||
            (order.counts?.uncertain ?? 0) > 0;
          const variations = (order.productItems ?? []).reduce(
            (sum, product) =>
              sum +
              (product.groups ?? []).reduce(
                (total, group) => total + (group.count ?? 0),
                0,
              ),
            0,
          );
          const canCancel =
            order.state === 'awaiting-preparation' ||
            order.state === 'prepared';
          return (
            <article
              key={order.id}
              data-order-number={order.number}
              className={`order-card ${review ? 'needs-review' : ''}`}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs font-semibold text-muted-foreground">
                  #{order.number}
                </span>
                <Badge variant={review ? 'warning' : stateVariant(order.state)}>
                  {order.partiallyCompleted
                    ? 'Encerrado parcialmente'
                    : review
                      ? 'Revisão'
                      : (STATE_LABELS[order.state] ?? order.state)}
                </Badge>
              </div>
              <h3>{order.name}</h3>
              <p className="order-card-meta">
                {order.products} {order.products === 1 ? 'produto' : 'produtos'}{' '}
                · {variations} {variations === 1 ? 'variação' : 'variações'}
              </p>
              {(order.generationCounts?.videos ?? 0) > 0 && (
                <p className="order-card-meta">
                  {order.generationCounts.images} imagens ·{' '}
                  {order.generationCounts.videos} takes
                </p>
              )}
              <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
                <button
                  type="button"
                  className="link-button"
                  aria-expanded={Boolean(expanded[order.id])}
                  aria-label="Detalhes"
                  onClick={() =>
                    setExpanded((current) => ({
                      ...current,
                      [order.id]: !current[order.id],
                    }))
                  }
                >
                  {expanded[order.id] ? 'Recolher detalhes' : 'Ver detalhes'}
                  <Icon name="chevron" className="h-3 w-3" />
                </button>
                {review && (
                  <button
                    type="button"
                    className="link-button text-warning"
                    onClick={onReview}
                  >
                    Revisar take <Icon name="chevron" className="h-3 w-3" />
                  </button>
                )}
                {order.state === 'completed' && (
                  <button
                    type="button"
                    className="link-button"
                    onClick={onVideos}
                  >
                    Ver vídeos <Icon name="chevron" className="h-3 w-3" />
                  </button>
                )}
              </div>
              {expanded[order.id] && (
                <>
                  <div className="mt-3 text-xs leading-relaxed text-muted-foreground">
                    <p>
                      Pedido #{order.number} · Ciclo {order.cycle} ·{' '}
                      {new Date(order.createdAt).toLocaleDateString('pt-BR')}
                    </p>
                    <p>
                      Imagem:{' '}
                      {imageModels.find(
                        (model) =>
                          model.id ===
                          (order.effectiveImageModel ?? order.imageModel),
                      )?.label ?? order.imageModel}
                    </p>
                    <p>
                      Vídeo:{' '}
                      {videoModels.find(
                        (model) => model.id === order.videoModel,
                      )?.label ?? order.videoModel}
                    </p>
                  </div>
                  <OrderDetails order={order} groupLabel={groupLabel} />
                  {canCancel && (
                    <Button
                      size="sm"
                      variant="destructive"
                      className="mt-3"
                      disabled={busy}
                      onClick={() => void onCancel(order.id)}
                    >
                      Cancelar pedido
                    </Button>
                  )}
                </>
              )}
            </article>
          );
        })}
        {!busy && !orders.length && (
          <div className="empty-state">
            <Icon name="layers" />
            <p>
              {snapshot?.databaseExists
                ? 'Nenhum pedido encontrado.'
                : 'Ainda não há banco de pedidos neste ambiente.'}
            </p>
          </div>
        )}
      </div>
      <footer className="saved-orders-footer">
        <span>
          {orders.length} {orders.length === 1 ? 'pedido' : 'pedidos'}
        </span>
        <Button
          variant="ghost"
          size="sm"
          className="h-auto p-0 text-xs text-muted-foreground"
          disabled={busy || !clearable.length}
          title="Remove da lista somente os pedidos liberados para limpeza, preservando o histórico."
          onClick={() => void onClear(clearable)}
        >
          <Icon name="archive" />
          Limpar pedidos ({clearable.length})
        </Button>
      </footer>
    </Card>
  );
}
