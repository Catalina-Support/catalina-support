import { Component, computed, effect, inject, input, output, signal } from '@angular/core';

import { TranslationService } from '../../core/i18n/translation.service';
import { Notice } from '../../shared/components/notice';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import { Dialog } from '../../shared/components/dialog';
import { errorKey } from '../../shared/errors';
import { TicketsService, type Tag } from './tickets.service';
import { SystemsService } from '../../shared/services/systems.service';

/**
 * The modal opened by the record's tags button (decision 82 of `docs/modules/tickets.md`).
 *
 * **Before, tagging was done with a field and its suggestions**, and every add and every remove was saved
 * immediately (decision 74). With the whole catalog that was awkward —the ten most used had to be fetched and
 * a newly created one did not show up—, so now tagging is done at once: **the whole catalog** is requested with
 * how many tickets each one carries (`this.tickets.etiquetas('', true)`, decision 68-quinquies), it is
 * **filtered by name** while typing, **several at a time** are checked and unchecked —those the
 * ticket already carries come checked— and **"Save" sends the whole list in a single `PATCH`** (the backend
 * replaces the ticket's with whatever arrives). "Cancel" changes nothing.
 *
 * **The `PATCH` is not done here**: the record does it with its `editar`, which is what already knows how to show the
 * result and the error where it is announced. This component only collects what has to be saved.
 *
 * The window is the project's (`app-dialog`, a native `<dialog>`): it traps focus, closes with
 * Escape and with its ✕. The search box is `app-field` —with its real label— and each checkbox carries the
 * name of its tag, so searching, checking and saving can be done **without a mouse**.
 */
@Component({
  selector: 'app-tags-modal',
  imports: [Notice, Button, Field, Dialog],
  templateUrl: './tags-modal.html',
})
export class ModalLabels {
  /** System of the Development ticket: its tags are its own, not the global ones. */
  readonly systemId = input<number | null>(null);

  /** Whether it is shown. When set to true, the whole catalog is fetched. */
  readonly open = input(false);
  /** The ticket number, which is only used to avoid repeating identifiers on the page. */
  readonly number = input.required<string>();
  /** The tags the ticket carries right now: they are the ones that come checked. */
  readonly labels = input<readonly string[]>([]);
  /** While the `PATCH` is on its way: the save button says so and it cannot be sent twice. */
  readonly working = input(false);

  /** It has been closed without saving (Cancel, Escape or the ✕). */
  readonly closed = output<void>();
  /** What has to be saved: the whole list of checked tags. */
  readonly save = output<readonly string[]>();

  private readonly tickets = inject(TicketsService);
  private readonly systems = inject(SystemsService);
  private readonly texts = inject(TranslationService);

  /** The whole catalog, as the API returns it: each tag with its ticket count. */
  protected readonly catalog = signal<readonly Tag[]>([]);
  /** What is written in the search box: it filters by name, without going to the server. */
  protected readonly searching = signal('');
  /** The ones checked right now, which is what is sent when saving. */
  protected readonly marked = signal<ReadonlySet<string>>(new Set());
  protected readonly loading = signal(false);
  protected readonly error = signal('');

  /** Avoids requesting the catalog again on every cycle: it is only requested when opening. */
  private wasOpen = false;

  constructor() {
    effect(() => {
      const open = this.open();

      if (open && !this.wasOpen) {
        this.wasOpen = true;
        void this.fetchTheCatalog();
      } else if (!open) {
        this.wasOpen = false;
      }
    });
  }

  protected t() {
    return this.texts.texts();
  }

  /** The catalog filtered **by name** with what is written. Empty, it is shown whole. */
  protected readonly filtered = computed<readonly Tag[]>(() => {
    const text = this.searching().trim().toLowerCase();
    if (!text) {
      return this.catalog();
    }

    return this.catalog().filter((label) => label.tag.toLowerCase().includes(text));
  });

  /** Checks or unchecks a tag: several can be touched before saving. */
  protected toggle(tag: string, marked: boolean): void {
    this.marked.update((current) => {
      const copy = new Set(current);
      if (marked) {
        copy.add(tag);
      } else {
        copy.delete(tag);
      }

      return copy;
    });
  }

  /** Sends the whole list of checked ones: the record saves it in a single `PATCH`. */
  protected saveTheMarked(): void {
    this.save.emit([...this.marked()]);
  }

  protected close(): void {
    this.closed.emit();
  }

  private async fetchTheCatalog(): Promise<void> {
    this.searching.set('');
    this.error.set('');
    this.loading.set(true);
    // Those the ticket already carries come checked: what is sent when saving is what remains.
    this.marked.set(new Set(this.labels()));

    try {
      const system = this.systemId();
      let labels: Tag[];
      if (system) {
        const [ofSystem, global] = await Promise.all([
          this.systems.labelsOfSystem(system),
          this.systems.labelsGlobalDevelopment(),
        ]);
        const byName = new Map<string, Tag>();
        for (const label of [...global.tags, ...ofSystem.tags]) {
          byName.set(label.name, { tag: label.name, tickets: label.tickets ?? 0 });
        }
        labels = [...byName.values()];
      } else {
        labels = (await this.tickets.labels('', true)).tags.slice();
      }
      this.catalog.set(this.withTheThatCarriesTheTicket(labels));
    } catch (error) {
      this.error.set(this.texts.error(errorKey(error)));
    } finally {
      this.loading.set(false);
    }
  }

  /**
   * The whole catalog **plus the ticket's tags that are not in it**.
   *
   * The backend replaces the ticket's tags with whatever arrives, so one that the ticket carries and
   * the catalog does not show —it should not happen: a ticket does not carry a tag that does not exist— would be
   * lost when saving. It is added to the list, without a count, so that it comes checked and can be kept.
   */
  private withTheThatCarriesTheTicket(catalog: readonly Tag[]): readonly Tag[] {
    const views = new Set(catalog.map((label) => label.tag));
    const thatMissing = this.labels()
      .filter((tag) => !views.has(tag))
      .map((tag) => ({ tag, tickets: 0 }));

    return thatMissing.length ? [...catalog, ...thatMissing] : catalog;
  }
}
