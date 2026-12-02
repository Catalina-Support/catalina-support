import { Component, input, model } from '@angular/core';

/** A switch option: what is saved and what is read. */
export interface SwitchOption {
  readonly value: string;
  readonly label: string;
}

/**
 * Segmented switch: one from the inventory of custom components
 * (`docs/interface-and-experience.md`, section 6.3). It is what the double view, the filters and —today—
 * the language and theme use.
 *
 * **It is a group of buttons, not a list of tabs**: it is navigated with Tab, activated with Enter or
 * Space, and each option says whether it is set with `aria-pressed`, which makes a screen reader
 * announce "Language: Spanish, pressed".
 *
 * Colors come from the theme: the chosen option uses the accent color and the others muted text, **and
 * it also carries a border**, so color is not the only thing saying which one is set (section 8).
 */
@Component({
  selector: 'app-switch',
  template: `
    <div
      role="group"
      [attr.aria-label]="label()"
      class="inline-flex max-w-full flex-wrap rounded-md border border-borde bg-superficie-suave p-0.5"
    >
      @for (option of options(); track option.value) {
        <button
          type="button"
          [attr.aria-pressed]="option.value === value()"
          [class]="classes(option)"
          (click)="choose(option.value)"
        >
          {{ option.label }}
        </button>
      }
    </div>
  `,
})
export class Switch {
  /** What it is for: "Language", "Theme". This is announced when entering the group. */
  readonly label = input.required<string>();
  readonly options = input.required<readonly SwitchOption[]>();

  /** The set option. It can be read and written: `[(valor)]="tema"`. */
  readonly value = model.required<string>();

  protected choose(value: string): void {
    this.value.set(value);
  }

  protected classes(option: SwitchOption): string {
    const base =
      'rounded px-3 py-1.5 text-sm min-h-9 transition ' +
      'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-foco';

    return option.value === this.value()
      ? `${base} bg-superficie text-texto font-medium shadow-sm ring-1 ring-borde-fuerte`
      : `${base} text-apagado hover:text-texto`;
  }
}
