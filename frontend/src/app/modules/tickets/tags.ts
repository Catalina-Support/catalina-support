export { interpolate } from '../../shared/texts';

import type { Texts } from '../../core/i18n/es';
import { dateIso } from '../../shared/dates';
import type { Category, Summary, Subcategory } from './tickets.service';
import type { Language } from '../../core/i18n/translation.service';
import type { SwitchOption } from '../../shared/components/switch';
import type { SelectOption } from '../../shared/components/select';

/**
 * The labels of the `tickets` module, **and a ticket's tags**.
 *
 * Statuses are **closed values**, the same ones the backend validates
 * (`docs/modules/tickets.md`, section 2.4), and they are here only once so that the inbox, the detail
 * and the history say the same thing.
 *
 * The name is shared on purpose: in this module "label" is both the label of a status and
 * a ticket's free tag (`red-wifi`). The second one lives here because it is **a screen
 * rule** —it is normalized while typing— and it has to be testable on its own
 * (`docs/modules/tickets.md`, section 2.3.2).
 */

/** The six statuses of the main ticket. */
export const STATES_OF_MAIN = [
  'new',
  'assigned',
  'in_progress',
  'waiting',
  'escalated',
  'resolved',
  'closed',
] as const;

/** The four of the internal one: the internal one **is** the escalation and its closure is shared. */
export const STATES_OF_INTERNAL = ['new', 'assigned', 'in_progress', 'waiting', 'resolved'] as const;

/** For filters and chips: the closed internal one is presented as `closed`, even if in the database it is still resolved. */
export const STATES_OF_INTERNAL_FILTER = [...STATES_OF_INTERNAL, 'closed'] as const;

/** The attachment types that can be viewed inside the ticket. Everything else is always downloaded. */
const PREVISUALIZABLES = ['png', 'jpg', 'jpeg', 'gif', 'webp', 'pdf'];

/**
 * What a status is called.
 *
 * **The user does not read internal jargon** (`docs/interface-and-experience.md`, section 3.5): for them
 * `escalated` is "In progress", because they have no reason to know it has gone to Development. Support,
 * Development and the Administrator see the real status, which is what they need to work.
 */
export function labelOfState(texts: Texts, state: string, isUser: boolean): string {
  const states = texts.estados as Record<string, string>;

  if (isUser) {
    const own = texts.estadosDelUsuario as Record<string, string>;
    return own[state] ?? states[state] ?? state;
  }

  return states[state] ?? state;
}

/** The status chips: all, and those that apply to that ticket type. */
export function optionsOfState(
  texts: Texts,
  internal: boolean,
  isUser: boolean,
): readonly SwitchOption[] {
  const states = internal ? STATES_OF_INTERNAL_FILTER : STATES_OF_MAIN;

  return [
    { value: '', label: texts.tickets.todosLosEstados },
    ...states.map((state) => ({
      value: state,
      label: labelOfState(texts, state, isUser),
    })),
  ];
}

/** The file type, lowercase and without the dot. */
export function extensionOf(name: string): string {
  const parts = name.toLowerCase().split('.');
  return parts.length > 1 ? parts[parts.length - 1] : '';
}

/** Whether that attachment can be viewed inside the ticket: images and PDF. */
export function canBePreviewed(name: string): boolean {
  return PREVISUALIZABLES.includes(extensionOf(name));
}

/** A weight in something readable: "203 KB", "1.2 MB". */
export function size(bytes: number): string {
  if (bytes < 1024) {
    return `${bytes} B`;
  }
  if (bytes < 1024 * 1024) {
    return `${Math.round(bytes / 1024)} KB`;
  }

  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}

/**
 * A date with its time in a readable ISO format: "2026-09-24 16:30".
 *
 * The format is the same in Spanish and English (owner's decision, 2026-11-05): a date
 * does not change order when the language changes. The time is still the installation's, which arrives in
 * `zona` (the public brand): a ticket stored in UTC is read at the time it is where the help
 * desk is, and not at the viewer's time. If `zona` does not arrive or `Intl` does not know it, it falls back to the browser's
 * without throwing (`shared/fechas.ts`).
 */
export function dateHour(iso: string | undefined, _language: Language, zone?: string): string {
  return dateIso(iso, zone);
}

/** A person's full name, which is how they are known. */
export function nameOf(person: { name: string; lastName: string } | undefined): string {
  if (!person) {
    return '';
  }

  return `${person.name} ${person.lastName}`.trim();
}

/**
 * Fills a sentence with its data: `{quien} changed the status to {estado}`.
 *
 * History sentences carry names and statuses inside, and translating them cannot mean assembling the
 * text in pieces in the code: in English the order changes. So the whole sentence lives in the dictionary and
 * here only the slots are replaced.
 */
/**
 * The text of one of the AI engine's two summaries. It keeps the language it was written in:
 * changing the global language neither erases nor hides already generated information.
 *
 * The content only appears when it belongs to the current version and is ready. While it is generated,
 * if the engine is unavailable or if it exhausted its retries, "—" is presented; the detail shows the
 * status separately and the lists remain clean.
 */
export function textOfSummary(
  summary: Summary | undefined,
  _language: Language,
  texts: Texts,
): string {
  if (!summary) {
    return texts.tickets.resumenVacio;
  }

  if (summary.state !== 'ready') {
    return texts.tickets.resumenVacio;
  }

  return (summary.text ?? '').trim() || texts.tickets.resumenVacio;
}

/**
 * Who can edit the ticket —the subject, the description **and the category**—.
 *
 * It is the rule the record reuses for the text and the category (and why the assignment pattern was
 * chosen): **the requester on their own and Support**; **Development does not write on the main ticket** and
 * **the Administrator does not touch it** (`docs/interface-and-experience.md`, section 3.4). A **closed ticket is
 * not edited** —it is reopened first— and the internal one is not touched: its subject, description and category are
 * the main ticket's.
 *
 * **Tags no longer go through here**: they have their own rule (`puedeEtiquetarElTicket`), because both
 * teams set them and each from their own ticket (decision 85).
 */
export function canEditTheTicket(options: {
  readonly readOnly: boolean;
  readonly closed: boolean;
  readonly internal: boolean;
  readonly isSupport: boolean;
  readonly isUser: boolean;
  readonly isOwn: boolean;
}): boolean {
  if (options.readOnly || options.closed || options.internal) {
    return false;
  }

  return options.isSupport || (options.isUser && options.isOwn);
}

/**
 * Who can **tag** a ticket.
 *
 * Tags belong to **the main ticket** and the internal one inherits them (decision 67), and **both
 * teams** set them (decision 85): **Support from the main ticket** and **Development from the internal one**, each
 * from the ticket they work on. The user neither sets them nor sees them (decision 82) and the Administrator
 * watches without buttons. A **closed ticket is not tagged**: it is reopened first.
 */
export function canTagTheTicket(options: {
  readonly readOnly: boolean;
  readonly closed: boolean;
  readonly internal: boolean;
  readonly isSupport: boolean;
  readonly isDevelopment: boolean;
}): boolean {
  if (options.readOnly || options.closed) {
    return false;
  }

  return options.internal ? options.isDevelopment : options.isSupport;
}

/** The roles that can work on a ticket, for the list of assignees. */
export function optionsOfOwner(
  texts: Texts,
  people: readonly { id: number; label: string }[],
): readonly SelectOption[] {
  return people.map((person) => ({
    value: String(person.id),
    label: person.label,
    group: texts.tickets.responsable,
  }));
}

// ------------------------------------------------------------------ a ticket's tags

/**
 * A tag's limit, in characters: **32**, and the backend checks it with `tickets.tag.tooLong`.
 *
 * The screen applies it on the field itself (`maxlength`), which is kinder than letting someone type and
 * answering with an error; the backend checks it again, because a limit that only lives in the
 * browser is not a limit.
 */
export const LIMIT_OF_LABEL = 32;

/**
 * Normalizes a tag the way people write it.
 *
 * **Lowercase, with hyphens instead of spaces and without accents** (decision 68): `Red Wifi` ends up as
 * `red-wifi`, and anything that is not an unaccented letter, a number or a hyphen is dropped. It is done **while typing**,
 * so that whoever writes sees what it will become and nobody sends `Wifi_Red` and `wifi-red` as two different
 * things. **The backend normalizes again** —that is its job, and it is what guarantees that two doors
 * end up in the same place—; this function exists so that the person sees it before sending it.
 *
 * Repeated hyphens are joined and edge ones are removed: `red--wifi-` and `red-wifi` are the
 * same tag, and leaving two ways to write it is exactly what normalization avoids.
 */
export function normalizeLabel(text: string): string {
  return cleanLabel(text)
    .replace(/-+/g, '-')
    .replace(/^-+|-+$/g, '');
}

/**
 * The same cleanup, **but without joining or trimming the hyphens**: it is the one applied while typing.
 *
 * If the trailing hyphen were trimmed while typing, writing `red wifi` would give `red` —the space
 * becomes a hyphen and the hyphen is dropped— and the second word would stick to the first: `redwifi`. With
 * this variant the field shows `red-wifi` while typing, and the final form is given by
 * `normalizarEtiqueta` when adding the tag.
 */
export function normalizeToWrite(text: string): string {
  return cleanLabel(text);
}

/** The common cleanup: no accents, lowercase, spaces to hyphens and out with what is not valid. */
function cleanLabel(text: string): string {
  return (
    text
      .normalize('NFD')
      // Accents arrive as loose marks after decomposition: they are removed, not replaced.
      .replace(/[\u0300-\u036f]/g, '')
      .toLowerCase()
      .replace(/\s+/g, '-')
      .replace(/[^a-z0-9-]/g, '')
  );
}

/**
 * The tags inside a text written in one go.
 *
 * The tag field closes with **Enter or comma**, and it also accepts pasting several separated by
 * spaces: this is what turns what is written into the real list of tags.
 */
export function labelsOfText(text: string): readonly string[] {
  return text
    .split(/[\s,]+/)
    .map(normalizeLabel)
    .filter(Boolean);
}

/**
 * Adds tags to the ones already there, **without duplicates** and normalizing whatever arrives.
 *
 * It is what the creation form and the record need: pressing a suggestion or writing the same one twice cannot
 * leave two identical tags, and the database would not allow it either (`UNIQUE (ticket_id, tag)`).
 */
export function labelsUnique(
  current: readonly string[],
  newValue: readonly string[],
): readonly string[] {
  const result = [...current];
  const views = new Set(current);

  for (const label of newValue) {
    const clean = normalizeLabel(label);
    if (clean && !views.has(clean)) {
      views.add(clean);
      result.push(clean);
    }
  }

  return result;
}

/**
 * The category selector options, with the first one to put in front.
 *
 * The creation form puts an empty option in front that **cannot be chosen**, so that the category is
 * truly required: until someone chooses, the selector says "Choose a category".
 */
export function optionsOfCategory(
  texts: Texts,
  categories: readonly Category[],
  first?: SelectOption,
): readonly SelectOption[] {
  return [
    ...(first ? [first] : []),
    ...categories.map((category) => ({
      value: String(category.id),
      label: category.name,
      group: texts.tickets.categoria,
    })),
  ];
}

/**
 * The subcategory selector options. The first empty option, as in the category, makes the
 * requirement visible; the caller decides when the selector is required.
 */
export function optionsOfSubcategory(
  texts: Texts,
  subcategories: readonly Subcategory[],
  first?: SelectOption,
): readonly SelectOption[] {
  return [
    ...(first ? [first] : []),
    ...subcategories.map((subcategory) => ({
      value: String(subcategory.id),
      label: subcategory.name,
      group: texts.tickets.subcategoria,
    })),
  ];
}
