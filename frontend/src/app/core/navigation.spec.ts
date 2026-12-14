import { ENTRIES, keyOfEntry, entriesFor, routeOfMenuActive } from './navigation';

describe('entriesFor', () => {
  it('the menu shows what exists, and only what exists', () => {
    // The list is already the one in the interface document (section 3.2). **"New ticket" left on
    // 2026-09-26** —it was confused with a module— and the two "todo" lists are there instead.
    const routes = ENTRIES.map((entry) => entry.route);

    expect(routes).toEqual([
      '/dashboard',
      '/my-tickets',
      '/tickets',
      '/kanban',
      '/tickets/categories',
      '/users',
      '/settings',
    ]);
  });

  it('each role has its entries, and no extra ones', () => {
    expect(entriesFor('user').map((entry) => entry.route)).toEqual(['/my-tickets']);

    expect(entriesFor('support').map((entry) => entry.route)).toEqual([
      '/dashboard',
      '/my-tickets',
      '/tickets',
    ]);

    expect(entriesFor('development').map((entry) => entry.route)).toEqual([
      '/dashboard',
      '/my-tickets',
      '/tickets',
      '/kanban',
      '/tickets/categories',
    ]);

    expect(entriesFor('administrator').map((entry) => entry.route)).toEqual([
      '/dashboard',
      '/tickets',
      '/kanban',
      '/tickets/categories',
      '/users',
      '/settings',
    ]);
  });

  it('Kanban belongs to Development and the Administrator, including the accumulated Admin', () => {
    const entry = ENTRIES.find((candidate) => candidate.route === '/kanban');
    expect(entry?.key).toBe('kanban');
    expect(entry?.roles).toEqual(['development', 'administrator']);
    expect(entriesFor('development').map((candidate) => candidate.route)).toContain('/kanban');
    expect(entriesFor('administrator').map((candidate) => candidate.route)).toContain('/kanban');
    expect(entriesFor('support', true).map((candidate) => candidate.route)).toContain('/kanban');
    expect(entriesFor('support').map((candidate) => candidate.route)).not.toContain('/kanban');
    expect(entriesFor('user').map((candidate) => candidate.route)).not.toContain('/kanban');
  });

  it('Development sees Categories only to manage tags', () => {
    const entry = ENTRIES.find((candidate) => candidate.route === '/tickets/categories');

    expect(entry?.key).toBe('categorias');
    expect(entry?.roles).toEqual(['administrator', 'development']);
    expect(entriesFor('development').map((candidate) => candidate.route)).toContain(
      '/tickets/categories',
    );
    for (const role of ['user', 'support']) {
      expect(entriesFor(role).map((candidate) => candidate.route)).not.toContain(
        '/tickets/categories',
      );
    }
  });

  it('the inbox belongs to those with their own tickets', () => {
    // The pure Administrator has no inbox: their list is Tickets. The menu does not invent two
    // entries that would lead to the same place.
    const inbox = ENTRIES.find((entry) => entry.route === '/my-tickets')!;

    expect(keyOfEntry(inbox, 'user')).toBe('misTickets');
    expect(keyOfEntry(inbox, 'development')).toBe('misTickets');
    expect(keyOfEntry(inbox, 'support')).toBe('misTickets');
    expect(entriesFor('administrator').map((entry) => entry.route)).not.toContain('/my-tickets');
  });

  it('the unified general list belongs to Support and Development', () => {
    const entry = ENTRIES.find((candidate) => candidate.route === '/tickets');
    expect(entry?.roles).toEqual(['support', 'development', 'administrator']);
    expect(entriesFor('user').map((candidate) => candidate.route)).not.toContain('/tickets');
    expect(entriesFor('administrator').map((candidate) => candidate.route)).toContain('/tickets');
  });

  it('only an administrator sees Settings', () => {
    expect(entriesFor('administrator').map((entry) => entry.route)).toContain('/settings');

    for (const role of ['user', 'support', 'development']) {
      expect(entriesFor(role).map((entry) => entry.route)).not.toContain('/settings');
    }
  });

  it('accumulates administrative entries without losing those of the operational role', () => {
    expect(entriesFor('support', true).map((entry) => entry.route)).toEqual([
      '/dashboard',
      '/my-tickets',
      '/tickets',
      '/kanban',
      '/tickets/categories',
      '/users',
      '/settings',
    ]);

    expect(entriesFor('development', true).map((entry) => entry.route)).toEqual([
      '/dashboard',
      '/my-tickets',
      '/tickets',
      '/kanban',
      '/tickets/categories',
      '/users',
      '/settings',
    ]);
  });

  it('does not turn a user into an administrator through navigation', () => {
    expect(entriesFor('user', true).map((entry) => entry.route)).toEqual(['/my-tickets']);
  });

  it('creating a ticket is not in the menu, for anyone', () => {
    // It is an inbox action, not a module (decision 53): the route still exists and is reached
    // from the button inside it.
    expect(ENTRIES.map((entry) => entry.route)).not.toContain('/tickets/new');
  });

  it('an unknown role sees nothing from anyone', () => {
    // If the backend sent a new role, the menu does not get ahead by showing extra entries: the
    // backend would reject it anyway, but the menu does not promise what does not exist.
    expect(entriesFor('superusuario')).toEqual([]);
    expect(entriesFor('')).toEqual([]);
  });

  it('each entry has its route and its text key', () => {
    for (const entry of ENTRIES) {
      expect(entry.route.startsWith('/')).toBe(true);
      expect(entry.key.length).toBeGreaterThan(0);
    }
  });
});

describe('routeOfMenuActive', () => {
  it('activates exactly the personal inbox or the general list', () => {
    expect(routeOfMenuActive('/my-tickets')).toBe('/my-tickets');
    expect(routeOfMenuActive('/tickets')).toBe('/tickets');
    expect(routeOfMenuActive('/tickets/categories')).toBe('/tickets/categories');
  });

  it('keeps auxiliary screens within their agreed module', () => {
    expect(routeOfMenuActive('/tickets/new')).toBe('/my-tickets');
    expect(routeOfMenuActive('/tickets/new', 'support')).toBe('/tickets');
    expect(routeOfMenuActive('/tickets/new', 'administrator')).toBe('/tickets');
    expect(routeOfMenuActive('/tickets/CS-2026-0001')).toBe('/my-tickets');
    expect(routeOfMenuActive('/tickets/INT-CS-2026-0001?view=both')).toBe('/my-tickets');
    expect(routeOfMenuActive('/users/42')).toBe('/users');
    expect(routeOfMenuActive('/mail')).toBe('/settings');
  });

  it('tolerates query, fragment, and trailing slash, and invents no selection for other screens', () => {
    expect(routeOfMenuActive('/dashboard?from=2026-09-19#charts')).toBe('/dashboard');
    expect(routeOfMenuActive('/users/')).toBe('/users');
    expect(routeOfMenuActive('/profile')).toBeNull();
    expect(routeOfMenuActive('/change-password')).toBeNull();
  });
});
