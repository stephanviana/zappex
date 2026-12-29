import * as React from 'react';
import {
  callService,
  controlQueue,
  type QueueSnapshot,
  type QueueTaskSummary,
} from '../lib/backend';
import { Button } from './ui/button';

type Decision = 'failed' | 'not_submitted';
interface QueueReviewProps {
  hideControls?: boolean;
  compact?: boolean;
  clientId: string;
  queue: QueueSnapshot;
  reload: () => Promise<void>;
  onNotice: (msg: string) => void;
  onError: (msg: string) => void;
}

export function QueueReview({
  clientId,
  queue,
  reload,
  onNotice,
  onError,
  hideControls = false,
  compact = false,
}: QueueReviewProps): React.JSX.Element {
  const [busy, setBusy] = React.useState(false);
  const pending = queue.tasks.filter((task) => task.state === 'uncertain');
  async function perform(
    action: () => Promise<unknown>,
    notice: string,
  ): Promise<void> {
    setBusy(true);
    onError('');
    onNotice('');
    try {
      await action();
      await reload();
      onNotice(notice);
    } catch (error) {
      await reload();
      onError(
        error instanceof Error
          ? error.message
          : 'Confira a fila e atualize o diagnóstico.',
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className={compact ? 'queue-review-inline' : 'space-y-3'}>
      {pending.map((task) => (
        <ReviewItem
          key={task.id + '-' + task.revision}
          task={task}
          compact={compact}
          busy={busy}
          resolve={(outcome) =>
            void perform(
              () =>
                callService<void>(
                  'ResolveTake',
                  clientId,
                  task.id,
                  task.revision,
                  outcome,
                ),
              'Decisão registrada. O take foi encerrado sem reenvio.',
            )
          }
          recover={() =>
            void perform(
              () =>
                callService<void>(
                  'RecoverTakeDownload',
                  clientId,
                  task.id,
                  task.revision,
                ),
              'Vídeo recuperado e MP4 confirmado pelo Chrome.',
            )
          }
        />
      ))}
      {!hideControls &&
        queue.projectReviews?.map((project) => (
          <div
            key={project.batchId}
            className="space-y-1 text-xs [overflow-wrap:anywhere]"
          >
            <p className="font-semibold">Criação incerta · {project.name}</p>
            <p>
              Confira o projeto no Flow. Peça ao agente para revisar o grupo e,
              se decidir encerrar, preservar o projeto sem criar outro.
            </p>
            {project.orderId && <p>Pedido {project.orderId}</p>}
            <p>Grupo {project.dispatchId || project.batchId}</p>
          </div>
        ))}
      {!hideControls && (
        <div className="flex flex-wrap items-center gap-2">
          <Button
            size="sm"
            variant="outline"
            disabled={
              busy ||
              (!queue.running &&
                (queue.blockedByReview ||
                  (!queue.operatorPaused && !queue.counts.queued)))
            }
            onClick={() =>
              void perform(
                () => controlQueue(clientId, queue.running ? 'pause' : 'start'),
                queue.running
                  ? 'Fila pausada.'
                  : 'Fila liberada para os takes já autorizados.',
              )
            }
          >
            {queue.running ? 'Pausar fila' : 'Retomar fila'}
          </Button>
          {!queue.running && !!queue.counts.queued && (
            <p className="text-xs text-muted-foreground">
              A retomada executa apenas os takes já autorizados na fila.
            </p>
          )}
        </div>
      )}
    </div>
  );
}

function ReviewItem({
  task,
  compact,
  busy,
  resolve,
  recover,
}: {
  task: QueueTaskSummary;
  compact: boolean;
  busy: boolean;
  resolve: (outcome: Decision) => void;
  recover: () => void;
}): React.JSX.Element {
  const [choice, setChoice] = React.useState<Decision | null>(null);
  const info = task.review;
  return (
    <section
      aria-label="Revisar take incerto"
      className={
        compact
          ? 'queue-review-item inline-review'
          : 'queue-review-item space-y-2 rounded-lg border border-border bg-muted/40 p-3 text-sm [overflow-wrap:anywhere]'
      }
    >
      {!compact && (
        <>
          <h3 className="font-semibold">
            {task.product} · {task.video} · {task.take}
          </h3>
          <p className="text-xs">
            {task.lastError?.message ||
              'O resultado desta tentativa ficou incerto.'}
          </p>
        </>
      )}
      {!compact && info && (
        <div className="space-y-1 text-xs text-muted-foreground">
          {info.projectId && <p>Projeto {info.projectId}</p>}
          {info.imageId && <p>Imagem {info.imageId}</p>}
          {info.operationId ? (
            <p>Operação de vídeo {info.operationId}</p>
          ) : (
            <p>
              Sem recibo do vídeo. Confira o projeto antes de decidir se houve
              envio.
            </p>
          )}
          {info.videoId && <p>Vídeo {info.videoId}</p>}
        </div>
      )}
      {info?.recoveryState === 'claimed' && (
        <p className="text-xs">
          Recuperação iniciada. Atualize a fila para conferir o resultado antes
          de encerrar.
        </p>
      )}
      {choice ? (
        <div className="space-y-2">
          <p>
            {choice === 'failed'
              ? 'Encerrar o take como falha? Qualquer recuperação pendente será encerrada.'
              : 'Você conferiu o projeto e confirma que a geração não foi enviada?'}
          </p>
          <p className="text-xs">
            A decisão mantém a fila pausada e não repete a geração.
          </p>
          <div className="flex flex-wrap gap-2">
            <Button
              variant="destructive"
              size="sm"
              disabled={busy}
              onClick={() => resolve(choice)}
            >
              Confirmar decisão
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={busy}
              onClick={() => setChoice(null)}
            >
              Voltar
            </Button>
          </div>
        </div>
      ) : (
        <>
          {!compact && info?.canRecover && (
            <p className="text-xs">
              Consulte a operação e baixe o MP4 pelo Chrome, sem gerar outro
              vídeo.
            </p>
          )}
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              variant="outline"
              disabled={busy}
              onClick={() => setChoice('failed')}
            >
              Encerrar como falha
            </Button>
            {info && !info.hasReceipt && (
              <Button
                size="sm"
                variant="outline"
                disabled={busy}
                onClick={() => setChoice('not_submitted')}
              >
                Não enviado
              </Button>
            )}
            {info?.canRecover && (
              <Button
                size="sm"
                className={
                  compact
                    ? 'bg-warning text-[#241b0e] hover:bg-[#ffda93]'
                    : undefined
                }
                disabled={busy}
                onClick={recover}
              >
                {busy ? 'Aguarde…' : 'Recuperar vídeo'}
              </Button>
            )}
          </div>
        </>
      )}
    </section>
  );
}
