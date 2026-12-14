import type { KanbanCard, KanbanMove, KanbanSla } from './kanban.service';

export type ColumnKey = 'pending' | 'progress' | 'waiting' | 'resolved' | 'closed';

export interface BoardColumn {
  readonly key: ColumnKey;
  /** The state a drop on this column would request. `null` is a source-only column. */
  readonly target: string | null;
  readonly states: readonly string[];
}

export const BOARD_COLUMNS: readonly BoardColumn[] = [
  { key: 'pending', target: null, states: ['new', 'assigned'] },
  { key: 'progress', target: 'in_progress', states: ['in_progress'] },
  { key: 'waiting', target: 'waiting', states: ['waiting'] },
  { key: 'resolved', target: 'resolved', states: ['resolved'] },
  { key: 'closed', target: 'closed', states: ['closed'] },
];

export function moveTo(card: KanbanCard, column: BoardColumn): KanbanMove | undefined {
  if (!column.target) return undefined;
  return card.moves.find((move) => move.to === column.target);
}

export function canDrop(card: KanbanCard, column: BoardColumn): boolean {
  return moveTo(card, column) !== undefined;
}

/** The static SLA chip of the board: the clock refreshes with the board, not every second. */
export function formatSlaTime(remainingSeconds: number): string {
  const expired = remainingSeconds < 0;
  const minutes = expired
    ? Math.ceil(Math.abs(remainingSeconds) / 60)
    : Math.floor(Math.abs(remainingSeconds) / 60);
  const days = Math.floor(minutes / (24 * 60));
  const hours = Math.floor((minutes % (24 * 60)) / 60);
  const rest = minutes % 60;
  const parts: string[] = [];
  if (days > 0) parts.push(`${days}d`);
  if (hours > 0) parts.push(`${hours}h`);
  parts.push(`${rest}m`);
  return `${expired ? '-' : ''}${parts.join(' ')}`;
}

export function slaTone(sla: KanbanSla): string {
  if (sla.finalized || sla.pausedReason === 'resolved' || sla.pausedReason === 'closed') {
    return 'text-exito';
  }
  if (sla.paused) return 'text-apagado';
  if (sla.remainingSeconds <= 0) return 'text-peligro';
  if (sla.remainingSeconds <= sla.notice2Seconds) return 'text-orange-600';
  if (sla.remainingSeconds <= sla.notice1Seconds) return 'text-aviso';
  return 'text-exito';
}

export function columnOfState(state: string): ColumnKey {
  switch (state) {
    case 'new':
    case 'assigned':
      return 'pending';
    case 'in_progress':
      return 'progress';
    case 'waiting':
      return 'waiting';
    case 'closed':
      return 'closed';
    default:
      return 'resolved';
  }
}
