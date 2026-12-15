import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

import { FABRICA, crearCuentaLista, entrar, salir, tokenDe } from '../ayudas';

/**
 * User stories of Development tickets: documentation, PDF generation, signing with a PKCS#12
 * certificate, the QR stamp and administrative revocation (docs/modules/tickets.md, section 37).
 *
 * The test uses the same test certificate for both signers. It is a fixture, not a real credential.
 */
test.use({ serviceWorkers: 'block' });
test.describe.configure({ timeout: 120_000 });

async function categoriaDeDesarrollo(request: APIRequestContext, token: string) {
  const response = await request.get('/api/tickets/categories', {
    headers: { Authorization: `Bearer ${token}` },
  });
  expect(response.status(), await response.text()).toBe(200);
  const { categories } = (await response.json()) as {
    categories: { id: number; developmentOnly?: boolean }[];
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
      subject: `Historia ${Date.now().toString(36)}`,
      description: 'Ticket for the user-story signature test.',
      priority: 'critical',
      categoryId: category.id,
    },
  });
  expect(response.status(), await response.text()).toBe(201);
  const body = (await response.json()) as { ticket: { number: string } };
  return body.ticket.number;
}

async function firmar(page: Page, story: ReturnType<Page['locator']>, password = 'secreto'): Promise<void> {
  await story.getByRole('button', { name: 'Firmar historia' }).click();
  const dialog = page.getByRole('dialog', { name: 'Firmar historia' });
  await expect(dialog).toBeVisible();
  await dialog.locator('input[type=file]').setInputFiles('fixtures/firma-prueba.p12');
  await dialog.getByLabel('Contraseña del archivo de firma').fill(password);
  await dialog.getByRole('button', { name: 'Firmar historia' }).click();
  await expect(dialog).toBeHidden({ timeout: 30_000 });
}

test.describe('User stories and electronic signatures', () => {
  test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se puede preparar la cuenta');

  test('a developer and the requester sign a story PDF and an administrator revokes it', async ({
    page,
    request,
  }) => {
    const requester = await crearCuentaLista(request, {
      role: 'user',
      name: 'Historia',
      lastName: 'Solicitante',
    });
    const developer = await crearCuentaLista(request, {
      role: 'development',
      name: 'Historia',
      lastName: 'Desarrollador',
    });

    const requesterToken = await tokenDe(request, requester.email, requester.password);
    const number = await crearTicketDeDesarrollo(request, requesterToken);
    const developerToken = await tokenDe(request, developer.email, developer.password);
    const assignment = await request.post(`/api/tickets/${number}/assign`, {
      headers: { Authorization: `Bearer ${developerToken}` },
      data: { assigneeId: developer.id },
    });
    expect(assignment.status(), await assignment.text()).toBe(200);

    const storyTitle = `Historia firmada ${Date.now().toString(36)}`;

    await entrar(page, developer.email, developer.password);
    await page.goto(`/tickets/${number}`);

    await page.getByRole('button', { name: 'Nueva historia' }).click();
    const creating = page.getByRole('dialog', { name: 'Nueva historia' });
    await creating.getByLabel('Título').fill(storyTitle);
    await creating.getByLabel('Como (rol)').fill('Analista de reportes');
    await creating.getByLabel('Quiero (requerimiento)').fill('Descargar el reporte: ñandú.');
    await creating
      .getByLabel('Porque (justificación)')
      .fill('Necesito revisar los datos mensualmente.');
    await creating
      .getByLabel('Criterio de aceptación')
      .fill('El PDF se firma y la historia queda bloqueada.');
    await creating.getByRole('button', { name: 'Guardar' }).click();
    await expect(creating).toBeHidden();

    const story = page.locator('[data-historia]').filter({ hasText: storyTitle });
    await expect(story).toBeVisible();
    await expect(story).toContainText(`${number}-01`);
    await story.getByRole('checkbox').check();
    await expect(story).toContainText('Hecha');

    await firmar(page, story);
    await expect(story).toContainText('Bloqueada por firma');
    await expect(story).toContainText('Desarrollador: Firmada');

    await salir(page);
    await entrar(page, requester.email, requester.password);
    await page.goto(`/tickets/${number}`);

    const requesterStory = page.locator('[data-historia]').filter({ hasText: storyTitle });
    await expect(requesterStory).toBeVisible();
    await firmar(page, requesterStory);
    await expect(requesterStory).toContainText('Solicitante: Firmada');
    await expect(requesterStory).toContainText('Desarrollador: Firmada');
    await expect(requesterStory.getByRole('button', { name: 'Firmar historia' })).toHaveCount(0);

    await salir(page);
    await entrar(page, FABRICA.email, FABRICA.password);
    await page.goto(`/tickets/${number}`);

    const adminStory = page.locator('[data-historia]').filter({ hasText: storyTitle });
    await expect(adminStory).toBeVisible();
    await adminStory.getByRole('button', { name: 'Revocar firmas' }).click();
    const revoking = page.getByRole('dialog', { name: 'Revocar las firmas vigentes' });
    await revoking.getByLabel('Motivo de la revocación').fill('Corrección de contenido');
    await revoking.getByRole('button', { name: 'Revocar firmas' }).click();
    await expect(revoking).toBeHidden();

    await expect(adminStory).not.toContainText('Bloqueada por firma');
    await expect(adminStory).toContainText('Revocada');

    await page.goto('/kanban');
    await expect(page.getByRole('heading', { name: 'Tablero Kanban' })).toBeVisible();
    const card = page.locator(`[data-ticket="${number}"]`);
    await expect(card).toBeVisible();
    await expect(card).toContainText('1/1 historias');
  });
});
