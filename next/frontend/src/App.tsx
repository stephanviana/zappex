import * as React from 'react';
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
import { Icon } from './components/icons';
import { ConnectionsPanel } from './components/ConnectionsPanel';
import { VideosPanel } from './components/VideosPanel';
import { ExternalRulesPanel } from './components/ExternalRulesPanel';
import { OrderForm } from './components/OrderForm';
import { OrdersList } from './components/OrdersList';
import { Badge } from './components/ui/badge';
import { Button } from './components/ui/button';

type ActiveTab = 'orders' | 'library' | 'connections' | 'videos';

export default function App(): React.JSX.Element {
  const [tab, setTab] = React.useState<ActiveTab>('orders');
  const [env, setEnv] = React.useState<EnvironmentInfo | null>(null);
  const [snapshot, setSnapshot] = React.useState<OrderSnapshot>();
  const [formats, setFormats] = React.useState<FormatCatalogueEntry[]>([]);
  const [libraryStatus, setLibraryStatus] =
    React.useState<LibraryStatus | null>(null);
  const [error, setError] = React.useState('');
  const [notice, setNotice] = React.useState('');
  const [busy, setBusy] = React.useState(false);
  const [formatsLoading, setFormatsLoading] = React.useState(false);

  const refreshOrders = React.useCallback(async (): Promise<void> => {
    setBusy(true);
    setError('');
    try {
      setSnapshot(await listOrders());
    } catch {
      setError(
        'Não foi possível consultar os pedidos locais. Verifique o banco e tente novamente.',
      );
    } finally {
      setBusy(false);
    }
  }, []);

  const refreshFormats = React.useCallback(async (): Promise<void> => {
    setFormatsLoading(true);
    try {
      const result = await listFormats();
      setFormats(result.formats);
      setLibraryStatus(result.status);
    } catch (caught) {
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
  }, [refreshOrders, refreshFormats]);

  async function handleClearOrders(ids: string[]): Promise<void> {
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

  async function handleCancelOrder(id: string): Promise<void> {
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

  return (
    <div className="app-shell" data-page={tab}>
      <header className="border-b border-border bg-card/60 backdrop-blur-sm">
        <div className="mx-auto flex max-w-[1680px] flex-wrap items-center justify-between gap-4 px-4 py-3 sm:px-8">
          <div className="flex items-center gap-3">
            <span
              aria-hidden="true"
              className="grid h-8 w-8 place-items-center rounded-lg bg-gradient-to-br from-[#075d4c] to-[#003c34] text-base font-extrabold text-primary"
            >
              F
            </span>
            <span className="text-base font-bold tracking-tight">
              FlashFlow
            </span>
            <Badge>Wails · Go</Badge>
          </div>

          <nav
            aria-label="Navegação principal"
            className="flex flex-wrap items-center gap-2"
          >
            <Button
              size="sm"
              variant={tab === 'orders' ? 'default' : 'ghost'}
              onClick={() => setTab('orders')}
            >
              <Icon name="package" />
              Pedidos
            </Button>
            <Button
              size="sm"
              variant={tab === 'library' ? 'default' : 'ghost'}
              onClick={() => setTab('library')}
            >
              <Icon name="book" />
              Biblioteca
            </Button>
            <Button
              size="sm"
              variant={tab === 'connections' ? 'default' : 'ghost'}
              onClick={() => setTab('connections')}
            >
              <Icon name="plug" />
              Conexões
            </Button>
            <Button
              size="sm"
              variant="outline"
              onClick={() => setTab('videos')}
            >
              <Icon name="folder" />
              Vídeos
            </Button>
          </nav>
        </div>
      </header>

      <main className="app-main mx-auto w-full max-w-[1680px] px-4 py-6 sm:px-8">
        <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
          <div>
            <h1 className="text-3xl font-bold tracking-tight">
              {tab === 'videos'
                ? 'Vídeos gerados'
                : tab === 'connections'
                  ? 'Conexões'
                  : tab === 'library'
                    ? 'Creative Rules'
                    : 'Seus pedidos'}
            </h1>
            <p className="mt-1 text-sm text-muted-foreground">
              Cadastre produtos, materiais e formatos ou gerencie a biblioteca
              criativa local.
            </p>
          </div>
          <Badge variant="secondary">FlashFlow · execução nativa Go</Badge>
        </div>

        {error && (
          <p
            role="alert"
            className="mb-4 rounded-lg border border-[#71444e] bg-[#35232c] px-4 py-3 text-sm text-destructive"
          >
            {error}
          </p>
        )}

        {notice && !error && (
          <p
            role="status"
            aria-live="polite"
            className="mb-4 rounded-lg border border-border bg-card px-4 py-3 text-sm text-foreground"
          >
            {notice}
          </p>
        )}

        <div className="orders-workspace" hidden={tab !== 'orders'}>
          <div className="orders-grid grid items-start gap-6 lg:grid-cols-[minmax(0,1.9fr)_minmax(0,1fr)]">
            <OrderForm
              formats={formats}
              libraryStatus={libraryStatus}
              formatsLoading={formatsLoading}
              imageModels={env?.imageModels}
              videoModels={env?.videoModels}
              cloneModes={env?.cloneModes}
              onRefreshFormats={async () => {
                await refreshFormats();
                setNotice('Catálogo de formatos atualizado.');
              }}
              onOpenLibrary={() => setTab('library')}
              onCreated={async () => {
                await refreshOrders();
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
              onClear={handleClearOrders}
              onCancel={handleCancelOrder}
            />
          </div>
        </div>
        {tab === 'videos' && <VideosPanel />}
        {tab === 'library' && (
          <ExternalRulesPanel
            directory={env?.libraryDir ?? '~/.flashflow/biblioteca'}
            onError={setError}
          />
        )}
        {tab === 'connections' && (
          <ConnectionsPanel
            onRefreshLibrary={refreshFormats}
            onError={setError}
            onNotice={setNotice}
          />
        )}
      </main>
    </div>
  );
}
