import { Component, input, model } from '@angular/core';

/**
 * Text area: one from the inventory of custom components
 * (`docs/interface-and-experience.md`, section 6.3).
 *
 * It is for what is written over several lines —a ticket description, a comment, the reason for an
 * escalation— and comes with a **real label**: a placeholder that disappears when typing does not say
 * what is being written, and this is the box where what happens is told (section 8).
 *
 * Like the text field, **the border is the strong one** (the one that reaches 3:1 contrast): it makes
 * it visible that something is written there.
 */
@Component({
  selector: 'app-text-area',
  template: `
    <div class="flex flex-col gap-1">
      <label [for]="identificador()" class="text-sm font-medium text-texto">{{ label() }}</label>

      <textarea
        [id]="identificador()"
        [rows]="rows()"
        [attr.aria-invalid]="error() ? 'true' : null"
        [attr.aria-describedby]="describedBy()"
        [disabled]="disabled()"
        [value]="value()"
        (input)="toWrite($event)"
        class="rounded-md border border-borde-fuerte bg-superficie px-3 py-2 text-sm text-texto"
      ></textarea>

      @if (error()) {
        <p [id]="identificador() + '-error'" class="text-sm text-peligro">{{ error() }}</p>
      } @else if (help()) {
        <p [id]="identificador() + '-ayuda'" class="text-sm text-apagado">{{ help() }}</p>
      }
    </div>
  `,
})
export class TextArea {
  readonly identificador = input.required<string>();
  readonly label = input.required<string>();
  readonly help = input('');
  readonly error = input('');
  readonly rows = input(5);
  readonly disabled = input(false);

  /** The text, two-way: the screen reads and writes it. */
  readonly value = model<string>('');

  protected toWrite(event: Event): void {
    this.value.set((event.target as HTMLTextAreaElement).value);
  }

  protected describedBy(): string | null {
    if (this.error()) {
      return `${this.identificador()}-error`;
    }

    return this.help() ? `${this.identificador()}-ayuda` : null;
  }
}
