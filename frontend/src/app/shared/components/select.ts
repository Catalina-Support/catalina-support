import { Component, computed, input, model } from '@angular/core';

/** A selector option: what is saved, what is read and which group it belongs to. */
export interface SelectOption {
  readonly value: string;
  readonly label: string;
  /** The group it is grouped under in the list: "Light", "Dark", "Roles". */
  readonly group: string;
  /**
   * Whether the option is shown but cannot be chosen.
   *
   * It is for what is planned but not working yet —today, creating directory accounts—: this way it is
   * visible and **something that would fail is not offered**
   * (`docs/interface-and-experience.md`, section 3.6).
   */
  readonly disabled?: boolean;
}

/** An assembled group, ready to render. */
interface SelectGroup {
  readonly name: string;
  readonly options: readonly SelectOption[];
}

/**
 * Selector: one from the inventory of custom components
 * (`docs/interface-and-experience.md`, section 6.3).
 *
 * It is a real `<select>`, with its label: it works with the keyboard, with a screen reader and on
 * mobile without building anything, and on mobile the system's native selector appears, which is what
 * people know. It is used when there are too many options for a segmented switch —the theme has
 * eight— and for filters.
 *
 * **Options are grouped** (`<optgroup>`): eight themes in a flat list read worse than separated into
 * light and dark.
 *
 * Colors come from the theme, and the border is **the strong one**: it makes it visible that there is a
 * control there.
 */
@Component({
  selector: 'app-select',
  template: `
    <div class="flex flex-col gap-1">
      @if (label()) {
        <!--
          La etiqueta se queda aunque no se vea: es el **nombre accesible** del control, y sin ella
          un lector de pantalla anunciaría un desplegable sin decir de qué. Cuando no se enseña, se
          oculta a la vista y sigue estando para quien la necesita.
        -->
        <label
          [for]="identificador()"
          [class]="labelVisible() ? 'text-sm font-medium text-texto' : 'sr-only'"
        >
          {{ label() }}
        </label>
      }

      <select
        [id]="identificador()"
        [disabled]="disabled()"
        [attr.aria-describedby]="help() ? identificador() + '-ayuda' : null"
        (change)="choose($event)"
        [class]="
          'h-[42px] rounded-md border border-borde-fuerte bg-superficie px-3 py-2 text-sm text-texto' +
          (widthComplete() ? ' w-full' : '')
        "
      >
        @for (group of groups(); track group.name) {
          <optgroup [label]="group.name">
            @for (option of group.options; track option.value) {
              <!-- The chosen option is marked on the option itself: that works when options are
                   painted after the value is assigned. -->
              <option
                [value]="option.value"
                [selected]="option.value === value()"
                [disabled]="option.disabled ?? false"
              >
                {{ option.label }}
              </option>
            }
          </optgroup>
        }
      </select>

      @if (help()) {
        <p [id]="identificador() + '-ayuda'" class="text-sm text-apagado">{{ help() }}</p>
      }
    </div>
  `,
})
export class Select {
  readonly identificador = input.required<string>();
  readonly label = input<string>('');
  /** Whether the label is shown. When false it remains for screen reader users and is not visible. */
  readonly labelVisible = input(true);
  readonly options = input.required<readonly SelectOption[]>();
  readonly disabled = input(false);
  /** A help text below, bound to the control: it explains an option that cannot be chosen. */
  readonly help = input<string>('');
  /**
   * Whether the dropdown takes the full width of its container.
   *
   * The side menu controls use it —**language and theme**, which sit one below the other and must
   * measure the same** (owner's decision, 2026-09-26)—. Elsewhere it measures its content, which is what
   * a filter or the assignee selector wants.
   */
  readonly widthComplete = input(false);

  /** The chosen option. It can be read and written: `[(valor)]="tema"`. */
  readonly value = model.required<string>();

  /** The grouped options, **in the order they arrive**: the caller decides what goes first. */
  protected readonly groups = computed<readonly SelectGroup[]>(() => {
    const groups = new Map<string, SelectOption[]>();

    for (const option of this.options()) {
      const existing = groups.get(option.group);
      if (existing) {
        existing.push(option);
      } else {
        groups.set(option.group, [option]);
      }
    }

    return [...groups.entries()].map(([name, options]) => ({ name, options }));
  });

  protected choose(event: Event): void {
    this.value.set((event.target as HTMLSelectElement).value);
  }
}
