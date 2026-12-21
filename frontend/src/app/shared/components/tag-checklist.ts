import { Component, computed, input, model, signal } from '@angular/core';

import { Field } from './field';

/** A selectable tag with the number of tickets that carry it. */
export interface TagOption {
  readonly tag: string;
  readonly tickets: number;
}

export interface TagChecklistLabels {
  readonly search: string;
  readonly total: string;
  readonly noTickets: string;
  readonly noMatches: string;
}

/**
 * The searchable checkbox list shared by the ticket tags modal and the Kanban quick actions.
 *
 * It does not fetch the catalog and does not save: the caller owns both operations. The selected
 * list is a model so the caller controls what is sent when its Save button is pressed.
 */
@Component({
  selector: 'app-tag-checklist',
  imports: [Field],
  templateUrl: './tag-checklist.html',
})
export class TagChecklist {
  readonly idPrefix = input.required<string>();
  readonly labels = input.required<TagChecklistLabels>();
  readonly catalog = input<readonly TagOption[]>([]);
  readonly selected = model<readonly string[]>([]);

  protected readonly searching = signal('');
  protected readonly filtered = computed<readonly TagOption[]>(() => {
    const text = this.searching().trim().toLowerCase();
    if (!text) return this.catalog();

    return this.catalog().filter((label) => label.tag.toLowerCase().includes(text));
  });

  protected isSelected(tag: string): boolean {
    return this.selected().includes(tag);
  }

  protected toggle(tag: string, marked: boolean): void {
    this.selected.update((current) => {
      const next = new Set(current);
      if (marked) next.add(tag);
      else next.delete(tag);
      return [...next];
    });
  }
}
