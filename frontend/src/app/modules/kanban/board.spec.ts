import { BOARD_COLUMNS, canDrop, columnOfState, formatSlaTime, moveTo } from './board';
import type { KanbanCard } from './kanban.service';

function card(overrides: Partial<KanbanCard> = {}): KanbanCard {
  return {
    number: 'DEV-1',
    internal: false,
    requestType: 'development',
    subject: 'Subject',
    state: 'new',
    priority: 'medium',
    tags: [],
    updatedAt: '2026-12-12T12:00:00Z',
    moves: [
      { to: 'in_progress', requiresComment: false, resolutions: [], reopen: false },
      { to: 'closed', requiresComment: true, resolutions: [], reopen: false },
    ],
    ...overrides,
  };
}

describe('Kanban board rules', () => {
  it('maps every state to one column', () => {
    expect(columnOfState('new')).toBe('pending');
    expect(columnOfState('assigned')).toBe('pending');
    expect(columnOfState('in_progress')).toBe('progress');
    expect(columnOfState('waiting')).toBe('waiting');
    expect(columnOfState('resolved')).toBe('resolved');
    expect(columnOfState('closed')).toBe('closed');
  });

  it('does not allow dropping into the pending column', () => {
    const pending = BOARD_COLUMNS[0];
    expect(moveTo(card(), pending)).toBeUndefined();
    expect(canDrop(card(), pending)).toBe(false);
  });

  it('allows only the moves the backend sent', () => {
    const progress = BOARD_COLUMNS[1];
    const closed = BOARD_COLUMNS[4];
    expect(canDrop(card(), progress)).toBe(true);
    expect(canDrop(card(), closed)).toBe(true);
    expect(canDrop(card({ moves: [] }), progress)).toBe(false);
  });

  it('formats the static SLA time without seconds', () => {
    expect(formatSlaTime(0)).toBe('0m');
    expect(formatSlaTime(3660)).toBe('1h 1m');
    expect(formatSlaTime(-120)).toBe('-2m');
  });
});
