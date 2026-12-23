import type * as React from 'react';
import { VIDEO_MATERIAL_LIMIT } from '../lib/backend';
import { CLONE_VIDEO_ACCEPT, type DraftProduct } from '../lib/order-draft';
import type { OrderDraftController } from './useOrderDraft';
import { Icon } from './icons';
import { Button } from './ui/button';

export function CloneVideoPicker({
  product,
  draft,
}: {
  product: DraftProduct;
  draft: OrderDraftController;
}): React.JSX.Element {
  const video = product.additional.find((selection) => selection.isVideo);
  return (
    <div className="rounded-lg border border-border bg-card/80 p-3">
      <span className="block text-sm font-semibold">Vídeo para clonagem</span>
      <p className="mt-1 text-xs text-muted-foreground">
        Um vídeo de referência para os formatos de clonagem deste produto. A
        imagem principal continua sendo a referência do produto no Flow.
      </p>
      <label className="mt-2 flex cursor-pointer items-center gap-3 rounded-xl border border-dashed border-[#7796a9] bg-surface-inset/70 p-3 hover:border-primary hover:bg-accent focus-within:ring-2 focus-within:ring-ring">
        <Icon name="video" className="h-6 w-6 text-muted-foreground" />
        <span className="min-w-0 flex-1">
          <strong className="block text-xs font-semibold">
            {video ? 'Trocar vídeo MP4' : 'Selecionar vídeo MP4'}
          </strong>
          <span className="block text-xs text-muted-foreground">
            MP4 · até {VIDEO_MATERIAL_LIMIT / 1024 / 1024} MB
          </span>
        </span>
        <input
          type="file"
          className="sr-only"
          accept={CLONE_VIDEO_ACCEPT}
          disabled={draft.submitting}
          aria-label="Vídeo MP4 para clonagem"
          onChange={(event) => {
            draft.selectCloneVideo(product.id, event.target.files);
            event.currentTarget.value = '';
          }}
        />
      </label>
      {video ? (
        <div className="mt-2 text-xs">
          <div className="flex items-center justify-between gap-2">
            <span className="min-w-0 flex-1 truncate text-muted-foreground">
              {video.file.name} · {(video.file.size / 1024 / 1024).toFixed(2)}{' '}
              MB
            </span>
            <Button
              size="sm"
              variant="secondary"
              disabled={draft.submitting}
              aria-label="Remover vídeo de clonagem"
              onClick={() => draft.removeMaterial(product.id, video.key)}
            >
              Remover
            </Button>
          </div>
          {video.previewUrl && (
            <video
              src={video.previewUrl}
              controls
              preload="metadata"
              playsInline
              aria-label={`Prévia de ${video.file.name}`}
              className="mt-2 max-h-48 w-full rounded-md border bg-surface-inset"
            />
          )}
        </div>
      ) : (
        <p className="mt-2 text-xs text-warning">
          Selecione um MP4 para salvar a clonagem.
        </p>
      )}
    </div>
  );
}
