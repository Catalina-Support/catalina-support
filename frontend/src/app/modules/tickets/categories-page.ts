import { Component, OnInit, inject, signal } from '@angular/core';

import { TranslationService } from '../../core/i18n/translation.service';
import { SessionService } from '../../core/services/session.service';
import { Notice, type ScreenMessage } from '../../shared/components/notice';
import { ToastService } from '../../shared/components/toast';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import { Dialog } from '../../shared/components/dialog';
import { Card } from '../../shared/components/card';
import { ActionMenu, type ActionMenuItem } from '../../shared/components/action-menu';
import { errorKey } from '../../shared/errors';
import { countLabel } from '../../shared/plural';
import { LIMIT_OF_LABEL, interpolate, normalizeToWrite, normalizeLabel } from './tags';
import { TicketsService, type Category, type Tag, type Subcategory } from './tickets.service';

/**
 * **Categories and tags**: the catalog with which each ticket is classified.
 *
 * It is a `tickets` screen and **not a Settings section** (decision 64): they are ticket data,
 * and a frontend module only talks to its own API (`docs/architecture.md`, section 4).
 *
 * **Two halves with the same weight** (decision 72): categories and tags, each with its
 * card, its description, its ticket count and its buttons. Before, tags were a read-only
 * list and that is where the ability to maintain them was missed.
 *
 * - **Support and the Administrator** create and rename, in both halves.
 * - **Only the Administrator** retires a category or puts it back (decision 64) and **retires a
 *   tag** (decision 73): the button is not shown to Support, because the interface does not offer what
 *   cannot be done.
 * - **Retiring a category is deactivating it** (decision 66): it stops being offered when creating, and tickets
 *   that have it keep it. **Retiring a tag is removing it from its tickets**, and that is why it
 *   **asks first** how many are affected (decision 72).
 *
 * **A tag's key is its name**, not an identifier: to rename and retire, the `tag`
 * being viewed is sent, and the service encodes it in the route. That is why the `@for` `track` and the
 * field identifiers come from the `tag` itself.
 */
@Component({
  selector: 'app-categories-page',
  imports: [Notice, Button, Field, Dialog, Card, ActionMenu],
  templateUrl: './categories-page.html',
})
export class CategoriesPage implements OnInit {
  private readonly tickets = inject(TicketsService);
  private readonly texts = inject(TranslationService);
  private readonly session = inject(SessionService);

  protected readonly categories = signal<readonly Category[]>([]);
  protected readonly labels = signal<readonly Tag[]>([]);
  protected readonly loading = signal(true);
  protected readonly working = signal(false);
  protected readonly message = signal<ScreenMessage | null>(null);

  /** Creating a category is a dialog, like the one for an account. */
  protected readonly showingCreation = signal(false);
  protected readonly newDevelopment = signal(false);
  protected readonly nameNew = signal('');

  /** Creating a tag is the same dialog, with a single field: its name. */
  protected readonly showingCreationOfLabel = signal(false);
  protected readonly labelNew = signal('');

  /** Creating a subcategory hangs from a category; the dialog carries its name. */
  protected readonly showingCreationOfSubcategory = signal(false);
  protected readonly categoryOfTheNewSubcategory = signal<Category | null>(null);
  protected readonly nameNewSubcategory = signal('');

  /** Renaming a subcategory is done in its row, like the category's. */
  protected readonly renamingSubcategory = signal<number | null>(null);
  protected readonly nameEditedOfSubcategory = signal('');

  /** Renaming is done in the row, where the category is. */
  protected readonly renaming = signal<number | null>(null);
  protected readonly nameEdited = signal('');

  /** Renaming a tag too, but its key is the name being viewed. */
  protected readonly renamingLabel = signal<string | null>(null);
  protected readonly nameEditedOfLabel = signal('');

  /** The tag waiting for confirmation to be retired: retiring it touches all its tickets. */
  protected readonly removingLabel = signal<Tag | null>(null);

  /** A tag's limit, for the field's `maxlength`. The backend checks it too. */
  protected readonly limitOfLabel = LIMIT_OF_LABEL;

  /** Whether the viewer is an Administrator: that is the only one who retires and puts back. */
  protected readonly isAdministrator = this.session.isAdministrator;

  private readonly toast = inject(ToastService);

  ngOnInit(): void {
    void this.load();
  }

  protected ticketsCount(count: number): string {
    return countLabel(count, this.t().tickets.ticketSingular, this.t().tickets.total);
  }

  protected tagsCount(count: number): string {
    return countLabel(count, this.t().tickets.tagSingular, this.t().tickets.etiquetas);
  }

  protected categoryActions(category: Category): readonly ActionMenuItem[] {
    return [
      { id: 'rename', label: this.t().tickets.renombrarCategoria, disabled: this.working() },
      {
        id: 'state',
        label: category.active
          ? this.t().tickets.retirarCategoria
          : this.t().tickets.reactivarCategoria,
        danger: category.active,
        disabled: this.working(),
      },
    ];
  }

  protected runCategoryAction(category: Category, action: string): void {
    if (action === 'rename') this.startRenamed(category);
    if (action === 'state')
      void (category.active ? this.remove(category) : this.reactivate(category));
  }

  protected subcategoryActions(subcategory: Subcategory): readonly ActionMenuItem[] {
    return [
      { id: 'rename', label: this.t().tickets.renombrarSubcategoria, disabled: this.working() },
      {
        id: 'state',
        label: subcategory.active
          ? this.t().tickets.retirarSubcategoria
          : this.t().tickets.reactivarSubcategoria,
        danger: subcategory.active,
        disabled: this.working(),
      },
    ];
  }

  protected runSubcategoryAction(subcategory: Subcategory, action: string): void {
    if (action === 'rename') this.startRenamedOfSubcategory(subcategory);
    if (action === 'state')
      void (subcategory.active
        ? this.removeSubcategory(subcategory)
        : this.reactivateSubcategory(subcategory));
  }

  protected labelActions(): readonly ActionMenuItem[] {
    return [
      { id: 'rename', label: this.t().tickets.renombrarEtiqueta, disabled: this.working() },
      {
        id: 'remove',
        label: this.t().tickets.retirarEtiqueta,
        danger: true,
        disabled: this.working(),
      },
    ];
  }

  protected runLabelAction(label: Tag, action: string): void {
    if (action === 'rename') this.startRenamedOfLabel(label);
    if (action === 'remove') this.openRemovalOfLabel(label);
  }

  protected t() {
    return this.texts.texts();
  }

  // ------------------------------------------------------------------ creating a category

  protected openCreation(): void {
    this.message.set(null);
    this.nameNew.set('');
    this.showingCreation.set(true);
  }

  protected closeCreation(): void {
    this.showingCreation.set(false);
  }

  protected async create(): Promise<void> {
    const name = this.nameNew().trim();
    if (!name) {
      this.message.set({
        variant: 'error',
        text: this.texts.error('tickets.category.name.required'),
      });
      return;
    }

    await this.act(async () => {
      await this.tickets.createCategory(name, this.newDevelopment());
      this.showingCreation.set(false);
      await this.load();
      return { variant: 'exito', text: this.t().tickets.categoriaCreada };
    });
  }

  // ------------------------------------------------------------------ creating a subcategory

  protected openCreationOfSubcategory(category: Category): void {
    this.message.set(null);
    this.categoryOfTheNewSubcategory.set(category);
    this.nameNewSubcategory.set('');
    this.showingCreationOfSubcategory.set(true);
  }

  protected closeCreationOfSubcategory(): void {
    this.showingCreationOfSubcategory.set(false);
  }

  protected async createTheSubcategory(): Promise<void> {
    const category = this.categoryOfTheNewSubcategory();
    const name = this.nameNewSubcategory().trim();
    if (!category) {
      return;
    }
    if (!name) {
      this.message.set({
        variant: 'error',
        text: this.texts.error('tickets.subcategory.name.required'),
      });
      return;
    }

    await this.act(async () => {
      await this.tickets.createSubcategory(category.id, name);
      this.showingCreationOfSubcategory.set(false);
      await this.load();
      return { variant: 'exito', text: this.t().tickets.subcategoriaCreada };
    });
  }

  // ------------------------------------------------------------------ renaming a subcategory

  protected startRenamedOfSubcategory(subcategory: Subcategory): void {
    this.message.set(null);
    this.renamingSubcategory.set(subcategory.id);
    this.nameEditedOfSubcategory.set(subcategory.name);
  }

  protected cancelRenamedOfSubcategory(): void {
    this.renamingSubcategory.set(null);
  }

  protected async saveNameOfSubcategory(subcategory: Subcategory): Promise<void> {
    const name = this.nameEditedOfSubcategory().trim();
    if (!name) {
      this.message.set({
        variant: 'error',
        text: this.texts.error('tickets.subcategory.name.required'),
      });
      return;
    }

    await this.act(async () => {
      await this.tickets.renameSubcategory(subcategory.id, name);
      this.renamingSubcategory.set(null);
      await this.load();
      return { variant: 'exito', text: this.t().tickets.subcategoriaRenombrada };
    });
  }

  // ------------------------------------------------------------------ retiring and putting back subcategories

  protected async removeSubcategory(subcategory: Subcategory): Promise<void> {
    await this.act(async () => {
      await this.tickets.changeStateOfSubcategory(subcategory.id, false);
      await this.load();
      return { variant: 'exito', text: this.t().tickets.subcategoriaRetiradaAviso };
    });
  }

  protected async reactivateSubcategory(subcategory: Subcategory): Promise<void> {
    await this.act(async () => {
      await this.tickets.changeStateOfSubcategory(subcategory.id, true);
      await this.load();
      return { variant: 'exito', text: this.t().tickets.subcategoriaReactivadaAviso };
    });
  }

  // ------------------------------------------------------------------ creating a tag

  protected openCreationOfLabel(): void {
    this.message.set(null);
    this.labelNew.set('');
    this.showingCreationOfLabel.set(true);
  }

  protected closeCreationOfLabel(): void {
    this.showingCreationOfLabel.set(false);
  }

  /**
   * It is normalized **while typing**, as in ticket creation, so that whoever writes sees
   * what it will become. The rule is not repeated: it lives in `normalizarAlEscribir` (`etiquetas.ts`).
   */
  protected toWriteLabel(value: string): void {
    this.labelNew.set(normalizeToWrite(value));
  }

  protected async createTheLabel(): Promise<void> {
    // The final form is given by `normalizarEtiqueta` when sending it: the field shows the trailing hyphen
    // while typing, and here it is trimmed (docs/modules/tickets.md, decision 68).
    const tag = normalizeLabel(this.labelNew());
    if (!tag) {
      this.message.set({ variant: 'error', text: this.texts.error('tickets.tag.required') });
      return;
    }

    await this.act(async () => {
      await this.tickets.createLabel(tag);
      this.showingCreationOfLabel.set(false);
      await this.load();
      return { variant: 'exito', text: this.t().tickets.etiquetaCreada };
    });
  }

  // ------------------------------------------------------------------ renaming a category

  protected startRenamed(category: Category): void {
    this.message.set(null);
    this.renaming.set(category.id);
    this.nameEdited.set(category.name);
  }

  protected cancelRenamed(): void {
    this.renaming.set(null);
  }

  protected async saveName(category: Category): Promise<void> {
    const name = this.nameEdited().trim();
    if (!name) {
      this.message.set({
        variant: 'error',
        text: this.texts.error('tickets.category.name.required'),
      });
      return;
    }

    await this.act(async () => {
      await this.tickets.renameCategory(category.id, name);
      this.renaming.set(null);
      await this.load();
      return { variant: 'exito', text: this.t().tickets.categoriaRenombrada };
    });
  }

  // ------------------------------------------------------------------ renaming a tag

  protected startRenamedOfLabel(label: Tag): void {
    this.message.set(null);
    this.renamingLabel.set(label.tag);
    this.nameEditedOfLabel.set(label.tag);
  }

  protected cancelRenamedOfLabel(): void {
    this.renamingLabel.set(null);
  }

  protected async saveNameOfLabel(label: Tag): Promise<void> {
    const tag = normalizeLabel(this.nameEditedOfLabel());
    if (!tag) {
      this.message.set({ variant: 'error', text: this.texts.error('tickets.tag.required') });
      return;
    }

    await this.act(async () => {
      // The change applies to **all tickets that carry it** (decision 72): that is why the
      // tag being viewed is sent and not a row identifier.
      await this.tickets.renameLabel(label.id!, tag);
      this.renamingLabel.set(null);
      await this.load();
      return { variant: 'exito', text: this.t().tickets.etiquetaRenombrada };
    });
  }

  // ------------------------------------------------------------------ retiring and putting back

  protected async remove(category: Category): Promise<void> {
    await this.act(async () => {
      await this.tickets.changeStateOfCategory(category.id, false);
      await this.load();
      return { variant: 'exito', text: this.t().tickets.categoriaRetiradaAviso };
    });
  }

  protected async reactivate(category: Category): Promise<void> {
    await this.act(async () => {
      await this.tickets.changeStateOfCategory(category.id, true);
      await this.load();
      return { variant: 'exito', text: this.t().tickets.categoriaReactivadaAviso };
    });
  }

  // ------------------------------------------------------------------ retiring a tag

  protected openRemovalOfLabel(label: Tag): void {
    this.message.set(null);
    this.removingLabel.set(label);
  }

  protected closeRemovalOfLabel(): void {
    this.removingLabel.set(null);
  }

  /**
   * The notice shown before retiring: it says **how many tickets are affected**, because removing it
   * removes it from all of them (decision 72). It is the same piece the detail uses when closing a ticket.
   */
  protected noticeOfRemovalOfLabel(): string {
    const label = this.removingLabel();
    if (!label) {
      return '';
    }

    return interpolate(this.t().tickets.avisoDeRetiradaDeEtiqueta, {
      label: label.tag,
      n: String(label.tickets),
    });
  }

  protected async removeTheLabel(): Promise<void> {
    const label = this.removingLabel();
    if (!label) {
      return;
    }

    await this.act(async () => {
      await this.tickets.removeLabel(label.id!);
      this.removingLabel.set(null);
      await this.load();
      return { variant: 'exito', text: this.t().tickets.etiquetaRetirada };
    });
  }

  // ------------------------------------------------------------------ the dirty work

  /** Fetches the catalog and the tags. It is what is requested again after each change. */
  private async load(): Promise<void> {
    try {
      // **The whole tag catalog**, not the ten most used: here they are maintained, and a newly
      // created one that carries no ticket has to be seen.
      const [catalog, used] = await Promise.all([
        this.tickets.categories(),
        this.tickets.labels('', true),
      ]);

      this.categories.set(catalog.categories);
      this.labels.set(used.tags);
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.loading.set(false);
    }
  }

  /** Does an action and leaves the screen informed of what happened, good or bad. */
  private async act(action: () => Promise<ScreenMessage>): Promise<void> {
    this.working.set(true);
    this.toast.close();

    try {
      this.toast.show(await action());
    } catch (error) {
      this.toast.show({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }
}
