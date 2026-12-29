import type * as React from 'react';
import brandIcon from '../../../branding/zappex.png';
import type { ConnectionOverview } from '../lib/backend';
import { Icon, type IconName, type NavigationIcon } from './icons';
export type Page =
  'orders' | 'queue' | 'videos' | 'library' | 'connections' | 'settings';
const groups: {
  label: string;
  pages: { id: Page; label: string; icon: IconName | NavigationIcon }[];
}[] = [
  {
    label: 'Produção',
    pages: [
      { id: 'orders', label: 'Pedidos', icon: 'layers' },
      { id: 'queue', label: 'Fila', icon: 'queue' },
      { id: 'videos', label: 'Vídeos gerados', icon: 'clapperboard' },
    ],
  },
  {
    label: 'Recursos',
    pages: [{ id: 'library', label: 'Biblioteca', icon: 'book' }],
  },
  {
    label: 'Sistema',
    pages: [{ id: 'connections', label: 'Conexões', icon: 'plug' }],
  },
];
export function Sidebar({
  page,
  navigate,
  status,
  collapsed,
  onCollapse,
}: {
  page: Page;
  navigate: (page: Page) => void;
  status: ConnectionOverview | null;
  collapsed: boolean;
  onCollapse: () => void;
}): React.JSX.Element {
  const connected =
    status?.clients.some((client) => client.connected && !client.revokedAt) ??
    false;
  const pending =
    (status?.queue?.counts.uncertain ?? 0) +
    (status?.queue?.projectReviews?.length ?? 0);
  return (
    <aside className="sidebar">
      <div className="brand">
        <span className="brand-mark">
          <img src={brandIcon} alt="" width={34} height={34} />
        </span>
        <span className="brand-name">Zappex</span>
        <button
          type="button"
          className="sidebar-collapse"
          aria-label={
            collapsed ? 'Expandir menu lateral' : 'Recolher menu lateral'
          }
          title={collapsed ? 'Expandir menu lateral' : 'Recolher menu lateral'}
          onClick={onCollapse}
        >
          <Icon name="panel" />
        </button>
      </div>
      <nav aria-label="Navegação principal" className="nav-groups">
        {groups
          .filter((group) => group.pages.length > 0)
          .map((group) => (
            <div className="nav-group" key={group.label}>
              <h2>{group.label}</h2>
              {group.pages.map((item) => (
                <button
                  type="button"
                  key={item.id}
                  className="nav-link"
                  title={item.label}
                  aria-label={item.label}
                  aria-current={page === item.id ? 'page' : undefined}
                  onClick={() => navigate(item.id)}
                >
                  <Icon name={item.icon} />
                  <span className="nav-label">{item.label}</span>
                  {item.id === 'queue' && pending > 0 && (
                    <span className="nav-count attention">{pending}</span>
                  )}
                </button>
              ))}
            </div>
          ))}
      </nav>
      <div className="sidebar-monitor">
        <button
          type="button"
          title={connected ? 'Flow conectado' : 'Flow desconectado'}
          onClick={() => navigate('connections')}
        >
          <span className={`status-dot ${connected ? 'connected' : ''}`} />
          <strong className="monitor-label">
            Flow {connected ? 'conectado' : 'desconectado'}
          </strong>
        </button>
        <p>
          {status?.apiListening
            ? 'Serviço local ativo'
            : 'Serviço local indisponível'}
        </p>
        <button
          type="button"
          className="queue-state"
          data-running={status?.queue?.running ?? false}
          title={status?.queue?.running ? 'Fila em execução' : 'Fila pausada'}
          onClick={() => navigate('queue')}
        >
          <Icon name={status?.queue?.running ? 'play' : 'pause'} />
          <span className="monitor-label">
            {status?.queue?.running ? 'Fila em execução' : 'Fila pausada'}
          </span>
        </button>
      </div>
    </aside>
  );
}
