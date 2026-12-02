import { Component, ElementRef, input, model, viewChild } from '@angular/core';

/** Something inserted into the text: a placeholder, for example. */
export interface Insertion {
  readonly label: string;
  readonly value: string;
  /** What it says on hover: what that placeholder is for. */
  readonly help?: string;
}

/** The editor labels. They come from outside: a `shared` component does not know which language is read. */
export interface EditorTexts {
  /** The accessible name of the button group: "Text formatting". */
  readonly toolbar: string;
  readonly bold: string;
  readonly italic: string;
  readonly list: string;
  readonly link: string;
  readonly viewPreview: string;
}

/**
 * Rich text editor: one from the inventory of custom components
 * (`docs/interface-and-experience.md`, section 6.3).
 *
 * **It is a text field with buttons that wrap the selection**, not an editor that paints the result as
 * you type (decision 1 of `docs/modules/mail.md`). There are three reasons, all product-related: what
 * is saved is **HTML** and should be inspectable; editable content brings a world of tags pasted from
 * anywhere; and **it accepts hand-written HTML**, because whoever administers the installation knows
 * what they are doing.
 *
 * **The preview is not painted by this component with its own rules**: the HTML arrives already
 * rendered from the backend, with the same sample data as the test email. This is what makes what you
 * see here what will be sent.
 *
 * Colors come from the theme, as everywhere.
 */
@Component({
  selector: 'app-editor',
  template: `
    <div class="flex flex-col gap-2">
      <div class="flex flex-wrap items-center gap-2">
        <label [for]="identificador()" class="text-sm font-medium text-texto">{{ label() }}</label>

        <!--
          Los botones van en grupo y con su nombre: un lector de pantalla tiene que poder decir que
          son el formato del texto, y qué hace cada uno.
        -->
        <div class="ml-auto flex flex-wrap gap-1" role="group" [attr.aria-label]="texts().toolbar">
          @for (button of buttons(); track button.text) {
            <button
              type="button"
              class="inline-flex min-h-9 items-center rounded-md border border-borde-fuerte px-2 text-sm text-texto hover:bg-superficie-suave"
              [attr.aria-label]="button.text"
              [attr.title]="button.text"
              (click)="button.apply()"
            >
              <span aria-hidden="true" [class]="button.classValue">{{ button.sample }}</span>
            </button>
          }
        </div>
      </div>

      <textarea
        #area
        [id]="identificador()"
        [rows]="rows()"
        [value]="value()"
        (input)="toWrite($event)"
        class="rounded-md border border-borde-fuerte bg-superficie px-3 py-2 font-mono text-sm text-texto"
      ></textarea>

      @if (help()) {
        <p class="text-sm text-apagado">{{ help() }}</p>
      }

      <!--
        What can be inserted at the cursor: the email markers, so nobody has to memorize how
        they are written. They are inserted from here, not from outside, because **whoever owns
        the field knows where the cursor is**.
      -->
      @if (insertions().length) {
        <div class="flex flex-col gap-1">
          <span class="text-xs font-medium text-apagado">{{ labelInsertions() }}</span>

          <div class="flex flex-wrap gap-1">
            @for (insertion of insertions(); track insertion.value) {
              <button
                type="button"
                class="inline-flex min-h-8 items-center rounded-md border border-borde-fuerte px-2 font-mono text-xs text-texto hover:bg-superficie-suave"
                [attr.title]="insertion.help || insertion.label"
                (click)="insert(insertion.value)"
              >
                {{ insertion.label }}
              </button>
            }
          </div>
        </div>
      }

      <!-- The preview: the HTML rendered by the backend, with its sample data. -->
      @if (showPreview()) {
        <div class="rounded-md border border-borde bg-superficie p-3">
          <p class="mb-2 text-xs font-medium uppercase text-apagado">{{ texts().viewPreview }}</p>

          @if (viewPreview()) {
            <div class="text-sm text-texto" [innerHTML]="viewPreview()"></div>
          } @else {
            <p class="text-sm text-apagado">{{ withoutViewPreview() }}</p>
          }
        </div>
      }
    </div>
  `,
})
export class Editor {
  readonly identificador = input.required<string>();
  readonly label = input.required<string>();
  readonly help = input('');
  readonly rows = input(10);
  readonly texts = input.required<EditorTexts>();
  /** What it says when there is no preview to show yet. */
  readonly withoutViewPreview = input('');
  /** The already rendered HTML. If it is empty, the notice above is shown. */
  readonly viewPreview = input('');
  /** Whether the preview is rendered below the editor. */
  readonly showPreview = input(true);
  /** What can be inserted at the cursor position. */
  readonly insertions = input<readonly Insertion[]>([]);
  readonly labelInsertions = input('');

  /** The HTML being edited, two-way. */
  readonly value = model<string>('');

  private readonly area = viewChild<ElementRef<HTMLTextAreaElement>>('area');

  /** The four buttons, with what they do. Assembled in the component to avoid repeating the template. */
  protected buttons(): readonly {
    text: string;
    sample: string;
    classValue: string;
    apply: () => void;
  }[] {
    return [
      {
        text: this.texts().bold,
        sample: 'N',
        classValue: 'font-bold',
        apply: () => this.wrap('<strong>', '</strong>'),
      },
      {
        text: this.texts().italic,
        sample: 'C',
        classValue: 'italic',
        apply: () => this.wrap('<em>', '</em>'),
      },
      { text: this.texts().list, sample: '≡', classValue: '', apply: () => this.list() },
      { text: this.texts().link, sample: '↗', classValue: '', apply: () => this.link() },
    ];
  }

  protected toWrite(event: Event): void {
    this.value.set((event.target as HTMLTextAreaElement).value);
  }

  /**
   * Writes something at the cursor, or at the end if the field does not have focus.
   *
   * This is what placeholders use: click `{{numero}}` and have it appear where you are writing, instead
   * of copying and pasting it.
   */
  insert(text: string): void {
    const area = this.area()?.nativeElement;
    if (!area) {
      return;
    }

    const start = area.selectionStart ?? area.value.length;
    const end = area.selectionEnd ?? area.value.length;

    area.value = area.value.slice(0, start) + text + area.value.slice(end);
    area.focus();
    area.setSelectionRange(start + text.length, start + text.length);

    this.value.set(area.value);
  }

  /** Wraps the selection between two tags, and keeps the inner text selected. */
  private wrap(before: string, after: string): void {
    const area = this.area()?.nativeElement;
    if (!area) {
      return;
    }

    const start = area.selectionStart;
    const end = area.selectionEnd;
    const text = area.value;
    const selected = text.slice(start, end);

    area.value = text.slice(0, start) + before + selected + after + text.slice(end);
    area.focus();
    area.setSelectionRange(start + before.length, start + before.length + selected.length);

    this.value.set(area.value);
  }

  /**
   * Turns the selection into a list: **one line, one item**.
   *
   * This is what someone expects when selecting three lines and pressing the list button; if nothing is
   * selected, it leaves an empty item to write in.
   */
  private list(): void {
    const area = this.area()?.nativeElement;
    if (!area) {
      return;
    }

    const start = area.selectionStart;
    const end = area.selectionEnd;
    const text = area.value;
    const selected = text.slice(start, end);

    const lines = selected
      .split('\n')
      .map((line) => line.trim())
      .filter((line) => line !== '');

    const elementos = (lines.length ? lines : ['']).map((line) => `<li>${line}</li>`).join('');
    const newValue = `<ul>${elementos}</ul>`;

    area.value = text.slice(0, start) + newValue + text.slice(end);
    area.focus();
    area.setSelectionRange(start + newValue.length, start + newValue.length);

    this.value.set(area.value);
  }

  /**
   * Puts a link over the selection and leaves the cursor **inside the address quotes**: that is what
   * has to be written next, so there is no need to look for it.
   */
  private link(): void {
    const area = this.area()?.nativeElement;
    if (!area) {
      return;
    }

    const start = area.selectionStart;
    const end = area.selectionEnd;
    const text = area.value;
    const selected = text.slice(start, end);

    const before = '<a href="';
    const newValue = `${before}">${selected}</a>`;

    area.value = text.slice(0, start) + newValue + text.slice(end);
    area.focus();
    // The cursor goes between the quotes, where the address is missing.
    area.setSelectionRange(start + before.length, start + before.length);

    this.value.set(area.value);
  }
}
