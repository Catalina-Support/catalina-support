import { Component, input, output } from '@angular/core';

import { Icon, type IconName } from './icon';

/**
 * Button: one from the inventory of custom components (docs/interface-and-experience.md, section 6.3).
 *
 * Four shapes —primary, secondary, danger and **the confirmation one**, which is green and says "it
 * worked" without a separate notice— plus a "working" state that **disables** the button: this prevents
 * someone from submitting the same thing twice by clicking twice.
 *
 * **It can carry an icon, and can be icon-only** (`soloIcono`), in which case it stays square and
 * **needs `etiqueta`**: a button with no text and no accessible name is a button nobody using a screen
 * reader can press.
 *
 * It is a real button (`<button>`), not a link styled as a button: this way it works with the keyboard,
 * with a screen reader and with Enter without adding anything.
 *
 * Colors come from the theme (classes that read CSS variables), never written here.
 */
@Component({
  selector: 'app-button',
  imports: [Icon],
  template: `
    <button
      [type]="type()"
      [disabled]="disabled() || working()"
      [class]="classes()"
      [attr.aria-label]="label() || null"
      (click)="clicked.emit()"
    >
      @if (iconName(); as icon) {
        <span [class]="classOfIcon()">
          <app-icon [name]="icon" />
        </span>
      }

      @if (!onlyIcon()) {
        {{ working() ? textWorking() : text() }}
      }
    </button>
  `,
})
export class Button {
  /**
   * The button text. **It can be empty** when the button is icon-only: then the accessible name must
   * come from `etiqueta`, or the button cannot be announced.
   */
  readonly text = input<string>('');
  /**
   * An icon drawn before the text, or **the only content** if `soloIcono`.
   *
   * It is **one of the project icons** (`app-icon`), not a character or an image: it is hidden from
   * screen reader users —the name comes from the text or from `etiqueta`— and inherits the button color,
   * so it works with all eight themes. Live examples are the ticket ones: copy the number, the green
   * check that confirms it, and the edit pencil.
   *
   * **It used to be a lone character** and was changed on 2026-09-28 (decision 76): `⧉` and `✏` were
   * not distinguishable, and depended on each device's font.
   */
  readonly iconName = input<IconName | null>(null);
  /** No text: the button is square and the icon leads. It needs `etiqueta`. */
  readonly onlyIcon = input(false);
  /** The accessible name of a button with no text (`aria-label`). */
  readonly label = input<string>('');
  /** The icon color, when it is not the button text color. */
  readonly classOfIcon = input<string>('');
  readonly textWorking = input<string>('');
  readonly type = input<'button' | 'submit'>('button');
  readonly variant = input<'principal' | 'secundario' | 'peligro' | 'exito'>('principal');
  readonly width = input(false);
  /** A 42 px variant for compact table headers; the rest keep the 44 px touch target. */
  readonly compact = input(false);
  readonly working = input(false);
  readonly disabled = input(false);

  readonly clicked = output<void>();

  protected classes(): string {
    const base =
      'inline-flex items-center justify-center gap-2 rounded-md px-4 py-2 text-sm font-medium transition ' +
      'disabled:cursor-not-allowed disabled:opacity-60';

    const variants: Record<string, string> = {
      principal: 'bg-primario text-primario-texto hover:brightness-110',
      secundario: 'bg-superficie-suave text-texto border border-borde hover:bg-superficie',
      peligro: 'bg-peligro text-primario-texto hover:brightness-110',
      // **The confirmation shape**: the one that says "it worked" without a separate notice. It is
      // green and comes from the theme, like everything. It is used while the confirmation lasts.
      exito: 'bg-exito-suave text-exito border border-exito',
    };

    return [
      base,
      this.compact() ? 'h-[42px]' : 'min-h-11',
      variants[this.variant()],
      this.width() ? 'w-full' : '',
      // An icon-only button does not carry the side padding of a text button: it stays square.
      // **An icon-only button is square and discreet** (owner's decision, 2026-09-29): it measured
      // 44 px and the record pencils felt too heavy. 36 px is still above the minimum
      // tap target —the UI test requires 32— and leaves the icon with room to breathe.
      this.onlyIcon() ? 'min-w-9 px-1.5 py-1.5' : '',
    ].join(' ');
  }
}
