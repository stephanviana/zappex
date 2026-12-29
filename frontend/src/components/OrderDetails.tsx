import * as React from 'react';
import { materialUrl, type OrderSummary } from '../lib/backend';
import { Icon } from './icons';
import { Button } from './ui/button';
export function OrderDetails({
  order,
  groupLabel,
}: {
  order: OrderSummary;
  groupLabel: (format: string, cloneMode: string | undefined) => string;
}): React.JSX.Element {
  const [loadedVideoIds, setLoadedVideoIds] = React.useState<
    Record<string, boolean>
  >({});
  const materials = order.materials ?? [];
  const dispatches = order.dispatches ?? [];
  return (
    <div className="mt-3 space-y-3 border-t pt-3 text-xs">
      {(order.productItems ?? []).map((product) => {
        const groups = product.groups ?? [];
        const refMat = materials.find((mat) => mat.id === product.referenceId);
        const videoIds = [
          ...new Set(
            groups
              .map((g) => g.videoReferenceId)
              .filter((id): id is string => Boolean(id)),
          ),
        ];
        return (
          <div key={product.id ?? product.name} className="space-y-1.5">
            <p className="font-semibold text-foreground">{product.name}</p>
            {groups.length > 0 && (
              <p className="text-muted-foreground">
                {groups
                  .map(
                    (group) =>
                      `${group.count} × ${groupLabel(group.format, group.cloneMode)}`,
                  )
                  .join('; ')}
              </p>
            )}
            {(product.information ?? '').trim() && (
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
              const mat = materials.find((m) => m.id === vidId);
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

      {dispatches.length > 0 && (
        <div className="space-y-1 border-t pt-2">
          <p className="font-semibold">Despachos e fila</p>
          {dispatches.map((dispatch) => (
            <p key={dispatch.id} className="text-muted-foreground">
              {dispatch.state}: {dispatch.message || 'Registrado'}
            </p>
          ))}
        </div>
      )}
    </div>
  );
}
