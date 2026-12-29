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
    <div className="clone-picker" data-has-video={Boolean(video)}>
      <div className="clone-file-row flex flex-wrap items-center gap-2">
        <Icon name="video" className="h-4 w-4 text-[var(--link)]" />
        <span
          className="min-w-0 max-w-[50%] truncate text-[13px]"
          title={video?.file.name}
        >
          {video?.file.name ?? 'Vídeo para clonagem'}
        </span>
        {video && (
          <span className="text-xs text-muted-foreground">
            {(video.file.size / 1048576).toFixed(2)} MB
          </span>
        )}
        <label className="ml-auto flex cursor-pointer items-center gap-2 text-xs font-semibold text-[var(--link)]">
          {video ? 'Trocar MP4' : 'Selecionar MP4'}
          <Icon name="refresh" className="h-3.5 w-3.5" />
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
        {video && (
          <Button
            size="icon"
            variant="ghost"
            className="clone-remove h-5 w-5 text-muted-foreground"
            disabled={draft.submitting}
            aria-label="Remover vídeo de clonagem"
            onClick={() => draft.removeMaterial(product.id, video.key)}
          >
            <Icon name="close" />
          </Button>
        )}
      </div>
      {video?.previewUrl && (
        <details className="clone-preview text-xs text-muted-foreground">
          <summary aria-label="Prévia do MP4" title="Prévia do MP4">
            <Icon name="play" className="h-3.5 w-3.5" />
          </summary>
          <video
            src={video.previewUrl}
            controls
            preload="metadata"
            playsInline
            aria-label={`Prévia de ${video.file.name}`}
            className="mt-2 max-h-48 w-full rounded-md border bg-surface-inset"
          />
        </details>
      )}
      {!video && (
        <p className="mt-2 text-xs text-warning">
          Selecione um MP4 de até {VIDEO_MATERIAL_LIMIT / 1048576} MB. Uma
          referência para todos os grupos de clonagem do produto.
        </p>
      )}
    </div>
  );
}
