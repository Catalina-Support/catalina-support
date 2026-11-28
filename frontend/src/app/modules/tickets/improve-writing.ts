import { Component, OnDestroy, computed, inject, input, output, signal } from '@angular/core';

import { TranslationService } from '../../core/i18n/translation.service';
import { Button } from '../../shared/components/button';
import { errorKey } from '../../shared/errors';
import { TicketsService, type EditorOfWriting } from './tickets.service';

/** Reviews a proposal next to the editor without ever replacing a draft automatically. */
@Component({
  selector: 'app-improve-writing',
  imports: [Button],
  template: `
    <div class="flex flex-col gap-3">
      <div>
        <app-button
          variant="secundario"
          iconName="ia"
          [text]="proposal() ? t().tickets.iaRedaccionRegenerar : t().tickets.iaRedaccionAbrir"
          [textWorking]="t().tickets.iaRedaccionGenerando"
          [working]="generating()"
          [disabled]="!draft().trim()"
          (clicked)="generate()"
        />
      </div>

      @if (proposal()) {
        <section
          class="flex flex-col gap-3 rounded-lg border border-borde bg-superficie-suave p-4"
          role="region"
          [attr.aria-label]="t().tickets.iaRedaccionTitulo"
        >
          <h3 class="text-sm font-semibold text-texto">{{ t().tickets.iaRedaccionTitulo }}</h3>
          <p class="select-text whitespace-pre-line text-sm text-texto">{{ proposal() }}</p>

          @if (obsolete()) {
            <p class="text-sm text-aviso" role="status">
              {{ t().tickets.iaRedaccionDesactualizada }}
            </p>
          }

          <div class="flex flex-wrap gap-2">
            <app-button
              [text]="t().tickets.iaRedaccionUsar"
              [disabled]="obsolete()"
              (clicked)="use()"
            />
            <app-button
              variant="secundario"
              [text]="t().tickets.iaRedaccionConservar"
              (clicked)="keepOriginal()"
            />
          </div>
        </section>
      }
    </div>
  `,
})
export class ImproveWriting implements OnDestroy {
  readonly number = input.required<string>();
  readonly editor = input.required<EditorOfWriting>();
  readonly draft = input.required<string>();
  readonly applied = output<string>();
  readonly failed = output<string>();

  private readonly tickets = inject(TicketsService);
  private readonly texts = inject(TranslationService);
  protected readonly t = this.texts.texts;

  protected readonly generating = signal(false);
  protected readonly proposal = signal('');
  private readonly draftOfTheProposal = signal('');
  private generation = 0;

  protected readonly obsolete = computed(
    () => this.proposal() !== '' && this.draft().trim() !== this.draftOfTheProposal(),
  );

  ngOnDestroy(): void {
    this.generation++;
  }

  protected async generate(): Promise<void> {
    const draft = this.draft().trim();
    if (!draft || this.generating()) return;

    const shift = ++this.generation;
    const previous = this.proposal().trim() || undefined;
    this.generating.set(true);
    try {
      const response = await this.tickets.improveWriting(
        this.number(),
        this.editor(),
        draft,
        previous,
      );
      if (shift !== this.generation) return;
      this.proposal.set(response.text);
      this.draftOfTheProposal.set(draft);
    } catch (error) {
      if (shift !== this.generation) return;
      this.proposal.set('');
      this.draftOfTheProposal.set('');
      this.failed.emit(this.texts.error(errorKey(error)));
    } finally {
      if (shift === this.generation) this.generating.set(false);
    }
  }

  protected use(): void {
    if (!this.proposal() || this.obsolete()) return;
    this.applied.emit(this.proposal());
    this.keepOriginal();
  }

  protected keepOriginal(): void {
    this.generation++;
    this.generating.set(false);
    this.proposal.set('');
    this.draftOfTheProposal.set('');
  }
}
