import { expect, test, type APIRequestContext } from '@playwright/test';

import { BUZON, FABRICA, crearCuentaLista, esperarMensaje, tokenDe, vaciarBuzon } from '../ayudas';

/**
 * Comment notifications (docs/modules/tickets.md, section 38). The scenario runs through the
 * real API and the real mailbox: a requester comments a Development ticket and its developer
 * receives the comment text, then the developer answers and the requester receives it.
 */
test.describe.configure({ timeout: 120_000 });

async function categoriaDeDesarrollo(request: APIRequestContext, token: string) {
  const response = await request.get('/api/tickets/categories', {
    headers: { Authorization: `Bearer ${token}` },
  });
  expect(response.status(), await response.text()).toBe(200);
  const { categories } = (await response.json()) as {
    categories: { id: number; developmentOnly?: boolean }[];
  };
  const category = categories.find((candidate) => candidate.developmentOnly);
  expect(category, 'the Development category must exist').toBeTruthy();
  return category!;
}

async function crearTicketDeDesarrollo(request: APIRequestContext, token: string): Promise<string> {
  const category = await categoriaDeDesarrollo(request, token);
  const response = await request.post('/api/tickets', {
    headers: { Authorization: `Bearer ${token}` },
    data: {
      requestType: 'development',
      subject: `Comentario ${Date.now().toString(36)}`,
      description: 'Ticket for the comment notification test.',
      priority: 'medium',
      categoryId: category.id,
    },
  });
  expect(response.status(), await response.text()).toBe(201);
  const body = (await response.json()) as { ticket: { number: string } };
  return body.ticket.number;
}

test.describe('Comment notifications', () => {
  test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se pueden crear cuentas');

  test('the requester comment reaches the developer and the answer reaches the requester', async ({ request }) => {
    const requester = await crearCuentaLista(request, {
      role: 'user',
      name: 'Comentario',
      lastName: 'Solicitante',
    });
    const developer = await crearCuentaLista(request, {
      role: 'development',
      name: 'Comentario',
      lastName: 'Desarrollador',
    });

    const requesterToken = await tokenDe(request, requester.email);
    const developerToken = await tokenDe(request, developer.email);
    const number = await crearTicketDeDesarrollo(request, requesterToken);

    const assignment = await request.post(`/api/tickets/${number}/assign`, {
      headers: { Authorization: `Bearer ${developerToken}` },
      data: { assigneeId: developer.id },
    });
    expect(assignment.status(), await assignment.text()).toBe(200);

    await vaciarBuzon(request);
    const question = `Necesito el cambio ${Date.now().toString(36)}`;
    const comment = await request.post(`/api/tickets/${number}/comments`, {
      headers: { Authorization: `Bearer ${requesterToken}` },
      data: { body: `<p>${question}</p>` },
    });
    expect(comment.status(), await comment.text()).toBe(201);

    const toDeveloper = await esperarMensaje(request, developer.email, `Nuevo comentario en ${number}`);
    expect(toDeveloper).toContain(question);
    const firstMailbox = await request.get(`${BUZON}/api/v1/messages?limit=50`);
    const firstMessages = (await firstMailbox.json()) as {
      messages: { Subject: string; To: { Address: string }[] }[];
    };
    const first = firstMessages.messages.find((message) => message.Subject === `Nuevo comentario en ${number}`);
    expect(first, 'the comment email must be in the mailbox').toBeTruthy();
    expect(first!.To.map((recipient) => recipient.Address)).toEqual([developer.email]);

    await vaciarBuzon(request);
    const answer = `Cambio listo ${Date.now().toString(36)}`;
    const reply = await request.post(`/api/tickets/${number}/comments`, {
      headers: { Authorization: `Bearer ${developerToken}` },
      data: { body: `<p>${answer}</p>` },
    });
    expect(reply.status(), await reply.text()).toBe(201);

    const toRequester = await esperarMensaje(request, requester.email, `Nuevo comentario en ${number}`);
    expect(toRequester).toContain(answer);
  });
});
