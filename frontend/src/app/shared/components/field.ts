import { Component, input, model, output } from '@angular/core';

/**
 * Text field: a real label, help and error below.
 *
 * **The label is not a placeholder that disappears when typing** (a real `<label>`, bound to the
 * field): it is what makes a screen reader say what is being written, and what allows reviewing the
 * form without losing your place (docs/interface-and-experience.md, section 8).
 *
 * The error is announced with `aria-describedby` and `aria-invalid`, so anyone who cannot see the
 * screen learns that something is wrong without leaving the field.
 *
 * **The border is the strong one** (the one that reaches 3:1 contrast): it makes it visible that
 * something is written there, and the contrast standard requires it for what identifies a control.
 * The light border is kept for decoration —cards, separators— so the application does not look like a
 * grid.
 *
 * **It is called `identificador` and not `id` on purpose**: Angular leaves static attributes on the
 * host element, so an `id` here appeared twice on the page —on the host and on the field— and the
 * label ended up pointing at the host. The field was left **without an accessible name**: Playwright
 * found it, not the unit tests, because it only shows in a real browser.
 */
@Component({
  selector: 'app-field',
  template: `
    <div class="flex flex-col gap-1">
      <label [for]="identificador()" class="text-sm font-medium text-texto">{{ label() }}</label>

      <input
        [id]="identificador()"
        [type]="type()"
        [autocomplete]="autocomplete()"
        [attr.placeholder]="example() || null"
        [attr.maxlength]="maximum() > 0 ? maximum() : null"
        [attr.aria-invalid]="error() ? 'true' : null"
        [attr.aria-describedby]="describedBy()"
        [disabled]="disabled()"
        [value]="value()"
        (input)="toWrite($event)"
        (blur)="toExit.emit()"
        class="rounded-md border border-borde-fuerte bg-superficie px-3 py-2 text-sm text-texto min-h-11"
      />

      @if (error()) {
        <p [id]="identificador() + '-error'" class="text-sm text-peligro">{{ error() }}</p>
      } @else if (help()) {
        <p [id]="identificador() + '-ayuda'" class="text-sm text-apagado">{{ help() }}</p>
      }
    </div>
  `,
})
export class Field {
  readonly identificador = input.required<string>();
  readonly label = input.required<string>();
  readonly type = input<'text' | 'email' | 'password' | 'search'>('text');
  /** What the browser can autofill. `current-password` and `new-password` are the ones
   *  that make a password manager offer to save (or not) the right thing. */
  readonly autocomplete = input<string>('off');
  readonly help = input<string>('');
  readonly error = input<string>('');
  readonly example = input<string>('');
  /**
   * The character limit, if any.
   *
   * It goes on the field itself (`maxlength`) so the browser does not allow typing more: this is
   * friendlier than letting someone type and answering with an error. The backend checks it anyway,
   * because a limit that lives only in the browser is not a limit.
   */
  readonly maximum = input(0);
  readonly disabled = input(false);

  /** The field value, two-way: the screen reads and writes it. */
  readonly value = model<string>('');

  readonly toExit = output<void>();

  protected toWrite(event: Event): void {
    this.value.set((event.target as HTMLInputElement).value);
  }

  protected describedBy(): string | null {
    if (this.error()) {
      return `${this.identificador()}-error`;
    }
    return this.help() ? `${this.identificador()}-ayuda` : null;
  }
}
