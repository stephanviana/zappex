import * as React from 'react';
import {
  DEFAULT_CLONE_MODE,
  FALLBACK_CLONE_MODES,
  FALLBACK_IMAGE_MODELS,
  FALLBACK_VIDEO_MODELS,
  materialUrl,
  type FormatCatalogueEntry,
  type ModelOption,
  type OrderSnapshot,
  type OrderSummary,
} from '../lib/backend';
import { Icon } from './icons';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card } from './ui/card';
import { Input } from './ui/input';

const STATE_LABELS: Record<string, string> = {
  'awaiting-preparation': 'Aguardando preparação',
  preparing: 'Em preparação',
  prepared: 'Preparado',
  dispatched: 'Enviado',
  completed: 'Concluído',
  failed: 'Falhou',
  uncertain: 'Incerto',
  blocked: 'Bloqueado',
  cancelled: 'Cancelado',
};

function stateVariant(
  state: string,
): 'default' | 'secondary' | 'success' | 'warning' | 'destructive' {
  switch (state) {
    case 'completed':
      return 'success';
    case 'prepared':
    case 'dispatched':
      return 'default';
    case 'preparing':
    case 'uncertain':
      return 'warning';
    case 'failed':
    case 'blocked':
      return 'destructive';
    default:
      return 'secondary';
  }
}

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
}: OrdersListProps): React.JSX.Element {
  const [search, setSearch] = React.useState('');
  const [expandedIds, setExpandedIds] = React.useState<Record<string, boolean>>(
    {},
  );
  const [loadedVideoIds, setLoadedVideoIds] = React.useState<
    Record<string, boolean>
  >({});

  const orders = (snapshot?.orders ?? []).filter(
    (order) =>
      order.name.toLocaleLowerCase().includes(search.toLocaleLowerCase()) ||
      String(order.number) === search.trim(),
  );
  const clearableIds = (snapshot?.orders ?? [])
    .filter((order) => order.clearable)
    .map((order) => order.id);

  function modelLabel(
    list: ModelOption[],
    id: string | undefined,
  ): string | null {
    if (!id) return null;
    return list.find((entry) => entry.id === id)?.label ?? id;
  }

  function groupLabel(format: string, cloneMode: string | undefined): string {
    if (format === 'clone') {
      const mode = cloneMode ?? DEFAULT_CLONE_MODE;
      return cloneModes.find((item) => item.id === mode)?.label ?? 'Clonagem';
    }
    return formats.find((item) => item.id === format)?.name ?? format;
  }

  function toggleOrder(id: string): void {
    setExpandedIds((prev) => ({ ...prev, [id]: !prev[id] }));
  }

  return (
    <Card aria-label="Pedidos salvos" className="order-panel p-5 md:p-6">
      <div className="mb-3 flex shrink-0 flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-xl font-bold tracking-tight">Pedidos salvos</h2>
          <p className="mt-1 text-xs text-muted-foreground">
            Use o número do pedido para operar a fila no chat.
          </p>
        </div>
        <Button
          variant="outline"
          size="sm"
          onClick={() => void onRefresh()}
          disabled={busy}
        >
          <Icon name="refresh" />
          Atualizar pedidos
        </Button>
      </div>

      <div className="mb-3 shrink-0 space-y-2.5">
        <label className="block text-xs font-semibold">
          Buscar pedido
          <Input
            className="mt-1"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            placeholder="Nome ou número"
          />
        </label>
        <Button
          variant="secondary"
          className="w-full"
          disabled={busy || clearableIds.length === 0}
          title="Remove da lista os pedidos sem envio ou finalizados que estejam liberados para limpeza."
          onClick={() => void onClear(clearableIds)}
        >
          Limpar pedidos ({clearableIds.length})
        </Button>
      </div>

      <div
        aria-live="polite"
        aria-busy={busy}
        aria-label="Lista de pedidos"
        role="region"
        tabIndex={0}
        className="order-panel-scroll space-y-3 pr-2"
      >
        {orders.map((order: OrderSummary) => {
          const isOpen = Boolean(expandedIds[order.id]);
          const imgLabel = modelLabel(
            imageModels,
            order.effectiveImageModel ?? order.imageModel,
          );
          const vidLabel = modelLabel(videoModels, order.videoModel);
          const canCancel =
            order.state === 'awaiting-preparation' ||
            order.state === 'prepared';
          return (
            <article
              key={order.id}
              data-order-number={order.number}
              className="rounded-xl border border-[#374e5c] bg-surface-inset/75 p-4"
            >
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div className="min-w-0 flex-1">
                  <p className="text-xs text-muted-foreground">
                    Pedido #{order.number} · Ciclo {order.cycle}
                  </p>
                  <h3 className="mt-0.5 text-base font-bold leading-snug">
                    {order.name}
                  </h3>
                </div>
                <Badge variant={stateVariant(order.state)}>
                  {order.partiallyCompleted
                    ? 'Encerrado parcialmente'
                    : (STATE_LABELS[order.state] ?? order.state)}
                </Badge>
              </div>

              <div className="mt-2 space-y-0.5 text-xs text-muted-foreground">
                <p>
                  {order.products}{' '}
                  {order.products === 1 ? 'produto' : 'produtos'} ·{' '}
                  {new Intl.DateTimeFormat('pt-BR', {
                    dateStyle: 'short',
                  }).format(order.createdAt)}
                </p>
                {imgLabel && <p>Imagem: {imgLabel}</p>}
                {vidLabel && <p>Vídeo: {vidLabel}</p>}
                {order.generationCounts.videos > 0 && (
                  <p>
                    Preparação: {order.generationCounts.images} imagem(ns) ·{' '}
                    {order.generationCounts.videos} vídeo(s)
                  </p>
                )}
              </div>

              {order.productItems.length > 0 && (
                <ul className="mt-2.5 divide-y divide-[#283b47] border-y border-[#283b47] text-xs">
                  {order.productItems.map((product) => (
                    <li
                      key={product.id}
                      className="flex items-center gap-2 py-1.5"
                    >
                      <Icon
                        name="package"
                        className="h-4 w-4 text-muted-foreground"
                      />
                      <span className="min-w-0 flex-1 truncate">
                        {product.name}
                      </span>
                    </li>
                  ))}
                </ul>
              )}

              <div className="mt-3 flex flex-wrap items-center justify-between gap-2">
                <button
                  type="button"
                  onClick={() => toggleOrder(order.id)}
                  aria-expanded={isOpen}
                  className="inline-flex items-center gap-1.5 text-xs font-semibold text-primary hover:underline"
                >
                  <Icon
                    name="chevron"
                    className={`h-3.5 w-3.5 transition-transform ${isOpen ? 'rotate-90' : ''}`}
                  />
                  Detalhes
                </button>
                {canCancel && (
                  <Button
                    size="sm"
                    variant="destructive"
                    disabled={busy}
                    onClick={() => void onCancel(order.id)}
                  >
                    Cancelar pedido
                  </Button>
                )}
              </div>

              {isOpen && (
                <div className="mt-3 space-y-3 border-t pt-3 text-xs">
                  {order.productItems.map((product) => {
                    const refMat = order.materials.find(
                      (mat) => mat.id === product.referenceId,
                    );
                    const videoIds = [
                      ...new Set(
                        product.groups
                          .map((g) => g.videoReferenceId)
                          .filter((id): id is string => Boolean(id)),
                      ),
                    ];
                    return (
                      <div key={product.id} className="space-y-1.5">
                        <p className="font-semibold text-foreground">
                          {product.name}
                        </p>
                        <p className="text-muted-foreground">
                          {product.groups
                            .map(
                              (group) =>
                                `${group.count} × ${groupLabel(group.format, group.cloneMode)}`,
                            )
                            .join('; ')}
                        </p>
                        {product.information.trim() && (
                          <p className="whitespace-pre-wrap rounded-md border bg-card p-2 text-muted-foreground">
                            {product.information}
                          </p>
                        )}
                        {refMat && refMat.available && (
                          <img
                            src={materialUrl(refMat.id)}
                            alt={`Principal: ${refMat.name}`}
                            loading="lazy"
                            className="max-h-36 rounded-md border object-contain"
                          />
                        )}
                        {videoIds.map((vidId) => {
                          const mat = order.materials.find(
                            (m) => m.id === vidId,
                          );
                          if (!mat) return null;
                          const loaded = Boolean(loadedVideoIds[mat.id]);
                          return (
                            <div key={mat.id} className="pt-1">
                              {!loaded ? (
                                <Button
                                  size="sm"
                                  variant="outline"
                                  onClick={() =>
                                    setLoadedVideoIds((prev) => ({
                                      ...prev,
                                      [mat.id]: true,
                                    }))
                                  }
                                >
                                  <Icon name="video" />
                                  Prévia: {mat.name}
                                </Button>
                              ) : (
                                <video
                                  src={materialUrl(mat.id)}
                                  controls
                                  preload="metadata"
                                  playsInline
                                  aria-label={`Referência de ${product.name}`}
                                  className="max-h-56 w-full rounded-md border bg-surface-inset"
                                />
                              )}
                            </div>
                          );
                        })}
                      </div>
                    );
                  })}

                  {order.dispatches.length > 0 && (
                    <div className="space-y-1 border-t pt-2">
                      <p className="font-semibold">Despachos e fila</p>
                      {order.dispatches.map((dispatch) => (
                        <p key={dispatch.id} className="text-muted-foreground">
                          {dispatch.state}: {dispatch.message || 'Registrado'}
                        </p>
                      ))}
                    </div>
                  )}
                </div>
              )}
            </article>
          );
        })}

        {!busy && orders.length === 0 && (
          <div className="rounded-xl border border-dashed p-8 text-center text-sm text-muted-foreground">
            {snapshot?.databaseExists
              ? 'Nenhum pedido encontrado.'
              : 'Ainda não há banco de pedidos neste ambiente.'}
          </div>
        )}
      </div>
    </Card>
  );
}
