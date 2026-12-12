import { ES } from '../../core/i18n/es';
import { EN } from '../../core/i18n/en';
import {
  STATES_OF_INTERNAL,
  STATES_OF_INTERNAL_FILTER,
  STATES_OF_MAIN,
  labelOfState,
  labelsOfText,
  labelsUnique,
  dateHour,
  interpolate,
  nameOf,
  normalizeToWrite,
  normalizeLabel,
  optionsOfCategory,
  optionsOfState,
  size,
  canEditTheTicket,
  canTagTheTicket,
  canBePreviewed,
  textOfSummary,
} from './tags';

describe('the labels of the tickets module', () => {
  it('the user reads their statuses, and **does not read internal jargon**', () => {
    // For the user, `escalated` is "In progress": they have no reason to know it has gone to Development
    // (docs/interface-and-experience.md, section 3.5).
    expect(labelOfState(ES, 'new', true)).toBe('Recibido');
    expect(labelOfState(ES, 'escalated', true)).toBe('En curso');
    expect(labelOfState(ES, 'waiting', true)).toBe('Esperándote');
    expect(labelOfState(EN, 'waiting', true)).toBe('Waiting for you');
    expect(labelOfState(ES, 'escalated', true)).not.toContain('escal');
  });

  it('those who work with tickets see the real status', () => {
    expect(labelOfState(ES, 'escalated', false)).toBe('Escalado');
    expect(labelOfState(ES, 'in_progress', false)).toBe('En progreso');
    expect(labelOfState(ES, 'waiting', false)).toBe('Esperando');
    expect(labelOfState(EN, 'waiting', false)).toBe('Waiting');
  });

  it('an unknown status is shown as is, instead of disappearing', () => {
    expect(labelOfState(ES, 'cancelado', false)).toBe('cancelado');
  });

  it('the internal ticket has no `escalated` among its statuses: the internal ticket **is** the escalation', () => {
    expect(STATES_OF_MAIN).toContain('escalated');
    expect(STATES_OF_MAIN).toContain('assigned');
    expect(STATES_OF_INTERNAL).not.toContain('escalated');
    expect(STATES_OF_INTERNAL).toContain('assigned');
    expect(STATES_OF_INTERNAL.length).toBe(5);
  });

  it('the status chips carry "all" in front and so do the ticket type chips', () => {
    const ofMain = optionsOfState(ES, false, false);

    expect(ofMain[0].value).toBe('');
    expect(ofMain.map((option) => option.value)).toContain('escalated');

    const ofInternal = optionsOfState(ES, true, false);
    expect(ofInternal.map((option) => option.value)).not.toContain('escalated');
    expect(STATES_OF_INTERNAL_FILTER).toContain('closed');

    const ofUser = optionsOfState(ES, false, true);
    expect(ofUser.find((option) => option.value === 'waiting')?.label).toBe('Esperándote');
  });

  it('only images and PDFs are previewed: everything else is downloaded', () => {
    for (const name of ['captura.png', 'foto.JPG', 'informe.pdf', 'dibujo.webp']) {
      expect(canBePreviewed(name)).toBe(true);
    }

    for (const name of ['hoja.xlsx', 'notas.txt', 'comprimido.zip', 'dibujo.svg']) {
      expect(canBePreviewed(name)).toBe(false);
    }
  });

  it('the size is shown in a readable unit', () => {
    expect(size(300)).toBe('300 B');
    expect(size(2048)).toBe('2 KB');
    expect(size(2 * 1024 * 1024)).toBe('2.0 MB');
  });
});

describe('the phrases and the dates', () => {
  it('a phrase is filled with its data, without assembling it in pieces', () => {
    expect(interpolate('{quien} lo pasó a «{estado}»', { who: 'Ana', state: 'En curso' })).toBe(
      'Ana lo pasó a «En curso»',
    );
  });

  it('a placeholder without data stays empty, not with braces', () => {
    expect(interpolate('{quien} lo cerró', {})).toBe(' lo cerró');
  });

  it('the date includes its time and uses ISO format, the same in both languages', () => {
    const written = dateHour('2026-09-24T16:30:00Z', 'es');

    expect(written).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/);
    expect(written).not.toContain('T');
    expect(dateHour('2026-09-24T16:30:00Z', 'en')).toBe(written);
  });

  // **The installation's time zone rules**: the installation has a configurable zone —an IANA name—
  // and it decides how all dates are read. Stored ones remain in UTC; what changes is
  // the time at which they are read, and not the viewer's.
  it('a UTC timestamp is read with the day it is in the installation zone', () => {
    // `2026-09-30T02:00:00Z` is **the 29th at 21:00** in Guayaquil: the day changes, which is exactly the
    // bug this fixes.
    expect(dateHour('2026-09-30T02:00:00Z', 'es', 'America/Guayaquil')).toBe('2026-09-29 21:00');
    expect(dateHour('2026-09-30T02:00:00Z', 'en', 'America/Guayaquil')).toBe('2026-09-29 21:00');
  });

  it('the installation zone overrides the browser zone of the viewer', () => {
    // The same timestamp read in two installation zones: the browser can only be in one, so
    // at least one of the two readings proves that the zone passed in is used and not its own.
    expect(dateHour('2026-09-30T02:00:00Z', 'es', 'America/Guayaquil')).toBe('2026-09-29 21:00');
    expect(dateHour('2026-09-30T02:00:00Z', 'es', 'Pacific/Kiritimati')).toBe('2026-09-30 16:00');
  });

  // The timestamp is public: if the zone does not arrive —or a name `Intl` does not know arrives— it is read with the
  // browser's, which is what was done before, instead of leaving the list unpainted.
  it('without a zone it falls back to the browser one, and does not crash', () => {
    const iso = '2026-09-30T02:00:00Z';
    const inTheBrowser = dateHour(iso, 'es');

    expect(inTheBrowser).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/);
    expect(dateHour(iso, 'en')).toBe(inTheBrowser);
    expect(dateHour(iso, 'es', '')).toBe(inTheBrowser);
    expect(dateHour(iso, 'es', '   ')).toBe(inTheBrowser);
    expect(dateHour(iso, 'es', 'Zona/Que-No-Existe')).toBe(inTheBrowser);
  });

  it('without a date nothing is invented', () => {
    expect(dateHour(undefined, 'es')).toBe('');
    expect(dateHour('esto no es una fecha', 'es')).toBe('');
  });

  it('the full name is assembled with what is available', () => {
    expect(nameOf({ name: 'Ana', lastName: 'Pérez' })).toBe('Ana Pérez');
    expect(nameOf(undefined)).toBe('');
  });
});

describe('the text of an AI engine summary', () => {
  // The content is shown only when the current version is ready. The statuses are explained
  // separately in the record; in the lists and in the text slot a clean "—" is kept.
  const ready = { state: 'ready', text: 'No puede entrar', language: 'es' };

  it('with the summary written in the global language, it is shown; an older one is not', () => {
    expect(textOfSummary(ready, 'es', ES)).toBe('No puede entrar');
    expect(textOfSummary(ready, 'en', ES)).toBe('No puede entrar');
  });

  it('while the engine is writing, it does not present content yet', () => {
    expect(textOfSummary({ state: 'pending' }, 'es', ES)).toBe('—');
  });

  it('without an engine or after a failure, replaces the content with a dash', () => {
    expect(textOfSummary({ state: 'no_engine' }, 'es', ES)).toBe('—');
    expect(textOfSummary({ state: 'error', errorKey: 'ai.invalid' }, 'es', ES)).toBe('—');
  });

  it('a ticket that has never requested a summary, and one with empty text, show "—"', () => {
    expect(textOfSummary(undefined, 'es', ES)).toBe('—');
    expect(textOfSummary({ state: 'ready', text: '   ', language: 'es' }, 'es', ES)).toBe('—');
  });
});

describe('tag normalization', () => {
  // It is the rule of decision 68: lowercase, spaces to hyphens and no accents. The backend applies
  // it again, and that is why the screen can show it as it is typed: both doors end up the same.
  it('lowercases and changes spaces to hyphens', () => {
    expect(normalizeLabel('Red Wifi')).toBe('red-wifi');
    expect(normalizeLabel('LICENCIA   OFFICE')).toBe('licencia-office');
  });

  it('removes accents and the ñ', () => {
    expect(normalizeLabel('Sesión Caída')).toBe('sesion-caida');
    expect(normalizeLabel('Año Nuevo')).toBe('ano-nuevo');
  });

  it('anything that is not a letter, number, or hyphen is dropped', () => {
    expect(normalizeLabel('red_wifi!')).toBe('redwifi');
    expect(normalizeLabel('a@b#c')).toBe('abc');
  });

  it('merges repeated hyphens and removes those at the ends', () => {
    // `red--wifi-` and `red-wifi` are the same tag: leaving two forms is exactly what
    // normalization avoids.
    expect(normalizeLabel('red--wifi-')).toBe('red-wifi');
    expect(normalizeLabel('  Red  ')).toBe('red');
  });

  it('while typing, the trailing hyphen is kept, or the second word would stick to the first', () => {
    // If it were trimmed while typing, writing "red wifi" would give "red" and then "redwifi". The final form is
    // given by `normalizarEtiqueta` when adding the tag.
    expect(normalizeToWrite('Red ')).toBe('red-');
    expect(normalizeToWrite('Red W')).toBe('red-w');
  });

  it('a text is split into its tags by spaces and commas', () => {
    // In the field the words have already gone through `normalizarAlEscribir`, so they arrive joined; this is
    // for what is pasted or written in one go.
    expect(labelsOfText('Red Wifi, licencia-office')).toEqual([
      'red',
      'wifi',
      'licencia-office',
    ]);
    expect(labelsOfText('red-wifi, vpn')).toEqual(['red-wifi', 'vpn']);
    expect(labelsOfText('  ,  ')).toEqual([]);
  });

  it('repeated tags are not added twice', () => {
    // The database has `UNIQUE (ticket_id, tag)`: letting them in would be asking the backend for an error.
    expect(labelsUnique(['red-wifi'], ['Red Wifi', 'vpn', 'vpn'])).toEqual(['red-wifi', 'vpn']);
  });
});

describe('the options of the category selector', () => {
  it('carry the category in front and its name as a label', () => {
    const options = optionsOfCategory(ES, [
      { id: 1, name: 'General', active: true, tickets: 3, subcategories: [] },
      { id: 2, name: 'Red', active: true, tickets: 0, subcategories: [] },
    ]);

    expect(options).toEqual([
      { value: '1', label: 'General', group: 'Categoría' },
      { value: '2', label: 'Red', group: 'Categoría' },
    ]);
  });

  it('the create form puts an empty option in front that cannot be chosen', () => {
    // It is what makes the category truly required: it starts by saying "Choose one".
    const options = optionsOfCategory(ES, [], {
      value: '',
      label: 'Elige una categoría',
      group: 'Categoría',
      disabled: true,
    });

    expect(options[0].disabled).toBe(true);
  });
});

describe('who can edit the text and category of a ticket', () => {
  // It is the record's rule (docs/interface-and-experience.md, section 3.4), and on it depends that the
  // category selector and the text pencils are offered to whoever really can use them. **Tags
  // have their own rule**, below: both teams set them (decision 85).
  const base = {
    readOnly: false,
    closed: false,
    internal: false,
    isSupport: false,
    isUser: false,
    isOwn: false,
  };

  it('Support can, and the requester on their own', () => {
    expect(canEditTheTicket({ ...base, isSupport: true })).toBe(true);
    expect(canEditTheTicket({ ...base, isUser: true, isOwn: true })).toBe(true);
  });

  it('a user cannot edit the ticket of another person', () => {
    expect(canEditTheTicket({ ...base, isUser: true, isOwn: false })).toBe(false);
  });

  it('the Administrator makes no changes, and Development does not write in the main ticket', () => {
    expect(canEditTheTicket({ ...base, isSupport: true, readOnly: true })).toBe(false);
    // Development is neither Support nor the requester: it is not their turn.
    expect(canEditTheTicket(base)).toBe(false);
  });

  it('a closed ticket cannot be edited, and the internal one is not touched', () => {
    expect(canEditTheTicket({ ...base, isSupport: true, closed: true })).toBe(false);
    expect(canEditTheTicket({ ...base, isSupport: true, internal: true })).toBe(false);
  });
});

describe('who can tag a ticket', () => {
  // Decision 85: tags belong to the main ticket and both teams set them, **each from the
  // ticket they work on** —Support on the main one and Development on the internal one—. It is not the edit
  // rule: that is why it has its own.
  const base = {
    readOnly: false,
    closed: false,
    internal: false,
    isSupport: false,
    isDevelopment: false,
  };

  it('Support tags the main ticket, and Development the internal one', () => {
    expect(canTagTheTicket({ ...base, isSupport: true })).toBe(true);
    expect(canTagTheTicket({ ...base, internal: true, isDevelopment: true })).toBe(true);
  });

  it('neither team can act on the other ticket: Development does not touch the main one, nor Support the internal one', () => {
    expect(canTagTheTicket({ ...base, isDevelopment: true })).toBe(false);
    expect(canTagTheTicket({ ...base, internal: true, isSupport: true })).toBe(false);
  });

  it('the Administrator watches, and a closed ticket cannot be tagged', () => {
    expect(canTagTheTicket({ ...base, isSupport: true, readOnly: true })).toBe(false);
    expect(canTagTheTicket({ ...base, isSupport: true, closed: true })).toBe(false);
    expect(
      canTagTheTicket({ ...base, internal: true, isDevelopment: true, closed: true }),
    ).toBe(false);
  });
});
