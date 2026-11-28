import { ES } from '../../core/i18n/es';
import {
  ORIGINS_OF_DIRECTORY,
  labelOfOrigin,
  labelOfRole,
  dateShort,
  optionsOfOrigin,
  optionsOfRole,
  reactivatesItself,
} from './tags';
import type { Account } from './users.service';

describe('the labels of the users module', () => {
  it('a role is read as it is called in the interface, not as the backend calls it', () => {
    expect(labelOfRole(ES, 'support')).toBe('Soporte técnico');
    expect(labelOfRole(ES, 'administrator')).toBe('Administrador');
  });

  it('an unknown value is shown as is, instead of disappearing', () => {
    // This is what keeps an account from showing no role if the backend introduces one: the
    // value is read, even if it is not translated, and it shows that something is off.
    expect(labelOfRole(ES, 'superusuario')).toBe('superusuario');
    expect(labelOfOrigin(ES, 'otro')).toBe('otro');
  });

  it('AD is only enabled when it is the current method, and Keycloak explains the first login', () => {
    const options = optionsOfOrigin(ES, false);

    expect(options.map((option) => option.value)).toEqual(['local', 'ad', 'keycloak']);

    expect(options.find((option) => option.value === 'local')?.disabled).toBe(false);
    expect(options.find((option) => option.value === 'ad')?.disabled).toBe(true);
    expect(options.find((option) => option.value === 'keycloak')?.disabled).toBe(true);
    expect(optionsOfOrigin(ES, true).find((option) => option.value === 'ad')?.disabled).toBe(
      false,
    );
    expect(ORIGINS_OF_DIRECTORY).toEqual(['keycloak']);
  });

  it('Support cannot hand out roles: only its own is offered for creation', () => {
    expect(optionsOfRole(ES, ['user']).map((option) => option.value)).toEqual(['user']);
    expect(optionsOfRole(ES, ['user', 'support', 'development', 'administrator'])).toHaveLength(
      4,
    );
  });
});

describe('dateShort', () => {
  it('writes the date in readable ISO, not as the backend sends it', () => {
    const written = dateShort('2026-09-24T16:30:00Z', 'es');

    // The backend sends ISO with T and Z; the screen shows `YYYY-MM-DD hh:mm`.
    expect(written).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/);
    expect(written).toContain('2026');
    expect(written).not.toContain('T');
    expect(written).not.toContain('Z');
    expect(dateShort('2026-09-24T16:30:00Z', 'en')).toBe(written);
  });

  it('someone who has never logged in has no date, and the screen supplies its text', () => {
    expect(dateShort(undefined, 'es')).toBe('');
    expect(dateShort('', 'es')).toBe('');
    expect(dateShort('esto-no-es-una-fecha', 'es')).toBe('');
  });

  // **The installation's time zone rules**: the installation has a configurable zone —an IANA name—
  // and it decides how all dates are read. The last sign-in is read at the time it is where
  // the help desk is, and not at the viewer's time.
  it('a UTC timestamp is read with the day it is in the installation zone', () => {
    // `2026-09-30T02:00:00Z` is **the 29th at 21:00** in Guayaquil: the day changes, which is exactly the
    // bug this fixes.
    expect(dateShort('2026-09-30T02:00:00Z', 'es', 'America/Guayaquil')).toBe('2026-09-29 21:00');
    expect(dateShort('2026-09-30T02:00:00Z', 'en', 'America/Guayaquil')).toBe('2026-09-29 21:00');
  });

  it('the installation zone overrides the browser zone of the viewer', () => {
    // The same timestamp read in two installation zones: the browser can only be in one, so
    // at least one of the two readings proves that the zone passed in is used and not its own.
    expect(dateShort('2026-09-30T02:00:00Z', 'es', 'America/Guayaquil')).toBe('2026-09-29 21:00');
    expect(dateShort('2026-09-30T02:00:00Z', 'es', 'Pacific/Kiritimati')).toBe('2026-09-30 16:00');
  });

  // The timestamp is public: if the zone does not arrive —or a name `Intl` does not know arrives— it is read with the
  // browser's, which is what was done before, instead of leaving the list unpainted.
  it('without a zone it falls back to the browser one, and does not crash', () => {
    const iso = '2026-09-30T02:00:00Z';
    const inTheBrowser = dateShort(iso, 'es');

    expect(inTheBrowser).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/);
    expect(dateShort(iso, 'en')).toBe(inTheBrowser);
    expect(dateShort(iso, 'es', '')).toBe(inTheBrowser);
    expect(dateShort(iso, 'es', '   ')).toBe(inTheBrowser);
    expect(dateShort(iso, 'es', 'Zona/Que-No-Existe')).toBe(inTheBrowser);
  });

  // **The interface does not offer what cannot be done**: manual reactivation of a Keycloak
  // account is rejected —its path has no way to check who is still there without a service
  // account in the realm—, so its record tells what happens instead of offering the button
  // (docs/modules/users.md, section 5, point 4).
  it('a deactivated Keycloak account reactivates itself, and the others do not', () => {
    const account = (origin: string, isActive: boolean): Account =>
      ({
        id: 1,
        name: 'Ana',
        lastName: 'Pérez',
        email: 'ana@ejemplo.com',
        role: 'user',
        origin,
        isActive,
        hasPassword: false,
      }) as Account;

    expect(reactivatesItself(account('keycloak', false))).toBe(true);
    // In AD the button is offered: there the directory is asked before returning access.
    expect(reactivatesItself(account('ad', false))).toBe(false);
    expect(reactivatesItself(account('local', false))).toBe(false);
    // And an active account is not reactivated: it already is.
    expect(reactivatesItself(account('keycloak', true))).toBe(false);
  });
});
