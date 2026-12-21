import { Component, computed, effect, inject, input, output, signal } from '@angular/core';

import { TranslationService } from '../../core/i18n/translation.service';
import { Button } from '../../shared/components/button';
import { Dialog } from '../../shared/components/dialog';
import { Field } from '../../shared/components/field';
import { Notice } from '../../shared/components/notice';
import { Select, type SelectOption } from '../../shared/components/select';
import { TagChecklist, type TagOption } from '../../shared/components/tag-checklist';
import { ToastService } from '../../shared/components/toast';
import { errorKey } from '../../shared/errors';
import {
  KanbanService,
  type KanbanCard,
  type KanbanMove,
  type KanbanQuickActions,
  type KanbanWatcher,
  type Priority,
} from './kanban.service';

/**
 * The hamburger's quick-actions modal. It owns loading the fresh context and saving the inline
 * actions; the page owns the board reload and the existing comment/resolution move dialog.
 */
@Component({
  selector: 'app-kanban-quick-actions',
  imports: [Button, Dialog, Field, Notice, Select, TagChecklist],
  templateUrl: './kanban-quick-actions.html',
})
export class KanbanQuickActionsPanel {
  readonly open = input(false);
  readonly card = input<KanbanCard | null>(null);

  readonly closed = output<void>();
  readonly changed = output<void>();
  readonly moveChosen = output<{ card: KanbanCard; move: KanbanMove }>();
  readonly openTicket = output<KanbanCard>();

  protected readonly context = signal<KanbanQuickActions | null>(null);
  protected readonly loading = signal(false);
  protected readonly actionsError = signal('');
  protected readonly assignmentError = signal('');
  protected readonly priorityError = signal('');
  protected readonly tagsError = signal('');
  protected readonly observersError = signal('');
  protected readonly working = signal('');

  protected readonly assigneeId = signal('');
  protected readonly priority = signal<Priority>('medium');
  protected readonly selectedTags = signal<readonly string[]>([]);
  protected readonly searchingPerson = signal('');

  private readonly kanban = inject(KanbanService);
  private readonly texts = inject(TranslationService);
  private readonly notices = inject(ToastService);

  private wasOpen = false;
  private loadedNumber = '';

  constructor() {
    effect(() => {
      const open = this.open();
      const card = this.card();
      if (!open) {
        this.wasOpen = false;
        this.loadedNumber = '';
        this.context.set(null);
        this.loading.set(false);
        this.actionsError.set('');
        this.clearErrors();
        return;
      }
      if (!card) return;
      if (!this.wasOpen || this.loadedNumber !== card.number) {
        this.wasOpen = true;
        this.loadedNumber = card.number;
        void this.loadContext(true);
      }
    });
  }

  protected t() {
    return this.texts.texts().kanban;
  }

  protected ticketsTexts() {
    return this.texts.texts().tickets;
  }

  protected readonly current = computed(() => this.context()?.card ?? this.card());

  protected readonly assigneeOptions = computed<readonly SelectOption[]>(() =>
    (this.context()?.assignees ?? []).map((person) => ({
      value: String(person.id),
      label: this.fullName(person),
      group: this.t().assignee,
    })),
  );

  protected readonly priorityOptions = computed<readonly SelectOption[]>(() => [
    { value: 'critical', label: this.t().priorityCritical, group: this.t().priority },
    { value: 'high', label: this.t().priorityHigh, group: this.t().priority },
    { value: 'medium', label: this.t().priorityMedium, group: this.t().priority },
    { value: 'low', label: this.t().priorityLow, group: this.t().priority },
  ]);

  protected readonly tagCatalog = computed<readonly TagOption[]>(() => {
    const data = this.context();
    if (!data) return [];
    const known = new Set(data.tags.map((tag) => tag.tag));
    const missing = data.card.tags
      .filter((tag) => !known.has(tag))
      .map((tag) => ({ tag, tickets: 0 }));
    return [...data.tags, ...missing];
  });

  protected readonly candidates = computed<readonly KanbanWatcher[]>(() => {
    const data = this.context();
    if (!data) return [];
    const observing = new Set(data.observers.map((person) => person.id));
    const query = this.searchingPerson().trim().toLowerCase();
    return data.people.filter((person) => {
      if (observing.has(person.id)) return false;
      if (!query) return true;
      return (
        this.fullName(person).toLowerCase().includes(query) ||
        person.email.toLowerCase().includes(query)
      );
    });
  });

  protected readonly hasInlineActions = computed(() => {
    const data = this.context();
    if (!data) return false;
    return (
      data.capabilities.assign ||
      data.card.moves.length > 0 ||
      data.capabilities.priority ||
      data.capabilities.tags ||
      data.capabilities.observers
    );
  });

  protected fullName(person: { name: string; lastName: string }): string {
    return `${person.name} ${person.lastName}`.trim();
  }

  protected stateLabel(state: string): string {
    switch (state) {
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

  protected dialogClosed(): void {
    this.closed.emit();
  }

  protected goToTicket(): void {
    const card = this.current();
    if (card) this.openTicket.emit(card);
  }

  protected chooseMove(move: KanbanMove): void {
    const data = this.context();
    if (!data || this.working()) return;
    this.moveChosen.emit({ card: data.card, move });
  }

  protected async saveAssignment(): Promise<void> {
    const data = this.context();
    const id = Number(this.assigneeId());
    if (!data || !Number.isFinite(id) || id <= 0 || this.working()) return;
    this.assignmentError.set('');
    this.working.set('assign');
    try {
      await this.kanban.assign(data.card.number, id);
      await this.refreshAfterChange();
      this.changed.emit();
      this.notices.show({ variant: 'exito', text: this.t().assigned });
    } catch (error) {
      this.assignmentError.set(this.texts.error(errorKey(error)));
      await this.reloadAfterFailure();
    } finally {
      this.working.set('');
    }
  }

  protected async savePriority(): Promise<void> {
    const data = this.context();
    if (!data || this.working()) return;
    this.priorityError.set('');
    this.working.set('priority');
    try {
      const result = await this.kanban.changePriority(data.card.number, this.priority());
      await this.refreshAfterChange();
      this.changed.emit();
      this.notices.show({ variant: 'exito', text: this.t().priorityChanged });
      if (result.warning) {
        this.notices.show({ variant: 'atencion', text: this.texts.error(result.warning) });
      }
    } catch (error) {
      this.priorityError.set(this.texts.error(errorKey(error)));
      await this.reloadAfterFailure();
    } finally {
      this.working.set('');
    }
  }

  protected async saveTags(): Promise<void> {
    const data = this.context();
    if (!data || this.working()) return;
    this.tagsError.set('');
    this.working.set('tags');
    try {
      await this.kanban.saveTags(data.card.number, [...this.selectedTags()]);
      await this.refreshAfterChange();
      this.changed.emit();
      this.notices.show({ variant: 'exito', text: this.t().tagsChanged });
    } catch (error) {
      this.tagsError.set(this.texts.error(errorKey(error)));
      await this.reloadAfterFailure();
    } finally {
      this.working.set('');
    }
  }

  protected async addObserver(person: KanbanWatcher): Promise<void> {
    const data = this.context();
    if (!data || this.working()) return;
    this.observersError.set('');
    this.working.set('observer');
    try {
      await this.kanban.addObserver(data.card.number, person.id);
      await this.refreshAfterChange();
      this.notices.show({ variant: 'exito', text: this.t().observerAdded });
    } catch (error) {
      this.observersError.set(this.texts.error(errorKey(error)));
      await this.reloadAfterFailure();
    } finally {
      this.working.set('');
    }
  }

  protected async removeObserver(person: KanbanWatcher): Promise<void> {
    const data = this.context();
    if (!data || this.working()) return;
    this.observersError.set('');
    this.working.set('observer');
    try {
      await this.kanban.removeObserver(data.card.number, person.id);
      await this.refreshAfterChange();
      this.notices.show({ variant: 'exito', text: this.t().observerRemoved });
    } catch (error) {
      this.observersError.set(this.texts.error(errorKey(error)));
      await this.reloadAfterFailure();
    } finally {
      this.working.set('');
    }
  }

  protected retry(): void {
    void this.loadContext(true);
  }

  protected removeObserverLabel(person: KanbanWatcher): string {
    return this.t().removeObserver + ': ' + this.fullName(person);
  }

  protected addObserverLabel(person: KanbanWatcher): string {
    return this.t().addObserver + ': ' + this.fullName(person);
  }

  private async loadContext(showLoading: boolean): Promise<void> {
    const card = this.card();
    if (!card) return;
    if (showLoading) this.loading.set(true);
    this.actionsError.set('');
    try {
      const context = await this.kanban.quickActions(card.number);
      if (!this.open() || this.loadedNumber !== card.number) return;
      this.context.set(context);
      this.assigneeId.set(context.card.assignee ? String(context.card.assignee.id) : '');
      this.priority.set(context.card.priority);
      this.selectedTags.set([...context.card.tags]);
      this.searchingPerson.set('');
    } catch (error) {
      this.actionsError.set(this.texts.error(errorKey(error)));
    } finally {
      if (showLoading) this.loading.set(false);
    }
  }

  private async refreshAfterChange(): Promise<void> {
    await this.loadContext(false);
  }

  private async reloadAfterFailure(): Promise<void> {
    await this.loadContext(false);
    this.changed.emit();
  }

  private clearErrors(): void {
    this.assignmentError.set('');
    this.priorityError.set('');
    this.tagsError.set('');
    this.observersError.set('');
  }
}
