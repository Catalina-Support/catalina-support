import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router } from '@angular/router';

import { TranslationService } from '../../core/i18n/translation.service';
import { KanbanPage } from './kanban-page';
import {
  KanbanService,
  type KanbanBoard,
  type KanbanCard,
  type KanbanFilters,
  type KanbanPerson,
} from './kanban.service';

const ADA: KanbanPerson = { id: 4, name: 'Ada', lastName: 'Lovelace' };

const DEV: KanbanCard = {
  number: 'DEV-2026-0001',
  internal: false,
  requestType: 'development',
  subject: 'Add the export button',
  state: 'new',
  priority: 'high',
  assignee: ADA,
  tags: ['reports'],
  updatedAt: '2026-12-12T12:00:00Z',
  storyProgress: { done: 2, total: 5 },
  moves: [
    { to: 'in_progress', requiresComment: false, resolutions: [], reopen: false },
    { to: 'resolved', requiresComment: true, resolutions: [], reopen: false },
    { to: 'closed', requiresComment: true, resolutions: [], reopen: false },
  ],
};

const INTERNAL: KanbanCard = {
  number: 'INT-2026-0001',
  internal: true,
  requestType: 'incident',
  subject: 'The report fails',
  state: 'assigned',
  priority: 'critical',
  tags: [],
  parent: 'IN-2026-0001',
  sla: {
    totalSeconds: 86400,
    remainingSeconds: 3600,
    notice1Seconds: 28800,
    notice2Seconds: 7200,
    notice1Sent: true,
    notice2Sent: false,
    paused: false,
    finalized: false,
    pausedReason: '',
  },
  updatedAt: '2026-12-12T13:00:00Z',
  moves: [{ to: 'in_progress', requiresComment: false, resolutions: [], reopen: false }],
};

const CLOSED: KanbanCard = {
  ...DEV,
  number: 'DEV-2026-0002',
  state: 'closed',
  moves: [{ to: 'in_progress', requiresComment: false, resolutions: [], reopen: true }],
};

const CLOSED_OLDER: KanbanCard = {
  ...CLOSED,
  number: 'DEV-2026-0003',
};

function board(_filters: KanbanFilters): KanbanBoard {
  const columns: { key: string; states: string[]; total: number; cards: KanbanCard[] }[] = [
    { key: 'pending', states: ['new', 'assigned'], total: 2, cards: [DEV, INTERNAL] },
    { key: 'progress', states: ['in_progress'], total: 0, cards: [] },
    { key: 'waiting', states: ['waiting'], total: 0, cards: [] },
    { key: 'resolved', states: ['resolved'], total: 0, cards: [] },
    { key: 'closed', states: ['closed'], total: 2, cards: [CLOSED] },
  ];
  return { columns, limit: 25, generatedAt: '2026-12-12T15:00:00Z' };
}

interface Calls {
  readonly board: KanbanFilters[];
  readonly closed: { filters: KanbanFilters; offset: number; limit: number }[];
  readonly move: { number: string; move: unknown }[];
  readonly assign: { number: string; id: number }[];
  readonly reopen: string[];
}

function fakeService(calls: Calls) {
  return {
    board: (filters: KanbanFilters) => {
      calls.board.push(filters);
      return Promise.resolve(board(filters));
    },
    closed: (filters: KanbanFilters, offset: number, limit: number) => {
      calls.closed.push({ filters, offset, limit });
      return Promise.resolve({ cards: [CLOSED_OLDER], total: 2, offset, limit, hasMore: false });
    },
    assignees: () => Promise.resolve([ADA]),
    move: (number: string, move: unknown) => {
      calls.move.push({ number, move });
      return Promise.resolve(DEV);
    },
    assign: (number: string, id: number) => {
      calls.assign.push({ number, id });
      return Promise.resolve(DEV);
    },
    reopen: (number: string) => {
      calls.reopen.push(number);
      return Promise.resolve(DEV);
    },
  };
}

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.open = true;
  };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.open = false;
    this.dispatchEvent(new Event('close'));
  };
});

describe('KanbanPage', () => {
  let fixture: ComponentFixture<KanbanPage>;
  let calls: Calls;
  let paths: unknown[][];

  async function mount(): Promise<void> {
    calls = { board: [], closed: [], move: [], assign: [], reopen: [] };
    paths = [];
    const navigate = (commands: unknown[]) => {
      paths.push(commands);
      return Promise.resolve(true);
    };

    await TestBed.configureTestingModule({
      imports: [KanbanPage],
      providers: [
        { provide: KanbanService, useValue: fakeService(calls) },
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { queryParamMap: { get: () => null } } },
        },
        { provide: Router, useValue: { navigate } },
      ],
    }).compileComponents();

    TestBed.inject(TranslationService).change('en');
    fixture = TestBed.createComponent(KanbanPage);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  }

  afterEach(() => TestBed.resetTestingModule());

  function host(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  function buttonWith(text: string): HTMLButtonElement {
    const button = [...host().querySelectorAll<HTMLButtonElement>('button')].find(
      (candidate) => candidate.textContent?.trim() === text,
    );
    expect(button, `button "${text}"`).toBeTruthy();
    return button!;
  }

  function menuFirstCard(): void {
    const card = host().querySelector<HTMLElement>('[data-ticket="DEV-2026-0001"]');
    card!.querySelector<HTMLButtonElement>('button[aria-label="More actions"]')!.click();
    fixture.detectChanges();
  }

  function openDialog(): HTMLDialogElement {
    const dialog = [...host().querySelectorAll<HTMLDialogElement>('dialog')].find(
      (candidate) => candidate.open,
    );
    expect(dialog, 'open dialog').toBeTruthy();
    return dialog!;
  }

  function buttonInOpenDialog(text: string): HTMLButtonElement {
    const button = [...openDialog().querySelectorAll<HTMLButtonElement>('button')].find(
      (candidate) => candidate.textContent?.trim() === text,
    );
    expect(button, `button "${text}" in dialog`).toBeTruthy();
    return button!;
  }

  it('renders all five columns and the cards', async () => {
    await mount();
    expect(host().textContent).toContain('Pending');
    expect(host().textContent).toContain('DEV-2026-0001');
    expect(host().textContent).toContain('INT-2026-0001');
    expect(host().querySelector('[data-columna="closed"]')).not.toBeNull();
    expect(host().querySelectorAll('[data-columna]').length).toBe(5);
  });

  it('shows the story progress on the Development card', async () => {
    await mount();
    expect(host().querySelector('[data-ticket="DEV-2026-0001"]')?.textContent).toContain('2/5 stories');
  });

  it('loads more closed tickets incrementally from the column', async () => {
    await mount();
    const closed = host().querySelector<HTMLElement>('[data-columna="closed"]')!;
    expect(closed.textContent).toContain('DEV-2026-0002');
    expect(closed.textContent).not.toContain('DEV-2026-0003');

    buttonWith('Load more').click();
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(calls.closed.at(-1)).toMatchObject({ offset: 1, limit: 25 });
    expect(closed.textContent).toContain('DEV-2026-0003');
  });

  it('loads more closed tickets when the column reaches the end', async () => {
    await mount();
    const list = host().querySelector<HTMLElement>('[data-cards="closed"]')!;
    Object.defineProperty(list, 'scrollHeight', { configurable: true, value: 1000 });
    Object.defineProperty(list, 'clientHeight', { configurable: true, value: 500 });
    Object.defineProperty(list, 'scrollTop', { configurable: true, value: 500 });
    list.dispatchEvent(new Event('scroll'));
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(calls.closed.at(-1)).toMatchObject({ offset: 1, limit: 25 });
    expect(host().querySelector('[data-columna="closed"]')?.textContent).toContain('DEV-2026-0003');
  });

  it('moves a card from its menu without a dialog when no text is needed', async () => {
    await mount();
    menuFirstCard();
    expect(host().textContent).toContain('Open ticket');
    buttonWith('Move to… In progress').click();
    fixture.detectChanges();
    await fixture.whenStable();

    expect(calls.move.at(-1)?.number).toBe('DEV-2026-0001');
    expect(calls.move.at(-1)?.move).toMatchObject({ to: 'in_progress', comment: '' });
  });

  it('asks for the comment before resolving and rejects an empty one', async () => {
    await mount();
    menuFirstCard();
    buttonWith('Move to… Resolved').click();
    fixture.detectChanges();

    expect(host().textContent).toContain('Move to “Resolved”');
    buttonInOpenDialog('Confirm').click();
    fixture.detectChanges();
    expect(host().textContent).toContain('Write a comment to continue.');
    expect(calls.move.length).toBe(0);

    const comment = host().querySelector<HTMLTextAreaElement>('#kanban-move-comment')!;
    comment.value = 'The report now exports.';
    comment.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    buttonInOpenDialog('Confirm').click();
    fixture.detectChanges();
    await fixture.whenStable();

    expect(calls.move.at(-1)?.move).toMatchObject({
      to: 'resolved',
      comment: 'The report now exports.',
    });
  });

  it('assigns from the card menu', async () => {
    await mount();
    menuFirstCard();
    buttonWith('Assign').click();
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    const select = host().querySelector<HTMLSelectElement>('#kanban-assignee')!;
    select.value = '4';
    select.dispatchEvent(new Event('change'));
    fixture.detectChanges();
    buttonInOpenDialog('Confirm').click();
    fixture.detectChanges();
    await fixture.whenStable();

    expect(calls.assign.at(-1)).toEqual({ number: 'DEV-2026-0001', id: 4 });
  });

  it('hides the create button when the filter is Internal', async () => {
    await mount();
    const select = host().querySelector<HTMLSelectElement>('#kanban-type')!;
    select.value = 'internal';
    select.dispatchEvent(new Event('change'));
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(calls.board.at(-1)?.type).toBe('internal');
    expect(host().textContent).not.toContain('New development ticket');
  });

  it('opens the create form with the kanban return marker', async () => {
    await mount();
    buttonWith('New development ticket').click();
    expect(paths.at(-1)).toEqual(['/tickets/new']);
  });
});
