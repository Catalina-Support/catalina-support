import { Component, HostListener, type OnDestroy, type OnInit, computed, inject, signal } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';

import { TranslationService } from '../../core/i18n/translation.service';
import { Button } from '../../shared/components/button';
import { Dialog } from '../../shared/components/dialog';
import { Field } from '../../shared/components/field';
import { Icon } from '../../shared/components/icon';
import { Notice } from '../../shared/components/notice';
import { Select, type SelectOption } from '../../shared/components/select';
import { Switch, type SwitchOption } from '../../shared/components/switch';
import { TextArea } from '../../shared/components/text-area';
import { ToastService } from '../../shared/components/toast';
import { errorKey } from '../../shared/errors';
import { interpolate } from '../../shared/texts';
import {
  BOARD_COLUMNS,
  type BoardColumn,
  type ColumnKey,
  canDrop,
  formatSlaTime,
  moveTo,
  slaTone,
} from './board';
import {
  FILTERS_EMPTY,
  KanbanService,
  type KanbanBoard,
  type KanbanCard,
  type KanbanFilters,
  type KanbanMove,
  type KanbanPerson,
  type Priority,
} from './kanban.service';

interface ColumnView {
  readonly key: string;
  readonly states: readonly string[];
  readonly total: number;
  readonly cards: readonly KanbanCard[];
  readonly definition: BoardColumn;
}

interface PendingMove {
  readonly card: KanbanCard;
  readonly move: KanbanMove;
}

@Component({
  selector: 'app-kanban-page',
  imports: [Button, Dialog, Field, Icon, Notice, Select, Switch, TextArea],
  templateUrl: './kanban-page.html',
  host: { class: 'block h-full min-h-0' },
})
export class KanbanPage implements OnInit, OnDestroy {
  private readonly kanban = inject(KanbanService);
  private readonly texts = inject(TranslationService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly notices = inject(ToastService);

  protected readonly board = signal<KanbanBoard | null>(null);
  protected readonly filters = signal<KanbanFilters>(FILTERS_EMPTY);
  protected readonly search = signal('');
  protected readonly loading = signal(true);
  protected readonly refreshing = signal(false);
  protected readonly error = signal(false);

  protected readonly dragging = signal<KanbanCard | null>(null);
  protected readonly dragOver = signal<ColumnKey | null>(null);
  private suppressClick = false;

  protected readonly menuCard = signal<KanbanCard | null>(null);
  protected readonly pendingMove = signal<PendingMove | null>(null);
  protected readonly moveComment = signal('');
  protected readonly moveResolution = signal('');
  protected readonly moveWorking = signal(false);
  protected readonly moveError = signal('');

  protected readonly assignCard = signal<KanbanCard | null>(null);
  protected readonly assignees = signal<readonly KanbanPerson[] | null>(null);
  protected readonly assigneeId = signal('');
  protected readonly assignWorking = signal(false);
  protected readonly assignError = signal('');

  private searchTimer: ReturnType<typeof setTimeout> | null = null;
  private lastRefresh = 0;
  private loadVersion = 0;
  protected readonly closedLoading = signal(false);


  protected readonly columns = computed<readonly ColumnView[]>(() => {
    const board = this.board();
    if (!board) return [];
    return board.columns.map((column) => {
      const definition = BOARD_COLUMNS.find((candidate) => candidate.key === column.key) ?? BOARD_COLUMNS[0];
      return { ...column, definition };
    });
  });


  protected readonly closedColumn = computed(() =>
    this.columns().find((column) => column.key === 'closed'),
  );

  protected readonly closedHasMore = computed(() => {
    const column = this.closedColumn();
    return !!column && column.cards.length < column.total;
  });

  protected readonly canCreate = computed(() => this.filters().type !== 'internal');

  protected readonly typeOptions = computed<readonly SelectOption[]>(() => [
    { value: '', label: this.t().all, group: this.t().type },
    { value: 'development', label: this.t().development, group: this.t().type },
    { value: 'internal', label: this.t().internal, group: this.t().type },
  ]);

  protected readonly priorityOptions = computed<readonly SelectOption[]>(() => [
    { value: '', label: this.t().all, group: this.t().priority },
    { value: 'critical', label: this.t().priorityCritical, group: this.t().priority },
    { value: 'high', label: this.t().priorityHigh, group: this.t().priority },
    { value: 'medium', label: this.t().priorityMedium, group: this.t().priority },
    { value: 'low', label: this.t().priorityLow, group: this.t().priority },
  ]);

  protected readonly mineOptions = computed<readonly SwitchOption[]>(() => [
    { value: 'all', label: this.t().all },
    { value: 'mine', label: this.t().mine },
  ]);

  protected readonly moveTitle = computed(() => {
    const pending = this.pendingMove();
    if (!pending) return '';
    return interpolate(this.t().moveTitle, { state: this.stateLabel(pending.move.to) });
  });

  protected readonly resolutionOptions = computed<readonly SwitchOption[]>(() => {
    const pending = this.pendingMove();
    if (!pending) return [];
    return pending.move.resolutions.map((value) => ({
      value,
      label: value === 'returned' ? this.t().returned : this.t().work,
    }));
  });

  protected readonly assigneeOptions = computed<readonly SelectOption[]>(() =>
    (this.assignees() ?? []).map((person) => ({
      value: String(person.id),
      label: `${person.name} ${person.lastName}`.trim(),
      group: this.t().assignee,
    })),
  );

  constructor() {
    // The route is read once in ngOnInit; the component survives the query-param navigations
    // caused by its own filters.
  }

  ngOnInit(): void {
    const query = this.route.snapshot.queryParamMap;
    const type = query.get('type');
    const priority = query.get('priority');
    const filters: KanbanFilters = {
      type: type === 'development' || type === 'internal' ? type : '',
      mine: query.get('mine') === '1',
      priority:
        priority === 'low' || priority === 'medium' || priority === 'high' || priority === 'critical'
          ? priority
          : '',
      q: query.get('q') ?? '',
    };
    this.filters.set(filters);
    this.search.set(filters.q);
    void this.load(true);
  }

  ngOnDestroy(): void {
    if (this.searchTimer) clearTimeout(this.searchTimer);
  }

  protected t() {
    return this.texts.texts().kanban;
  }

  protected labelOfColumn(key: string): string {
    switch (key) {
      case 'pending':
        return this.t().pending;
      case 'progress':
        return this.t().progress;
      case 'waiting':
        return this.t().waiting;
      case 'resolved':
        return this.t().resolved;
      case 'closed':
        return this.t().closed;
      default:
        return key;
    }
  }

  protected stateLabel(state: string): string {
    switch (state) {
      case 'new':
      case 'assigned':
      case 'in_progress':
        return this.t().progress;
      case 'waiting':
        return this.t().waiting;
      case 'resolved':
        return this.t().resolved;
      case 'closed':
        return this.t().closed;
      default:
        return state;
    }
  }

  protected priorityLabel(priority: Priority): string {
    switch (priority) {
      case 'critical':
        return this.t().priorityCritical;
      case 'high':
        return this.t().priorityHigh;
      case 'medium':
        return this.t().priorityMedium;
      default:
        return this.t().priorityLow;
    }
  }

  protected typeLabel(card: KanbanCard): string {
    return card.internal ? this.t().internal : this.t().development;
  }

  protected assigneeName(person: KanbanPerson | undefined): string {
    return person ? `${person.name} ${person.lastName}`.trim() : this.t().unassigned;
  }

  protected slaText(card: KanbanCard): string {
    return card.sla ? formatSlaTime(card.sla.remainingSeconds) : '';
  }

  protected slaClass(card: KanbanCard): string {
    return card.sla ? slaTone(card.sla) : '';
  }

  protected isTruncated(column: ColumnView): boolean {
    return column.cards.length < column.total;
  }

  protected showOf(column: ColumnView): string {
    return interpolate(this.t().showOf, { shown: String(column.cards.length), total: String(column.total) });
  }

  protected async load(initial = false): Promise<void> {
    const version = ++this.loadVersion;
    this.closedLoading.set(false);
    if (initial) this.loading.set(true);
    else this.refreshing.set(true);
    this.error.set(false);
    try {
      const board = await this.kanban.board(this.filters());
      if (version !== this.loadVersion) return;
      this.board.set(board);
      this.lastRefresh = Date.now();
    } catch {
      if (version !== this.loadVersion) return;
      this.error.set(true);
    } finally {
      if (version === this.loadVersion) {
        this.loading.set(false);
        this.refreshing.set(false);
      }
    }
  }

  protected async refresh(): Promise<void> {
    await this.load();
  }

  protected setType(value: string): void {
    const type = value === 'development' || value === 'internal' ? value : '';
    this.applyFilters({ type });
  }

  protected setPriority(value: string): void {
    const priority =
      value === 'low' || value === 'medium' || value === 'high' || value === 'critical'
        ? (value as Priority)
        : '';
    this.applyFilters({ priority });
  }

  protected setMine(value: string): void {
    this.applyFilters({ mine: value === 'mine' });
  }

  protected onColumnScroll(event: Event, column: ColumnView): void {
    if (column.key !== 'closed') return;
    const target = event.target as HTMLElement;
    if (target.scrollTop + target.clientHeight >= target.scrollHeight - 80) {
      void this.loadMoreClosed();
    }
  }

  protected async loadMoreClosed(): Promise<void> {
    const column = this.closedColumn();
    if (this.loading() || this.refreshing() || !column || this.closedLoading() || !this.closedHasMore()) return;

    const version = this.loadVersion;
    const filters = this.filters();
    this.closedLoading.set(true);
    try {
      const page = await this.kanban.closed(filters, column.cards.length, 25);
      if (version !== this.loadVersion) return;
      this.board.update((board) => {
        if (!board) return board;
        return {
          ...board,
          columns: board.columns.map((candidate) =>
            candidate.key === 'closed'
              ? { ...candidate, cards: [...candidate.cards, ...page.cards], total: page.total }
              : candidate,
          ),
        };
      });
    } catch (error) {
      if (version !== this.loadVersion) return;
      this.notices.show({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      if (version === this.loadVersion) this.closedLoading.set(false);
    }
  }

  protected searchChanged(value: string): void {
    this.search.set(value);
    if (this.searchTimer) clearTimeout(this.searchTimer);
    this.searchTimer = setTimeout(() => this.applyFilters({ q: value }), 350);
  }

  private applyFilters(patch: Partial<KanbanFilters>): void {
    const next = { ...this.filters(), ...patch };
    this.filters.set(next);
    this.search.set(next.q);
    void this.syncUrl(next);
    void this.load();
  }

  private async syncUrl(filters: KanbanFilters): Promise<void> {
    await this.router.navigate([], {
      relativeTo: this.route,
      queryParams: {
        type: filters.type || null,
        mine: filters.mine ? '1' : null,
        priority: filters.priority || null,
        q: filters.q.trim() || null,
      },
      replaceUrl: true,
    });
  }

  protected createTicket(): void {
    if (!this.canCreate()) return;
    void this.router.navigate(['/tickets/new'], {
      queryParams: { from: 'kanban', type: 'development' },
    });
  }

  protected openTicket(card: KanbanCard): void {
    if (this.suppressClick) {
      this.suppressClick = false;
      return;
    }
    this.closeMenu();
    void this.router.navigate(['/tickets', card.number]);
  }

  protected startDrag(event: DragEvent, card: KanbanCard): void {
    if (!card.moves.length) {
      event.preventDefault();
      return;
    }
    this.suppressClick = true;
    this.dragging.set(card);
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = 'move';
      event.dataTransfer.setData('text/plain', card.number);
    }
  }

  protected endDrag(): void {
    this.dragging.set(null);
    this.dragOver.set(null);
    setTimeout(() => (this.suppressClick = false), 60);
  }

  protected over(event: DragEvent, column: ColumnView): void {
    if (!this.dragging()) return;
    event.preventDefault();
    this.dragOver.set(column.definition.key);
  }

  protected drop(event: DragEvent, column: ColumnView): void {
    event.preventDefault();
    const card = this.dragging();
    this.dragging.set(null);
    this.dragOver.set(null);
    if (!card) return;
    const move = moveTo(card, column.definition);
    if (!move) {
      this.notices.show({ variant: 'atencion', text: this.t().invalidMove });
      return;
    }
    this.beginMove(card, move);
  }

  protected isDropTarget(column: ColumnView): boolean {
    const card = this.dragging();
    return card ? canDrop(card, column.definition) : false;
  }

  protected openMenu(event: Event, card: KanbanCard): void {
    event.stopPropagation();
    this.menuCard.set(card);
  }

  protected closeMenu(): void {
    this.menuCard.set(null);
  }

  protected chooseFromMenu(card: KanbanCard, move: KanbanMove): void {
    this.closeMenu();
    this.beginMove(card, move);
  }

  protected beginMove(card: KanbanCard, move: KanbanMove): void {
    if (move.reopen) {
      void this.performReopen(card);
      return;
    }
    if (move.requiresComment || move.resolutions.length > 0) {
      this.pendingMove.set({ card, move });
      this.moveComment.set('');
      this.moveError.set('');
      this.moveResolution.set(move.resolutions.includes('work') ? 'work' : (move.resolutions[0] ?? ''));
      return;
    }
    void this.performMove(card, move, '', '');
  }

  protected async performReopen(card: KanbanCard): Promise<void> {
    try {
      await this.kanban.reopen(card.number);
      this.notices.show({ variant: 'exito', text: this.t().moved });
      await this.load();
    } catch (error) {
      this.notices.show({ variant: 'error', text: this.texts.error(errorKey(error)) });
      await this.load();
    }
  }

  protected async confirmMove(): Promise<void> {
    const pending = this.pendingMove();
    if (!pending) return;
    if (pending.move.requiresComment && !this.moveComment().trim()) {
      this.moveError.set(this.t().commentRequired);
      return;
    }
    const resolution = pending.move.resolutions.includes(this.moveResolution())
      ? this.moveResolution()
      : (pending.move.resolutions[0] ?? '');
    await this.performMove(pending.card, pending.move, this.moveComment(), resolution);
  }

  private async performMove(card: KanbanCard, move: KanbanMove, comment: string, resolution: string): Promise<void> {
    this.moveWorking.set(true);
    this.moveError.set('');
    try {
      await this.kanban.move(card.number, {
        to: move.to,
        comment,
        resolution,
        reopen: false,
      });
      this.pendingMove.set(null);
      this.notices.show({ variant: 'exito', text: this.t().moved });
      await this.load();
    } catch (error) {
      const text = this.texts.error(errorKey(error));
      if (this.pendingMove()) this.moveError.set(text);
      else this.notices.show({ variant: 'error', text });
      await this.load();
    } finally {
      this.moveWorking.set(false);
    }
  }

  protected closeMove(): void {
    if (this.moveWorking()) return;
    this.pendingMove.set(null);
    this.moveError.set('');
  }

  protected assignFromMenu(card: KanbanCard): void {
    this.closeMenu();
    this.assignCard.set(card);
    this.assignError.set('');
    this.assigneeId.set(card.assignee ? String(card.assignee.id) : '');
    if (this.assignees() === null) void this.loadAssignees();
  }

  protected closeAssign(): void {
    if (this.assignWorking()) return;
    this.assignCard.set(null);
    this.assignError.set('');
  }

  private async loadAssignees(): Promise<void> {
    try {
      this.assignees.set(await this.kanban.assignees());
    } catch (error) {
      this.assignError.set(this.texts.error(errorKey(error)));
    }
  }

  protected async confirmAssign(): Promise<void> {
    const card = this.assignCard();
    const id = Number(this.assigneeId());
    if (!card || !Number.isFinite(id) || id <= 0) return;
    this.assignWorking.set(true);
    this.assignError.set('');
    try {
      await this.kanban.assign(card.number, id);
      this.assignCard.set(null);
      this.notices.show({ variant: 'exito', text: this.t().assigned });
      await this.load();
    } catch (error) {
      this.assignError.set(this.texts.error(errorKey(error)));
    } finally {
      this.assignWorking.set(false);
    }
  }

  @HostListener('window:focus')
  protected onFocus(): void {
    this.refreshIfIdle();
  }

  @HostListener('document:visibilitychange')
  protected onVisibility(): void {
    if (!document.hidden) this.refreshIfIdle();
  }

  private refreshIfIdle(): void {
    if (this.loading() || this.refreshing()) return;
    if (this.dragging() || this.menuCard() || this.pendingMove() || this.assignCard()) return;
    const now = Date.now();
    if (now - this.lastRefresh < 1500) return;
    this.lastRefresh = now;
    void this.load();
  }

}
