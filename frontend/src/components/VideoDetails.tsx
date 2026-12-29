import type * as React from 'react';
import type { VideoRecord } from '../lib/videos';
import { filename, fileSize } from '../lib/videos';
import { FALLBACK_VIDEO_MODELS } from '../lib/backend';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card } from './ui/card';
import { Icon } from './icons';
export function VideoDetails({
  video,
  open,
  copy,
}: {
  video: VideoRecord;
  open: () => void;
  copy: (text: string) => void;
}): React.JSX.Element {
  return (
    <Card aria-label="Detalhes do vídeo" className="video-details scroll-area">
      <div className="panel-heading">
        <h2>Detalhes do vídeo</h2>
        <Badge variant={video.replacement ? 'secondary' : 'success'}>
          <Icon
            name={video.replacement ? 'clock' : 'confirmed'}
            className="mr-1.5 h-3.5 w-3.5"
          />
          {video.replacement ? 'Versão anterior' : 'Confirmado'}
        </Badge>
      </div>
      <h2 className="text-xl font-semibold tracking-tight">{video.product}</h2>
      <p className="mt-1 text-[13px] text-[var(--link)]">
        {video.video} / {video.take}
      </p>
      <div className="metadata">
        <Badge>{video.aspect}</Badge>
        <Badge>{fileSize(video.fileSize)}</Badge>
        <Badge>Tentativa {String(video.attempt).padStart(2, '0')}</Badge>
      </div>
      <p className="mb-3 text-xs text-muted-foreground">
        {FALLBACK_VIDEO_MODELS.find((model) => model.id === video.model)
          ?.label ?? video.model}{' '}
        · {new Date(video.createdAt).toLocaleString('pt-BR')}
      </p>
      <div className="border-t pt-2">
        <div className="prompt-section">
          <div className="flex items-center justify-between">
            <h3 className="eyebrow">Fala</h3>
            {video.copy && (
              <button
                type="button"
                className="copy-button"
                onClick={() => copy(video.copy)}
              >
                Copiar <Icon name="copy" />
              </button>
            )}
          </div>
          <p>{video.copy || 'Cena sem fala.'}</p>
        </div>
        <div className="prompt-section">
          <div className="flex items-center justify-between">
            <h3 className="eyebrow">Prompt de vídeo</h3>
            <button
              type="button"
              className="copy-button"
              onClick={() => copy(video.prompt)}
            >
              Copiar <Icon name="copy" />
            </button>
          </div>
          <p>{video.prompt}</p>
        </div>
      </div>
      <footer>
        <h3 className="eyebrow">Arquivo</h3>
        <p className="flex items-start gap-2">
          <Icon name="file" />
          {filename(video.filePath)}
          <button
            type="button"
            className="copy-button ml-auto"
            aria-label="Copiar caminho do vídeo"
            onClick={() => copy(video.filePath)}
          >
            <Icon name="copy" />
          </button>
        </p>
        <p className="text-muted-foreground">
          {video.fileStatus === 'available'
            ? 'Arquivo disponível'
            : video.fileStatus === 'changed'
              ? 'Tamanho do arquivo alterado'
              : 'Arquivo movido ou indisponível'}
        </p>
        <Button
          className="w-full"
          disabled={video.fileStatus === 'missing'}
          onClick={open}
        >
          <Icon name="folder" />
          Abrir pasta do vídeo
        </Button>
      </footer>
    </Card>
  );
}
