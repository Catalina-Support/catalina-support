import {
  Component,
  ElementRef,
  computed,
  effect,
  input,
  model,
  signal,
  viewChild,
} from '@angular/core';

/** The per-file limit, the same as the backend and leaving margin below nginx's. */
export const MAX_FILE_BYTES = 25 << 20;

/**
 * The accepted extensions, **the same closed list as the backend**
 * (`docs/modules/tickets.md`, section 2.3).
 *
 * It is repeated here on purpose, with the backend as the authority: the copy is used to say "that file
 * is not allowed" **when it is chosen**, without uploading 3 MB just to be told later. If the list
 * changes tomorrow, it changes in both places, and the backend error remains as a safety net.
 *
 * The **four video formats** arrived on 2026-09-26 (decision 47): `mp4` and `webm`, which any browser can
 * play, and also `mov` and `avi`, which many cannot —and then the viewer's download button remains,
 * which is the stated and accepted consequence—.
 */
const ALLOWED_EXTENSIONS = [
  'pdf',
  'png',
  'jpg',
  'jpeg',
  'gif',
  'webp',
  'mp4',
  'webm',
  'mov',
  'avi',
  'doc',
  'docx',
  'xls',
  'xlsx',
  'ppt',
  'pptx',
  'odt',
  'ods',
  'odp',
  'txt',
  'csv',
  'log',
  'md',
  'css',
  // **Text and code** (decision 54, 2026-09-26): always downloaded, never painted.
  'sql',
  'json',
  'xml',
  'yml',
  'yaml',
  'ini',
  'conf',
  'cnf',
  'sh',
  'bash',
  'bat',
  'ps1',
  'py',
  'js',
  'ts',
  'java',
  'php',
  'go',
  'cs',
  'rb',
  'pl',
  'kt',
  'rs',
  'swift',
  'c',
  'h',
  'cpp',
  'hpp',
  'vue',
  'jsx',
  'tsx',
  'htaccess',
  'env',
  'properties',
  'diff',
  'patch',
  'bak',
  'old',
  'zip',
  'rar',
  'tar',
  'gz',
  'tgz',
  '7z',
];

/** Those shown inline within the text. */
const IMAGES = ['png', 'jpg', 'jpeg', 'gif', 'webp'];

/** And those shown with a player. */
const VIDEOS = ['mp4', 'webm', 'mov', 'avi'];

/** The file type, lowercase and without the dot. */
export function extensionOf(name: string): string {
  const parts = name.toLowerCase().split('.');

  return parts.length > 1 ? parts[parts.length - 1] : '';
}

/** Whether that extension is in the closed list. */
export function extensionAllowed(name: string): boolean {
  const parts = name.toLowerCase().split('.');
  if (parts.length < 2) {
    return false;
  }

  return ALLOWED_EXTENSIONS.includes(parts[parts.length - 1]);
}

/** Whether that file is shown inline: an image. */
export function isImage(name: string): boolean {
  return IMAGES.includes(extensionOf(name));
}

/** Whether that file is shown inline: a video, with its player. */
export function isVideo(name: string): boolean {
  return VIDEOS.includes(extensionOf(name));
}

/**
 * Whether a link address can be saved: **it must start with `http`, `https` or `mailto`**
 * (docs/modules/tickets.md, section 2.3).
 *
 * It is the same rule the backend applies on save, and here it says so beforehand: a link starting with
 * `javascript:` is not inserted and the reason is explained, instead of rejecting the whole comment for
 * something the person did not write.
 */
export function addressAllowed(target: string): boolean {
  const value = target.trim().toLowerCase();

  return value.startsWith('http://') || value.startsWith('https://') || value.startsWith('mailto:');
}

/* --------------------------------------------------------------------------------------------
 * What is taken from the canvas for saving
 * ------------------------------------------------------------------------------------------ */

/**
 * The elements that **never enter the text**, neither themselves nor what they contain: executable code,
 * styles and forms. The backend rejects them anyway —its whitelist is the only gate— but here they are
 * removed before sending anything, because text that cannot be saved is worse than text sent without
 * the invalid part.
 */
const OUTSIDE = [
  'script',
  'style',
  'iframe',
  'object',
  'embed',
  'form',
  'input',
  'textarea',
  'select',
  'button',
  'link',
  'meta',
];

/**
 * The name each tag gets on save. Whatever is not here **is unwrapped**: its text remains and the tag
 * goes, which keeps a `<font>` or `<span>` pasted from anywhere from bringing down the whole comment.
 *
 * `div` is saved as `p` because that is what the browser inserts when separating lines in an editable
 * content, and `b`/`i`/`strike`/`del` are saved with their modern names: formatting copied from
 * elsewhere arrives with the old names, and the backend accepts both, but saving only one keeps stored
 * text reading the same every time.
 */
const HOW_ITS_CALLED: Record<string, string> = {
  div: 'p',
  b: 'strong',
  i: 'em',
  strike: 's',
  del: 's',
};

/** The tags saved as is, without attributes, when they are in the whitelist. */
const AS_IS = ['p', 'br', 'strong', 'em', 'u', 's', 'ul', 'ol', 'li'];

/** The marker shown on screen for an attachment that cannot be displayed. It is never saved. */
export const MISSING_CLASS = 'adjunto-que-falta';

/** And the preview class within the canvas. It is not saved either: it only affects how writing looks. */
/**
 * How an attachment looks **while it is being written**: with the same limit as when reading it, because
 * what is seen while writing must be what will be sent (decision 55, 2026-09-26: 480 × 360 at most, and
 * clicking opens the large viewer).
 */
export const PREVIEW_CLASS =
  'max-h-[360px] max-w-[min(100%,480px)] rounded-md border border-borde';

/** A file name, ready to go inside an attribute. */
function escapeAttribute(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/"/g, '&quot;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;');
}

/** And the text, ready to go between two tags. */
function escapeText(value: string): string {
  return value.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

/** Plain text turned into HTML: line breaks are respected, and nothing more. */
export function textAsHtml(text: string): string {
  return text
    .split(/\r\n|\r|\n/)
    .map((line) => escapeText(line))
    .join('<br>');
}

/**
 * The canvas HTML, **ready to save**: without addresses and only with the attributes from the backend
 * whitelist (docs/modules/tickets.md, section 2.3).
 *
 * It is the easiest trap to step on in all of this. While writing, image and video carry a browser
 * `blob:` address and the preview carries its classes; if that reached the database, the address would
 * mean nothing tomorrow —and the class is not in the whitelist— so the backend would reject the whole
 * comment with `tickets.body.notAllowed`. Both are removed here: what comes out of this function is text
 * with `data-adjunto` and nothing else.
 */
export function htmlSavable(root: HTMLElement): string {
  return Array.from(root.childNodes)
    .map((nodo) => htmlOfNodo(nodo))
    .join('');
}

function htmlOfNodo(nodo: Node): string {
  if (nodo.nodeType === Node.TEXT_NODE) {
    return escapeText(nodo.nodeValue ?? '');
  }
  if (nodo.nodeType !== Node.ELEMENT_NODE) {
    return '';
  }

  const elemento = nodo as HTMLElement;
  const label = elemento.tagName.toLowerCase();

  if (OUTSIDE.includes(label)) {
    return '';
  }

  // The marker for an attachment that cannot be displayed belongs to the screen, not the text: out it goes.
  if (elemento.classList.contains(MISSING_CLASS)) {
    return '';
  }

  const children = Array.from(elemento.childNodes)
    .map((child) => htmlOfNodo(child))
    .join('');

  if (label === 'img') {
    const attachment = elemento.getAttribute('data-adjunto');
    return attachment ? `<img data-adjunto="${escapeAttribute(attachment)}">` : '';
  }

  if (label === 'video') {
    const attachment = elemento.getAttribute('data-adjunto');
    // **Without `controls`**: the screen adds the player when painting, and the attribute is not in the
    // backend whitelist (`backend/modules/tickets/services/body.go`).
    return attachment ? `<video data-adjunto="${escapeAttribute(attachment)}">${children}</video>` : '';
  }

  if (label === 'a') {
    const attachment = elemento.getAttribute('data-adjunto');
    if (attachment) {
      return `<a data-adjunto="${escapeAttribute(attachment)}">${children}</a>`;
    }

    const target = (elemento.getAttribute('href') ?? '').trim();
    // An invalid address takes the link with it, not the text: what was written remains.
    return addressAllowed(target)
      ? `<a href="${escapeAttribute(target)}">${children}</a>`
      : children;
  }

  // **A mention is saved as is**: the identifier is the datum and the name read is what is
  // inside. A `data-mencion` that is not an identifier is unwrapped —the text remains and the tag
  // goes— which is what is done with any tag not in the list.
  if (label === 'span') {
    const mention = (elemento.getAttribute(MENTION_ATTRIBUTE) ?? '').trim();

    return /^[1-9][0-9]{0,17}$/.test(mention)
      ? `<span ${MENTION_ATTRIBUTE}="${escapeAttribute(mention)}">${children}</span>`
      : children;
  }

  const name = HOW_ITS_CALLED[label] ?? label;
  if (AS_IS.includes(name)) {
    return name === 'br' ? '<br>' : `<${name}>${children}</${name}>`;
  }

  // What is not in the list is unwrapped: the text remains and the tag goes.
  return children;
}

/* --------------------------------------------------------------------------------------------
 * The component
 * ------------------------------------------------------------------------------------------ */

/** The editor labels. They come from outside: a `shared` component does not know which language is read. */
/**
 * A person who can be tagged: their identifier and what they are called.
 *
 * **The identifier is what is saved** and the name is what is read (docs/modules/tickets.md, decision
 * 58): names repeat and change, and a mention saved by name breaks on its own.
 */
export interface EditorPerson {
  readonly id: number;
  readonly name: string;
  /**
   * The email, **so people can be searched by it** and to tell two people with the same name apart.
   *
   * It is optional because someone without one still works; it is shown next to the name in the list of
   * people to tag, which is where it is needed (`docs/interface-and-experience.md`, decision 74).
   */
  readonly email?: string;
}

/**
 * What is being written after an at-sign, if a mention is being written.
 *
 * It receives **the text before the cursor** and returns what was written after the last `@`, or `null`
 * if there is no half-written mention. It is separate —and pure— so it can be tested without a browser:
 * it is the rule that decides when the list of people to tag appears while typing (decision 74).
 */
export function mentionWritten(textBeforeOfCursor: string): string | null {
  // **The mention is the last word, and starts with an at-sign**: the at-sign at the start of that
  // word is found and whatever follows is the search. This makes **typing the full email** work
  // (`@soporte2@demo.com`), which is what the owner requested (decision 74) —which is why it is not cut at
  // the second at-sign— and as soon as there is a space, the mention is no longer half-written.
  const last = textBeforeOfCursor.match(/(?:^|\s)@(\S*)$/);

  return last ? last[1] : null;
}

/**
 * Where the tagging list is placed, **next to the cursor** (decision 89).
 *
 * It is a pure function so it can be tested without a browser: it receives **where the cursor is** on
 * screen, **how wide the list can be** and **the window height**, and returns where to place it.
 *
 * It is placed **below the line being written**; if it does not fit there, **above**; and it is
 * **pressed against the edge** so it never goes off the right side. It used to appear above the comment
 * block, where the eye cannot find it: the owner reported it.
 */
export function suggestionsPlacement(
  cursor: { left: number; top: number; below: number },
  listHeight: number,
  window: { width: number; height: number },
  listWidth = 320,
): { left: number; top: number; maxHeight: number } {
  const margin = 8;
  const fitsBelow = cursor.below + listHeight + margin <= window.height;
  const top = fitsBelow
    ? cursor.below + 4
    : Math.max(margin, cursor.top - listHeight - 4);

  // And it never goes off the right side: if it does not fit, it is pressed against the edge.
  const left = Math.max(
    margin,
    Math.min(cursor.left, window.width - listWidth - margin),
  );

  return { left, top, maxHeight: listHeight };
}

/** How tall the tagging list can be before it starts scrolling. */
const LIST_HEIGHT = 200;

/** The attribute of a mention: whom it names, by identifier (decision 58). */
export const MENTION_ATTRIBUTE = 'data-mencion';

export interface EditorWithAttachmentsTexts {
  /** The accessible name of the button group: "Text formatting". */
  readonly toolbar: string;
  readonly bold: string;
  readonly italic: string;
  readonly underline: string;
  readonly strikethrough: string;
  readonly bulletList: string;
  readonly numberedList: string;
  readonly link: string;
  readonly attach: string;
  /** Tagging another technician or developer: the name enters the text and the person starts watching. */
  readonly tag: string;
  readonly tagTO: string;
  readonly withoutPeople: string;
  /** What is requested to add a link, and what is said if the address is invalid. */
  readonly address: string;
  readonly addressPut: string;
  readonly addressCancel: string;
  readonly addressInvalid: string;
  /** What is said when a file is not allowed, with the list of invalid ones after it. */
  readonly rejectionNotice: string;
  /** And what is placed over an attachment that cannot be displayed. */
  readonly attachmentNotUploaded: string;
}

/**
 * Editor with attachments inside: one from the inventory of custom components
 * (`docs/interface-and-experience.md`, section 6.5), and the writing box for a ticket and a comment.
 *
 * **A normal text box cannot carry an image inside**, and the requirement is that files live where they
 * are placed and **are really visible while writing** (docs/modules/tickets.md, sections 2.3 and 4,
 * decisions 45 to 47). That is why the canvas is a `contenteditable` with a button bar that acts on the
 * selection.
 *
 * **`document.execCommand` is used**, which is obsolete and still what exists: the alternative is a
 * full editor library, and this product **adds no component libraries** (`AGENTS.md`). What a real
 * editor needs —formatting the selection, inserting at the cursor, pasting without formatting— has
 * always been in that API, works in every supported browser and does not bring a hundred kilobytes of
 * dependencies. The day it disappears, the only thing to replace is this file.
 *
 * **The three attachment doors insert the file where the cursor is**: paste (`Ctrl+V`), drag it over and
 * the button. All three check the same thing —the closed extension list and the size limit— and warn
 * about what is invalid in the same way.
 *
 * **What is saved carries no addresses**: `html()` returns the text with the reference by name
 * (`data-adjunto`) and only with the attributes the backend accepts. The `blob:` address seen while
 * writing belongs to the browser and is dropped on save.
 *
 * **The component uploads nothing.** It returns the text and the new files —those inside the text that
 * are not already in the ticket— and the caller uploads them: it lives in `shared`, which cannot depend
 * on any module.
 */
@Component({
  selector: 'app-editor-with-attachments',
  template: `
    <div class="flex flex-col gap-2">
      <div class="flex flex-wrap items-center gap-2">
        <!--
          La etiqueta es la de verdad y apunta al lienzo con su atributo for: es lo que hace que el
          cuadro de escribir se pueda localizar y anunciar como un campo, y no como un adorno
          (sección 8).
        -->
        <label
          [id]="identificador() + '-etiqueta'"
          [for]="identificador()"
          class="text-sm font-medium text-texto"
        >
          {{ label() }}
        </label>

        <!--
          Los botones van en grupo y con su nombre: un lector de pantalla tiene que poder decir que son
          el formato del texto y qué hace cada uno.
        -->
        <div class="ml-auto flex flex-wrap gap-1" role="group" [attr.aria-label]="texts().toolbar">
          @for (button of buttons(); track button.text) {
            <button
              type="button"
              class="inline-flex min-h-9 items-center rounded-md border border-borde-fuerte px-2 text-sm text-texto hover:bg-superficie-suave"
              [attr.aria-label]="button.text"
              [attr.title]="button.text"
              (mousedown)="noRemoveTheFocus($event)"
              (click)="button.apply()"
            >
              <span aria-hidden="true" [class]="button.classValue">{{ button.sample }}</span>
            </button>
          }

          <!--
            **Tag**: inserts the name of a technician or developer into the comment and turns that
            person into a ticket observer (docs/modules/tickets.md, decision 58). It is offered only
            to those who may do it —Support and Development— and only when there is someone to call.
          -->
          @if (canTag() && people().length) {
            <button
              type="button"
              class="inline-flex min-h-9 items-center gap-1 rounded-md border border-borde-fuerte px-2 text-sm text-texto hover:bg-superficie-suave"
              [attr.aria-expanded]="choosingPerson()"
              [attr.title]="texts().tag"
              (mousedown)="noRemoveTheFocus($event)"
              (click)="togglePeople()"
            >
              <span aria-hidden="true">@</span>
              {{ texts().tag }}
            </button>
          }

          <!--
            The attach button is the third door, with the file field inside and hidden: on mobile
            this opens the camera or files, which is what users expect. The field is what receives
            the click, so it works with the keyboard.
          -->
          <label
            class="inline-flex min-h-9 cursor-pointer items-center gap-1 rounded-md border border-borde-fuerte bg-superficie px-2 text-sm text-texto hover:bg-superficie-suave"
          >
            <span aria-hidden="true">📎</span>
            {{ texts().attach }}
            <input #field type="file" multiple class="sr-only" (change)="chooseFiles($event)" />
          </label>
        </div>
      </div>

      <!-- The link is requested with its address and checked before it is inserted. -->
      @if (askingLink()) {
        <div
          class="flex flex-wrap items-end gap-2 rounded-md border border-borde bg-superficie-suave p-2"
        >
          <div class="flex flex-col gap-1">
            <label class="text-xs font-medium text-texto" [for]="identificador() + '-direccion'">
              {{ texts().address }}
            </label>
            <input
              [id]="identificador() + '-direccion'"
              type="text"
              [value]="address()"
              (input)="toWriteTheAddress($event)"
              class="min-h-9 rounded-md border border-borde-fuerte bg-superficie px-2 text-sm text-texto"
            />
          </div>

          <button
            type="button"
            class="inline-flex min-h-9 items-center rounded-md border border-borde-fuerte bg-superficie px-2 text-sm text-texto hover:bg-superficie-suave"
            (click)="putTheLink()"
          >
            {{ texts().addressPut }}
          </button>

          <button
            type="button"
            class="inline-flex min-h-9 items-center rounded-md border border-borde-fuerte bg-superficie px-2 text-sm text-apagado hover:text-texto"
            (click)="closeTheLink()"
          >
            {{ texts().addressCancel }}
          </button>

          @if (linkInvalid()) {
            <p class="text-sm text-peligro" role="alert">{{ texts().addressInvalid }}</p>
          }
        </div>
      }

      <!--
        El buscador de personas: los técnicos y los desarrolladores activos, en botones. Se elige uno y su
        nombre entra donde está el cursor; **la lista entera y no un desplegable**, porque son pocas
        personas y verlas todas de un vistazo es lo que hace rápido llamar a alguien.
      -->
      @if (choosingPerson()) {
        <div
          class="flex flex-col gap-2 rounded-md border border-borde bg-superficie-suave p-2"
          [attr.aria-label]="texts().tagTO"
          role="group"
        >
          <span class="text-xs font-medium text-texto">{{ texts().tagTO }}</span>

          @if (people().length) {
            <div class="flex flex-wrap gap-1">
              @for (person of people(); track person.id) {
                <button
                  type="button"
                  class="inline-flex min-h-9 items-center rounded-md border border-borde-fuerte bg-superficie px-2 text-sm text-texto hover:bg-superficie-suave"
                  (mousedown)="noRemoveTheFocus($event)"
                  (click)="tagTO(person)"
                >
                  {{ person.name }}
                </button>
              }
            </div>
          } @else {
            <p class="text-sm text-apagado">{{ texts().withoutPeople }}</p>
          }

          <button
            type="button"
            class="inline-flex min-h-9 w-fit items-center rounded-md border border-borde-fuerte px-2 text-sm text-apagado hover:text-texto"
            (click)="togglePeople()"
          >
            {{ texts().addressCancel }}
          </button>
        </div>
      }

      <!--
        **Suggestions shown while typing an at-sign** (owner's decision, 2026-09-28): filtered by
        what has been typed —name or email— and **the email is shown next to each one**, which is
        what distinguishes two people with the same name. Choose with the mouse or the keyboard
        (the item is a real button), and **Escape** closes the list without touching the text.
      -->
      @if (canTag() && mentionToMedia() !== null && suggestionsOfMention().length) {
        <div
          class="fixed z-50 flex max-w-[20rem] flex-wrap gap-1 overflow-y-auto rounded-md border border-borde-fuerte bg-superficie p-2 shadow-lg"
          role="listbox"
          [style.left.px]="suggestionsPosition()?.left"
          [style.top.px]="suggestionsPosition()?.top"
          [style.max-height.px]="suggestionsPosition()?.maxHeight"
        >
          @for (person of suggestionsOfMention(); track person.id) {
            <button
              type="button"
              role="option"
              class="inline-flex flex-col items-start rounded-md border border-borde-fuerte bg-superficie px-2 py-1 text-left text-sm text-texto hover:bg-superficie-suave"
              (mousedown)="noRemoveTheFocus($event)"
              (click)="tagFromTheText(person)"
            >
              <span>{{ person.name }}</span>

              @if (person.email) {
                <span class="text-xs text-apagado">{{ person.email }}</span>
              }
            </button>
          }
        </div>
      }

      <!--
        El lienzo. Es un campo de verdad para quien lo lee con un lector de pantalla (su rol y sus
        atributos aria), y por eso las pruebas de interfaz lo encuentran por su etiqueta como
        cualquier otro campo.
      -->
      <div
        #canvas
        [id]="identificador()"
        [attr.contenteditable]="disabled() ? 'false' : 'true'"
        role="textbox"
        aria-multiline="true"
        [attr.aria-labelledby]="identificador() + '-etiqueta'"
        [attr.aria-describedby]="help() ? identificador() + '-ayuda' : null"
        [attr.aria-disabled]="disabled() ? 'true' : null"
        (input)="toWrite(); toWriteInTheCanvas()"
        (keydown.escape)="closeTheSuggestions()"
        (paste)="paste($event)"
        (dragover)="dragging($event)"
        (dragleave)="leaving()"
        (drop)="drop($event)"
        (blur)="toExit()"
        [class]="classesOfCanvas()"
      ></div>

      @if (error()) {
        <p class="text-sm text-peligro" role="alert">{{ error() }}</p>
      } @else if (help()) {
        <p [id]="identificador() + '-ayuda'" class="text-sm text-apagado">{{ help() }}</p>
      }
    </div>
  `,
})
export class EditorWithAttachments {
  readonly identificador = input.required<string>();
  readonly label = input.required<string>();
  readonly help = input('');
  readonly texts = input.required<EditorWithAttachmentsTexts>();
  readonly disabled = input(false);

  /**
   * The addresses of attachments already in the ticket, **by file name**: what was uploaded at some point
   * and must be shown again when editing (the screen requests them with the session and caches them,
   * `docs/modules/tickets.md`, section 2.3).
   */
  readonly addresses = input<ReadonlyMap<string, string>>(new Map());

  /**
   * Who can be tagged: active technicians and developers, the same list as assignees
   * (`GET /api/tickets/assignees`). Empty means tagging is not offered.
   */
  readonly people = input<readonly EditorPerson[]>([]);

  /** Whether this person can tag: **Support and Development**, and nobody else (decision 59). */
  readonly canTag = input(false);

  /** Whether the people search is open. */
  protected readonly choosingPerson = signal(false);

  /**
   * What is being written after the `@`, if a mention is being written.
   *
   * `null` means "there is no half-written mention": it is what turns the suggestion list on and off
   * while typing (decision 74). It is stored **without the at-sign**.
   */
  protected readonly mentionToMedia = signal<string | null>(null);

  /**
   * Where the suggestion list is shown, **next to the cursor** (decision 89): it is calculated with
   * `colocacionDeLasSugerencias` every time a key is pressed, because the cursor moves.
   */
  protected readonly suggestionsPosition = signal<{
    left: number;
    top: number;
    maxHeight: number;
  } | null>(null);

  /** The people matching what has been written after the `@`, by name or email. */
  protected readonly suggestionsOfMention = computed<readonly EditorPerson[]>(() => {
    const written = (this.mentionToMedia() ?? '').trim().toLowerCase();
    const people = this.people();

    const fit = written
      ? people.filter(
          (person) =>
            person.name.toLowerCase().includes(written) ||
            (person.email ?? '').toLowerCase().includes(written),
        )
      : people;

    // **What starts with the typed text comes first** (and by name before email): when searching for
    // "At-sign": what is wanted is whoever is named that, not whoever has it in the middle. It is sorted rather than
    // only filtered because the list has a limit, and with many similar names the one being sought can
    // end up outside the first ones —it happened in the at-sign test, with accounts from other runs—.
    const sorted = written ? [...fit].sort((to, b) => size(to) - size(b)) : fit;

    // **A limit**: the list is shown while typing, it is not a separate search.
    return sorted.slice(0, 8);

    function size(person: EditorPerson): number {
      const name = person.name.toLowerCase();
      const email = (person.email ?? '').toLowerCase();

      if (name.startsWith(written)) return 0;
      if (email.startsWith(written)) return 1;

      return 2;
    }
  });

  /** The text being written, **already ready to save**, two-way. */
  readonly value = model<string>('');

  /** The new files inside the text: the ones to upload when submitting. */
  readonly files = signal<readonly File[]>([]);

  protected readonly error = signal('');
  protected readonly askingLink = signal(false);
  protected readonly address = signal('');
  protected readonly linkInvalid = signal(false);

  private readonly active = signal(false);
  private readonly canvas = viewChild<ElementRef<HTMLElement>>('canvas');

  /** The files attached here, by name. */
  private readonly newValue = new Map<string, File>();

  /** And their temporary address while writing, also by name. */
  private readonly temporary = new Map<string, string>();

  /** The last thing painted in the canvas, to avoid painting it again when its own change is heard. */
  private lastPainted = '';

  /** The selection from when "Link" was pressed: the address field takes focus. */
  private rangeSaved: Range | null = null;

  constructor() {
    // Lines are separated with `<p>`, which is what the whitelist accepts: the browser, unless told
    // otherwise, inserts `<div>`, and although it is converted on save, it is better for the canvas to have
    // the saved shape from the start.
    if (typeof document.execCommand === 'function') {
      document.execCommand('defaultParagraphSeparator', false, 'p');
      // And formatting is applied with tags, not inline `style`, which is not in the whitelist.
      document.execCommand('styleWithCSS', false, 'false');
    }

    effect(() => {
      const value = this.value();
      // It is also read here so the preview resolves as soon as the address arrives.
      this.addresses();

      const elemento = this.canvas()?.nativeElement;
      if (!elemento) {
        return;
      }

      if (value !== this.lastPainted) {
        this.lastPainted = value;
        elemento.innerHTML = value ?? '';
        this.trackInnerFiles(elemento);
      }

      this.resolver(elemento);
    });
  }

  // ------------------------------------------------------------------ what it returns

  /** The canvas text, ready to save: without addresses and only with what the backend accepts. */
  html(): string {
    const elemento = this.canvas()?.nativeElement;

    return elemento ? htmlSavable(elemento) : '';
  }

  /** What the text says, without tags: this determines whether a comment is empty. */
  textPlain(): string {
    return (this.canvas()?.nativeElement.textContent ?? '').trim();
  }

  /** Clears the canvas and forgets its files: what is done after submitting the comment. */
  clean(): void {
    const elemento = this.canvas()?.nativeElement;

    this.revokeTemporary();
    this.newValue.clear();
    this.files.set([]);
    this.error.set('');
    this.lastPainted = '';

    if (elemento) {
      elemento.innerHTML = '';
    }

    this.value.set('');
  }

  // ------------------------------------------------------------------ attachments

  /**
   * Collects what was pasted: **a file, or text**.
   *
   * What is pasted with formatting —the HTML of an email, something from Word— **is pasted as plain
   * text**: it would bring tags not in the whitelist, and the whole comment would be rejected because
   * of something the person did not write. Line breaks are respected, which is what is visible when
   * pasting.
   *
   * A pasted **file** (a screenshot, something copied from the file explorer) does enter, and enters as
   * an attachment, at the cursor position.
   */
  protected paste(event: ClipboardEvent): void {
    const files = Array.from(event.clipboardData?.files ?? []);
    if (files.length) {
      event.preventDefault();
      this.meter(files);
      return;
    }

    const text = event.clipboardData?.getData('text/plain') ?? '';
    if (!text) {
      return;
    }

    event.preventDefault();
    this.insertHtml(textAsHtml(text));
    this.update();
  }

  protected dragging(event: DragEvent): void {
    // Without this, the browser opens the file in a tab instead of letting it drop here.
    event.preventDefault();
    this.active.set(true);
  }

  protected leaving(): void {
    this.active.set(false);
  }

  protected drop(event: DragEvent): void {
    event.preventDefault();
    this.active.set(false);

    this.meter(Array.from(event.dataTransfer?.files ?? []));
  }

  protected chooseFiles(event: Event): void {
    const field = event.target as HTMLInputElement;
    this.meter(Array.from(field.files ?? []));
    // The field is cleared so choosing the same file twice triggers the change again.
    field.value = '';
  }

  /**
   * Inserts the valid files **at the cursor position**, each with its preview.
   *
   * What is invalid is reported with the usual notice and does not enter: the closed extension list and
   * the size limit are the same across the three doors (decision 43).
   */
  private meter(newValue: readonly File[]): void {
    const rejected: string[] = [];
    const allowed: File[] = [];

    for (const file of newValue) {
      if (!extensionAllowed(file.name) || file.size > MAX_FILE_BYTES) {
        rejected.push(file.name);
        continue;
      }

      allowed.push(file);
    }

    this.error.set(
      rejected.length ? `${this.texts().rejectionNotice} ${rejected.join(', ')}` : '',
    );

    if (!allowed.length) {
      return;
    }

    // The cursor is placed at the end if focus is not inside: this makes the attach button
    // insert the file into the text even when focus is on the button itself.
    this.prepareTheCursor();

    for (const file of allowed) {
      const url = URL.createObjectURL(file);

      this.newValue.set(file.name, file);
      this.temporary.set(file.name, url);

      this.insertHtml(this.reference(file.name, url));
    }

    this.update();
  }

  /** How an attachment looks inside the canvas, with its temporary address. */
  private reference(name: string, url: string): string {
    const escaped = escapeAttribute(name);

    if (isImage(name)) {
      return `<img data-adjunto="${escaped}" src="${url}" alt="${escaped}" class="${PREVIEW_CLASS}">`;
    }

    if (isVideo(name)) {
      // **With controls here**: while writing, what is attached can be checked, and the large viewer does
      // not exist in this box; when reading, the video comes with its play button and the viewer.
      return `<video data-adjunto="${escaped}" src="${url}" controls class="${PREVIEW_CLASS}"></video>`;
    }

    return `<a data-adjunto="${escaped}" href="${url}">${escapeText(name)}</a>`;
  }

  /**
   * Resolves each reference to its address: the temporary one for what was just attached, or the one
   * the screen brought for an attachment already in the ticket.
   *
   * What cannot be resolved **is not left silent**: it is marked, because a file named in the text that
   * is not there is what is seen when an upload fails (decision 44).
   */
  private resolver(elemento: HTMLElement): void {
    for (const attachment of Array.from(elemento.querySelectorAll<HTMLElement>('[data-adjunto]'))) {
      const name = attachment.getAttribute('data-adjunto') ?? '';
      const url = this.temporary.get(name) ?? this.addresses().get(name);

      if (!url) {
        if (!attachment.classList.contains(MISSING_CLASS)) {
          attachment.replaceWith(this.missingMarker(name));
        }
        continue;
      }

      if (attachment.tagName === 'IMG' || attachment.tagName === 'VIDEO') {
        attachment.setAttribute('src', url);
        attachment.className = PREVIEW_CLASS;
        if (attachment.tagName === 'IMG') {
          attachment.setAttribute('alt', name);
        } else {
          attachment.setAttribute('controls', '');
        }
        continue;
      }

      attachment.setAttribute('href', url);
      attachment.className = 'text-primario underline';
    }
  }

  /** The box saying that file is missing, where it was. */
  private missingMarker(name: string): HTMLElement {
    const brand = document.createElement('span');

    brand.className = `${MISSING_CLASS} mx-1 inline-flex items-center gap-1 rounded-md border border-aviso bg-aviso-suave px-2 py-0.5 text-xs text-aviso`;
    brand.textContent = `${this.texts().attachmentNotUploaded}: ${name || '—'}`;

    return brand;
  }

  /** The new files inside the text right now, in the order they appear. */
  private trackInnerFiles(elemento: HTMLElement): void {
    const inside: File[] = [];

    for (const attachment of Array.from(elemento.querySelectorAll<HTMLElement>('[data-adjunto]'))) {
      const file = this.newValue.get(attachment.getAttribute('data-adjunto') ?? '');
      if (file) {
        inside.push(file);
      }
    }

    this.files.set(inside);
  }

  // ------------------------------------------------------------------ the text

  protected toWrite(): void {
    this.update();
  }

  /** What changed the text: the saveable HTML is extracted and the files inside are reviewed. */
  private update(): void {
    const elemento = this.canvas()?.nativeElement;
    if (!elemento) {
      return;
    }

    const html = htmlSavable(elemento);
    this.lastPainted = html;
    this.value.set(html);
    this.trackInnerFiles(elemento);
  }

  protected toExit(): void {
    this.active.set(false);
  }

  // ------------------------------------------------------------------ the bar

  /** The buttons, with what they do. Assembled in the component to avoid repeating the template. */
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
        apply: () => this.format('bold'),
      },
      {
        text: this.texts().italic,
        sample: 'C',
        classValue: 'italic',
        apply: () => this.format('italic'),
      },
      {
        text: this.texts().underline,
        sample: 'S',
        classValue: 'underline',
        apply: () => this.format('underline'),
      },
      {
        text: this.texts().strikethrough,
        sample: 'T',
        classValue: 'line-through',
        apply: () => this.format('strikeThrough'),
      },
      {
        text: this.texts().bulletList,
        sample: '≡',
        classValue: '',
        apply: () => this.format('insertUnorderedList'),
      },
      {
        text: this.texts().numberedList,
        sample: '1.',
        classValue: '',
        apply: () => this.format('insertOrderedList'),
      },
      { text: this.texts().link, sample: '↗', classValue: '', apply: () => this.openTheLink() },
    ];
  }

  /**
   * The buttons **do not take focus away from the canvas**: the selection is what they act on, and a
   * button that takes the selection when pressed is useless.
   */
  /**
   * Looks at what is written before the cursor: if it is an `@` followed by anything —no spaces— it opens
   * the suggestion list filtered by that (decision 74). If not, it closes it.
   *
   * It is read from the canvas text and not from a separate field because the mention **goes inside the
   * comment**: it is what is being written, and what must be replaced when choosing someone.
   */
  protected toWriteInTheCanvas(): void {
    const range = this.rangeCurrent();
    const nodo = range?.startContainer;

    if (!range || !nodo || nodo.nodeType !== Node.TEXT_NODE) {
      this.mentionToMedia.set(null);

      return;
    }

    const written = mentionWritten((nodo.textContent ?? '').slice(0, range.startOffset));

    this.mentionToMedia.set(written);

    // **And the list appears where the cursor is** (decision 89), not above the comment block.
    this.suggestionsPosition.set(written === null ? null : this.positionNextToCursor(range));
  }

  /** Where to put the list: the cursor rectangle, passed through the pure helper. */
  private positionNextToCursor(
    range: Range,
  ): { left: number; top: number; maxHeight: number } | null {
    const box = range.getBoundingClientRect();
    if (!box.width && !box.height) {
      // A cursor with no box (rare, but it happens) gives nowhere to put it: better not to show it in the wrong place.
      return null;
    }

    return suggestionsPlacement(
      { left: box.left, top: box.top, below: box.bottom },
      LIST_HEIGHT,
      { width: window.innerWidth, height: window.innerHeight },
    );
  }

  /** Closes the suggestion list without choosing anyone; what was written stays as is. */
  protected closeTheSuggestions(): void {
    this.mentionToMedia.set(null);
    this.suggestionsPosition.set(null);
  }

  /**
   * Inserts the mention **in place of the `@` being written**: it deletes the at-sign and what was typed
   * after it, and leaves the name. This way what remains in the comment is the mention, not `@sop` plus
   * the name.
   */
  protected tagFromTheText(person: EditorPerson): void {
    const written = this.mentionToMedia() ?? '';
    const range = this.rangeCurrent();

    if (range && range.startContainer.nodeType === Node.TEXT_NODE) {
      // The `@` and whatever was typed after it are deleted, since that is what is being replaced.
      const deleted = document.createRange();
      const nodo = range.startContainer;
      const fromValue = Math.max(0, range.startOffset - written.length - 1);

      deleted.setStart(nodo, fromValue);
      deleted.setEnd(nodo, range.startOffset);
      deleted.deleteContents();

      const selection = document.getSelection();
      selection?.removeAllRanges();
      selection?.addRange(deleted);
    }

    this.tagTO(person);
  }

  /** Opens or closes the people search. */
  protected togglePeople(): void {
    this.choosingPerson.update((open) => !open);
  }

  /**
   * Inserts the mention at the cursor.
   *
   * What is written is **the identifier and the name**: the identifier is the datum —it is what is saved
   * and what the watch points to— and the name is what is read. A space follows, so writing can continue
   * without sticking to the mention.
   */
  protected tagTO(person: EditorPerson): void {
    const name = escapeText(person.name);

    this.insertHtml(`<span ${MENTION_ATTRIBUTE}="${person.id}">${name}</span>&nbsp;`);
    this.choosingPerson.set(false);
    this.canvas()?.nativeElement.focus();
  }

  protected noRemoveTheFocus(event: Event): void {
    event.preventDefault();
  }

  /** Applies a formatting command to the selection. */
  private format(order: string): void {
    const elemento = this.canvas()?.nativeElement;
    if (!elemento) {
      return;
    }

    if (typeof document.execCommand !== 'function') {
      return;
    }

    // Formatting is applied with tags, not inline `style`, which is not in the whitelist.
    document.execCommand('styleWithCSS', false, 'false');
    elemento.focus();
    document.execCommand(order, false);
    this.update();
  }

  private openTheLink(): void {
    this.rangeSaved = this.rangeCurrent();
    this.address.set('');
    this.linkInvalid.set(false);
    this.askingLink.set(true);
  }

  protected toWriteTheAddress(event: Event): void {
    this.address.set((event.target as HTMLInputElement).value);
    this.linkInvalid.set(false);
  }

  protected closeTheLink(): void {
    this.askingLink.set(false);
    this.linkInvalid.set(false);
    this.rangeSaved = null;
  }

  /**
   * Puts the link over the selection, or inserts it with its address if nothing was selected.
   *
   * **The address is checked first**: anything not starting with `http`, `https` or `mailto` is not
   * inserted and the reason is explained, instead of rejecting the whole comment when saving.
   */
  protected putTheLink(): void {
    const target = this.address().trim();

    if (!addressAllowed(target)) {
      this.linkInvalid.set(true);
      return;
    }

    this.restoreTheRange();
    this.insertHtml(`<a href="${escapeAttribute(target)}">${escapeText(target)}</a>`, true);
    this.closeTheLink();
    this.update();
  }

  // ------------------------------------------------------------------ the cursor

  /** Places the cursor at the end if focus is not inside the canvas: the file lands where it should. */
  private prepareTheCursor(): void {
    const elemento = this.canvas()?.nativeElement;
    if (!elemento) {
      return;
    }

    const selection = document.getSelection();
    if (selection && selection.rangeCount && elemento.contains(selection.anchorNode)) {
      return;
    }

    elemento.focus();

    const range = document.createRange();
    range.selectNodeContents(elemento);
    range.collapse(false);

    selection?.removeAllRanges();
    selection?.addRange(range);
  }

  /** The current range, or one at the end of the canvas. */
  private rangeCurrent(): Range | null {
    const elemento = this.canvas()?.nativeElement;
    if (!elemento) {
      return null;
    }

    const selection = document.getSelection();
    if (selection && selection.rangeCount && elemento.contains(selection.anchorNode)) {
      return selection.getRangeAt(0).cloneRange();
    }

    const range = document.createRange();
    range.selectNodeContents(elemento);
    range.collapse(false);

    return range;
  }

  private restoreTheRange(): void {
    const range = this.rangeSaved;
    if (!range) {
      return;
    }

    const selection = document.getSelection();
    selection?.removeAllRanges();
    selection?.addRange(range);
  }

  /**
   * Inserts HTML at the cursor.
   *
   * It is `execCommand('insertHTML')` when the browser has it —which inserts at the cursor position
   * respecting the selection— and manual when it does not (jsdom, which unit tests run on, does not
   * implement it).
   */
  private insertHtml(html: string, onSelection = false): void {
    const elemento = this.canvas()?.nativeElement;
    if (!elemento) {
      return;
    }

    this.prepareTheCursor();

    if (typeof document.execCommand === 'function') {
      document.execCommand('insertHTML', false, html);
      return;
    }

    const range = this.rangeCurrent();
    if (!range) {
      return;
    }

    if (onSelection && !range.collapsed) {
      range.deleteContents();
    }

    const nodo = range.createContextualFragment(html);
    const last = nodo.lastChild;
    range.insertNode(nodo);

    if (last) {
      const after = document.createRange();
      after.setStartAfter(last);
      after.collapse(true);

      const selection = document.getSelection();
      selection?.removeAllRanges();
      selection?.addRange(after);
    }
  }

  private revokeTemporary(): void {
    for (const url of this.temporary.values()) {
      URL.revokeObjectURL(url);
    }

    this.temporary.clear();
  }

  /** The canvas, with the field style and the drag style on top. */
  protected classesOfCanvas(): string {
    const base = [
      'min-h-24 rounded-md border px-3 py-2 text-sm text-texto whitespace-pre-line',
      '[&_img]:max-w-full [&_img]:rounded-md [&_video]:max-w-full [&_ul]:list-disc [&_ul]:pl-5 [&_ol]:list-decimal [&_ol]:pl-5',
      this.active() ? 'border-primario bg-superficie-suave' : 'border-borde-fuerte bg-superficie',
      this.disabled() ? 'opacity-60' : '',
    ];

    return base.join(' ');
  }
}
