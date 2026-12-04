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
import { TicketsService, type Category, type Subcategory } from './tickets.service';

/**
 * **Categories and subcategories**: the classification catalog of every ticket.
 *
 * It is a `tickets` screen and **not a Settings section** (decision 64): they are ticket data,
 * and a frontend module only talks to its own API (`docs/architecture.md`, section 4).
 *
 * **Tags are no longer maintained here**: they live in the `tags` module, which manages the global
 * catalog and the tags of each development category.
 *
 * - **Support and the Administrator** create and rename categories and subcategories.
 * - **Only the Administrator** retires a category or a subcategory, or puts it back (decision 64).
 * - **Retiring is deactivating** (decision 66): it stops being offered when creating, and the
 *   tickets that have it keep it.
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

  /** Whether the viewer is an Administrator: that is the only one who retires and puts back. */
  protected readonly isAdministrator = this.session.isAdministrator;

  private readonly toast = inject(ToastService);

  ngOnInit(): void {
    void this.load();
  }

  protected ticketsCount(count: number): string {
    return countLabel(count, this.t().tickets.ticketSingular, this.t().tickets.total);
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

  // ------------------------------------------------------------------ the dirty work

  /** Fetches the catalog. It is what is requested again after each change. */
  private async load(): Promise<void> {
    try {
      const catalog = await this.tickets.categories();

      this.categories.set(catalog.categories);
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
