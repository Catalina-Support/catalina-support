import { expect, test, type APIRequestContext } from '@playwright/test';

import { FABRICA, crearCuentaLista, elegirValor, entrar, tokenDe } from '../ayudas';

/**
 * The Kanban board: the five active columns, the card menu, a real move and the filters
 * (docs/modules/kanban.md). The board is tested with a Development account, which is the role that
 * uses it; the Administrator case checks that the same board opens and not the Support queue.
 */
test.use({ serviceWorkers: 'block' });

async function categoriaDeDesarrollo(request: APIRequestContext, token: string) {
  const response = await request.get('/api/tickets/categories', {
    headers: { Authorization: `Bearer ${token}` },
  });
  expect(response.status(), await response.text()).toBe(200);
  const { categories } = (await response.json()) as {
    categories: { id: number; name: string; developmentOnly?: boolean }[];
  };
  const category = categories.find((candidate) => candidate.developmentOnly) ?? categories[0];
  expect(category, 'the Development category must exist').toBeTruthy();
  return category!;
}

async function crearTicketDeDesarrollo(request: APIRequestContext, token: string): Promise<string> {
  const category = await categoriaDeDesarrollo(request, token);
  const response = await request.post('/api/tickets', {
    headers: { Authorization: `Bearer ${token}` },
    data: {
      requestType: 'development',
      subject: `Kanban ${Date.now().toString(36)}`,
      description: 'Created by the Kanban interface test.',
      categoryId: category.id,
    },
  });
  expect(response.status(), await response.text()).toBe(201);
  const body = (await response.json()) as { ticket: { number: string } };
  return body.ticket.number;
}

async function crearEtiquetaDeDesarrollo(request: APIRequestContext, token: string): Promise<string> {
  const category = await categoriaDeDesarrollo(request, token);
  const tag = `kanban-${Date.now().toString(36)}`;
  const response = await request.post('/api/tickets/tags', {
    headers: { Authorization: `Bearer ${token}` },
    data: { tag, categoryId: category.id },
  });
  expect(response.status(), await response.text()).toBe(201);
  return tag;
}

async function estadoDe(request: APIRequestContext, token: string, numero: string): Promise<string> {
  const response = await request.get(`/api/tickets/${numero}`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  expect(response.status(), await response.text()).toBe(200);
  const body = (await response.json()) as { ticket: { state: string } };
  return body.ticket.state;
}

async function detalleDe(request: APIRequestContext, token: string, numero: string) {
  const response = await request.get(`/api/tickets/${numero}`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  expect(response.status(), await response.text()).toBe(200);
  return (await response.json()) as {
    ticket: { priority: string; assignee?: { id: number }; tags: string[] };
    observers: { account?: { id: number } }[];
  };
}

function quickSection(dialog: import('@playwright/test').Locator, heading: string) {
  return dialog.locator('section').filter({ hasText: heading });
}

test.describe.configure({ timeout: 60_000 });

test.describe('Kanban', () => {
  test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se puede preparar la cuenta');

  test('a Development user moves a card and filters the board', async ({ page, request }) => {
    const developer = await crearCuentaLista(request, {
      role: 'development',
      name: 'Kanban',
      lastName: 'Developer',
    });
    const token = await tokenDe(request, developer.email, developer.password);
    const numero = await crearTicketDeDesarrollo(request, token);

    await entrar(page, developer.email, developer.password);
    await page.goto(`/kanban?q=${encodeURIComponent(numero)}`);

    await expect(page.getByRole('heading', { name: 'Tablero Kanban' })).toBeVisible();
    const card = page.locator(`[data-ticket="${numero}"]`);
    await expect(card).toBeVisible();
    await expect(page.locator('[data-columna="pending"]')).toContainText(numero);

    // The card menu is the accessible path and also the touch path.
    await card.getByRole('button', { name: 'Más acciones' }).click();
    await expect(page.getByRole('dialog', { name: 'Acciones rápidas' })).toBeVisible();
    await page.getByRole('button', { name: 'Mover a… En progreso' }).click();

    await expect(page.locator('[data-columna="progress"] [data-ticket="' + numero + '"]')).toBeVisible();
    expect(await estadoDe(request, token, numero)).toBe('in_progress');

    // Closed is always visible; its tickets load incrementally inside the column.
    await expect(page.locator('[data-columna="closed"]')).toBeVisible();

    // The create button is meaningless when the Internal filter is on.
    await page.locator('#kanban-type').selectOption('internal');
    await expect(page.getByRole('button', { name: 'Nuevo ticket de Desarrollo' })).toHaveCount(0);

    await page.locator('#kanban-type').selectOption('development');
    await page.getByRole('button', { name: 'Nuevo ticket de Desarrollo' }).click();
    await expect(page).toHaveURL(/\/tickets\/new\?.*from=kanban/);
    await expect(page).toHaveURL(/type=development/);
    await expect(page.getByRole('radio', { name: /Desarrollo/ })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    await expect(page.getByRole('link', { name: 'Volver' })).toHaveAttribute('href', '/kanban');
  });

  test('an invalid drop does not move the card', async ({ page, request }, info) => {
    test.skip(info.project.name !== 'pc', 'Drag with the mouse is the PC case; touch uses the menu');
    const developer = await crearCuentaLista(request, {
      role: 'development',
      name: 'Kanban',
      lastName: 'Drag',
    });
    const token = await tokenDe(request, developer.email, developer.password);
    const numero = await crearTicketDeDesarrollo(request, token);

    await entrar(page, developer.email, developer.password);
    await page.goto(`/kanban?q=${encodeURIComponent(numero)}`);

    const card = page.locator(`[data-ticket="${numero}"]`);
    await expect(card).toBeVisible();
    const dataTransfer = await page.evaluateHandle(() => new DataTransfer());
    const waiting = page.locator('[data-columna="waiting"]');
    await card.dispatchEvent('dragstart', { dataTransfer });
    await waiting.dispatchEvent('dragover', { dataTransfer });
    await waiting.dispatchEvent('drop', { dataTransfer });
    await card.dispatchEvent('dragend', { dataTransfer });

    await expect(page.getByText('Ese cambio de estado no es posible.')).toBeVisible();
    expect(await estadoDe(request, token, numero)).toBe('assigned');
  });

  test('only the ticket number opens the ticket', async ({ page, request }) => {
    const developer = await crearCuentaLista(request, {
      role: 'development',
      name: 'Kanban',
      lastName: 'Link',
    });
    const token = await tokenDe(request, developer.email, developer.password);
    const numero = await crearTicketDeDesarrollo(request, token);

    await entrar(page, developer.email, developer.password);
    await page.goto(`/kanban?q=${encodeURIComponent(numero)}`);
    const card = page.locator(`[data-ticket="${numero}"]`);
    await expect(card).toBeVisible();

    const before = page.url();
    await card.locator('p').first().click();
    expect(page.url()).toBe(before);
    await card.getByRole('link', { name: numero }).click();
    await expect(page).toHaveURL(new RegExp(`/tickets/${numero}$`));
  });

  test('quick actions change assignment, priority, tags and observers', async ({ page, request }) => {
    const developer = await crearCuentaLista(request, {
      role: 'development',
      name: 'Kanban',
      lastName: 'Quick',
    });
    const watcherName = `Kanban${Date.now().toString(36)}`;
    const watcher = await crearCuentaLista(request, {
      role: 'support',
      name: watcherName,
      lastName: 'Watcher',
    });
    const token = await tokenDe(request, developer.email, developer.password);
    const tagName = await crearEtiquetaDeDesarrollo(request, token);
    const numero = await crearTicketDeDesarrollo(request, token);

    await entrar(page, developer.email, developer.password);
    await page.goto(`/kanban?q=${encodeURIComponent(numero)}`);
    const card = page.locator(`[data-ticket="${numero}"]`);
    await card.getByRole('button', { name: 'Más acciones' }).click();
    const dialog = page.getByRole('dialog', { name: 'Acciones rápidas' });
    await expect(dialog).toBeVisible();

    const assignment = quickSection(dialog, 'Asignación');
    await elegirValor(assignment.locator('#kanban-quick-assignee'), String(developer.id));
    await assignment.getByRole('button', { name: 'Guardar' }).click();
    await expect(assignment.getByRole('button', { name: 'Guardar' })).toBeEnabled();

    const priority = quickSection(dialog, 'Prioridad');
    await elegirValor(priority.locator('#kanban-quick-priority'), 'high');
    await priority.getByRole('button', { name: 'Guardar' }).click();
    await expect(priority.getByRole('button', { name: 'Guardar' })).toBeEnabled();

    const tags = quickSection(dialog, 'Etiquetas');
    const firstTag = tags.locator(`input[aria-label="${tagName}"]`);
    await firstTag.check();
    await tags.getByRole('button', { name: 'Guardar' }).click();
    await expect(tags.getByRole('button', { name: 'Guardar' })).toBeEnabled();

    const observers = quickSection(dialog, 'Observadores');
    await observers.getByLabel('Buscar por nombre o correo').fill(watcher.name);
    await observers.getByRole('button', { name: `Añadir observador: ${watcherName} ${watcher.lastName}` }).click();
    await expect(observers.getByText(`${watcherName} ${watcher.lastName}`)).toBeVisible();
    await expect(observers.getByRole('button', { name: `Quitar observador: ${watcherName} ${watcher.lastName}` })).toBeEnabled();

    const added = await detalleDe(request, token, numero);
    expect(added.ticket.assignee?.id).toBe(developer.id);
    expect(added.ticket.priority).toBe('high');
    expect(added.ticket.tags).toContain(tagName);
    expect(added.observers.some((observer) => observer.account?.id === watcher.id)).toBe(true);

    const refreshed = quickSection(dialog, 'Observadores');
    await refreshed.getByRole('button', { name: `Quitar observador: ${watcherName} ${watcher.lastName}` }).click();
    await expect(dialog).toBeVisible();
    const removed = await detalleDe(request, token, numero);
    expect(removed.observers.some((observer) => observer.account?.id === watcher.id)).toBe(false);
  });

  test('a closed Development ticket only offers reopening in quick actions', async ({ page, request }) => {
    const developer = await crearCuentaLista(request, {
      role: 'development',
      name: 'Kanban',
      lastName: 'Closed',
    });
    const token = await tokenDe(request, developer.email, developer.password);
    const numero = await crearTicketDeDesarrollo(request, token);
    const closed = await request.post(`/api/tickets/${numero}/state`, {
      headers: { Authorization: `Bearer ${token}` },
      data: { state: 'closed', comment: 'Closed by the quick-actions test.' },
    });
    expect(closed.status(), await closed.text()).toBe(200);

    await entrar(page, developer.email, developer.password);
    await page.goto(`/kanban?q=${encodeURIComponent(numero)}`);
    const card = page.locator(`[data-ticket="${numero}"]`);
    await card.getByRole('button', { name: 'Más acciones' }).click();
    const dialog = page.getByRole('dialog', { name: 'Acciones rápidas' });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Mover a… En progreso' })).toBeVisible();
    for (const heading of ['Asignación', 'Prioridad', 'Etiquetas', 'Observadores']) {
      await expect(dialog.getByRole('heading', { name: heading })).toHaveCount(0);
    }
  });

  test('the Administrator sees the Development board, not the Support queue', async ({ page }) => {
    await entrar(page, FABRICA.email, FABRICA.password);
    await page.goto('/kanban');

    await expect(page.getByRole('heading', { name: 'Tablero Kanban' })).toBeVisible();
    await expect(page.locator('[data-columna="pending"]')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Nuevo ticket de Desarrollo' })).toBeVisible();
  });
});
