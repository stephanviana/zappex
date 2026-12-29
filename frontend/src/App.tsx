import * as React from 'react';
import {
  StartupGuide,
  shouldShowStartupGuide,
} from './components/StartupGuide';
import {
  cancelOrder,
  clearOrders,
  getEnvironment,
  listFormats,
  listOrders,
  type EnvironmentInfo,
  type FormatCatalogueEntry,
  type LibraryStatus,
  type OrderSnapshot,
} from './lib/backend';
import { useConnections } from './lib/useConnections';
import { playNotification, usePreferences } from './lib/preferences';
import { Sidebar, type Page } from './components/Sidebar';
import { ScreenHeader } from './components/ScreenHeader';
import { Icon } from './components/icons';
import { ConnectionsPanel } from './components/ConnectionsPanel';
import { VideosPanel } from './components/VideosPanel';
import { LibraryPanel } from './components/LibraryPanel';
import { QueuePanel } from './components/QueuePanel';
import { SettingsPanel } from './components/SettingsPanel';
import { OrderForm } from './components/OrderForm';
import { OrdersList } from './components/OrdersList';
import { Button } from './components/ui/button';
import { Badge } from './components/ui/badge';
export default function App(): React.JSX.Element {
  const [page, setPage] = React.useState<Page>('orders');
  const [guideOpen, setGuideOpen] = React.useState(shouldShowStartupGuide);
  function dismissGuide(): void {
    setGuideOpen(false);
    try {
      localStorage.setItem('zappex.startup-guide.v1', 'dismissed');
    } catch {
      /* The guide remains dismissible when local storage is unavailable. */
    }
  }
  const [env, setEnv] = React.useState<EnvironmentInfo | null>(null);
  const [snapshot, setSnapshot] = React.useState<OrderSnapshot>();
  const [formats, setFormats] = React.useState<FormatCatalogueEntry[]>([]);
  const [libraryStatus, setLibraryStatus] =
    React.useState<LibraryStatus | null>(null);
  const [error, setError] = React.useState('');
  const [notice, setNotice] = React.useState('');
  const [busy, setBusy] = React.useState(false);
  const [formatsLoading, setFormatsLoading] = React.useState(false);
  const [showSaved, setShowSaved] = React.useState(false);
  const [toolbar, setToolbar] = React.useState<HTMLDivElement | null>(null);
  const [preferences, savePreferences] = usePreferences();
  const connections = useConnections(setError);
  const previousReviews = React.useRef<Set<string> | null>(null);
  const previousCompleted = React.useRef<Set<string> | null>(null);
  React.useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(''), 8000);
    return (): void => window.clearTimeout(timer);
  }, [notice]);
  const refreshOrders = React.useCallback(
    async (quiet = false): Promise<void> => {
      if (!quiet) {
        setBusy(true);
        setError('');
      }
      try {
        setSnapshot(await listOrders());
      } catch {
        if (!quiet)
          setError(
            'Não foi possível consultar os pedidos locais. Verifique o banco e tente novamente.',
          );
      } finally {
        if (!quiet) setBusy(false);
      }
    },
    [],
  );
  const refreshFormats = React.useCallback(async (): Promise<void> => {
    setFormatsLoading(true);
    try {
      const result = await listFormats();
      setFormats(
        result.formats.map((entry) => ({
          ...entry,
          origin: result.origins?.[entry.id],
        })),
      );
      setLibraryStatus(result.status);
    } catch (caught) {
      setLibraryStatus(null);
      setFormats([]);
      setNotice(
        caught instanceof Error
          ? caught.message
          : 'Não foi possível ler os formatos locais.',
      );
    } finally {
      setFormatsLoading(false);
    }
  }, []);
  React.useEffect(() => {
    void getEnvironment()
      .then(setEnv)
      .catch(() => {});
    void refreshOrders();
    void refreshFormats();
    const timer = window.setInterval(() => void refreshOrders(true), 10000);
    return (): void => window.clearInterval(timer);
  }, [refreshOrders, refreshFormats]);
  React.useEffect(() => {
    if (!connections.status?.queue) return;
    const pending = new Set(
      connections.status.queue.tasks
        .filter((task) => task.state === 'uncertain')
        .map((task) => task.id),
    );
    if (
      preferences.reviewNotifications &&
      previousReviews.current &&
      [...pending].some((id) => !previousReviews.current?.has(id))
    ) {
      setNotice(
        'A fila precisa de atenção. Abra Fila para revisar os recibos antes de retomar.',
      );
      if (preferences.sound) {
        try {
          playNotification();
        } catch {
          /* Audio can be unavailable in a WebView. */
        }
      }
    }
    previousReviews.current = pending;
  }, [connections.status, preferences.reviewNotifications, preferences.sound]);
  React.useEffect(() => {
    if (!snapshot) return;
    const completed = new Set(
      snapshot.orders
        .filter((order) => order.state === 'completed')
        .map((order) => order.id),
    );
    if (
      preferences.completionNotifications &&
      previousCompleted.current &&
      [...completed].some((id) => !previousCompleted.current?.has(id))
    ) {
      setNotice(
        'Pedido concluído. Confira os arquivos confirmados em Vídeos gerados.',
      );
      if (preferences.sound) {
        try {
          playNotification();
        } catch {
          /* Audio can be unavailable in a WebView. */
        }
      }
    }
    previousCompleted.current = completed;
  }, [snapshot, preferences.completionNotifications, preferences.sound]);
  async function handleClear(ids: string[]): Promise<void> {
    if (!ids.length) return;
    setBusy(true);
    setError('');
    try {
      const result = await clearOrders(ids);
      await refreshOrders();
      setNotice(
        `${result.cleared} pedido(s) removido(s) da lista. Próximo pedido: #${result.nextNumber}.`,
      );
    } catch (caught) {
      setError(
        caught instanceof Error
          ? caught.message
          : 'Não foi possível limpar os pedidos.',
      );
    } finally {
      setBusy(false);
    }
  }
  async function handleCancel(id: string): Promise<void> {
    setBusy(true);
    setError('');
    try {
      const cancelled = await cancelOrder(id);
      await refreshOrders();
      setNotice(`Pedido #${cancelled.number} cancelado.`);
    } catch (caught) {
      setError(
        caught instanceof Error
          ? caught.message
          : 'Não foi possível cancelar o pedido.',
      );
    } finally {
      setBusy(false);
    }
  }
  const refreshConnections = async (): Promise<void> => connections.refresh();
  const connected =
    connections.status?.clients.some(
      (client) => client.connected && !client.revokedAt,
    ) ?? false;
  return (
    <div
      className="app-shell"
      data-page={page}
      data-collapsed={preferences.collapsed}
      data-density={preferences.density}
    >
      <StartupGuide
        open={guideOpen}
        onClose={dismissGuide}
        navigate={setPage}
      />
      <Sidebar
        page={page}
        navigate={setPage}
        status={connections.status}
        collapsed={preferences.collapsed}
        onCollapse={() => {
          try {
            savePreferences({
              ...preferences,
              collapsed: !preferences.collapsed,
            });
          } catch {
            setError('Não foi possível salvar a preferência do menu.');
          }
        }}
      />
      <main className="app-main">
        {(error || notice) && (
          <div className="feedback-stack">
            <div className={`notice ${error ? 'error' : ''}`}>
              <p role={error ? 'alert' : 'status'} aria-live="polite">
                {error || notice}
              </p>
              <button
                type="button"
                aria-label="Fechar aviso"
                onClick={() => {
                  setError('');
                  setNotice('');
                }}
              >
                <Icon name="close" />
              </button>
            </div>
          </div>
        )}
        <section className="orders-workspace screen" hidden={page !== 'orders'}>
          <ScreenHeader
            title="Pedidos"
            badge={
              <Badge variant="default" className="orders-compact-badge">
                {showSaved ? 'Pedidos salvos' : 'Novo pedido'}
              </Badge>
            }
          >
            <div
              className="flex flex-wrap justify-end gap-2"
              ref={setToolbar}
            />
            <Button
              variant="outline"
              className="orders-toggle"
              onClick={() => setShowSaved(!showSaved)}
            >
              <Icon name="panel" />
              {showSaved
                ? 'Novo pedido'
                : `Pedidos salvos · ${snapshot?.orders.length ?? 0}`}
            </Button>
          </ScreenHeader>
          <div className="page-content">
            <div className="orders-grid" data-show-saved={showSaved}>
              <OrderForm
                toolbar={toolbar}
                formats={formats}
                libraryStatus={libraryStatus}
                formatsLoading={formatsLoading}
                imageModels={env?.imageModels}
                videoModels={env?.videoModels}
                cloneModes={env?.cloneModes}
                onRefreshFormats={refreshFormats}
                onCreated={async () => {
                  await refreshOrders();
                  setShowSaved(true);
                }}
                onError={setError}
                onNotice={setNotice}
              />
              <OrdersList
                snapshot={snapshot}
                busy={busy}
                formats={formats}
                imageModels={env?.imageModels}
                videoModels={env?.videoModels}
                cloneModes={env?.cloneModes}
                onRefresh={refreshOrders}
                onClear={handleClear}
                onCancel={handleCancel}
                onReview={() => setPage('queue')}
                onVideos={() => setPage('videos')}
              />
            </div>
          </div>
        </section>
        {page === 'videos' && <VideosPanel />}
        {page === 'queue' && (
          <QueuePanel
            status={connections.status}
            loading={connections.loading}
            refresh={refreshConnections}
            onError={setError}
            onNotice={setNotice}
            onVideos={() => setPage('videos')}
          />
        )}
        {page === 'library' && (
          <LibraryPanel
            formats={formats}
            status={libraryStatus}
            loading={formatsLoading}
            refresh={refreshFormats}
            onError={setError}
            onNotice={setNotice}
          />
        )}
        {page === 'connections' && (
          <ConnectionsPanel
            status={connections.status}
            loading={connections.loading}
            checkedAt={connections.checkedAt}
            refresh={refreshConnections}
            onError={setError}
            onNotice={setNotice}
            onQueue={() => setPage('queue')}
            onNavigate={setPage}
          />
        )}
        {page === 'settings' && (
          <SettingsPanel
            preferences={preferences}
            savePreferences={savePreferences}
            environment={env}
            formats={formats}
            connected={connected}
            onError={setError}
            onNotice={setNotice}
            onLibrary={() => setPage('library')}
            onGuide={() => setGuideOpen(true)}
          />
        )}
      </main>
    </div>
  );
}
