import { Component, ElementRef, effect, input, output, viewChild } from '@angular/core';

/**
 * Dialog: one from the inventory of custom components
 * (`docs/interface-and-experience.md`, section 6.3).
 *
 * It is a **native `<dialog>`**, not a `<div>` styled as a window, because the browser already provides
 * what a dialog must do: it closes with **Escape**, traps focus while open and **returns focus to where
 * it was** when closed (section 8). Building that by hand is the sure way to get it wrong.
 *
 * Its content is provided by the caller: all that is here is the window, its title and its close
 * button.
 */
@Component({
  selector: 'app-dialog',
  template: `
    <dialog #window [attr.aria-label]="title()" (close)="closed.emit()" [class]="classes()">
      <div class="flex items-start gap-4 border-b border-borde px-5 py-4">
        <h2 class="flex-1 text-base font-semibold text-texto">{{ title() }}</h2>

        <button
          type="button"
          class="inline-flex h-9 w-9 items-center justify-center rounded-md border border-borde-fuerte text-apagado hover:text-texto"
          [attr.aria-label]="labelClose()"
          (click)="close()"
        >
          <span aria-hidden="true">✕</span>
        </button>
      </div>

      <div class="px-5 py-4">
        <ng-content />
      </div>
    </dialog>
  `,
})
export class Dialog {
  readonly title = input.required<string>();
  readonly labelClose = input('Cerrar');
  /** Whether it is shown. When set to false, it closes. */
  readonly open = input(false);

  /**
   * How wide it is. `normal` is a form window —creating an account, a ticket action— and **`grande` is
   * the attachment viewer** (decision 48): an image or a PDF needs room to be seen, and a form window's
   * width is not enough.
   */
  readonly size = input<'normal' | 'grande' | 'vista'>('normal');

  readonly closed = output<void>();

  // It is not `required`: the window does not exist until the view is created, and the effect below
  // also runs before that.
  private readonly window = viewChild<ElementRef<HTMLDialogElement>>('window');

  constructor() {
    effect(() => {
      const elemento = this.window()?.nativeElement;
      if (!elemento) {
        return;
      }

      if (this.open() && !elemento.open) {
        elemento.showModal();
      } else if (!this.open() && elemento.open) {
        elemento.close();
      }
    });
  }

  /** Closes the window: the browser reports `close`, and that report is what goes outward. */
  protected close(): void {
    this.window()?.nativeElement.close();
  }

  protected classes(): string {
    // **`m-auto` is mandatory, and it is not cosmetic** (reported by the owner on 2026-09-28): the
    // native `<dialog>` centers with `margin: auto`, which comes from the browser stylesheet, and **the
    // Tailwind reset sets `margin: 0` on everything** —`*, ::before, ::after`— so the window
    // went to the corner. Measured: it appeared at `x: 0, y: 0`. Restoring `auto` is what centers it, and
    // `max-h` with its own scroll is what prevents a tall window from overflowing at the bottom.
    const base =
      'm-auto max-h-[calc(100dvh-2rem)] max-w-[calc(100vw-2rem)] overflow-auto rounded-lg border border-borde bg-superficie p-0 text-texto backdrop:bg-black/40';
    const widths: Record<string, string> = {
      normal: 'w-[min(32rem,calc(100vw-2rem))]',
      vista: 'w-[min(44rem,calc(100vw-2rem))]',
      grande: 'w-[min(72rem,calc(100vw-2rem))]',
    };

    return [base, widths[this.size()] ?? widths['normal']].join(' ');
  }
}
