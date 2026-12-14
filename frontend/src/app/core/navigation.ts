import type { Texts } from './i18n/es';

/** A product role, as the backend calls it. */
export type Role = 'user' | 'support' | 'development' | 'administrator';

/** The keys of the menu entries, which are the text dictionary keys. */
export type MenuKey = keyof Texts['menu'];

/**
 * A side menu entry.
 *
 * An empty `roles` list means "for everyone who is signed in".
 */
export interface EntryOfMenu {
  readonly route: string;
  readonly key: MenuKey;
  /**
   * What the entry is called for a role, when it is not the same for everyone.
   *
   * The inbox is **a single screen for User, Support and Development**, who call it "My tickets".
   * The pure Administrator has no inbox of their own: they use the general Tickets list.
   */
  readonly keyByRole?: Partial<Record<Role, MenuKey>>;
  /** Which icon it carries when the menu is collapsed: the component draws them itself. */
  readonly icon:
    'dashboard' | 'kanban' | 'tickets' | 'principales' | 'categorias' | 'usuarios' | 'configuracion';
  readonly roles: readonly Role[];
}

/**
 * The menu entries.
 *
 * **The list is what can be used today**, and it is the one in
 * `docs/interface-and-experience.md`, section 3.2: **My tickets**, **Main tickets**, **Internal
 * tickets**, Users and Settings.
 *
 * **"New ticket" is no longer there** (owner's decision, 2026-09-26): it was confused with a module,
 * and creating a ticket is an inbox action, not a place. The button lives inside the inbox and the
 * `/tickets/new` route still exists.
 *
 * **The general Tickets list is for Support, Development and the Administrator**. For Support and
 * Development, the Inbox is "mine"; for the pure Administrator, Tickets is their only list, because
 * they have no tickets of their own and a separate Inbox would show exactly the same thing.
 */
export const ENTRIES: readonly EntryOfMenu[] = [
  {
    route: '/dashboard',
    key: 'dashboard',
    icon: 'dashboard',
    roles: ['support', 'development', 'administrator'],
  },
  {
    route: '/my-tickets',
    key: 'misTickets',
    icon: 'tickets',
    roles: ['user', 'support', 'development'],
  },
  {
    route: '/tickets',
    key: 'tickets',
    icon: 'principales',
    roles: ['support', 'development', 'administrator'],
  },
  {
    // The board sits immediately below Tickets, as the owner requested on 2026-12-12.
    route: '/kanban',
    key: 'kanban',
    icon: 'kanban',
    roles: ['development', 'administrator'],
  },
  {
    // **"Categories and tags" is a `tickets` screen** (decision 64): the catalogue is ticket
    // data and its place is this module, not Settings. It is maintained by Support, who create and
    // rename entries, and **retiring one is Administrator-only** —they also see it— because leaving the
    // catalogue with no active entry would break "there is no ticket without a category".
    route: '/tickets/categories',
    key: 'categorias',
    icon: 'categorias',
    roles: ['administrator', 'development'],
  },
  { route: '/users', key: 'usuarios', icon: 'usuarios', roles: ['administrator'] },
  { route: '/settings', key: 'configuracion', icon: 'configuracion', roles: ['administrator'] },
];

/** What an entry is called for that role: some have different names depending on the viewer. */
export function keyOfEntry(entry: EntryOfMenu, role: string): MenuKey {
  return entry.keyByRole?.[role as Role] ?? entry.key;
}

/**
 * Which single entry represents the current screen.
 *
 * The visible routes match exactly: `/tickets` is not the visual parent of the other lists. Auxiliary
 * screens without an entry of their own keep the membership agreed in
 * `docs/interface-and-experience.md`, section 45.
 */
export function routeOfMenuActive(routeCurrent: string, role = 'user'): string | null {
  const route = routeCurrent.split(/[?#]/, 1)[0].replace(/\/$/, '') || '/';

  if (ENTRIES.some((entry) => entry.route === route)) {
    return route;
  }

  if (route === '/tickets/new') {
    return role === 'user' ? '/my-tickets' : '/tickets';
  }

  if (/^\/tickets\/[^/]+$/.test(route)) {
    return role === 'administrator' ? '/tickets' : '/my-tickets';
  }

  if (/^\/users\/[^/]+$/.test(route)) {
    return '/users';
  }

  if (route === '/mail') {
    return '/settings';
  }

  return null;
}

/** The entries that belong to that role. */
export function entriesFor(
  role: string,
  isAdmin = role === 'administrator',
): readonly EntryOfMenu[] {
  const administrationValidate =
    role === 'administrator' || (isAdmin && (role === 'support' || role === 'development'));
  return ENTRIES.filter(
    (entry) =>
      entry.roles.length === 0 ||
      entry.roles.includes(role as Role) ||
      (administrationValidate && entry.roles.includes('administrator')),
  );
}
