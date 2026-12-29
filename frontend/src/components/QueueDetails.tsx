import * as React from 'react';
import { callService, type QueueTaskSummary } from '../lib/backend';
import { TASK_LABELS, taskTone } from '../lib/queue-presentation';
import { ScreenHeader } from './ScreenHeader';
import { Icon } from './icons';
import { Badge } from './ui/badge';
import { Button } from './ui/button';
import { Card } from './ui/card';
export function QueueDetails({
  task,
  clientId,
  onError,
  onNotice,
}: {
  task: QueueTaskSummary;
  clientId: string;
  onError: (message: string) => void;
  onNotice: (message: string) => void;
}): React.JSX.Element {
  const dialog = React.useRef<HTMLDialogElement>(null);
  const [receipts, setReceipts] = React.useState('');
  const [reading, setReading] = React.useState(false);
  async function read(): Promise<void> {
    setReading(true);
    try {
      const result = await callService<unknown>(
        'TakeReceipts',
        clientId,
        task.id,
      );
      setReceipts(JSON.stringify(result, null, 2));
      dialog.current?.showModal();
    } catch (error) {
      onError(
        error instanceof Error
          ? error.message
          : 'Não foi possível ler os recibos.',
      );
    } finally {
      setReading(false);
    }
  }
  async function copy(text: string): Promise<void> {
    try {
      await navigator.clipboard.writeText(text);
      onNotice('Identificador copiado.');
    } catch {
      onError('Não foi possível copiar o identificador.');
    }
  }
  return (
    <Card className="queue-details">
      <header className="panel-heading">
        <h2>Detalhes do take</h2>
        <Badge variant={taskTone(task.state)}>
          {TASK_LABELS[task.state] ?? task.state}
        </Badge>
      </header>
      <h3 className="text-base font-semibold">
        {task.video} · {task.take}
      </h3>
      <p className="mt-1 text-[13px] text-muted-foreground">{task.product}</p>
      {task.review?.projectId && (
        <p className="mt-2 break-all text-xs text-muted-foreground">
          Projeto {task.review.projectId}
        </p>
      )}
      <dl className="connection-facts border-y my-4">
        <div>
          <dt>Tentativa</dt>
          <dd>{String(task.attemptCount ?? 0).padStart(2, '0')}</dd>
        </div>
        <div>
          <dt>Imagem</dt>
          <dd className={task.review?.imageId ? 'text-success' : ''}>
            {task.review?.imageId ? 'Confirmada' : 'Consulte os recibos'}
          </dd>
        </div>
        <div>
          <dt>Operação de vídeo</dt>
          <dd className={task.review?.operationId ? 'text-success' : ''}>
            {task.review?.operationId ? 'Recebida' : 'Consulte os recibos'}
          </dd>
        </div>
        <div>
          <dt>Arquivo MP4</dt>
          <dd
            className={
              task.state === 'completed' && task.result?.filePath
                ? 'text-success'
                : 'text-warning'
            }
          >
            {task.state === 'completed' && task.result?.filePath
              ? 'Confirmado'
              : 'Pendente'}
          </dd>
        </div>
      </dl>
      {task.review?.operationId && (
        <div>
          <p className="eyebrow mb-3">Operação no Flow</p>
          <div className="flex items-center gap-3">
            <p className="break-all text-xs">{task.review.operationId}</p>
            <button
              type="button"
              className="copy-button ml-auto"
              aria-label="Copiar operação"
              onClick={() => void copy(task.review?.operationId ?? '')}
            >
              <Icon name="copy" />
            </button>
          </div>
        </div>
      )}
      {task.lastError?.message && (
        <p className="my-4 text-xs text-muted-foreground">
          {task.lastError.message}
        </p>
      )}
      <Button
        variant="outline"
        className="mt-auto w-full"
        disabled={reading}
        onClick={() => void read()}
      >
        <Icon name="file" />
        {reading ? 'Lendo recibos…' : 'Ver recibos'}
      </Button>
      <dialog
        ref={dialog}
        aria-label="Recibos do take"
        className="document-dialog"
      >
        <ScreenHeader title="Recibos do take">
          <Button
            variant="ghost"
            size="icon"
            aria-label="Fechar recibos"
            onClick={() => dialog.current?.close()}
          >
            <Icon name="close" />
          </Button>
        </ScreenHeader>
        <pre className="scroll-area mt-4 whitespace-pre-wrap break-all text-xs">
          {receipts}
        </pre>
      </dialog>
    </Card>
  );
}
