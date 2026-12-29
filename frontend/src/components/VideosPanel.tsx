import * as React from 'react';
import { callService, openFolder, FALLBACK_VIDEO_MODELS } from '../lib/backend';
import { fileSize, type VideoRecord } from '../lib/videos';
import { VideoDetails } from './VideoDetails';
import { ScreenHeader } from './ScreenHeader';
import { Button } from './ui/button';
import { Card } from './ui/card';
import { Badge } from './ui/badge';
import { Input } from './ui/input';
import { Select } from './ui/select';
import { Icon } from './icons';
export function VideosPanel(): React.JSX.Element {
  const [videos, setVideos] = React.useState<VideoRecord[]>([]);
  const [error, setError] = React.useState('');
  const [notice, setNotice] = React.useState('');
  const [loading, setLoading] = React.useState(false);
  const [search, setSearch] = React.useState('');
  const [production, setProduction] = React.useState('');
  const [scene, setScene] = React.useState('');
  const [model, setModel] = React.useState('');
  const [sort, setSort] = React.useState('newest');
  const [page, setPage] = React.useState(0);
  const [selectedId, setSelectedId] = React.useState('');
  const refresh = React.useCallback(async (): Promise<void> => {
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
  async function copy(text: string): Promise<void> {
    try {
      await navigator.clipboard.writeText(text);
      setNotice('Copiado para a área de transferência.');
    } catch {
      setError('Não foi possível copiar para a área de transferência.');
    }
  }
  const filtered = videos
    .filter(
      (video) =>
        (!production || video.video === production) &&
        (!scene || video.take === scene) &&
        (!model || video.model === model) &&
        [video.product, video.video, video.take, video.model]
          .join(' ')
          .toLocaleLowerCase()
          .includes(search.toLocaleLowerCase()),
    )
    .sort((a, b) =>
      sort === 'oldest' ? a.createdAt - b.createdAt : b.createdAt - a.createdAt,
    );
  const pageCount = Math.max(1, Math.ceil(filtered.length / 8));
  const currentPage = Math.min(page, pageCount - 1);
  const visible = filtered.slice(currentPage * 8, currentPage * 8 + 8);
  const selected =
    visible.find((video) => video.id === selectedId) ?? visible[0];
  return (
    <section aria-label="Vídeos gerados" className="screen">
      <ScreenHeader
        title="Vídeos gerados"
        badge={
          <Badge>
            {videos.length} {videos.length === 1 ? 'arquivo' : 'arquivos'}
          </Badge>
        }
      >
        <Button
          variant="outline"
          aria-label="Atualizar vídeos"
          disabled={loading}
          onClick={() => void refresh()}
        >
          <Icon name="refresh" />
          Atualizar
        </Button>
      </ScreenHeader>
      <div className="page-content videos-workspace">
        <div className="page-toolbar">
          <div className="search-field">
            <Icon name="search" />
            <Input
              aria-label="Buscar vídeos"
              placeholder="Buscar produto, cena ou produção"
              value={search}
              onChange={(event) => {
                setSearch(event.target.value);
                setPage(0);
              }}
            />
          </div>
          {[
            {
              label: 'Produção',
              value: production,
              set: setProduction,
              values: [...new Set(videos.map((video) => video.video))],
              placeholder: 'Todas as produções',
            },
            {
              label: 'Cena',
              value: scene,
              set: setScene,
              values: [...new Set(videos.map((video) => video.take))],
              placeholder: 'Todas as cenas',
            },
            {
              label: 'Modelo',
              value: model,
              set: setModel,
              values: [...new Set(videos.map((video) => video.model))],
              placeholder: 'Todos os modelos',
            },
          ].map((filter) => (
            <Select
              key={filter.label}
              className="w-auto max-w-[220px]"
              aria-label={filter.label}
              value={filter.value}
              onChange={(event) => {
                filter.set(event.target.value);
                setPage(0);
              }}
            >
              <option value="">{filter.placeholder}</option>
              {filter.values.map((value) => (
                <option key={value} value={value}>
                  {filter.label === 'Modelo'
                    ? (FALLBACK_VIDEO_MODELS.find((entry) => entry.id === value)
                        ?.label ?? value)
                    : value}
                </option>
              ))}
            </Select>
          ))}
          <Select
            aria-label="Ordenar vídeos"
            className="w-auto"
            value={sort}
            onChange={(event) => {
              setSort(event.target.value);
              setPage(0);
            }}
          >
            <option value="newest">Mais recentes</option>
            <option value="oldest">Mais antigos</option>
          </Select>
        </div>
        {error && (
          <p role="alert" className="notice error mb-4">
            {error}
          </p>
        )}
        {notice && (
          <p role="status" className="notice mb-4">
            {notice}
          </p>
        )}
        {!loading && !videos.length ? (
          <Card className="empty-state">
            <Icon name="video" />
            <p>Os vídeos confirmados aparecerão aqui após a geração.</p>
          </Card>
        ) : (
          <div className="detail-grid videos-grid">
            <Card className="video-list">
              <div className="scroll-area">
                <table className="video-table" aria-label="Arquivos de vídeo">
                  <thead>
                    <tr>
                      <th>Produto</th>
                      <th>Cena</th>
                      <th className="optional-column">Modelo</th>
                      <th className="optional-column">Tamanho</th>
                      <th className="optional-column">Hora</th>
                      <th className="video-status" aria-label="Estado">
                        <Icon name="check" />
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {visible.map((video) => (
                      <tr
                        key={video.id}
                        className="data-row"
                        aria-selected={selected?.id === video.id}
                        tabIndex={0}
                        onClick={() => setSelectedId(video.id)}
                        onKeyDown={(event) => {
                          if (event.key === 'Enter' || event.key === ' ') {
                            event.preventDefault();
                            setSelectedId(video.id);
                          }
                        }}
                      >
                        <td>
                          <strong>{video.product}</strong>
                          <small>{video.video}</small>
                        </td>
                        <td>{video.take}</td>
                        <td className="optional-column">
                          {FALLBACK_VIDEO_MODELS.find(
                            (entry) => entry.id === video.model,
                          )?.label ?? video.model}
                        </td>
                        <td className="optional-column">
                          {fileSize(video.fileSize)}
                        </td>
                        <td className="optional-column">
                          {new Date(video.createdAt).toLocaleTimeString(
                            'pt-BR',
                            { hour: '2-digit', minute: '2-digit' },
                          )}
                        </td>
                        <td
                          className="video-status"
                          title={
                            video.replacement ? 'Versão anterior' : 'Confirmado'
                          }
                        >
                          <Icon
                            name={video.replacement ? 'clock' : 'confirmed'}
                            className={
                              video.replacement
                                ? 'text-warning'
                                : 'text-success'
                            }
                          />
                          <span className="sr-only">
                            {video.replacement
                              ? 'Versão anterior'
                              : 'Confirmado'}
                          </span>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
                {!visible.length && (
                  <div className="empty-state">
                    Nenhum vídeo corresponde aos filtros.
                  </div>
                )}
              </div>
              <footer className="table-footer">
                <span>
                  {filtered.length ? currentPage * 8 + 1 : 0}–
                  {Math.min((currentPage + 1) * 8, filtered.length)} de{' '}
                  {filtered.length}{' '}
                  {filtered.length === 1 ? 'arquivo' : 'arquivos'}
                </span>
                <div className="flex items-center gap-2">
                  <Button
                    size="icon"
                    variant="ghost"
                    aria-label="Página anterior"
                    disabled={currentPage === 0}
                    onClick={() => setPage(currentPage - 1)}
                  >
                    <Icon name="chevron" className="h-3.5 w-3.5 rotate-180" />
                  </Button>
                  <strong>
                    {currentPage + 1} / {pageCount}
                  </strong>
                  <Button
                    size="icon"
                    variant="ghost"
                    aria-label="Próxima página"
                    disabled={currentPage >= pageCount - 1}
                    onClick={() => setPage(currentPage + 1)}
                  >
                    <Icon name="chevron" />
                  </Button>
                </div>
              </footer>
            </Card>
            {selected && (
              <VideoDetails
                video={selected}
                open={() => void folder(selected.id)}
                copy={(text) => void copy(text)}
              />
            )}
          </div>
        )}
      </div>
    </section>
  );
}
