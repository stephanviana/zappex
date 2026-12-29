import type { QueueTaskSummary } from './backend';
export const TASK_LABELS: Record<string, string> = {
  queued: 'Na fila',
  dispatching: 'Enviando',
  submitted: 'Recebido',
  generating: 'Em produção',
  download_pending: 'Baixando',
  completed: 'Confirmado',
  uncertain: 'Incerto',
  failed: 'Falhou',
  cancelled: 'Cancelado',
};
export function taskTone(
  state: string,
): 'success' | 'warning' | 'destructive' | 'default' | 'secondary' {
  if (state === 'completed') return 'success';
  if (state === 'uncertain') return 'warning';
  if (state === 'failed') return 'destructive';
  if (
    ['dispatching', 'submitted', 'generating', 'download_pending'].includes(
      state,
    )
  )
    return 'default';
  return 'secondary';
}
export function groupTasks(tasks: QueueTaskSummary[]): {
  product: string;
  variations: { name: string; tasks: QueueTaskSummary[] }[];
  scenes: string[];
  tasks: QueueTaskSummary[];
}[] {
  const products = new Map<string, QueueTaskSummary[]>();
  for (const task of tasks)
    products.set(task.product, [...(products.get(task.product) ?? []), task]);
  return [...products].map(([product, productTasks]) => {
    const variations = new Map<string, QueueTaskSummary[]>();
    for (const task of productTasks)
      variations.set(task.video, [...(variations.get(task.video) ?? []), task]);
    return {
      product,
      tasks: productTasks,
      scenes: [...new Set(productTasks.map((task) => task.take))],
      variations: [...variations].map(([name, variationTasks]) => ({
        name,
        tasks: variationTasks,
      })),
    };
  });
}
