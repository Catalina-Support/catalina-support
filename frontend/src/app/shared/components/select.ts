import { Component, computed, ElementRef, input, model, signal, viewChild } from '@angular/core';

import { Dialog } from './dialog';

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
 * With four options or fewer it is a real `<select>`: it works with the keyboard, with a screen
 * reader and on mobile without building anything. With more than four options it becomes a button
 * that opens a searchable dialog, because a long native list is hard to scan. The chosen option is
 * only a draft until **Seleccionar** is pressed; **Cancelar**, Escape or closing discards it.
 */
@Component({
  selector: 'app-select',
  imports: [Dialog],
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

      @if (!usesModal()) {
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
      } @else {
        <button
          type="button"
          [id]="identificador()"
          [disabled]="disabled()"
          [attr.aria-describedby]="help() ? identificador() + '-ayuda' : null"
          aria-haspopup="dialog"
          [attr.aria-expanded]="modalOpen()"
          (click)="open()"
          [class]="
            'flex h-[42px] items-center justify-between gap-3 rounded-md border border-borde-fuerte bg-superficie px-3 py-2 text-left text-sm text-texto disabled:opacity-60' +
            (widthComplete() ? ' w-full' : '')
          "
        >
          <span class="truncate">{{ selectedLabel() }}</span>
          <span aria-hidden="true" class="text-apagado">⌄</span>
        </button>
      }

      @if (help()) {
        <p [id]="identificador() + '-ayuda'" class="text-sm text-apagado">{{ help() }}</p>
      }
    </div>

    @if (modalOpen()) {
      <app-dialog
        class="contents"
        [title]="label() || searchText()"
        [labelClose]="closeTextResolved()"
        [open]="true"
        (closed)="cancel()"
      >
        <div class="flex max-h-[70vh] flex-col gap-3">
          <input
            #search
            type="search"
            class="h-[42px] rounded-md border border-borde-fuerte bg-superficie px-3 py-2 text-sm text-texto"
            [value]="query()"
            [placeholder]="searchText()"
            [attr.aria-label]="searchText()"
            (input)="query.set($any($event.target).value)"
          />

          <div
            class="min-h-0 overflow-auto"
            role="listbox"
            [attr.aria-label]="label() || searchText()"
          >
            @for (group of filteredGroups(); track group.name) {
              <div class="mb-2">
                <p class="px-2 py-1 text-xs font-medium uppercase text-apagado">{{ group.name }}</p>
                @for (option of group.options; track option.value) {
                  <button
                    type="button"
                    role="option"
                    class="flex w-full items-center justify-between gap-3 rounded-md px-2 py-2 text-left text-sm text-texto hover:bg-superficie-suave disabled:opacity-50"
                    [disabled]="option.disabled ?? false"
                    [attr.data-value]="option.value"
                    [attr.aria-selected]="option.value === draft()"
                    [class.bg-superficie-suave]="option.value === draft()"
                    (click)="mark(option)"
                  >
                    <span>{{ option.label }}</span>
                    @if (option.value === draft()) {
                      <span aria-hidden="true">✓</span>
                    }
                  </button>
                }
              </div>
            } @empty {
              <p class="px-2 py-3 text-sm text-apagado">{{ noResults() }}</p>
            }
          </div>

          <div class="flex flex-wrap justify-end gap-2 border-t border-borde pt-3">
            <button
              type="button"
              class="inline-flex min-h-9 items-center rounded-md border border-borde-fuerte px-3 text-sm text-texto hover:bg-superficie-suave"
              (click)="cancel()"
            >
              {{ cancelTextResolved() }}
            </button>
            <button
              type="button"
              class="inline-flex min-h-9 items-center rounded-md bg-primario px-3 text-sm text-sobre-primario hover:opacity-90 disabled:opacity-50"
              [disabled]="draft() === null"
              (click)="confirm()"
            >
              {{ selectTextResolved() }}
            </button>
          </div>
        </div>
      </app-dialog>
    }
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

  /** Optional localized texts; callers may override them. */
  readonly searchPlaceholder = input('');
  readonly noResultsText = input('');
  readonly cancelText = input('');
  readonly selectText = input('');
  readonly closeText = input('');

  protected readonly modalOpen = signal(false);
  protected readonly query = signal('');
  /** The option selected in the dialog but not applied yet. */
  protected readonly draft = signal<string | null>(null);
  private readonly searchInput = viewChild<ElementRef<HTMLInputElement>>('search');

  protected readonly usesModal = computed(() => this.options().length > 4);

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

  protected readonly filteredGroups = computed<readonly SelectGroup[]>(() => {
    const needle = this.searchable(this.query().trim());

    if (!needle) {
      return this.groups();
    }

    return this.groups()
      .map((group) => ({
        ...group,
        options: group.options.filter((option) => this.searchable(option.label).includes(needle)),
      }))
      .filter((group) => group.options.length > 0);
  });

  protected readonly selectedLabel = computed(
    () => this.options().find((option) => option.value === this.value())?.label ?? '',
  );

  protected choose(event: Event): void {
    this.value.set((event.target as HTMLSelectElement).value);
  }

  protected open(): void {
    if (this.disabled()) {
      return;
    }

    this.draft.set(this.value());
    this.query.set('');
    this.modalOpen.set(true);
    setTimeout(() => this.searchInput()?.nativeElement.focus(), 0);
  }

  protected mark(option: SelectOption): void {
    if (option.disabled) {
      return;
    }

    this.draft.set(option.value);
  }

  protected confirm(): void {
    const chosen = this.draft();
    if (chosen === null) {
      return;
    }

    this.value.set(chosen);
    this.modalOpen.set(false);
    this.draft.set(null);
    this.query.set('');
  }

  protected cancel(): void {
    this.modalOpen.set(false);
    this.draft.set(null);
    this.query.set('');
  }

  protected searchText(): string {
    return this.searchPlaceholder() || this.fallbackText('Buscar', 'Search');
  }

  protected noResults(): string {
    return this.noResultsText() || this.fallbackText('Sin resultados', 'No results');
  }

  protected cancelTextResolved(): string {
    return this.cancelText() || this.fallbackText('Cancelar', 'Cancel');
  }

  protected selectTextResolved(): string {
    return this.selectText() || this.fallbackText('Seleccionar', 'Select');
  }

  protected closeTextResolved(): string {
    return this.closeText() || this.fallbackText('Cerrar', 'Close');
  }

  private fallbackText(spanish: string, english: string): string {
    return document.documentElement.lang.toLowerCase().startsWith('es') ? spanish : english;
  }

  private searchable(text: string): string {
    return text
      .toLocaleLowerCase()
      .normalize('NFD')
      .replace(/[\u0300-\u036f]/g, '');
  }
}
