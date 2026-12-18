import * as React from 'react';
import { callService, openFolder } from '../lib/backend';
import { Button } from './ui/button';
import { Card } from './ui/card';
import { Badge } from './ui/badge';
import { Icon } from './icons';

interface VideoRecord {
  id: string;
  product: string;
  video: string;
  take: string;
  model: string;
  aspect: string;
  prompt: string;
  copy: string;
  attempt: number;
  createdAt: number;
  filePath: string;
  fileSize: number;
  fileStatus: string;
  replacement: boolean;
}

export function VideosPanel(): React.JSX.Element {
  const [videos, setVideos] = React.useState<VideoRecord[]>([]);
  const [error, setError] = React.useState('');
  const [loading, setLoading] = React.useState(false);
  const [search, setSearch] = React.useState('');
  const refresh = React.useCallback(async () => {
    setLoading(true);
    try {
      setVideos(await callService<VideoRecord[]>('ListVideos'));
      setError('');
    } catch (caught) {
      setError(
        caught instanceof Error
          ? caught.message
          : 'Falha ao consultar os vídeos.',
      );
    } finally {
      setLoading(false);
    }
  }, []);
  React.useEffect(() => {
    void refresh();
  }, [refresh]);
  async function folder(id?: string): Promise<void> {
    try {
      if (id) await callService('OpenVideoFolder', id);
      else await openFolder('videos');
    } catch (caught) {
      setError(
        caught instanceof Error
          ? caught.message
          : 'Não foi possível abrir a pasta.',
      );
    }
  }
  return (
    <section aria-label="Vídeos gerados" className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <input
          aria-label="Buscar vídeos"
          className="min-w-0 flex-1 rounded-md border border-border bg-card px-3 py-2"
          placeholder="Buscar produto, cena ou modelo"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <Button
          variant="outline"
          disabled={loading}
          onClick={() => void refresh()}
        >
          <Icon name="refresh" />
          Atualizar vídeos
        </Button>
        <Button variant="outline" onClick={() => void folder()}>
          <Icon name="folder" />
          Abrir pasta
        </Button>
      </div>
      {error && <p role="alert">{error}</p>}
      {!loading && videos.length === 0 && (
        <Card className="p-8 text-center text-muted-foreground">
          Os vídeos confirmados aparecerão aqui após a geração.
        </Card>
      )}
      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        {videos
          .filter((v) =>
            [v.product, v.video, v.take, v.model]
              .join(' ')
              .toLocaleLowerCase()
              .includes(search.toLocaleLowerCase()),
          )
          .map((v) => (
            <Card key={v.id} className="min-w-0 space-y-3 p-5">
              <div className="flex justify-between gap-2">
                <h2 className="font-bold">{v.product}</h2>
                <Badge>
                  {v.replacement ? 'Versão anterior' : 'Confirmado'}
                </Badge>
              </div>
              <p>
                {v.take} · {v.model} · {v.aspect}
              </p>
              <p className="text-sm text-muted-foreground">
                {new Date(v.createdAt).toLocaleString()} · Tentativa {v.attempt}{' '}
                · {(v.fileSize / 1048576).toFixed(2)} MB
              </p>
              <p className="break-all text-xs text-muted-foreground">
                {v.filePath}
              </p>
              <p className="text-sm">
                {v.fileStatus === 'available'
                  ? 'Arquivo disponível'
                  : v.fileStatus === 'changed'
                    ? 'Tamanho do arquivo alterado'
                    : 'Arquivo movido ou indisponível'}
              </p>
              <details>
                <summary className="cursor-pointer text-sm">
                  Ver prompt e fala
                </summary>
                <p className="mt-2 whitespace-pre-wrap break-words text-sm">
                  {v.prompt}
                </p>
                {v.copy && (
                  <p className="mt-2 whitespace-pre-wrap text-sm">{v.copy}</p>
                )}
              </details>
              <Button
                variant="outline"
                disabled={v.fileStatus === 'missing'}
                onClick={() => void folder(v.id)}
              >
                <Icon name="folder" />
                Abrir pasta do vídeo
              </Button>
            </Card>
          ))}
      </div>
    </section>
  );
}
