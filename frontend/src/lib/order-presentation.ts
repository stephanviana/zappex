export const STATE_LABELS: Record<string, string> = {
  'awaiting-preparation': 'A preparar',
  preparing: 'Em preparação',
  prepared: 'Preparado',
  dispatched: 'Em produção',
  completed: 'Concluído',
  failed: 'Falhou',
  uncertain: 'Revisão',
  blocked: 'Bloqueado',
  cancelled: 'Cancelado',
};
export function stateVariant(
  state: string,
): 'default' | 'secondary' | 'success' | 'warning' | 'destructive' {
  if (state === 'completed') return 'success';
  if (state === 'prepared' || state === 'dispatched') return 'default';
  if (state === 'preparing' || state === 'uncertain') return 'warning';
  if (state === 'failed' || state === 'blocked') return 'destructive';
  return 'secondary';
}
