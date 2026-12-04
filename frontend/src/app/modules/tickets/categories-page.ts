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
import { interpolate } from './tags';
import { TicketsService, type Category, type Subcategory, type Tag } from './tickets.service';

/** The three things the screen can retire, each with what the confirmation needs. */
type PendingRemoval =
  | { readonly kind: 'category'; readonly category: Category }
  | { readonly kind: 'subcategory'; readonly subcategory: Subcategory }
  | { readonly kind: 'tag'; readonly tag: Tag };

/**
 * **Categories, subcategories and tags**: the classification catalog of every ticket.
 *
 * It is a `tickets` screen and **not a Settings section** (decision 64): they are ticket data,
 * and a frontend module only talks to its own API (`docs/architecture.md`, section 4).
 *
 * The tags live in the same screen: the global catalog at the top and, under each development
 * category, the tags that are only offered when that category is the ticket's. Retiring a
 * category, a subcategory or a tag asks first.
 *
 * - **Support and the Administrator** create and rename categories, subcategories and tags.
 * - **Only the Administrator** retires them, or puts categories and subcategories back (decision 64).
 * - **Retiring a category or a subcategory is deactivating** (decision 66): it stops being offered
 *   when creating, and the tickets that have it keep it.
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
  protected readonly globalTags = signal<readonly Tag[]>([]);
  protected readonly tagsByCategory = signal<Record<number, readonly Tag[]>>({});
  protected readonly loading = signal(true);
  protected readonly working = signal(false);
  protected readonly message = signal<ScreenMessage | null>(null);

  /** Creating a category is a dialog, like the one for an account. */
  protected readonly showingCreation = signal(false);
  protected readonly newDevelopment = signal(false);
  protected readonly nameNew = signal('');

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

  /** Creating a tag opens the same dialog for the global catalog or for a category. */
  protected readonly creatingTag = signal<
    { readonly kind: 'global' } | { readonly kind: 'category'; readonly category: Category } | null
  >(null);
  protected readonly tagNameNew = signal('');
  protected readonly tagDevelopmentNew = signal(false);

  /** Renaming a tag is done in its row, with its development mark. */
  protected readonly editingTag = signal<number | null>(null);
  protected readonly tagNameEdited = signal('');
  protected readonly tagDevelopmentEdited = signal(false);

  /** The entry waiting for confirmation to be retired. */
  protected readonly removal = signal<PendingRemoval | null>(null);

  /** Whether the viewer is an Administrator: that is the only one who retires and puts back. */
  protected readonly isAdministrator = this.session.isAdministrator;

  private readonly toast = inject(ToastService);

  ngOnInit(): void {
    void this.load();
  }

  protected ticketsCount(count: number): string {
    return countLabel(count, this.t().tickets.ticketSingular, this.t().tickets.total);
  }

  protected tagsOf(categoryId: number): readonly Tag[] {
    return this.tagsByCategory()[categoryId] ?? [];
  }

  protected newTagCategoryName(): string {
    const context = this.creatingTag();
    return context?.kind === 'category' ? context.category.name : '';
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
    if (action === 'state') {
      if (category.active) {
        this.askToRemoveCategory(category);
      } else {
        void this.reactivate(category);
      }
    }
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
    if (action === 'state') {
      if (subcategory.active) {
        this.askToRemoveSubcategory(subcategory);
      } else {
        void this.reactivateSubcategory(subcategory);
      }
    }
  }

  protected tagActions(): readonly ActionMenuItem[] {
    return [
      { id: 'rename', label: this.t().tags.edit, disabled: this.working() },
      { id: 'remove', label: this.t().tags.delete, danger: true, disabled: this.working() },
    ];
  }

  protected runTagAction(tag: Tag, action: string): void {
    if (action === 'rename') this.startEditTag(tag);
    if (action === 'remove') this.askToRemoveTag(tag);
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

  // ------------------------------------------------------------------ tags

  protected openCreationOfGlobalTag(): void {
    this.message.set(null);
    this.tagNameNew.set('');
    this.tagDevelopmentNew.set(false);
    this.creatingTag.set({ kind: 'global' });
  }

  protected openCreationOfCategoryTag(category: Category): void {
    this.message.set(null);
    this.tagNameNew.set('');
    this.tagDevelopmentNew.set(false);
    this.creatingTag.set({ kind: 'category', category });
  }

  protected closeCreationOfTag(): void {
    this.creatingTag.set(null);
  }

  protected async createTheTag(): Promise<void> {
    const context = this.creatingTag();
    const name = this.tagNameNew().trim();
    if (!context) {
      return;
    }
    if (!name) {
      this.message.set({ variant: 'error', text: this.texts.error('tickets.tag.required') });
      return;
    }

    await this.act(async () => {
      if (context.kind === 'global') {
        await this.tickets.createLabel(name, this.tagDevelopmentNew());
      } else {
        await this.tickets.createCategoryLabel(
          context.category.id,
          name,
          this.tagDevelopmentNew(),
        );
      }
      this.creatingTag.set(null);
      await this.load();
      return { variant: 'exito', text: this.t().tags.created };
    });
  }

  protected startEditTag(tag: Tag): void {
    this.message.set(null);
    this.editingTag.set(tag.id ?? null);
    this.tagNameEdited.set(tag.tag);
    this.tagDevelopmentEdited.set(tag.developmentOnly ?? false);
  }

  protected cancelEditTag(): void {
    this.editingTag.set(null);
  }

  protected async saveEditTag(tag: Tag): Promise<void> {
    if (tag.id === undefined) {
      return;
    }

    await this.act(async () => {
      await this.tickets.renameLabel(tag.id!, this.tagNameEdited(), this.tagDevelopmentEdited());
      this.editingTag.set(null);
      await this.load();
      return { variant: 'exito', text: this.t().tags.updated };
    });
  }

  // ------------------------------------------------------------------ retiring, with confirmation

  protected askToRemoveCategory(category: Category): void {
    this.message.set(null);
    this.removal.set({ kind: 'category', category });
  }

  protected askToRemoveSubcategory(subcategory: Subcategory): void {
    this.message.set(null);
    this.removal.set({ kind: 'subcategory', subcategory });
  }

  protected askToRemoveTag(tag: Tag): void {
    this.message.set(null);
    this.removal.set({ kind: 'tag', tag });
  }

  protected cancelRemoval(): void {
    this.removal.set(null);
  }

  protected removalTitle(): string {
    const pending = this.removal();
    if (!pending) {
      return '';
    }
    if (pending.kind === 'category') {
      return interpolate(this.t().tickets.retirarCategoriaPregunta, {
        nombre: pending.category.name,
      });
    }
    if (pending.kind === 'subcategory') {
      return interpolate(this.t().tickets.retirarSubcategoriaPregunta, {
        nombre: pending.subcategory.name,
      });
    }
    return interpolate(this.t().tickets.retirarEtiquetaPregunta, { nombre: pending.tag.tag });
  }

  protected removalConsequence(): string {
    const pending = this.removal();
    if (!pending) {
      return '';
    }
    if (pending.kind === 'category') {
      return this.t().tickets.retirarCategoriaConsecuencia;
    }
    if (pending.kind === 'subcategory') {
      return this.t().tickets.retirarSubcategoriaConsecuencia;
    }
    return interpolate(this.t().tickets.retirarEtiquetaConsecuencia, {
      n: String(pending.tag.tickets),
    });
  }

  protected async confirmRemoval(): Promise<void> {
    const pending = this.removal();
    if (!pending) {
      return;
    }
    this.removal.set(null);

    await this.act(async () => {
      if (pending.kind === 'category') {
        await this.tickets.changeStateOfCategory(pending.category.id, false);
      } else if (pending.kind === 'subcategory') {
        await this.tickets.changeStateOfSubcategory(pending.subcategory.id, false);
      } else {
        await this.tickets.removeLabel(pending.tag.id!);
      }
      await this.load();
      return {
        variant: 'exito',
        text:
          pending.kind === 'category'
            ? this.t().tickets.categoriaRetiradaAviso
            : pending.kind === 'subcategory'
              ? this.t().tickets.subcategoriaRetiradaAviso
              : this.t().tags.deleted,
      };
    });
  }

  protected async reactivateSubcategory(subcategory: Subcategory): Promise<void> {
    await this.act(async () => {
      await this.tickets.changeStateOfSubcategory(subcategory.id, true);
      await this.load();
      return { variant: 'exito', text: this.t().tickets.subcategoriaReactivadaAviso };
    });
  }

  protected async reactivate(category: Category): Promise<void> {
    await this.act(async () => {
      await this.tickets.changeStateOfCategory(category.id, true);
      await this.load();
      return { variant: 'exito', text: this.t().tickets.categoriaReactivadaAviso };
    });
  }

  // ------------------------------------------------------------------ the dirty work

  /** Fetches the catalog, the global tags and the tags of each development category. */
  private async load(): Promise<void> {
    try {
      const [catalog, global] = await Promise.all([
        this.tickets.categories(),
        this.tickets.labels('', true),
      ]);

      const development = catalog.categories.filter((category) => category.developmentOnly);
      const perCategory = await Promise.all(
        development.map(async (category) => {
          const tags = await this.tickets.categoryTags(category.id);
          return [category.id, tags.tags] as const;
        }),
      );

      this.categories.set(catalog.categories);
      this.globalTags.set(global.tags);
      this.tagsByCategory.set(Object.fromEntries(perCategory) as Record<number, readonly Tag[]>);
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
