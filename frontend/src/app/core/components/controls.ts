import { Component, OnDestroy, computed, inject, input, signal } from '@angular/core';

import { TranslationService } from '../i18n/translation.service';
import {
  THEME_DEFINITIONS,
  ThemeService,
  type Theme,
  type ThemeDefinition,
} from '../services/theme.service';
import { Dialog } from '../../shared/components/dialog';

/**
 * The theme control. It belongs to the shell, not to any screen: entry uses it before signing in
 * and the side menu uses it in its controls area (`docs/interface-and-experience.md`, 6.2).
 */
@Component({
  selector: 'app-controls',
  imports: [Dialog],
  template: `
    <div class="flex w-full flex-col gap-2">
      <label for="tema" class="sr-only">{{ t().tema.etiqueta }}</label>
      <button
        type="button"
        id="tema"
        class="flex h-[42px] w-full items-center justify-between gap-3 rounded-md border border-borde-fuerte bg-superficie px-3 py-2 text-left text-sm text-texto hover:bg-superficie-suave"
        aria-haspopup="dialog"
        [attr.aria-label]="t().tema.etiqueta"
        [attr.aria-expanded]="pickerOpen()"
        (click)="open()"
      >
        <span class="truncate">{{ nameOf(theme.theme()) }}</span>
        <span aria-hidden="true" class="text-apagado">⌄</span>
      </button>
    </div>

    @if (pickerOpen()) {
      <app-dialog
        class="contents"
        [title]="t().tema.elegir"
        [labelClose]="t().comun.cerrar"
        [open]="true"
        (closed)="cancel()"
      >
        <div class="flex max-h-[72vh] flex-col gap-4 overflow-auto">
          @for (group of groups(); track group.name) {
            <section>
              <h3 class="mb-2 text-sm font-semibold text-texto">{{ group.name }}</h3>
              <div class="grid gap-2 sm:grid-cols-2">
                @for (definition of group.themes; track definition.id) {
                  <button
                    type="button"
                    class="flex min-h-16 items-center gap-3 rounded-md border p-2 text-left hover:bg-superficie-suave"
                    [class.border-primario]="theme.theme() === definition.id"
                    [class.border-borde]="theme.theme() !== definition.id"
                    [attr.aria-pressed]="theme.theme() === definition.id"
                    (click)="select(definition)"
                  >
                    <span
                      class="flex h-10 w-16 shrink-0 overflow-hidden rounded border border-borde"
                    >
                      <span
                        class="h-full flex-1"
                        [style.background]="definition.colors.background"
                      ></span>
                      <span
                        class="h-full flex-1"
                        [style.background]="definition.colors.surface"
                      ></span>
                      <span
                        class="h-full flex-1"
                        [style.background]="definition.colors.primary"
                      ></span>
                      <span
                        class="h-full flex-1"
                        [style.background]="definition.colors.text"
                      ></span>
                    </span>
                    <span class="min-w-0 flex-1">
                      <span class="block truncate text-sm font-medium text-texto">{{
                        nameOf(definition.id)
                      }}</span>
                      @if (definition.highContrast) {
                        <span class="text-xs text-apagado">{{ t().tema.altoContraste }}</span>
                      }
                    </span>
                    @if (theme.theme() === definition.id) {
                      <span aria-hidden="true" class="text-primario">✓</span>
                    }
                  </button>
                }
              </div>
            </section>
          }

          <div class="flex flex-wrap justify-end gap-2 border-t border-borde pt-3">
            <button
              type="button"
              class="inline-flex min-h-9 items-center rounded-md border border-borde-fuerte px-3 text-sm text-texto hover:bg-superficie-suave"
              (click)="cancel()"
            >
              {{ t().comun.cancelar }}
            </button>
            <button
              type="button"
              class="inline-flex min-h-9 items-center rounded-md bg-primario px-3 text-sm text-primario-texto hover:opacity-90"
              (click)="confirm()"
            >
              {{ t().tema.seleccionar }}
            </button>
          </div>
        </div>
      </app-dialog>
    }
  `,
})
export class Controls implements OnDestroy {
  /** In the side menu they are stacked; on the entry screen they are in a centered row. */
  readonly vertical = input(false);

  protected readonly texts = inject(TranslationService);
  protected readonly theme = inject(ThemeService);
  protected readonly pickerOpen = signal(false);

  protected t() {
    return this.texts.texts();
  }

  protected readonly groups = computed<
    readonly { name: string; themes: readonly ThemeDefinition[] }[]
  >(() => [
    {
      name: this.t().tema.claros,
      themes: THEME_DEFINITIONS.filter((definition) => definition.group === 'light'),
    },
    {
      name: this.t().tema.oscuros,
      themes: THEME_DEFINITIONS.filter((definition) => definition.group === 'dark'),
    },
  ]);

  protected open(): void {
    this.theme.preview(this.theme.theme());
    this.pickerOpen.set(true);
  }

  protected select(definition: ThemeDefinition): void {
    this.theme.preview(definition.id);
  }

  protected confirm(): void {
    this.theme.change(this.theme.theme());
    this.pickerOpen.set(false);
  }

  protected cancel(): void {
    this.theme.clearPreview();
    this.pickerOpen.set(false);
  }

  protected nameOf(theme: Theme): string {
    const names: Record<Theme, string> = {
      light: this.t().tema.light,
      dark: this.t().tema.dark,
      paper: this.t().tema.paper,
      fog: this.t().tema.fog,
      contrast: this.t().tema.contrast,
      graphite: this.t().tema.graphite,
      night: this.t().tema.night,
      sepia: this.t().tema.sepia,
      sand: this.t().tema.sand,
      mint: this.t().tema.mint,
      rose: this.t().tema.rose,
      sky: this.t().tema.sky,
      lilac: this.t().tema.lilac,
      lemon: this.t().tema.lemon,
      'contrast-dark': this.t().tema.contrastDark,
      forest: this.t().tema.forest,
      ocean: this.t().tema.ocean,
      plum: this.t().tema.plum,
      ember: this.t().tema.ember,
      slate: this.t().tema.slate,
    };
    return names[theme];
  }

  ngOnDestroy(): void {
    if (this.pickerOpen()) {
      this.theme.clearPreview();
    }
  }
}
