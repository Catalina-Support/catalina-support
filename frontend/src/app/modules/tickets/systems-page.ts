import { Component, OnInit, inject, signal } from '@angular/core';

import { TranslationService } from '../../core/i18n/translation.service';
import { Notice } from '../../shared/components/notice';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import { Card } from '../../shared/components/card';
import { ActionMenu, type ActionMenuItem } from '../../shared/components/action-menu';
import { errorKey } from '../../shared/errors';
import { countLabel } from '../../shared/plural';
import { SystemsService, type SystemTag, type System } from '../../shared/services/systems.service';

@Component({
  selector: 'app-systems-page',
  imports: [Notice, Button, Field, Card, ActionMenu],
  templateUrl: './systems-page.html',
})
export class SystemsPage implements OnInit {
  private readonly systems = inject(SystemsService);
  private readonly texts = inject(TranslationService);

  protected readonly systemList = signal<readonly System[]>([]);
  protected readonly selected = signal<number | null>(null);
  protected readonly labels = signal<readonly SystemTag[]>([]);
  protected readonly labelsGlobal = signal<readonly SystemTag[]>([]);
  protected readonly newTagGlobal = signal('');
  protected readonly tagGlobalRenaming = signal<number | null>(null);
  protected readonly nameTagGlobalEdited = signal('');
  protected readonly loading = signal(true);
  protected readonly working = signal(false);
  protected readonly newSystem = signal('');
  protected readonly newTag = signal('');
  protected readonly renaming = signal<number | null>(null);
  protected readonly nameEdited = signal('');
  protected readonly tagRenaming = signal<number | null>(null);
  protected readonly nameTagEdited = signal('');
  protected readonly message = signal<{
    variant: 'error' | 'exito' | 'atencion';
    text: string;
  } | null>(null);

  ngOnInit(): void {
    void this.load();
  }

  protected ticketsCount(count: number): string {
    return countLabel(count, this.t().tickets.ticketSingular, this.t().tickets.total);
  }

  protected tagsCount(count: number): string {
    return countLabel(count, this.t().tickets.tagSingular, this.t().tickets.etiquetas);
  }

  protected t() {
    return this.texts.texts();
  }

  protected async load(): Promise<void> {
    this.loading.set(true);
    try {
      const [{ systems }, global] = await Promise.all([
        this.systems.systemList(),
        this.systems.labelsGlobalDevelopment(),
      ]);
      this.systemList.set(systems);
      this.labelsGlobal.set(global.tags);
      if (this.selected() === null && systems.length) this.select(systems[0].id);
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.loading.set(false);
    }
  }

  protected select(id: number): void {
    this.selected.set(id);
    void this.loadLabels();
  }

  protected toggleSystem(id: number): void {
    if (this.selected() === id) {
      this.selected.set(null);
      this.labels.set([]);
      return;
    }
    this.select(id);
  }

  private async loadLabels(): Promise<void> {
    const id = this.selected();
    if (id === null) return;
    try {
      this.labels.set((await this.systems.labelsOfSystem(id)).tags);
    } catch {
      this.labels.set([]);
    }
  }

  protected tagActions(): readonly ActionMenuItem[] {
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

  protected runTagAction(tag: SystemTag, action: string): void {
    if (action === 'rename') this.startRenamedOfTagGlobal(tag);
    if (action === 'remove') void this.removeTagGlobal(tag);
  }

  protected runSystemTagAction(tag: SystemTag, action: string): void {
    if (action === 'rename') this.startRenamedOfTag(tag);
    if (action === 'remove') void this.removeTag(tag);
  }

  protected systemActions(system: System): readonly ActionMenuItem[] {
    return [
      { id: 'rename', label: this.t().tickets.renombrarSistema, disabled: this.working() },
      {
        id: 'toggle',
        label:
          system.active === false
            ? this.t().tickets.activarSistema
            : this.t().tickets.retirarSistema,
        danger: system.active !== false,
        disabled: this.working(),
      },
    ];
  }

  protected runSystemAction(system: System, action: string): void {
    if (action === 'rename') this.startRenamed(system);
    if (action === 'toggle') void this.toggle(system);
  }

  protected async createSystem(): Promise<void> {
    const name = this.newSystem().trim();
    if (!name || this.working()) return;
    this.working.set(true);
    try {
      await this.systems.createSystem(name);
      this.newSystem.set('');
      await this.load();
      this.message.set({ variant: 'exito', text: this.t().tickets.sistemaCreado });
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }

  protected startRenamed(system: System): void {
    this.renaming.set(system.id);
    this.nameEdited.set(system.name);
  }

  protected cancelRenamed(): void {
    this.renaming.set(null);
    this.nameEdited.set('');
  }

  protected async saveRenamed(system: System): Promise<void> {
    const name = this.nameEdited().trim();
    if (!name || this.working()) return;
    this.working.set(true);
    try {
      await this.systems.updateSystem(system.id, name, system.active !== false);
      this.cancelRenamed();
      await this.load();
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }

  protected startRenamedOfTag(tag: SystemTag): void {
    this.tagRenaming.set(tag.id);
    this.nameTagEdited.set(tag.name);
  }

  protected cancelRenamedOfTag(): void {
    this.tagRenaming.set(null);
    this.nameTagEdited.set('');
  }

  protected async saveRenamedOfTag(tag: SystemTag): Promise<void> {
    const name = this.nameTagEdited().trim();
    if (!name || this.working()) return;
    this.working.set(true);
    try {
      await this.systems.renameLabelOfSystem(tag.id, name);
      this.cancelRenamedOfTag();
      await this.loadLabels();
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }

  protected async createTagGlobal(): Promise<void> {
    const name = this.newTagGlobal().trim();
    if (!name || this.working()) return;
    this.working.set(true);
    try {
      await this.systems.createLabelGlobalDevelopment(name);
      this.newTagGlobal.set('');
      await this.load();
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }

  protected startRenamedOfTagGlobal(tag: SystemTag): void {
    this.tagGlobalRenaming.set(tag.id);
    this.nameTagGlobalEdited.set(tag.name);
  }

  protected cancelRenamedOfTagGlobal(): void {
    this.tagGlobalRenaming.set(null);
    this.nameTagGlobalEdited.set('');
  }

  protected async saveRenamedOfTagGlobal(tag: SystemTag): Promise<void> {
    const name = this.nameTagGlobalEdited().trim();
    if (!name || this.working()) return;
    this.working.set(true);
    try {
      await this.systems.renameLabelGlobalDevelopment(tag.id, name);
      this.cancelRenamedOfTagGlobal();
      await this.load();
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }

  protected async removeTagGlobal(tag: SystemTag): Promise<void> {
    if (this.working()) return;
    this.working.set(true);
    try {
      await this.systems.removeLabelGlobalDevelopment(tag.id);
      await this.load();
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }

  protected async toggle(system: System): Promise<void> {
    if (this.working()) return;
    this.working.set(true);
    try {
      await this.systems.updateSystem(system.id, system.name, system.active === false);
      await this.load();
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }

  protected async createTag(): Promise<void> {
    const id = this.selected();
    const name = this.newTag().trim();
    if (id === null || !name || this.working()) return;
    this.working.set(true);
    try {
      await this.systems.createLabelOfSystem(id, name);
      this.newTag.set('');
      await this.loadLabels();
      await this.load();
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }

  protected async removeTag(tag: SystemTag): Promise<void> {
    if (this.working()) return;
    this.working.set(true);
    try {
      await this.systems.removeLabelOfSystem(tag.id);
      await this.loadLabels();
      await this.load();
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }
}
