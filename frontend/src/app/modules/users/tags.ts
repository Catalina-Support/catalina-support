import type { Texts } from '../../core/i18n/es';
import type { Language } from '../../core/i18n/translation.service';
import { dateIso } from '../../shared/dates';
import type { SelectOption } from '../../shared/components/select';
import type { Account } from './users.service';

/**
 * The labels and closed lists of the `users` module.
 *
 * Roles and origins are **closed values**, the same ones the backend validates
 * (`docs/modules/users.md`, sections 2 and 9). They are here only once so that the three screens
 * —the list, the record and the profile— say the same thing, and so that adding a value is not searching in three
 * templates.
 */

/** The four account roles, in the order they are offered. */
export const ROLES = ['user', 'support', 'development', 'administrator'] as const;

/** The three origins of an account. */
export const ORIGINS = ['local', 'ad', 'keycloak'] as const;

/**
 * The origins that **cannot be chosen today**.
 *
 * Creating a directory account and changing the origin toward it require asking the directory,
 * and that path does not exist yet: the backend rejects them with `users.directory.notFound`
 * (`docs/modules/users.md`, section 5, point 4). On the screen **they are shown and come out disabled**, with
 * their note, instead of being offered and failing later (`docs/interface-and-experience.md`, section 3.6).
 *
 * The day the directory path arrives, this stays empty and no screen has to be touched.
 */
export const ORIGINS_OF_DIRECTORY: readonly string[] = ['keycloak'];

/** What a role is called in the interface. */
export function labelOfRole(texts: Texts, role: string): string {
  const name = texts.papeles[role as keyof Texts['papeles']];
  return name ?? role;
}

/** What an origin is called in the interface. */
export function labelOfOrigin(texts: Texts, origin: string): string {
  const name = texts.origenes[origin as keyof Texts['origenes']];
  return name ?? origin;
}

/** The roles that can be handed out: Support only creates users, and the screen decides that. */
export function optionsOfRole(
  texts: Texts,
  roles: readonly string[],
): readonly SelectOption[] {
  return roles.map((role) => ({
    value: role,
    label: labelOfRole(texts, role),
    group: texts.usuarios.role,
  }));
}

/** The three origins, with the directory ones **disabled** while their path does not exist. */
export function optionsOfOrigin(texts: Texts, adAvailable = false): readonly SelectOption[] {
  return ORIGINS.map((origin) => ({
    value: origin,
    label: labelOfOrigin(texts, origin),
    group: texts.usuarios.origen,
    disabled: ORIGINS_OF_DIRECTORY.includes(origin) || (origin === 'ad' && !adAvailable),
  }));
}

/**
 * Whether that account **reactivates itself** when entering through its path.
 *
 * This is the Keycloak case: its path has no way to ask "do you still know this person?"
 * without a service account in the realm, so manual reactivation is rejected —and it says
 * why—, and access returns by itself as soon as the person enters (docs/modules/users.md, section 5, point
 * 4). **The interface does not offer what cannot be done**: instead of the button, it tells what happens.
 *
 * In AD it is offered: there the button asks the directory before returning access.
 */
export function reactivatesItself(account: Account): boolean {
  return !account.isActive && account.origin === 'keycloak';
}

/**
 * A date in a readable ISO format: "2026-09-24 16:30".
 *
 * **The format is the same in Spanish and English** (owner's decision, 2026-11-05): a
 * date does not change order when the language changes. If there is no date —they have never signed in— an
 * empty value is returned, and the screen adds its text.
 *
 * **The time is the installation's**, which arrives in `zona` (the public brand): the last sign-in is
 * read at the time it is where the help desk is, and not at the viewer's time. If `zona` does not arrive or
 * `Intl` does not know it, it falls back to the browser's without throwing (`shared/fechas.ts`).
 */
export function dateShort(iso: string | undefined, _language: Language, zone?: string): string {
  return dateIso(iso, zone);
}
