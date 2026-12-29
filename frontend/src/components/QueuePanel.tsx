import * as React from 'react';
import { controlQueue, type ConnectionOverview } from '../lib/backend';
import { groupTasks, TASK_LABELS, taskTone } from '../lib/queue-presentation';
import { QueueDetails } from './QueueDetails';
import { QueueReview } from './QueueReview';
import { ScreenHeader } from './ScreenHeader';
import { Icon } from './icons';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card } from './ui/card';
export function QueuePanel({
  status,
  loading,
  refresh,
  onError,
  onNotice,
  onVideos,
}: {
  status: ConnectionOverview | null;
  loading: boolean;
  refresh: () => Promise<void>;
  onError: (message: string) => void;
  onNotice: (message: string) => void;
  onVideos: () => void;
}): React.JSX.Element {
  const [selectedId, setSelectedId] = React.useState('');
  const [busy, setBusy] = React.useState(false);
  const queue = status?.queue;
  const clientId = status?.activeClientId ?? '';
  const selected =
    queue?.tasks.find((task) => task.id === selectedId) ??
    queue?.tasks.find((task) => task.state === 'uncertain') ??
    queue?.tasks[0];
  const counts = queue?.counts ?? {};
  const active =
    (counts.dispatching ?? 0) +
    (counts.submitted ?? 0) +
    (counts.generating ?? 0) +
    (counts.download_pending ?? 0);
  const pending =
    (counts.uncertain ?? 0) + (queue?.projectReviews?.length ?? 0);
  const recent = queue?.tasks
    .filter((task) => !['queued', 'cancelled'].includes(task.state))
    .toSorted(
      (a, b) =>
        b.updatedAt - a.updatedAt ||
        Number(b.lastError?.code === 'flow_unusual_activity') -
          Number(a.lastError?.code === 'flow_unusual_activity'),
    )[0];
  const activity =
    queue?.operatorPaused &&
    recent?.lastError?.code === 'flow_unusual_activity';
  async function control(): Promise<void> {
    if (!clientId || !queue) return;
    setBusy(true);
    onError('');
    try {
      await controlQueue(clientId, queue.running ? 'pause' : 'start');
      await refresh();
      onNotice(
        queue.running
          ? 'Fila pausada.'
          : 'Fila liberada para os takes já autorizados.',
      );
    } catch (error) {
      onError(
        error instanceof Error
          ? error.message
          : 'Não foi possível atualizar a fila.',
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="screen" aria-label="Fila de produção">
      <ScreenHeader
        title="Fila de produção"
        badge={
          <Badge variant={queue?.running ? 'success' : 'warning'}>
            <Icon
              name={queue?.running ? 'play' : 'pause'}
              className="mr-1 h-3 w-3"
            />
            {queue?.running ? 'Em execução' : 'Pausada'}
          </Badge>
        }
      >
        <Button
          variant="outline"
          disabled={loading}
          onClick={() => void refresh()}
        >
          <Icon name="refresh" />
          Atualizar
        </Button>
        <Button
          variant="outline"
          disabled={
            busy ||
            !queue ||
            !clientId ||
            (!queue.running &&
              (queue.blockedByReview ||
                (!queue.operatorPaused && !counts.queued)))
          }
          onClick={() => void control()}
        >
          <Icon name={queue?.running ? 'pause' : 'play'} />
          {queue?.running ? 'Pausar fila' : 'Retomar fila'}
        </Button>
      </ScreenHeader>
      <div className="page-content">
        <div className="queue-stats">
          {[
            {
              label: 'Na fila',
              value: counts.queued ?? 0,
              icon: 'queue' as const,
              tone: '',
            },
            {
              label: 'Em produção',
              value: active,
              icon: 'activity' as const,
              tone: 'blue',
            },
            {
              label: 'Confirmados',
              value: counts.completed ?? 0,
              icon: 'confirmed' as const,
              tone: 'green',
            },
            {
              label: 'Para revisar',
              value: pending,
              icon: 'warning' as const,
              tone: 'amber',
            },
          ].map((stat) => (
            <Card key={stat.label} className="queue-stat">
              <span className={`icon-tile ${stat.tone}`}>
                <Icon name={stat.icon} />
              </span>
              <div>
                <p>{stat.label}</p>
                <strong>{stat.value}</strong>
              </div>
            </Card>
          ))}
        </div>
        {(queue?.blockedByReview || activity) && (
          <div className="queue-banner">
            <span className="icon-tile amber">
              <Icon name="warning" />
            </span>
            <div>
              <h2>
                {activity
                  ? 'O Flow sinalizou atividade incomum'
                  : 'Confira o vídeo antes de retomar a fila'}
              </h2>
              <p>
                {selected?.state === 'uncertain' && selected.review?.canRecover
                  ? 'O Flow recebeu a operação. Recupere o MP4 sem gerar outro vídeo.'
                  : 'Confira o projeto e revise as pendências. A fila aguarda sua decisão para retomar.'}
              </p>
            </div>
            {queue && selected?.state === 'uncertain' && (
              <QueueReview
                compact
                hideControls
                clientId={clientId}
                queue={{ ...queue, tasks: [selected] }}
                reload={refresh}
                onNotice={onNotice}
                onError={onError}
              />
            )}
          </div>
        )}
        {queue?.projectReviews?.map((project) => (
          <div key={project.batchId} className="notice warning mb-4">
            <strong>Criação incerta · {project.name}</strong>
            <p className="mt-2 text-xs">
              Peça ao agente para revisar o grupo{' '}
              {project.dispatchId || project.batchId}
              {project.orderId ? ` do pedido ${project.orderId}` : ''}. O
              histórico e a pausa permanecem preservados.
            </p>
          </div>
        ))}
        {queue && queue.tasks.length ? (
          <div className="detail-grid queue-grid">
            <div className="space-y-4">
              {groupTasks(queue.tasks).map((group) => {
                const completed = group.tasks.filter(
                  (task) => task.state === 'completed',
                ).length;
                return (
                  <Card key={group.product} className="queue-production">
                    <header className="flex flex-wrap items-center justify-between gap-3">
                      <div>
                        <h2 className="text-lg font-semibold tracking-tight">
                          {group.product}
                        </h2>
                        <p className="mt-1 text-xs text-muted-foreground">
                          {group.variations.length}{' '}
                          {group.variations.length === 1
                            ? 'variação'
                            : 'variações'}{' '}
                          · {group.tasks.length}{' '}
                          {group.tasks.length === 1 ? 'take' : 'takes'}
                        </p>
                      </div>
                      <button
                        type="button"
                        className="link-button"
                        onClick={onVideos}
                      >
                        Ver vídeos <Icon name="chevron" />
                      </button>
                    </header>
                    <div className="queue-progress">
                      <progress
                        max={group.tasks.length}
                        value={completed}
                        aria-label={`Takes confirmados de ${group.product}`}
                      />
                      <span>
                        {completed} de {group.tasks.length}{' '}
                        {group.tasks.length === 1 ? 'take' : 'takes'}
                      </span>
                    </div>
                    <div className="queue-table-scroll">
                      <table className="queue-table">
                        <thead>
                          <tr>
                            <th>Variação</th>
                            {group.scenes.map((scene) => (
                              <th key={scene}>{scene}</th>
                            ))}
                          </tr>
                        </thead>
                        <tbody>
                          {group.variations.map((variation) => (
                            <tr
                              key={variation.name}
                              className={
                                variation.tasks.some(
                                  (task) => task.id === selected?.id,
                                )
                                  ? `selected ${variation.tasks.some((task) => task.state === 'uncertain') ? 'review' : ''}`
                                  : ''
                              }
                            >
                              <th>
                                <strong>{variation.name}</strong>
                                <small>{variation.tasks[0]?.format}</small>
                              </th>
                              {group.scenes.map((scene) => {
                                const task = variation.tasks.find(
                                  (item) => item.take === scene,
                                );
                                return (
                                  <td key={scene}>
                                    {task ? (
                                      <button
                                        type="button"
                                        aria-label={`${variation.name} · ${scene}: ${TASK_LABELS[task.state] ?? task.state}`}
                                        className={`task-state ${taskTone(task.state)}`}
                                        onClick={() => setSelectedId(task.id)}
                                      >
                                        <Icon
                                          name={
                                            task.state === 'completed'
                                              ? 'confirmed'
                                              : task.state === 'uncertain'
                                                ? 'warning'
                                                : 'clock'
                                          }
                                        />
                                        {TASK_LABELS[task.state] ?? task.state}
                                      </button>
                                    ) : (
                                      <span className="text-muted-foreground">
                                        —
                                      </span>
                                    )}
                                  </td>
                                );
                              })}
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                    <p className="mt-6 text-xs text-muted-foreground">
                      A fila mantém a ordem das variações e as cenas de cada
                      formato.
                    </p>
                  </Card>
                );
              })}
            </div>
            {selected && (
              <QueueDetails
                key={selected.id}
                task={selected}
                clientId={clientId}
                onError={onError}
                onNotice={onNotice}
              />
            )}
          </div>
        ) : (
          <Card className="empty-state">
            <Icon name="queue" />
            <h2 className="font-semibold text-foreground">
              Nenhum take na fila
            </h2>
            <p>
              Os takes aparecerão após o preparo e a autorização do pedido no
              chat.
            </p>
          </Card>
        )}
        {queue && !queue.running && !!counts.queued && (
          <p className="mt-4 text-xs text-muted-foreground">
            A retomada executa apenas os takes já autorizados na fila.
          </p>
        )}
      </div>
    </section>
  );
}
