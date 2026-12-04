import { Component, OnInit, inject, signal } from '@angular/core';

import { TranslationService } from '../../core/i18n/translation.service';
import { Notice, type ScreenMessage } from '../../shared/components/notice';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import { Card } from '../../shared/components/card';
import { errorKey } from '../../shared/errors';
import { TicketsService, type Category, type Tag } from './tickets.service';

/**
 * **Tags**: the global catalog and the tags of each development category.
 *
 * A tag may be marked as development: main Incident tickets ignore it, while Development tickets
 * and internal work may use it. Category tags are only offered when that category is the ticket's.
 */
@Component({
  selector: 'app-tags-page',
  imports: [Notice, Button, Field, Card],
  templateUrl: './tags-page.html',
})
export class TagsPage implements OnInit {
  private readonly tickets = inject(TicketsService);
  private readonly texts = inject(TranslationService);

  protected readonly globalTags = signal<readonly Tag[]>([]);
  protected readonly categories = signal<readonly Category[]>([]);
  protected readonly selected = signal<number | null>(null);
  protected readonly categoryTags = signal<readonly Tag[]>([]);
  protected readonly loading = signal(true);
  protected readonly working = signal(false);

  protected readonly newGlobal = signal('');
  protected readonly newGlobalDevelopment = signal(false);
  protected readonly newCategoryTag = signal('');
  protected readonly newCategoryDevelopment = signal(false);

  protected readonly editing = signal<number | null>(null);
  protected readonly editName = signal('');
  protected readonly editDevelopment = signal(false);

  protected readonly message = signal<ScreenMessage | null>(null);

  ngOnInit(): void {
    void this.load();
  }

  protected t() {
    return this.texts.texts();
  }

  protected async load(): Promise<void> {
    this.loading.set(true);
    try {
      const [global, categories] = await Promise.all([
        this.tickets.labels('', true),
        this.tickets.categories(),
      ]);
      this.globalTags.set(global.tags);
      this.categories.set(categories.categories.filter((category) => category.developmentOnly));
      if (this.selected() !== null) {
        await this.loadCategoryTags(this.selected()!);
      }
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.loading.set(false);
    }
  }

  protected async loadCategoryTags(categoryId: number): Promise<void> {
    const response = await this.tickets.categoryTags(categoryId);
    this.categoryTags.set(response.tags);
  }

  protected async selectCategory(value: string): Promise<void> {
    const id = value ? Number(value) : null;
    this.selected.set(id);
    this.categoryTags.set([]);
    if (id !== null) {
      try {
        await this.loadCategoryTags(id);
      } catch (error) {
        this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
      }
    }
  }

  protected async createGlobal(): Promise<void> {
    await this.run(async () => {
      await this.tickets.createLabel(this.newGlobal(), this.newGlobalDevelopment());
      this.newGlobal.set('');
      this.newGlobalDevelopment.set(false);
      await this.load();
      this.message.set({ variant: 'exito', text: this.t().tags.created });
    });
  }

  protected async createCategoryTag(): Promise<void> {
    const category = this.selected();
    if (category === null) {
      return;
    }
    await this.run(async () => {
      await this.tickets.createCategoryLabel(category, this.newCategoryTag(), this.newCategoryDevelopment());
      this.newCategoryTag.set('');
      this.newCategoryDevelopment.set(false);
      await this.loadCategoryTags(category);
      this.message.set({ variant: 'exito', text: this.t().tags.created });
    });
  }

  protected startEdit(tag: Tag): void {
    this.editing.set(tag.id ?? null);
    this.editName.set(tag.tag);
    this.editDevelopment.set(tag.developmentOnly ?? false);
  }

  protected cancelEdit(): void {
    this.editing.set(null);
  }

  protected async saveEdit(tag: Tag): Promise<void> {
    if (tag.id === undefined) {
      return;
    }
    await this.run(async () => {
      await this.tickets.renameLabel(tag.id!, this.editName(), this.editDevelopment());
      const category = this.selected();
      await this.load();
      if (category !== null) {
        await this.loadCategoryTags(category);
      }
      this.editing.set(null);
      this.message.set({ variant: 'exito', text: this.t().tags.updated });
    });
  }

  protected async remove(tag: Tag): Promise<void> {
    if (tag.id === undefined) {
      return;
    }
    await this.run(async () => {
      await this.tickets.removeLabel(tag.id!);
      const category = this.selected();
      await this.load();
      if (category !== null) {
        await this.loadCategoryTags(category);
      }
      this.message.set({ variant: 'exito', text: this.t().tags.deleted });
    });
  }

  private async run(action: () => Promise<void>): Promise<void> {
    this.working.set(true);
    this.message.set(null);
    try {
      await action();
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }
}
