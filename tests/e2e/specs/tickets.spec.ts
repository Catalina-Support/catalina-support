import { readFileSync } from 'node:fs';

import { expect, test, type APIRequestContext, type Locator, type Page } from '@playwright/test';

import {
  abrirDesdeLaLista,
  abrirMenuSiEsCajon,
  asignarA,
  buscarEnLaLista,
  filtrarEnLaLista,
  crearCuentaLista,
  entrar,
  elegirOpcion,
  elegirValor,
  elegirEstado,
  esperarMensaje,
  entrarComo,
  BUZON,
  FABRICA,
  salir,
  tokenDe,
  tokenDeFabrica,
  vaciarBuzon,
} from '../ayudas';

/**
 * The ticket screens: the inbox, the sign-up and the detail
 * (`docs/interface-and-experience.md`, sections 3.3, 3.4 and 3.7).
 *
 * They are complete and **chained** journeys: the same ticket goes through the user who opens it,
 * Support who asks and escalates, and Development who returns it. It is the case no unit test can
 * tell, because it lives in the four roles at once.
 *
 * Data is set up through the API (accounts and, when needed, the ticket) because what is being tested
 * here is the screen, not the sign-up: the sign-up has its own tests in the backend.
 */

/**
 * The test files, **for real**: a screenshot and a PDF the browser knows how to open.
 *
 * They are read from disk and not invented with loose bytes because there are things that can only
 * be checked with a real file: that the image **is seen** (a `naturalWidth` greater than zero) and
 * that the viewer shows the PDF instead of downloading it.
 */
// The dev service worker would bypass Playwright's route interception in this file.
test.use({ serviceWorkers: 'block' });

const CAPTURA = readFileSync('archivos/captura.png');
/** Opens the row's overflow menu and chooses one of its options. */
async function accionDeLaFila(row: Locator, accion: string): Promise<void> {
  await row.getByRole('button', { name: 'Más acciones' }).first().click();
  await row.getByRole('menuitem', { name: accion, exact: true }).click();
}

const INFORME = readFileSync('archivos/informe.pdf');

/** The same PNG, in base64, for what has to be built inside the page: paste and drag. */
const CAPTURA_EN_BASE64 = CAPTURA.toString('base64');

/** The number the detail shows in its title: it is the ticket that was just opened. */
async function numeroEnPantalla(page: Page): Promise<string> {
  const titulo = page.getByRole('heading', { level: 1 });
  await expect(titulo).toBeVisible();

  const numero = (await titulo.textContent())?.trim() ?? '';
  expect(numero, 'la cabecera del ticket tiene que llevar su número').toMatch(/^(INT-)?[A-Z0-9]+-\d{4}-\d+/);

  return numero;
}

/**
 * Creates a ticket through the API and returns its number and subject.
 *
 * **The subject carries a unique mark**: in development each run's tickets pile up —deleting a ticket
 * does not exist—, and two tickets with the same subject make any text search find two and the test
 * fail on its own, not because of the screen.
 */
async function ticketDePrueba(
  request: APIRequestContext,
  token: string,
  asunto: string,
  descripcion = 'Creado por las pruebas de interfaz.',
  priority: 'low' | 'medium' | 'high' | 'critical' = 'medium',
): Promise<{ numero: string; asunto: string }> {
  const unico = `${asunto} ${Date.now().toString(36)}`;

  // **Every ticket is born with a category** (docs/modules/tickets.md, decision 65): without it, the
  // API rejects it with `tickets.category.required`, so the helper requests the catalog and uses the
  // one named «General» —the one the migration brings— or, if it is not there, the first active one.
  const catalogo = await request.get('/api/tickets/categories', {
    headers: { Authorization: `Bearer ${token}` },
  });
  expect(catalogo.status(), await catalogo.text()).toBe(200);

  const { categories } = (await catalogo.json()) as {
    categories: { id: number; name: string; developmentOnly?: boolean }[];
  };
  const categoria =
    categories.find((c) => c.name === 'General') ??
    categories.find((c) => !c.developmentOnly) ??
    categories[0]!;

  const respuesta = await request.post('/api/tickets', {
    headers: { Authorization: `Bearer ${token}` },
    data: { subject: unico, description: descripcion, categoryId: categoria.id, priority },
  });

  expect(respuesta.status(), await respuesta.text()).toBe(201);
  const cuerpo = (await respuesta.json()) as { ticket: { number: string } };

  return { numero: cuerpo.ticket.number, asunto: unico };
}

/** A ticket's detail, as the API returns it: it is where what was saved is checked. */
async function detalleDe(
  request: APIRequestContext,
  token: string,
  numero: string,
): Promise<{
  ticket: {
    number: string;
    priority?: 'low' | 'medium' | 'high' | 'critical';
    /** The AI engine's two fields, with their state and the global language (`docs/modules/ai.md`). */
    insights?: {
      summary: { state: string; text?: string; language?: string };
      lastAction: { state: string; text?: string; language?: string };
    };
  };
  comments: { id: number; body: string; visibility?: 'public' | 'private' }[];
  attachments: { id: number; filename: string; commentId?: number | null }[];
  history?: { event: string; fromState?: string; toState?: string }[];
}> {
  const respuesta = await request.get(`/api/tickets/${numero}`, {
    headers: { Authorization: `Bearer ${token}` },
  });

  expect(respuesta.status(), await respuesta.text()).toBe(200);

  return (await respuesta.json()) as never;
}

/**
 * Pastes a real file, **with a browser paste event**: it is what the screen receives when someone
 * presses `Ctrl+V` with a screenshot in the clipboard.
 *
 * A `DataTransfer` is built with a `File` inside and the event is dispatched on the named field,
 * which is exactly what the browser does. No screen method is called: if the screen does not look for
 * files where the browser puts them, this does not find them.
 */
async function pegarUnArchivo(page: Page, etiquetaDelCampo: string, nombre: string): Promise<void> {
  const campo = page.getByLabel(etiquetaDelCampo);

  await campo.evaluate((nodo, datos) => {
    const transferencia = new DataTransfer();
    transferencia.items.add(
      new File([Uint8Array.from(atob(datos.base64), (letra) => letra.charCodeAt(0))], datos.nombre, {
        type: 'image/png',
      }),
    );

    nodo.dispatchEvent(
      new ClipboardEvent('paste', { clipboardData: transferencia, bubbles: true, cancelable: true }),
    );
  }, { base64: CAPTURA_EN_BASE64, nombre });
}

/**
 * And drops it on top, with the drag event: it is the third door, and the one used by whoever has the
 * explorer window next to it (`docs/modules/tickets.md`, decision 43).
 */
async function soltarUnArchivo(page: Page, etiquetaDelCampo: string, nombre: string): Promise<void> {
  const campo = page.getByLabel(etiquetaDelCampo);

  await campo.evaluate((nodo, datos) => {
    const transferencia = new DataTransfer();
    transferencia.items.add(
      new File([Uint8Array.from(atob(datos.base64), (letra) => letra.charCodeAt(0))], datos.nombre, {
        type: 'image/png',
      }),
    );

    nodo.dispatchEvent(
      new DragEvent('drop', { dataTransfer: transferencia, bubbles: true, cancelable: true }),
    );
  }, { base64: CAPTURA_EN_BASE64, nombre });
}

/** The width of an already painted image: it is what says it **is really seen** and is not a hole. */
async function anchoDeLaImagen(imagen: Locator): Promise<{ natural: number; ancho: number }> {
  return imagen.evaluate((nodo) => ({
    natural: (nodo as HTMLImageElement).naturalWidth,
    ancho: nodo.getBoundingClientRect().width,
  }));
}

/** The painted body of a conversation message: the formatted text, with its attachments inside. */
function cuerpoDe(page: Page, indice = -1): Locator {
  return page.locator('div.cuerpo-con-adjuntos').nth(indice);
}

/**
 * What is inside the body, **in document order**: the text chunks and the attachments the text names.
 * It is what allows checking that an image ended up **between** two paragraphs and not only that it
 * appears.
 */
async function ordenDelCuerpo(
  cuerpo: Locator,
): Promise<{ orden: string[]; texto: string; adjuntos: string[] }> {
  return cuerpo.evaluate((nodo) => {
    const recorrido: string[] = [];

    const andar = (elemento: Element): void => {
      for (const hijo of Array.from(elemento.childNodes)) {
        if (hijo.nodeType === Node.TEXT_NODE) {
          const texto = (hijo.nodeValue ?? '').trim();
          if (texto) {
            recorrido.push(`texto:${texto}`);
          }
          continue;
        }

        if (hijo.nodeType !== Node.ELEMENT_NODE) {
          continue;
        }

        const etiqueta = (hijo as Element).tagName.toLowerCase();
        if (etiqueta === 'img' || etiqueta === 'video') {
          recorrido.push(`adjunto:${(hijo as Element).getAttribute('data-adjunto')}`);
          continue;
        }
        if (etiqueta === 'a' && (hijo as Element).hasAttribute('data-adjunto')) {
          recorrido.push(`adjunto:${(hijo as Element).getAttribute('data-adjunto')}`);
          continue;
        }

        andar(hijo as Element);
      }
    };

    andar(nodo);

    return {
      orden: recorrido,
      texto: recorrido.filter((parte) => parte.startsWith('texto:')).join('|'),
      adjuntos: recorrido.filter((parte) => parte.startsWith('adjunto:')),
    };
  }) as Promise<{ orden: string[]; texto: string; adjuntos: string[] }>;
}

// The copy button uses the browser clipboard: without permission, the browser blocks it, and the
// screen says so instead of staying quiet. Here it is given permission so the good path can be tested.
test.use({ permissions: ['clipboard-read', 'clipboard-write'] });

test.describe('The journey of a ticket', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se pueden crear cuentas');
  });

  test('priority is corrected, stays in the URL, keeps the history and notifies only once', async ({
    page,
    request,
  }) => {
    test.setTimeout(90_000);
    const solicitante = await crearCuentaLista(request, { name: 'Alicia', lastName: 'Prioridad' });
    const soporte = await crearCuentaLista(request, {
      role: 'support',
      name: 'Bruno',
      lastName: 'Prioridad',
    });
    const tokenSolicitante = await tokenDe(request, solicitante.email);
    const tokenSoporte = await tokenDe(request, soporte.email);
    const { numero } = await ticketDePrueba(
      request,
      tokenSolicitante,
      'Prioridad operativa',
      '<p>Este caso permite comprobar los cuatro niveles.</p>',
      'low',
    );

    await vaciarBuzon(request);
    await entrarComo(page, soporte.email);
    await page.goto(`/tickets/${numero}`);
    await expect(page.getByText('Baja', { exact: true })).toBeVisible();
    await page.getByRole('button', { name: 'Cambiar la prioridad' }).click();
    await page.locator(`#prioridad-${numero}`).selectOption('critical');
    await page.getByRole('button', { name: 'Guardar', exact: true }).click();
    await expect(page.getByText('Crítica', { exact: true })).toBeVisible();

    await expect
      .poll(async () => {
        const respuesta = await request.get(`${BUZON}/api/v1/messages?limit=50`);
        const cuerpo = (await respuesta.json()) as {
          messages: { Subject: string; To: { Address: string }[] }[];
        };
        return cuerpo.messages.filter(
          (mensaje) =>
            mensaje.Subject.endsWith(numero) &&
            mensaje.To.some((destino) => destino.Address === soporte.email),
        );
      })
      .toHaveLength(1);

    for (const priority of ['low', 'critical'] as const) {
      const cambio = await request.patch(`/api/tickets/${numero}/actions/priority`, {
        headers: { Authorization: `Bearer ${tokenSoporte}` },
        data: { priority },
      });
      expect(cambio.status(), await cambio.text()).toBe(200);
    }

    const ficha = await detalleDe(request, tokenSolicitante, numero);
    expect(ficha.ticket.priority).toBe('critical');
    expect(ficha.history?.filter((entrada) => entrada.event === 'priority')).toHaveLength(3);

    const despues = await request.get(`${BUZON}/api/v1/messages?limit=50`);
    const correos = (await despues.json()) as {
      messages: { Subject: string; To: { Address: string }[] }[];
    };
    expect(
      correos.messages.filter(
        (mensaje) =>
          mensaje.Subject.endsWith(numero) &&
          mensaje.To.some((destino) => destino.Address === soporte.email),
      ),
    ).toHaveLength(1);

    await page.goto('/tickets?type=principal&priority=critical&priority=high&order=updated');
    await expect(page).toHaveURL(/priority=critical&priority=high&order=updated/);
    await buscarEnLaLista(page, numero);
    await expect(page.locator(`[aria-label="Abrir ticket: ${numero}"]`).first()).toBeVisible();
    await page.reload();
    await expect(page).toHaveURL(/priority=critical&priority=high&order=updated/);

    await entrarComo(page, solicitante.email);
    await page.goto(`/tickets/${numero}`);
    await expect(page.getByText('Crítica', { exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Cambiar la prioridad' })).toHaveCount(0);
  });

  test('Support opens a ticket for a person with no account and creates it without giving them access', async ({
    page,
    request,
  }) => {
    const soporte = await crearCuentaLista(request, {
      role: 'support',
      name: 'Sofía',
      lastName: 'Soporte',
    });
    const correo = `nueva-${Date.now().toString(36)}@example.invalid`;

    await entrarComo(page, soporte.email);
    await page.goto('/tickets/new');

    const marca = Date.now().toString(36);
    await page.getByLabel('Asunto', { exact: true }).fill(`Llamada de ${marca}`);
    await page.getByLabel('Descripción').fill('La persona no tiene cuenta en la plataforma.');
    await elegirOpcion(page.getByLabel('Categoría'), 'General');
    await page.getByLabel('¿Para quién es el ticket?').fill(correo);
    await page.getByLabel('Nombre', { exact: true }).fill('Nueva');
    await page.getByLabel('Apellidos', { exact: true }).fill('Persona');

    await page.getByRole('button', { name: 'Crear el ticket' }).click();

    // The account is created in the same step and Support is notified; it receives no access.
    await expect(page).toHaveURL(/\/tickets\/[A-Z0-9-]+$/);
    await expect(page.getByText('Cuenta creada para el ticket.')).toBeVisible();

    const numero = await numeroEnPantalla(page);
    const detalle = await detalleDe(
      request,
      await tokenDe(request, soporte.email, soporte.password),
      numero,
    );
    expect(detalle.ticket.requester?.email).toBe(correo);
  });

  test('Support gets the configured AI help and the user does not get the button', async ({
    page,
    request,
  }) => {
    const solicitante = await crearCuentaLista(request, { name: 'Lucía', lastName: 'Solicitante' });
    const soporte = await crearCuentaLista(request, { role: 'support', name: 'Mateo', lastName: 'Soporte' });
    const tokenSolicitante = await tokenDe(request, solicitante.email);
    const { numero } = await ticketDePrueba(
      request,
      tokenSolicitante,
      'Ayuda de redacción',
      '<p>La conexión se interrumpe cada pocos minutos.</p>',
    );

    await entrarComo(page, soporte.email);
    await page.goto(`/tickets/${numero}`);
    const editor = page.getByLabel('Escribe un comentario');
    await editor.fill('hola lucía mandame el error que aparece');

    const abrir = page.getByRole('button', { name: 'Mejorar con IA' });
    await expect(abrir).toBeVisible();
    await abrir.click();

    const propuesta = page.getByRole('region', { name: 'Propuesta de la IA' });
    await expect(propuesta).toBeVisible();
    await expect(propuesta).toContainText('mensaje exacto');
    await expect(editor).toHaveText('hola lucía mandame el error que aparece');

    await propuesta.getByRole('button', { name: 'Usar propuesta' }).click();
    await expect(editor).toContainText('mensaje exacto');
    expect((await detalleDe(request, tokenSolicitante, numero)).comments).toHaveLength(0);

    await salir(page);
    await entrarComo(page, solicitante.email);
    await page.goto(`/tickets/${numero}`);
    await expect(page.getByRole('button', { name: 'Mejorar con IA' })).toHaveCount(0);
  });

  test('the user opens a ticket, follows it, closes it and reopens it', async ({ page, request }, info) => {
    test.setTimeout(60_000);
    const ana = await crearCuentaLista(request);

    await entrarComo(page, ana.email);

    // A user lands in **their tickets**, not on a home screen: there is no home any more.
    await expect(page).toHaveURL(/\/my-tickets$/);

    // **The module name, the filters and «Nuevo ticket» go in the same row** (owner's decision,
    // 2026-09-28): putting them together leaves one more table row in view. It is measured by their
    // center: if they were on two rows, the second would be lower.
    const titulo = page.getByRole('heading', { name: 'Mis tickets' });
    const buscar = page.getByRole('button', { name: 'Buscar', exact: true });
    const nuevo = page.getByRole('button', { name: 'Nuevo ticket' }).first();

    await expect(titulo).toBeVisible();
    await expect(buscar).toBeVisible();
    await expect(nuevo).toBeVisible();

    // At a PC width all three share a row; on mobile they spread out on their own, and that is also
    // what was asked for (that they fit, not that they overlap).
    if (info.project.name === 'pc') {
      const centros = await Promise.all(
        [titulo, buscar, nuevo].map(async (elemento) => {
          const caja = await elemento.boundingBox();

          return (caja?.y ?? 0) + (caja?.height ?? 0) / 2;
        }),
      );

      expect(
        Math.max(...centros) - Math.min(...centros),
        'el título, los filtros y «Nuevo ticket» tienen que estar en la misma fila',
      ).toBeLessThan(8);
    }

    // The sign-up is a screen, and it carries its button from the inbox.
    await page.getByRole('button', { name: 'Nuevo ticket' }).first().click();
    await expect(page).toHaveURL(/\/tickets\/new$/);

    const marca = Date.now().toString(36);
    await page.getByLabel('Asunto', { exact: true }).fill(`No puedo entrar ${marca}`);
    await page.getByLabel('Descripción').fill('Desde esta mañana me da error al entrar.');

    // **The category is required** (docs/modules/tickets.md, decision 65): without choosing it, the
    // sign-up does not create the ticket. «General» is chosen, which is the one the migration brings
    // and is always there.
    await elegirOpcion(page.getByLabel('Categoría'), 'General');

    // Priority is born in the sign-up, with Medium as the factory value, and the user can propose it.
    const prioridad = page.getByLabel('Prioridad');
    await expect(prioridad).toHaveValue('medium');
    await prioridad.selectOption('high');

    // A real attachment, through the file field: it is the path a person follows. **It goes inside
    // the text**, at the place where the cursor is (docs/modules/tickets.md, section 2.3).
    await page.locator('input[type=file]').setInputFiles({
      name: 'captura.png',
      mimeType: 'image/png',
      buffer: CAPTURA,
    });

    // And it is seen while typing: it is what the owner asked for.
    const enElEditor = page.getByLabel('Descripción').locator('img[data-adjunto="captura.png"]');
    await expect(enElEditor).toBeVisible();
    expect(
      (await anchoDeLaImagen(enElEditor)).natural,
      'la vista previa se ve al escribir',
    ).toBeGreaterThan(0);

    await page.getByRole('button', { name: 'Crear el ticket' }).click();

    // Creating it goes to the ticket, which is what whoever just opened it wants to see.
    await expect(page).toHaveURL(/\/tickets\/[A-Z0-9-]+$/);
    const numero = await numeroEnPantalla(page);
    await expect(page.getByText('Alta', { exact: true })).toBeVisible();
    expect((await detalleDe(request, await tokenDe(request, ana.email, ana.password), numero)).ticket.priority).toBe('high');

    // The state the user reads is not the backend's: it is plain language.
    await expect(page.getByText('Recibido').first()).toBeVisible();
    await expect(page.getByText('escalated')).toHaveCount(0);

    // And the attachment is **inside the description**, in view and with its size.
    const enLaDescripcion = cuerpoDe(page, 0).locator('img[data-adjunto="captura.png"]');
    await expect(enLaDescripcion).toBeVisible();
    expect((await anchoDeLaImagen(enLaDescripcion)).natural).toBeGreaterThan(0);

    // The user comments: the conversation grows and is still theirs.
    await page.getByLabel('Escribe un comentario').fill('¿Hay novedades?');
    await page.getByRole('button', { name: 'Comentar' }).click();
    await expect(
      page.locator('.cuerpo-con-adjuntos').filter({ hasText: '¿Hay novedades?' }).last(),
    ).toBeVisible();

    // **Closing is chosen by its state and confirmed in the window** (decisions 80 and 81), and
    // **without saying why it is not closed**: it first tries to confirm without the comment, and the
    // ticket stays open.
    await elegirEstado(page, numero, 'closed');
    await page.getByRole('button', { name: 'Confirmar', exact: true }).click();
    await expect(page.getByRole('dialog'), 'la ventana sigue abierta sin el comentario').toBeVisible();
    await expect(page.getByText('Este ticket está cerrado')).toHaveCount(0);

    await page.getByLabel('Comentario del cierre').fill('Lo cierro yo: ya me lo arreglaron.');
    await page.getByRole('button', { name: 'Confirmar', exact: true }).click();

    await expect(page.getByText('Cerrado').first()).toBeVisible();
    await expect(
      page.getByText('Lo cierro yo: ya me lo arreglaron.', { exact: true }),
      'el comentario del cierre queda en la conversación',
    ).toBeVisible();

    // A closed ticket does not accept comments: it explains why, and **reopening is chosen in the
    // dropdown**, which is where the ticket's actions live.
    await expect(page.getByLabel('Escribe un comentario')).toHaveCount(0);
    await expect(page.getByText('Este ticket está cerrado')).toBeVisible();

    // **Reopening is also confirmed in its window** (decision 80), and it explains that it reopens.
    await elegirEstado(page, numero, 'in_progress');
    await page.getByRole('button', { name: 'Confirmar', exact: true }).click();
    await expect(page.getByLabel('Escribe un comentario')).toBeVisible();
    await expect(page.getByText('En curso').first()).toBeVisible();

    // And the number is copied, which is what is said out loud. **The button is only an icon** and
    // confirms with a green check for a few seconds (owner's decision, 2026-09-27): no text taking up
    // space, and with the accessible name changing, which is what someone who cannot see the color
    // hears.
    const copiar = page.getByRole('button', { name: 'Copiar el número' });
    await expect(copiar.locator('svg[data-icono="copiar"]')).toBeVisible();

    // **And it is not confused with the edit pencil** (owner's decision, 2026-09-28): before they
    // were two characters —`⧉` and `✏`— that looked alike at 16 px, and the second came out as a
    // color emoji depending on the font. It is checked that **the two drawings are different**, not
    // only that there is an icon.
    const editar = page.getByRole('button', { name: 'Editar el asunto' });
    const dibujoDeCopiar = await copiar.locator('svg').innerHTML();
    const dibujoDeEditar = await editar.locator('svg').innerHTML();

    expect(dibujoDeCopiar, 'el de copiar y el de editar no pueden ser el mismo dibujo').not.toBe(
      dibujoDeEditar,
    );

    await copiar.click();

    const copiado = page.getByRole('button', { name: 'Copiado' });
    await expect(copiado.locator('svg[data-icono="visto"]')).toBeVisible();
    await expect(copiado).toHaveClass(/text-exito/);

    // **And the green is the theme's**, checked on what the browser paints and not on the class name:
    // it asks for the color of a probe painted with `var(--exito)` and compares. That way it also
    // works with the other seven themes.
    //
    // It waits for the transition to finish: the button has `transition`, so the first reading takes
    // the color halfway between the previous one and the green (this test caught it: it returned
    // `#1b5f38` when the theme's is `#1b6b3a`).
    const verdeDelTema = await page.evaluate(() => {
      const sonda = document.createElement('span');
      sonda.style.color = 'var(--exito)';
      document.body.appendChild(sonda);
      const color = getComputedStyle(sonda).color;
      sonda.remove();

      return color;
    });
    await expect
      .poll(async () => copiado.evaluate((nodo) => getComputedStyle(nodo).color), {
        message: 'el visto no llega al verde del tema',
      })
      .toBe(verdeDelTema);

    // And after two seconds it returns to how it was on its own.
    await expect(
      page.getByRole('button', { name: 'Copiar el número' }).locator('svg[data-icono="copiar"]'),
      'a los dos segundos vuelve el icono de copiar',
    ).toBeVisible({ timeout: 5000 });

    expect(numero).toMatch(/^[A-Z0-9]+-\d{4}-\d+$/);
  });

  test('Support asks the user and escalates; Development sends it back to their inbox', async ({
    page,
    request,
  }, info) => {
    // The journey chains four roles and now includes the return and the shared close: it needs more
    // than the default 30 s.
    test.setTimeout(120_000);

    const soporte = await crearCuentaLista(request, { role: 'support' });
    const desarrollo = await crearCuentaLista(request, { role: 'development' });
    const ana = await crearCuentaLista(request);

    await entrarComo(page, soporte.email);

    // Support lands in the personal inbox.
    await page.goto('/my-tickets');
    await expect(page).toHaveURL(/\/my-tickets$/);
    // Support's inbox is **«Mis tickets»**: what is theirs, not everything there is (decision 52).
    await expect(page.getByRole('heading', { name: 'Mis tickets' })).toBeVisible();

    // The ticket is opened by the user, who is the one who opens tickets: Support handles it.
    const { numero } = await ticketDePrueba(request, await tokenDe(request, ana.email), 'Escalado y devuelto');

    // **It searches in «Tickets»**, which is the list of everything there is (decision 52): the
    // ticket belongs to the user and may not be theirs —the shift will give it to one technician or
    // another—, so searching it in «Mis tickets» would depend on who got it. It is searched by its
    // number, which is how a ticket is found: in development there are many and the new one falls on
    // the last page.
    await page.goto('/tickets?type=principal');
    await expect(page.getByRole('heading', { name: 'Tickets' })).toBeVisible();
    await buscarEnLaLista(page, numero);
    await expect(page.locator(`[aria-label="Abrir ticket: ${numero}"]`).first()).toBeVisible();

    // It enters the detail from the row's quick view.
    await abrirDesdeLaLista(page, numero);
    await expect(page).toHaveURL(new RegExp(`/tickets/${numero}$`));

    // First one starts working it: nobody asks without having looked at it, and the transition table
    // does not allow going from `new` to `waiting`.
    // **Every state is confirmed in its window** (decision 80), including starting.
    await elegirEstado(page, numero, 'in_progress');
    await page.getByRole('button', { name: 'Confirmar', exact: true }).click();
    await expect(page.getByText('En progreso').first()).toBeVisible();

    // **«En espera» is only confirmed** (decision 88): before it asked for the text —the question to
    // the user— and now it asks for none. The window still says what is going to happen.
    await elegirEstado(page, numero, 'waiting');
    await expect(page.getByRole('dialog')).toContainText('El ticket queda esperando la respuesta');
    await expect(page.getByLabel('La pregunta')).toHaveCount(0);
    await page.getByRole('button', { name: 'Confirmar', exact: true }).click();

    await expect(page.getByText('Esperando').first()).toBeVisible();

    // And it escalates: without a reason it does not escalate, and the reason is what is asked for.
    await elegirEstado(page, numero, 'escalated');
    await expect(page.getByText('Sin el motivo')).toBeVisible();
    await page.getByLabel('Motivo').fill('Probado en local y en el navegador: falla el servidor de sesiones.');
    await page.getByRole('button', { name: 'Confirmar', exact: true }).click();

    await expect(page.getByText('Escalado').first()).toBeVisible();

    // With the internal one created, the view switch appears. On PC both sides can be seen and on
    // mobile one switches between the main and the internal one.
    const vista = page.getByRole('group', { name: 'Qué quieres ver' });
    await expect(vista).toBeVisible();
    await expect(page.getByText('Principal', { exact: true })).toBeVisible();

    // **And the number and state come out only once**: they were painted by the page header and by
    // the ticket's own header, and the owner saw them twice in `CS-2026-0017` (decision 74).
    await expect(page.getByRole('heading', { level: 1, name: numero })).toHaveCount(1);
    await expect(page.getByRole('heading', { name: numero })).toHaveCount(1);

    // **And the back button says only «Volver»** (owner's decision, 2026-09-28).
    await expect(page.getByRole('button', { name: 'Volver', exact: true })).toBeVisible();

    if (info.project.name === 'movil') {
      await vista.getByRole('button', { name: 'Interno' }).click();
    } else {
      await vista.getByRole('button', { name: 'Los dos' }).click();
    }

    // **The internal number appears in two places, and both are valid**: in the page header —next to
    // the main one— and in its column's header (owner's decision, 2026-09-28).
    await expect(page.getByText(`INT-${numero}`).first()).toBeVisible();

    // **And with both tickets in view there is one action control per column** (decision 78), each
    // with its own: from a single control at the top one would not know which one is having its state
    // changed.
    if (info.project.name === 'pc') {
      await expect(page.locator(`#acciones-${numero}`)).toBeVisible();
    }
    await expect(page.locator(`#acciones-INT-${numero}`)).toBeVisible();

    // **Support also reassigns the internal one** (decision 50), and the ticket may have no assignee:
    // internal ones are born without distribution by default. The side panel hid it from Support and
    // showed it only to Development; this is the case that watches over it.
    if (info.project.name === 'pc') {
      await vista.getByRole('button', { name: 'Interno' }).click();
    }
    await asignarA(page, desarrollo.id);
    await expect(page.getByText('Ticket asignado.')).toBeVisible();

    // Development lands in **what is theirs**, which is the internal ones: Support has just assigned
    // it from the side panel, so it is already in their inbox. It is also in **Tickets internos**,
    // which is the list of everything there is (decision 52).
    await entrarComo(page, desarrollo.email);
    await page.goto('/my-tickets');
    await expect(page.getByRole('heading', { name: 'Mis tickets' })).toBeVisible();

    // The global Tickets list now has only main ones: the internal one is found in the inbox of
    // whoever it is assigned to, which is what Support just did.
    await buscarEnLaLista(page, `INT-${numero}`);
    await expect(page.locator(`[aria-label="Abrir ticket: INT-${numero}"]`).first()).toBeVisible();

    await abrirDesdeLaLista(page, `INT-${numero}`);
    await expect(page.getByText('Motivo del escalado:')).toBeVisible();

    // **It is assigned from the ticket itself** (decision 50): the list shortcut no longer exists,
    // and from here one sees who it is passed to. And with that the internal one is in what is theirs.
    await asignarA(page, desarrollo.id);
    await expect(page.getByText('Ticket asignado.')).toBeVisible();

    await page.goto('/my-tickets');
    await expect(page.getByRole('heading', { name: 'Mis tickets' })).toBeVisible();
    await buscarEnLaLista(page, `INT-${numero}`);
    await expect(page.locator(`[aria-label="Abrir ticket: INT-${numero}"]`).first()).toBeVisible();

    await abrirDesdeLaLista(page, `INT-${numero}`);
    await expect(page.getByText('Motivo del escalado:')).toBeVisible();
    // **Scoped to the timeline**, and not to the whole page: since 2026-09-27 the escalation reason
    // is also shown in the internal one's side panel, and in this test the reason text and the
    // description text are the same, so searching the whole screen finds two.
    await expect(page.getByRole('main').getByText('Probado en local y en el navegador').first()).toBeVisible();

    // First one starts working it: it is not resolved from `new`.
    await elegirEstado(page, `INT-${numero}`, 'in_progress');
    await page.getByRole('button', { name: 'Confirmar', exact: true }).click();
    await expect(page.getByText('En progreso').first()).toBeVisible();

    // **«No es un cambio de código» resolves the internal one with the `returned` result** (1.0.4):
    // it does not close it, it returns the case to Support and the why goes in the required comment.
    await elegirEstado(page, `INT-${numero}`, 'resolved');
    await page
      .getByRole('group', { name: 'Resultado' })
      .getByRole('button', { name: 'No es un cambio de código' })
      .click();
    await page.getByLabel('Qué se ha hecho').fill(
      'Es una duda de uso: se resuelve explicándole cómo entrar.',
    );
    await page.getByRole('button', { name: 'Confirmar', exact: true }).click();

    await expect(page.getByText('Resuelto').first()).toBeVisible();
    await expect(page.getByText('Este interno se devolvió a Soporte')).toBeVisible();

    // **The header chip follows the number shown**: in the resolved internal one, the `INT-…` carries
    // «Resuelto» and not the main one's «En progreso».
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(`INT-${numero}`);
    await expect(page.locator('main app-status').first()).toContainText('Resuelto');

    // And the case has returned to Support: the main one is no longer escalated.
    await entrarComo(page, soporte.email);
    await page.goto(`/tickets/${numero}`);
    await expect(page.getByText('En progreso').first()).toBeVisible();

    // The main one's close is shared: the resolved internal one is shown as closed.
    await elegirEstado(page, numero, 'closed');
    await page.getByLabel('Comentario del cierre').fill('Cerrado tras la devolución de Desarrollo.');
    await page.getByRole('button', { name: 'Confirmar', exact: true }).click();
    await expect(page.getByText('Cerrado').first()).toBeVisible();
    await page.goto(`/tickets/INT-${numero}`);
    await expect(page.locator('main app-status').first()).toContainText('Cerrado');
  });
});

/**
 * Appearance, measured on what the browser paints.
 *
 * A screen without styles passes every structure test: here it is checked that the state carries its
 * color and border, that the cards have the theme border, that the side panel is **on the right on PC
 * and below on mobile** (section 3.4) and that the inbox table **does not exist** on mobile, where
 * cards are used (section 7).
 */
test.describe('The appearance of the ticket', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se pueden crear cuentas');
    void page;
  });

  test('the state carries its color, the side panel sits where it should, and there is no table on mobile', async ({
    page,
    request,
  }, info) => {
    const ana = await crearCuentaLista(request);
    const { numero } = await ticketDePrueba(request, await tokenDe(request, ana.email), 'Aspecto');

    // The console and the requests: a screen asking for something that does not exist looks bad even
    // if the text is there.
    const fallos: string[] = [];
    page.on('requestfailed', (peticion) => fallos.push(peticion.url()));
    page.on('response', (respuesta) => {
      if (respuesta.status() >= 400) {
        fallos.push(`${respuesta.status()} ${respuesta.url()}`);
      }
    });

    await entrarComo(page, ana.email);

    // The inbox on PC is a table; on mobile, cards.
    if (info.project.name === 'pc') {
      await expect(page.locator('table')).toBeVisible();
      await expect(page.locator('table thead th').first()).toBeVisible();

      // The rows are table rows, not cards: no vertical separation and no rounded corners.
      const tabla = await page.locator('table').evaluate((nodo) => ({
        separacion: getComputedStyle(nodo).borderSpacing,
        radio: getComputedStyle(nodo.querySelector('tbody td')!).borderTopLeftRadius,
      }));
      expect(tabla.separacion).toBe('0px');
      expect(tabla.radio).toBe('0px');
    } else {
      await expect(page.locator('table')).toHaveCount(0);
      await expect(page.locator('li').first()).toBeVisible();
    }

    await page.goto(`/tickets/${numero}`);

    // The description card: with the theme border and background, not transparent. The text body
    // goes inside, so the card is its parent.
    const tarjeta = cuerpoDe(page, 0).locator('..');
    const estiloTarjeta = await tarjeta.evaluate((nodo) => {
      const estilo = getComputedStyle(nodo);
      return {
        borde: estilo.borderTopWidth,
        colorBorde: estilo.borderTopColor,
        fondo: estilo.backgroundColor,
      };
    });

    expect(estiloTarjeta.borde).toBe('1px');
    expect(estiloTarjeta.fondo).not.toBe('rgba(0, 0, 0, 0)');
    expect(estiloTarjeta.colorBorde).not.toBe('rgba(0, 0, 0, 0)');

    // The state: with its text and with its color, never only color.
    const estado = page.locator('app-status span').first();
    await expect(estado).toHaveText('Recibido');

    const estiloEstado = await estado.evaluate((nodo) => {
      const estilo = getComputedStyle(nodo);
      return { borde: estilo.borderTopWidth, colorBorde: estilo.borderTopColor, color: estilo.color };
    });

    expect(estiloEstado.borde).toBe('1px');
    expect(estiloEstado.colorBorde).not.toBe('rgba(0, 0, 0, 0)');
    expect(estiloEstado.color).not.toBe('rgb(0, 0, 0)');

    // And the two columns where the document says: the side panel on the right on PC, below on mobile.
    const descripcion = await tarjeta.boundingBox();
    const ficha = await page.getByRole('heading', { name: 'La ficha' }).boundingBox();

    expect(descripcion).not.toBeNull();
    expect(ficha).not.toBeNull();

    if (info.project.name === 'pc') {
      expect(ficha!.x).toBeGreaterThan(descripcion!.x + descripcion!.width - 1);
    } else {
      expect(ficha!.y).toBeGreaterThan(descripcion!.y + descripcion!.height - 1);
    }

    // And **the formatted editor is seen**: its bar, its buttons and its canvas with the field
    // border. A screen without styles would pass the above and fail here.
    const caja = page.getByLabel('Escribe un comentario');
    await expect(caja).toBeVisible();

    const barra = page.getByRole('group', { name: 'Formato del texto' });
    await expect(barra).toBeVisible();
    await expect(barra.getByRole('button', { name: 'Negrita' })).toBeVisible();
    await expect(barra.getByRole('button', { name: 'Adjuntar' })).toBeVisible();

    const estiloDelBoton = await barra
      .getByRole('button', { name: 'Negrita' })
      .evaluate((nodo) => {
        const estilo = getComputedStyle(nodo);
        return { borde: estilo.borderTopWidth, colorBorde: estilo.borderTopColor, alto: estilo.height };
      });

    expect(estiloDelBoton.borde).toBe('1px');
    expect(estiloDelBoton.colorBorde).not.toBe('rgba(0, 0, 0, 0)');
    expect(parseFloat(estiloDelBoton.alto), 'el botón tiene que poder pulsarse').toBeGreaterThanOrEqual(32);

    const estiloDelLienzo = await caja.evaluate((nodo) => {
      const estilo = getComputedStyle(nodo);
      return { borde: estilo.borderTopWidth, fondo: estilo.backgroundColor };
    });

    expect(estiloDelLienzo.borde).toBe('1px');
    expect(estiloDelLienzo.fondo).not.toBe('rgba(0, 0, 0, 0)');

    // And **nothing goes off screen**: the editor bar, with its buttons and the attach one, wraps onto
    // several lines on a mobile instead of pushing the page wide.
    const desborde = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(desborde, 'la pantalla no puede desbordarse a lo ancho').toBeLessThanOrEqual(1);

    expect(fallos, `peticiones que fallaron: ${fallos.join(', ')}`).toEqual([]);
  });
});

test.describe('The inbox, by role', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se puede entrar');
  });

  test('the Administrator looks at tickets: sees both types and cannot touch anything', async ({
    page,
    request,
  }) => {
    // The ticket is opened by someone else: the Administrator **does not create tickets** —the matrix
    // says so— and that is why the test cannot set it up with their account.
    const quienPide = await crearCuentaLista(request);

    await entrarComo(page, FABRICA.email, FABRICA.password);

    // The Administrator lands on the panel and their single list is Tickets.
    await expect(page).toHaveURL(/\/dashboard$/);
    await page.goto('/tickets');
    await expect(page.getByRole('heading', { name: 'Tickets' })).toBeVisible();

    // The type chip is theirs —it is the only role that sees both—, and since 2026-09-27 it lives
    // **inside the search modal**: it is checked by opening it.
    await page.getByRole('button', { name: 'Buscar', exact: true }).click();
    await expect(page.getByRole('dialog').getByRole('group', { name: 'Tipo' })).toBeVisible();
    // The window closes with its ✕, which is called «Cerrar» and not «Cancelar» (decision 77): before
    // it was called the same as the cancel button inside the window.
    await page.getByRole('dialog').getByRole('button', { name: 'Cerrar' }).click();

    const { numero, asunto } = await ticketDePrueba(
      request,
      await tokenDe(request, quienPide.email),
      'Un ticket para mirar',
    );

    await buscarEnLaLista(page, numero);
    await page.locator(`[aria-label="Abrir ticket: ${numero}"]`).first().click();

    // They read the whole ticket and **nothing is offered to them**: no comment, no move, no assign.
    await expect(page.getByRole('heading', { level: 1, name: numero })).toBeVisible();
    await expect(page.getByText(asunto)).toBeVisible();
    await expect(page.getByText('No hay nada que hacer aquí')).toBeVisible();
    await expect(page.getByLabel('Escribe un comentario')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Asignar', exact: true })).toHaveCount(0);

    // And the type chip leads to the internal ones, which now lives inside the search modal.
    await page.goto('/tickets');
    await filtrarEnLaLista(page, 'Tipo', 'Internos');
    await expect(page.getByRole('heading', { name: 'Tickets' })).toBeVisible();
  });
});

/**
 * **A comment's attachments, with its three doors**: paste, drag and choose the file, and **inside
 * the text**, at the place where the cursor is (`docs/modules/tickets.md`, section 2.3 and decisions
 * 41 to 49).
 *
 * Paste and drag are fired **with real events**, with their `DataTransfer` and their `File` inside,
 * which is what the screen receives when someone pastes a screenshot or drops it on top. No method is
 * called from inside: if the screen does not look for files where the browser puts them, this fails.
 *
 * The attached images are **real PNGs**, and that is why it can be checked that they are seen
 * (`naturalWidth`): with invented bytes the test would pass without anything being seen.
 */
/**
 * **The three lists** (owner's decisions, 2026-09-26): «Mis tickets» is mine —what is assigned, what
 * I opened and where I have commented—, and the two lists of "everything" are for Support and
 * Development.
 *
 * It is the case that tells what no unit test can: that two technicians see different things from the
 * same database, and that **reassignment is done inside the ticket** and moves the ticket from one
 * inbox to the other.
 */
test.describe('The ticket lists', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se pueden crear cuentas');
    void page;
  });

  test('«Mis tickets» is what is mine, and the two all-ticket lists show what there is', async ({
    page,
    request,
  }) => {
    // The case signs up three accounts, walks both lists and verifies two reassignments.
    test.setTimeout(60_000);

    const soporteA = await crearCuentaLista(request, { role: 'support' });
    const soporteB = await crearCuentaLista(request, { role: 'support' });
    const quienPide = await crearCuentaLista(request);

    const { numero } = await ticketDePrueba(
      request,
      await tokenDe(request, quienPide.email),
      'Un ticket para repartir',
    );

    // **The ticket is in the everything list**, which is where anyone on the team finds it. It is
    // searched by number, which is how a ticket is searched.
    //
    // Shift distribution may assign it to any active technician. The case then sets both assignees
    // and checks that the ticket changes inbox.
    await entrarComo(page, soporteA.email);
    await page.goto('/my-tickets');
    await expect(page.getByRole('heading', { name: 'Mis tickets' })).toBeVisible();

    await page.goto('/tickets?type=principal');
    await expect(page.getByRole('heading', { name: 'Tickets' })).toBeVisible();
    await buscarEnLaLista(page, numero);
    await expect(page.locator(`[aria-label="Abrir ticket: ${numero}"]`).first()).toBeVisible();

    // A takes it from the side panel. It is chosen by its identifier because test accounts share a
    // name.
    await page.locator(`[aria-label="Abrir ticket: ${numero}"]`).first().click();
    await expect(page.getByRole('heading', { level: 1, name: numero })).toBeVisible();
    await asignarA(page, soporteA.id);
    await expect(page.getByText('Ticket asignado.')).toBeVisible();

    // And now it is in what is theirs: "mine" is what I have assigned.
    await page.goto('/my-tickets');
    await buscarEnLaLista(page, numero);
    await expect(page.locator(`[aria-label="Abrir ticket: ${numero}"]`).first()).toBeVisible();

    // **And the owner's example**: one technician passes it to another technician. B enters through
    // the everything list, assigns it from the ticket, and the ticket changes inbox.
    await entrarComo(page, soporteB.email);
    await page.goto('/tickets?type=principal');
    await buscarEnLaLista(page, numero);
    await page.locator(`[aria-label="Abrir ticket: ${numero}"]`).first().click();
    await expect(page.getByRole('heading', { level: 1, name: numero })).toBeVisible();
    await asignarA(page, soporteB.id);
    await expect(page.getByText('Ticket asignado.')).toBeVisible();

    await page.goto('/my-tickets');
    await buscarEnLaLista(page, numero);
    await expect(page.locator(`[aria-label="Abrir ticket: ${numero}"]`).first()).toBeVisible();

    // And it is gone from A's inbox: they do not have it assigned, did not open it and have not
    // commented on it.
    //
    // **It navigates to the list after signing in**, instead of trusting where sign-in leaves it: on
    // mobile, filling the search before the screen is A's finds the previous person's list, and the
    // test fails because of a race and not because of the product (it happened to this very test).
    await entrarComo(page, soporteA.email);
    await page.goto('/my-tickets');
    await expect(page.getByRole('heading', { name: 'Mis tickets' })).toBeVisible();
    await buscarEnLaLista(page, numero);
    await expect(page.locator(`[aria-label="Abrir ticket: ${numero}"]`)).toHaveCount(0);
  });

  test('the general list clears the type and does not show the Principal/Interno switch', async ({ page, request }) => {
    const soporte = await crearCuentaLista(request, { role: 'support' });

    await entrarComo(page, soporte.email);
    await page.goto('/tickets?type=principal');
    await expect(page.getByRole('heading', { name: 'Tickets', exact: true })).toBeVisible();
    await expect(page).toHaveURL(/\/tickets$/);
    await expect(page.getByRole('group', { name: 'Tipo de ticket' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Nuevo ticket' })).toHaveCount(0);
  });

  test('the user has no type chip and does not see the all-ticket lists', async ({ page, request }) => {
    const ana = await crearCuentaLista(request);

    await entrarComo(page, ana.email);
    await page.goto('/my-tickets');
    await expect(page.getByRole('heading', { name: 'Mis tickets' })).toBeVisible();

    // Without a chip: their tickets are main ones, and a one-option filter is noise.
    await expect(page.getByRole('group', { name: 'Tipo' })).toHaveCount(0);

    await abrirMenuSiEsCajon(page);
    const menu = page.locator('aside');
    await expect(menu.getByRole('link', { name: 'Tickets', exact: true })).toHaveCount(0);

    // And if they type the address by hand, the guard takes them to «sin permiso».
    await page.goto('/tickets?type=principal');
    await expect(page).toHaveURL(/\/forbidden$/);
  });
});

test.describe('Attachments in comments', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se pueden crear cuentas');
  });

  /**
   * **The three doors put the image where the cursor is**, and it is seen while typing.
   *
   * It is the case the owner asked for: the preview is seen **also while editing**, and not as a text
   * that represents the file (decision 46).
   */
  test('the three doors put the image into the text, and it is visible while typing', async ({
    page,
    request,
  }) => {
    const ana = await crearCuentaLista(request);
    const suyo = await tokenDe(request, ana.email);
    const { numero } = await ticketDePrueba(request, suyo, 'Las tres puertas');

    await entrarComo(page, ana.email);
    await page.goto(`/tickets/${numero}`);

    const caja = page.getByLabel('Escribe un comentario');
    await caja.fill('Primero.');

    // Door 1: the attach button, which is a real file field.
    await page.locator('input[type=file]').setInputFiles('archivos/captura.png');

    // Door 2: paste, with the cursor in the text.
    await pegarUnArchivo(page, 'Escribe un comentario', 'captura-pegada.png');

    // Door 3: drag and drop on top.
    await soltarUnArchivo(page, 'Escribe un comentario', 'captura-soltada.png');

    await caja.click();
    await page.keyboard.press('End');
    await page.keyboard.type(' Y despues.');

    // **They are really seen while typing**, all three, with their size.
    await expect(caja.locator('img[data-adjunto]')).toHaveCount(3);
    for (const nombre of ['captura.png', 'captura-pegada.png', 'captura-soltada.png']) {
      const imagen = caja.locator(`img[data-adjunto="${nombre}"]`);
      await expect(imagen, `la imagen de la puerta «${nombre}» se ve al escribir`).toBeVisible();

      const medida = await anchoDeLaImagen(imagen);
      expect(medida.natural, `«${nombre}» no se ha pintado`).toBeGreaterThan(0);
      expect(medida.ancho).toBeGreaterThan(0);
    }

    await page.getByRole('button', { name: 'Comentar' }).click();
    await expect(page.getByText('Comentario escrito.')).toBeVisible();

    // And after saving, in the conversation: all three in line, with their size.
    //
    // **With a 480 × 360 cap** (decision 55, of 2026-09-26): a full-screen screenshot took up the
    // whole conversation width. What the browser paints is **measured**, which is the only thing that
    // distinguishes "it has a cap" from "it almost has it".
    const cuerpo = cuerpoDe(page);
    await expect(cuerpo.locator('img[data-adjunto]')).toHaveCount(3);
    for (const nombre of ['captura.png', 'captura-pegada.png', 'captura-soltada.png']) {
      const imagen = cuerpo.locator(`img[data-adjunto="${nombre}"]`);
      await expect(imagen).toBeVisible();
      expect((await anchoDeLaImagen(imagen)).natural).toBeGreaterThan(0);

      const pintada = await imagen.evaluate((nodo) => {
        const caja = nodo.getBoundingClientRect();
        return { ancho: caja.width, alto: caja.height };
      });

      expect(pintada.ancho, `${nombre} no puede pasar de 480 px`).toBeLessThanOrEqual(480);
      expect(pintada.alto, `${nombre} no puede pasar de 360 px`).toBeLessThanOrEqual(360);
    }

    // **What is saved are references by name, and no address**: if the preview's `blob:` traveled,
    // the backend would reject the whole comment (`tickets.body.notAllowed`).
    const detalle = await detalleDe(request, suyo, numero);
    const guardado = detalle.comments[detalle.comments.length - 1].body;

    for (const nombre of ['captura.png', 'captura-pegada.png', 'captura-soltada.png']) {
      expect(guardado, `falta la referencia a «${nombre}»`).toContain(`data-adjunto="${nombre}"`);
    }
    expect(guardado, 'el texto guardado no puede llevar direcciones').not.toContain('src=');
    expect(guardado).not.toContain('blob:');
    expect(guardado, 'el texto guardado no puede llevar clases').not.toContain('class=');

    // And the image is pressed to see it full size: the viewer, with its two buttons (decision 48).
    await cuerpo.locator('img[data-adjunto="captura.png"]').click();

    const visor = page.locator('dialog[open]');
    await expect(visor).toBeVisible();
    await expect(visor.getByRole('button', { name: 'Descargar' })).toBeVisible();
    await expect(visor.getByRole('button', { name: 'Abrir en una pestaña' })).toBeVisible();

    const pestana = page.waitForEvent('popup');
    await visor.getByRole('button', { name: 'Abrir en una pestaña' }).click();
    expect((await pestana).url(), 'la pestaña lleva el archivo').toMatch(/^blob:/);
  });

  /**
   * **A comment can be only a file** (decision 41): "look at this" with the screenshot and without
   * writing anything. What cannot be done is sending nothing, and that is said **before** sending it,
   * which is where the rule holds (files upload after the comment, so the backend cannot check it).
   */
  test('a comment can be just a file, and with nothing it is not sent', async ({ page, request }) => {
    const ana = await crearCuentaLista(request);
    const suyo = await tokenDe(request, ana.email);
    const { numero } = await ticketDePrueba(request, suyo, 'Sólo el archivo');

    await entrarComo(page, ana.email);
    await page.goto(`/tickets/${numero}`);

    // Without text, with its PDF: the file goes into the text as its link, with its name.
    await page.locator('input[type=file]').setInputFiles('archivos/informe.pdf');
    await expect(page.getByLabel('Escribe un comentario').locator('a[data-adjunto="informe.pdf"]')).toHaveText(
      'informe.pdf',
    );

    await page.getByRole('button', { name: 'Comentar' }).click();
    await expect(page.getByText('Comentario escrito.')).toBeVisible();

    // The comment exists **without its own text**: what it carries inside is the file reference.
    const detalle = await detalleDe(request, suyo, numero);
    const comentario = detalle.comments[detalle.comments.length - 1];

    expect(comentario.body).toContain('data-adjunto="informe.pdf"');
    expect(
      detalle.attachments.some((adjunto) => adjunto.commentId === comentario.id),
      'el archivo cuelga de ese comentario',
    ).toBe(true);

    // And on screen **no empty body is left**: the one without text is read through its attachments,
    // without a hole that looks like a failure.
    const vacios = await page
      .locator('div.cuerpo-con-adjuntos')
      .evaluateAll((nodos) => nodos.filter((nodo) => (nodo.textContent ?? '').trim() === '').length);

    expect(vacios, 'un comentario sin texto no puede dejar un cuerpo vacío').toBe(0);

    // And with nothing —no text and no files— it is not sent.
    await page.getByRole('button', { name: 'Comentar' }).click();
    await expect(page.getByText('Escribe algo o adjunta un archivo antes de mandarlo.')).toBeVisible();
  });

  /** **The image stays between the two paragraphs**, at the place where it was put, and not at the end. */
  test('an image between two paragraphs stays between them', async ({ page, request }) => {
    const ana = await crearCuentaLista(request);
    const suyo = await tokenDe(request, ana.email);
    const { numero } = await ticketDePrueba(request, suyo, 'La imagen en medio');

    await entrarComo(page, ana.email);
    await page.goto(`/tickets/${numero}`);

    const caja = page.getByLabel('Escribe un comentario');
    await caja.click();

    // Three lines with the cursor where it belongs: the first is typed, the second is opened, **the
    // image is pasted there** and the third is opened for the text below.
    await page.keyboard.type('Antes de la imagen.');
    await page.keyboard.press('Enter');
    await pegarUnArchivo(page, 'Escribe un comentario', 'en-medio.png');
    // The image uploads in the background; the comment cannot go out before it exists.
    await expect(page.locator('img[data-adjunto="en-medio.png"]')).toBeVisible({ timeout: 15_000 });
    await page.keyboard.press('Enter');
    await page.keyboard.type('Despues de la imagen.');

    await page.getByRole('button', { name: 'Comentar' }).click();
    await expect(page.getByText('Comentario escrito.')).toBeVisible();
    await page.reload();
    await expect(page.locator('img[data-adjunto="en-medio.png"]')).toBeVisible();

    // **The order is looked at in the DOM**, which is what makes the image be in its place and not at
    // the end: first the text above, then the attachment and then the text below, one after another.
    const orden = await ordenDelCuerpo(cuerpoDe(page));

    expect(orden.orden, 'la imagen va entre los dos párrafos').toEqual([
      'texto:Antes de la imagen.',
      'adjunto:en-medio.png',
      'texto:Despues de la imagen.',
    ]);
  });

  /**
   * A PDF and a Word: **one opens the viewer and the other downloads**, which is the difference that
   * decision 46 fixes.
   */
  test('the PDF opens the viewer and the Word file downloads', async ({ page, request }) => {
    const ana = await crearCuentaLista(request);
    const suyo = await tokenDe(request, ana.email);
    const { numero } = await ticketDePrueba(request, suyo, 'Un PDF y un Word');

    await entrarComo(page, ana.email);
    await page.goto(`/tickets/${numero}`);

    await page.getByLabel('Escribe un comentario').fill('Van los dos documentos.');
    await page.locator('input[type=file]').setInputFiles({
      name: 'informe.pdf',
      mimeType: 'application/pdf',
      buffer: INFORME,
    });
    await page.locator('input[type=file]').setInputFiles({
      name: 'acta.docx',
      mimeType: 'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
      buffer: Buffer.from('un docx de prueba'),
    });

    // Inside the text, both are seen as **their link**, with their name.
    const caja = page.getByLabel('Escribe un comentario');
    await expect(caja.locator('a[data-adjunto="informe.pdf"]')).toHaveText('informe.pdf');
    await expect(caja.locator('a[data-adjunto="acta.docx"]')).toHaveText('acta.docx');

    await page.getByRole('button', { name: 'Comentar' }).click();
    await expect(page.getByText('Comentario escrito.')).toBeVisible();

    const cuerpo = cuerpoDe(page);

    // The PDF: it is pressed and **the viewer opens**, with its two buttons, and **Descargar downloads it**.
    await cuerpo.locator('a[data-adjunto="informe.pdf"]').click();

    const visor = page.locator('dialog[open]');
    await expect(visor).toBeVisible();
    await expect(visor.getByRole('button', { name: 'Descargar' })).toBeVisible();
    await expect(visor.getByRole('button', { name: 'Abrir en una pestaña' })).toBeVisible();

    const descargaDelVisor = page.waitForEvent('download');
    await visor.getByRole('button', { name: 'Descargar' }).click();
    expect((await descargaDelVisor).suggestedFilename()).toBe('informe.pdf');

    await visor.getByRole('button', { name: 'Cerrar la vista previa' }).click();
    await expect(page.locator('dialog[open]')).toHaveCount(0);

    // The Word: it is pressed and **downloads**, with no viewer in between.
    const descarga = page.waitForEvent('download');
    await cuerpo.locator('a[data-adjunto="acta.docx"]').click();
    expect((await descarga).suggestedFilename()).toBe('acta.docx');
    await expect(page.locator('dialog[open]')).toHaveCount(0);

    // And none of this has left addresses in the saved text.
    const detalle = await detalleDe(request, suyo, numero);
    expect(detalle.comments[detalle.comments.length - 1].body).not.toContain('blob:');
  });

  /**
   * **The text that is saved, nailed down**: it is the contract with the backend, which only accepts
   * its tags and attributes and **rejects the whole comment** (`422 tickets.body.notAllowed`) if
   * anything else slips in —a class, a `style`, an address—.
   *
   * The exact HTML is asserted on purpose: it is the example the document shows, and any extra
   * attribute that slipped in tomorrow would make this fail before the screen.
   */
  test('what is saved is the text with its references, and nothing else', async ({ page, request }) => {
    const ana = await crearCuentaLista(request);
    const suyo = await tokenDe(request, ana.email);
    const { numero } = await ticketDePrueba(request, suyo, 'El texto que se guarda');

    await entrarComo(page, ana.email);
    await page.goto(`/tickets/${numero}`);

    await page.getByLabel('Escribe un comentario').fill('Mira lo que me sale, con el informe.');
    await page.locator('input[type=file]').setInputFiles('archivos/captura.png');
    await page.locator('input[type=file]').setInputFiles({
      name: 'informe.pdf',
      mimeType: 'application/pdf',
      buffer: INFORME,
    });

    await page.getByRole('button', { name: 'Comentar' }).click();
    await expect(page.getByText('Comentario escrito.')).toBeVisible();

    const detalle = await detalleDe(request, suyo, numero);

    expect(detalle.comments[detalle.comments.length - 1].body).toBe(
      'Mira lo que me sale, con el informe.' +
        '<img data-adjunto="captura.png">' +
        '<a data-adjunto="informe.pdf">informe.pdf</a>',
    );

    // And reading it shows the same: the inline image and the PDF as a link, both inside the text.
    const cuerpo = cuerpoDe(page);
    await expect(cuerpo.locator('img[data-adjunto="captura.png"]')).toBeVisible();
    await expect(cuerpo.locator('a[data-adjunto="informe.pdf"]')).toHaveText('informe.pdf');
  });

  /**
   * A video **is seen as a thumbnail and plays in the viewer** (decision 55, of 2026-09-26), and its
   * four formats are accepted (decision 47).
   *
   * Before it sent its player inside the conversation, and the viewer only appeared when the browser
   * did not know how to play it. Now the click always opens it: it is where it is seen large and
   * downloaded.
   *
   * What is saved is still the reference **without `controls`**: that attribute is not on the
   * backend's allowlist, so if it traveled, the whole text would be rejected.
   */
  test('a video appears as a thumbnail and plays in the viewer', async ({ page, request }) => {
    const ana = await crearCuentaLista(request);
    const suyo = await tokenDe(request, ana.email);
    const { numero } = await ticketDePrueba(request, suyo, 'Un vídeo dentro');

    await entrarComo(page, ana.email);
    await page.goto(`/tickets/${numero}`);

    await page.getByLabel('Escribe un comentario').fill('Va el vídeo.');
    await page.locator('input[type=file]').setInputFiles({
      name: 'grabacion.mp4',
      mimeType: 'video/mp4',
      buffer: Buffer.from('un mp4 de prueba'),
    });

    // While typing: the player, with its controls and its real file. **Here it is**: while typing
    // what is attached is checked, and the large viewer does not exist in this box.
    const enElEditor = page.getByLabel('Escribe un comentario').locator('video[data-adjunto="grabacion.mp4"]');
    await expect(enElEditor).toBeVisible();
    expect(
      await enElEditor.evaluate((nodo) => ({
        controls: (nodo as HTMLVideoElement).controls,
        archivo: (nodo as HTMLVideoElement).src.startsWith('blob:'),
      })),
    ).toEqual({ controls: true, archivo: true });

    await page.getByRole('button', { name: 'Comentar' }).click();
    await expect(page.getByText('Comentario escrito.')).toBeVisible();

    // And what is saved is the reference, without `controls` and without an address.
    const detalle = await detalleDe(request, suyo, numero);
    const guardado = detalle.comments[detalle.comments.length - 1].body;

    expect(guardado).toContain('<video data-adjunto="grabacion.mp4">');
    expect(guardado, '`controls` no está en la lista blanca del backend').not.toContain('controls');
    expect(guardado).not.toContain('src=');

    // In the conversation: **without a player**, with the size cap and inside the button that opens it.
    const enLaConversacion = cuerpoDe(page).locator('video[data-adjunto="grabacion.mp4"]');
    await expect(enLaConversacion).toBeVisible();
    const pintado = await enLaConversacion.evaluate((nodo) => {
      const caja = nodo.getBoundingClientRect();
      return {
        controls: (nodo as HTMLVideoElement).controls,
        ancho: caja.width,
        alto: caja.height,
      };
    });

    expect(pintado.controls, 'el reproductor no va en la conversación').toBe(false);
    expect(pintado.ancho, 'el vídeo no puede pasar de 480 px').toBeLessThanOrEqual(480);
    expect(pintado.alto, 'el vídeo no puede pasar de 360 px').toBeLessThanOrEqual(360);

    // And **the click opens the large viewer**, with the player and the two buttons (decisions 48 and 55).
    await page.getByRole('button', { name: 'Ver el vídeo en grande: grabacion.mp4' }).click();

    const visor = page.locator('dialog[open]');
    await expect(visor).toBeVisible();
    await expect(visor.locator('video')).toBeVisible();
    await expect(visor.getByRole('button', { name: 'Descargar' })).toBeVisible();
    await expect(visor.getByRole('button', { name: 'Abrir en una pestaña' })).toBeVisible();
  });

  /**
   * **A large screenshot does not eat the conversation** (decision 55): it is seen with the 480 × 360
   * cap and whole when pressed.
   *
   * This test's image measures **900 × 700**, larger than the cap on purpose: with the other tests'
   * screenshot —480 × 300, just the cap— the check would pass without any cap existing.
   */
  test('a screenshot larger than the cap appears reduced, and whole in the viewer', async ({
    page,
    request,
  }) => {
    const ana = await crearCuentaLista(request);
    const suyo = await tokenDe(request, ana.email);
    const { numero } = await ticketDePrueba(request, suyo, 'Una captura enorme');

    await entrarComo(page, ana.email);
    await page.goto(`/tickets/${numero}`);

    await page.getByLabel('Escribe un comentario').fill('Mira el pantallazo.');
    await page.locator('input[type=file]').setInputFiles('archivos/captura-grande.png');
    await page.getByRole('button', { name: 'Comentar' }).click();
    await expect(page.getByText('Comentario escrito.')).toBeVisible();

    const imagen = cuerpoDe(page).locator('img[data-adjunto="captura-grande.png"]');
    await expect(imagen).toBeVisible();

    const medida = await imagen.evaluate((nodo) => {
      const caja = nodo.getBoundingClientRect();
      return {
        natural: (nodo as HTMLImageElement).naturalWidth,
        ancho: caja.width,
        alto: caja.height,
      };
    });

    // The file is really larger —it has not been cropped or something else uploaded—…
    expect(medida.natural).toBe(900);

    // …and what is painted fits within the cap: 900 × 700 does not fit in 480 × 360, so it is
    // reduced. **Which of the two caps rules depends on the screen width** —on PC the height (360) and
    // on mobile the conversation width—, so both limits are checked and **the proportion**, which is
    // what distinguishes "reduced without deforming" from "squeezed".
    expect(medida.ancho).toBeLessThanOrEqual(480);
    expect(medida.alto).toBeLessThanOrEqual(360);
    expect(medida.ancho, 'tiene que encogerse: el archivo mide 900').toBeLessThan(900);
    expect(medida.ancho / medida.alto).toBeCloseTo(900 / 700, 1);

    // **And it does not overflow**: the cap is "whatever fits, and at most 480", not "480 and let the
    // page widen". With plain `max-w-[480px]` the 480 image went off a 412 px mobile and the whole
    // document went to 530: this layer found it, because the click on a button of the same card
    // started to fail. Here it is checked at both widths.
    const desborde = await page.evaluate(() => ({
      documento: document.documentElement.scrollWidth,
      ventana: window.innerWidth,
    }));

    expect(desborde.documento, 'la conversación no puede tener scroll horizontal').toBeLessThanOrEqual(
      desborde.ventana,
    );

    // And when pressed, the viewer shows it whole, with its two buttons.
    await imagen.click();

    const visor = page.locator('dialog[open]');
    await expect(visor).toBeVisible();
    await expect(visor.locator('img')).toBeVisible();
    await expect(visor.getByRole('button', { name: 'Descargar' })).toBeVisible();
  });

  /**
   * **Text and code are also attached** (decision 54, of 2026-09-26): a `.sql`, a `.json` or a `.log`
   * is what is sent when the case is a query that fails or a deployment that does not start, and
   * until that day the extension list did not have them —`css`, `md` and `log` yes, `sql` no—.
   *
   * What matters is checked: that **they are taken** (the editor does not reject them), that **they
   * are saved** like any attachment, that pressing them **downloads them** —they are never painted
   * inline— and that the list is still closed: the `svg` is rejected as before.
   */
  test('a .sql file is attached and downloaded, and a .svg is still rejected', async ({ page, request }) => {
    const ana = await crearCuentaLista(request);
    const suyo = await tokenDe(request, ana.email);
    const { numero } = await ticketDePrueba(request, suyo, 'Con la consulta dentro');

    await entrarComo(page, ana.email);
    await page.goto(`/tickets/${numero}`);

    const caja = page.getByLabel('Escribe un comentario');
    await caja.fill('Va la consulta que falla.');

    await page.locator('input[type=file]').setInputFiles({
      name: 'consulta.sql',
      mimeType: 'application/sql',
      buffer: Buffer.from('select * from tickets where 1 = 1;'),
    });

    // It is taken: it appears in the text as a link with its name, and **without the rejection notice**.
    await expect(caja.locator('a[data-adjunto="consulta.sql"]')).toHaveText('consulta.sql');
    await expect(page.getByText('Estos archivos no se han añadido')).toHaveCount(0);

    await page.getByRole('button', { name: 'Comentar' }).click();
    await expect(page.getByText('Comentario escrito.')).toBeVisible();

    // And it uploads and is saved: it is among the comment's attachments.
    const detalle = await detalleDe(request, suyo, numero);
    expect(detalle.comments[detalle.comments.length - 1].body).toContain('data-adjunto="consulta.sql"');
    expect(detalle.attachments.map((adjunto) => adjunto.filename)).toContain('consulta.sql');

    // Pressing it **downloads it**, with no viewer: it is not an image, nor a video, nor a PDF.
    const descarga = page.waitForEvent('download');
    await cuerpoDe(page).locator('a[data-adjunto="consulta.sql"]').click();
    expect((await descarga).suggestedFilename()).toBe('consulta.sql');
    await expect(page.locator('dialog[open]')).toHaveCount(0);

    // **And the list is still closed**: the `svg` does not enter, and it is said before uploading it.
    await caja.fill('Y ahora un dibujo.');
    await page.locator('input[type=file]').setInputFiles({
      name: 'dibujo.svg',
      mimeType: 'image/svg+xml',
      buffer: Buffer.from('<svg xmlns="http://www.w3.org/2000/svg"></svg>'),
    });

    await expect(page.getByText('Estos archivos no se han añadido')).toBeVisible();
    await expect(page.getByText('dibujo.svg')).toBeVisible();
  });

  /**
   * **An attachment the text does not name stays in its list, at the end** (decision 49): it is what
   * makes tickets and comments that already exist —whose text references nothing— look as before.
   */
  test('an attachment the text does not name stays in the list at the end', async ({ page, request }) => {
    const ana = await crearCuentaLista(request);
    const suyo = await tokenDe(request, ana.email);
    const { numero } = await ticketDePrueba(request, suyo, 'Uno fuera del texto');

    await entrarComo(page, ana.email);
    await page.goto(`/tickets/${numero}`);

    await page.getByLabel('Escribe un comentario').fill('Con la captura dentro.');
    await page.locator('input[type=file]').setInputFiles('archivos/captura.png');
    await page.getByRole('button', { name: 'Comentar' }).click();
    await expect(page.getByText('Comentario escrito.')).toBeVisible();

    // And another file the text does not name, attached to the same comment: it is what happens with
    // everything that was uploaded before this change.
    const detalle = await detalleDe(request, suyo, numero);
    const comentario = detalle.comments[detalle.comments.length - 1];

    const subida = await request.post(`/api/tickets/${numero}/attachments`, {
      headers: { Authorization: `Bearer ${suyo}` },
      multipart: {
        commentId: String(comentario.id),
        file: {
          name: 'fuera-del-texto.txt',
          mimeType: 'text/plain',
          buffer: Buffer.from('un archivo que el texto no nombra'),
        },
      },
    });
    expect(subida.status(), await subida.text()).toBe(201);

    await page.reload();

    // The one the text names is **inside**, with its image…
    const cuerpo = cuerpoDe(page);
    await expect(cuerpo.locator('img[data-adjunto="captura.png"]')).toBeVisible();

    // …and the one it does not name, **in its list at the end**, with its name and its buttons.
    const enLaLista = page.locator('app-attachment').filter({ hasText: 'fuera-del-texto.txt' });
    await expect(enLaLista).toBeVisible();
    await expect(enLaLista.getByRole('button', { name: 'Descargar' })).toBeVisible();

    // The image inside is not repeated in the list: what the text already shows is not shown twice.
    await expect(page.locator('app-attachment').filter({ hasText: 'captura.png' })).toHaveCount(0);
  });

  /**
   * **When editing a comment with an image, the preview is seen also in the editor**: it is what the
   * owner asked for, and what keeps the text from being a pile of tags.
   */
  test('when editing a comment, the image is visible in the editor', async ({ page, request }) => {
    const ana = await crearCuentaLista(request);
    const suyo = await tokenDe(request, ana.email);
    const { numero } = await ticketDePrueba(request, suyo, 'Editar con imagen');

    await entrarComo(page, ana.email);
    await page.goto(`/tickets/${numero}`);

    await page.getByLabel('Escribe un comentario').fill('Con la captura.');
    await page.locator('input[type=file]').setInputFiles('archivos/captura.png');
    await page.getByRole('button', { name: 'Comentar' }).click();
    await expect(page.getByText('Comentario escrito.')).toBeVisible();

    // **Exact**: since 2026-09-28 the side panel has «Editar el asunto» and «Editar la descripción»,
    // and without `exact` this `first()` took the description pencil instead of the comment button.
    await page.getByRole('button', { name: 'Editar', exact: true }).first().click();

    // **The editor of the comment being edited**, not another: since 2026-09-28 the side panel has
    // **its own editor** for the description (it is edited where it is shown), so on the page there
    // are two, and its own carries the comment identifier.
    // The identifier goes **on the canvas itself** (which is the `textbox`), not on a parent.
    const editor = page.locator('[id^="editar-comentario-"][role="textbox"]');
    const imagen = editor.locator('img[data-adjunto="captura.png"]');
    await expect(imagen).toBeVisible();
    expect(
      (await anchoDeLaImagen(imagen)).natural,
      'la vista previa se ve también al editar',
    ).toBeGreaterThan(0);

    // And saving without touching anything leaves the text as it was, with its reference and without
    // addresses. **The first of the two**: since 2026-09-27 the side panel has its own «Guardar» for
    // the category and tags, and the conversation's comes earlier on screen —the timeline is on the
    // left and the side panel on the right—, so "the" save button is no longer just one.
    await page.getByRole('button', { name: 'Guardar' }).first().click();
    await expect(page.getByText('Comentario guardado.')).toBeVisible();

    const detalle = await detalleDe(request, suyo, numero);
    const guardado = detalle.comments[detalle.comments.length - 1].body;

    expect(guardado).toContain('data-adjunto="captura.png"');
    expect(guardado).not.toContain('blob:');
  });

  /**
   * Pasting text **does not bring its formatting**: the HTML of an email or Word would bring tags
   * that are not on the allowlist, and the comment would be rejected entirely for something the
   * person did not write (docs/modules/tickets.md, section 2.3 and
   * `docs/interface-and-experience.md`, section 6.5).
   */
  test('pasting formatted text goes in as plain text', async ({ page, request }) => {
    const ana = await crearCuentaLista(request);
    const suyo = await tokenDe(request, ana.email);
    const { numero } = await ticketDePrueba(request, suyo, 'Pegar sin formato');

    await entrarComo(page, ana.email);
    await page.goto(`/tickets/${numero}`);

    const caja = page.getByLabel('Escribe un comentario');
    await caja.click();

    await caja.evaluate((nodo) => {
      const transferencia = new DataTransfer();
      transferencia.setData('text/html', '<b>Hola</b> <span style="color: red">mundo</span>');
      transferencia.setData('text/plain', 'Hola mundo\nsegunda linea');

      nodo.dispatchEvent(
        new ClipboardEvent('paste', { clipboardData: transferencia, bubbles: true, cancelable: true }),
      );
    });

    await page.getByRole('button', { name: 'Comentar' }).click();
    await expect(page.getByText('Comentario escrito.')).toBeVisible();

    const detalle = await detalleDe(request, suyo, numero);
    const guardado = detalle.comments[detalle.comments.length - 1].body;

    expect(guardado).toContain('Hola mundo');
    expect(guardado, 'el formato del original no entra').not.toContain('<b>');
    expect(guardado).not.toContain('style=');

    // Line breaks are respected: it is what is seen when pasting.
    expect(guardado).toContain('<br>');
    await expect(page.locator('.cuerpo-con-adjuntos').filter({ hasText: 'segunda linea' }).last()).toBeVisible();
  });

  /**
   * **If a file does not upload after publishing the comment** (decision 44): the comment **stays**
   * —it is written and whoever wrote it saw it—, it tells **which file** is missing and the button
   * uploads it **to the same comment**, without writing it again. And its placeholder is seen **in
   * the text**, marked, which is what decision 49 added.
   *
   * The failure is provoked **by cutting the upload in the browser**, which is the only thing that
   * makes this really testable: with a healthy server, an upload never fails on its own.
   */
  test('if a file fails to upload, it is reported and can be retried without rewriting the comment', async ({
    page,
    request,
  }) => {
    const ana = await crearCuentaLista(request);
    const suyo = await tokenDe(request, ana.email);
    const { numero } = await ticketDePrueba(request, suyo, 'Una subida que falla');

    await entrarComo(page, ana.email);
    await page.goto(`/tickets/${numero}`);

    // The first upload is cut; from then on, everything goes through.
    let cortadas = 0;
    await page.route('**/api/tickets/*/attachments', async (ruta) => {
      if (ruta.request().method() === 'POST' && cortadas === 0) {
        cortadas++;
        await ruta.abort('failed');
        return;
      }

      await ruta.continue();
    });

    await page.getByLabel('Escribe un comentario').fill('Va con captura.');
    await page.locator('input[type=file]').setInputFiles({
      name: 'no-subio.png',
      mimeType: 'image/png',
      buffer: CAPTURA,
    });
    await page.getByRole('button', { name: 'Comentar' }).click();

    // The notice says which one is missing, and the comment is published **only once**.
    await expect(
      page.getByText('El comentario se ha publicado, pero no se han podido subir estos archivos:'),
    ).toBeVisible();
    await expect(page.getByText('no-subio.png').first()).toBeVisible();
    await expect(page.locator('.cuerpo-con-adjuntos').filter({ hasText: 'Va con captura.' })).toHaveCount(1);
    await expect(page.getByLabel('Escribe un comentario')).toHaveText('');

    // **And the missing one's placeholder is seen in the text**, marked: the file is named and did not upload.
    const marca = cuerpoDe(page).locator('[data-adjunto-que-falta="no-subio.png"]');
    await expect(marca).toBeVisible();
    await expect(marca).toContainText('no-subio.png');

    // The button uploads it to the same comment: the notice goes away, the placeholder becomes the
    // image and the comment is still there only once.
    await page.getByRole('button', { name: 'Reintentar la subida' }).click();

    await expect(page.getByText('Ya están subidos todos los archivos del comentario.')).toBeVisible();
    await expect(
      page.getByText('El comentario se ha publicado, pero no se han podido subir estos archivos:'),
    ).toHaveCount(0);
    await expect(cuerpoDe(page).locator('[data-adjunto-que-falta]')).toHaveCount(0);

    const enElTexto = cuerpoDe(page).locator('img[data-adjunto="no-subio.png"]');
    await expect(enElTexto).toBeVisible();
    expect((await anchoDeLaImagen(enElTexto)).natural).toBeGreaterThan(0);
    await expect(page.locator('.cuerpo-con-adjuntos').filter({ hasText: 'Va con captura.' })).toHaveCount(1);
  });

  /** The sign-up also understands pasting: it is where most screenshots are attached (section 4.1). */
  test('ticket creation accepts a pasted screenshot', async ({ page, request }) => {
    const ana = await crearCuentaLista(request);

    await entrarComo(page, ana.email);
    await page.goto('/tickets/new');

    const marca = Date.now().toString(36);
    await page.getByLabel('Asunto', { exact: true }).fill(`Pegada ${marca}`);
    await page.getByLabel('Descripción').fill('Va la captura pegada.');

    // The category is required: without it, the sign-up does not create the ticket.
    await elegirOpcion(page.getByLabel('Categoría'), 'General');

    await pegarUnArchivo(page, 'Descripción', 'captura-del-alta.png');
    await expect(
      page.getByLabel('Descripción').locator('img[data-adjunto="captura-del-alta.png"]'),
    ).toBeVisible();

    await page.getByRole('button', { name: 'Crear el ticket' }).click();
    await expect(page).toHaveURL(/\/tickets\/[A-Z0-9-]+$/);

    // The sign-up has one more step —create, upload and save the description again—, and **it is not
    // noticed**: the image is inside the description, with its size.
    const imagen = cuerpoDe(page, 0).locator('img[data-adjunto="captura-del-alta.png"]');
    await expect(imagen).toBeVisible();
    expect((await anchoDeLaImagen(imagen)).natural).toBeGreaterThan(0);
  });

  /**
   * **The inbox search does not find by a tag**: a ticket's description is HTML, and searching «img»
   * on the raw HTML would find all that carry an image (`docs/modules/tickets.md`, section 2.3). The
   * backend strips the tags before comparing, and this checks it **through the API**, which is where
   * the query is.
   */
  test('the inbox does not find a ticket by an HTML tag in its text', async ({ page, request }) => {
    const ana = await crearCuentaLista(request);
    const suyo = await tokenDe(request, ana.email);

    // The description carries an image, and its text does not say the word "img" anywhere.
    const { numero, asunto } = await ticketDePrueba(
      request,
      suyo,
      'Con una imagen dentro',
      '<p>Mira lo que me sale:</p><img data-adjunto="captura.png">',
    );

    const busqueda = await request.get('/api/tickets', {
      headers: { Authorization: `Bearer ${suyo}` },
      params: { q: 'img' },
    });

    expect(busqueda.status(), await busqueda.text()).toBe(200);
    const pagina = (await busqueda.json()) as { tickets: { number: string }[] };

    expect(
      pagina.tickets.some((ticket) => ticket.number === numero),
      'buscar «img» no puede encontrar un ticket por la etiqueta de su imagen',
    ).toBe(false);

    // And searching its real text does find it: the test is not saying the search does not work, but
    // that **it does not look inside the tags**.
    const porTexto = await request.get('/api/tickets', {
      headers: { Authorization: `Bearer ${suyo}` },
      params: { q: 'Mira lo que me sale' },
    });
    const encontrados = ((await porTexto.json()) as { tickets: { number: string }[] }).tickets;

    expect(encontrados.some((ticket) => ticket.number === numero)).toBe(true);
    expect(asunto).toContain('Con una imagen dentro');

    // And on screen, the same: the inbox does not show it when searching «img».
    await entrarComo(page, ana.email);
    await page.goto('/my-tickets');
    await buscarEnLaLista(page, 'img');
    await expect(page.locator(`[aria-label="Abrir ticket: ${numero}"]`)).toHaveCount(0);
  });
});

/**
 * **The two fields the AI engine writes**: «Motivo» and «Última acción», in the list and in the side
 * panel (`docs/modules/ai.md`).
 *
 * The engine really takes time —measured, between 12 and 24 seconds per field—, so the test that the
 * texts arrive **waits**, and if the engine is not configured it says so and skips: the application
 * has to work without it, and that is checked here too.
 */
test.describe('The AI engine summaries', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se pueden crear cuentas');
    void page;
  });

  test('the list presents the summary fields on PC and mobile', async ({ page, request }, info) => {
    const ana = await crearCuentaLista(request);
    await ticketDePrueba(request, await tokenDe(request, ana.email), 'Para mirar las columnas');

    await entrarComo(page, ana.email);
    await page.goto('/my-tickets');
    await expect(page.getByRole('heading', { name: 'Mis tickets' })).toBeVisible();

    if (info.project.name === 'pc') {
      await expect(page.locator('table thead th')).toHaveText([
        'Ticket',
        'Asunto',
        'Resumen',
        'Última actualización',
      ]);
      await expect(page.locator('table tbody tr').first().locator('td').first()).toContainText(
        /[A-Z]+-\d{4}-\d+/,
      );
      await expect(page.locator('table tbody tr').first()).toContainText('Para mirar las columnas');
    } else {
      const tarjeta = page.locator('li').filter({ hasText: 'Para mirar las columnas' }).last();
      await expect(tarjeta).toContainText('Resumen');
      await expect(tarjeta).toContainText('Última acción');
    }
  });

  test('the row navigates straight to the detail without a quick view', async ({ page, request }, info) => {
    const ana = await crearCuentaLista(request);
    const { numero } = await ticketDePrueba(
      request,
      await tokenDe(request, ana.email),
      'Para abrir la vista rápida',
    );

    await entrarComo(page, ana.email);
    await page.goto('/my-tickets');
    await expect(page.getByRole('heading', { name: 'Mis tickets' })).toBeVisible();

    const fila =
      info.project.name === 'pc'
        ? page.locator('table tbody tr').first()
        : page.locator('li').filter({ hasText: 'Para abrir la vista rápida' }).last();
    await fila.click();

    await expect(page).toHaveURL(new RegExp(`/tickets/${numero}$`));
    await expect(page.locator('dialog[open]')).toHaveCount(0);
  });

  test('the summary and the last action are written and appear in the list', async ({
    page,
    request,
  }) => {
    const soporte = await crearCuentaLista(request, { role: 'support' });
    const ana = await crearCuentaLista(request);
    const { numero } = await ticketDePrueba(
      request,
      await tokenDe(request, ana.email),
      'No puedo entrar a la aplicación',
      '<p>Desde esta mañana me sale usuario o contraseña incorrectos.</p>',
    );
    const suyo = await tokenDe(request, ana.email);

    await expect
      .poll(
        async () => {
          const detalle = await detalleDe(request, suyo, numero);
          return [detalle.ticket.insights?.summary.state, detalle.ticket.insights?.lastAction.state];
        },
        { timeout: 30_000 },
      )
      .toEqual(['ready', 'ready']);

    const listo = await detalleDe(request, suyo, numero);
    expect(listo.ticket.insights?.summary.text?.length ?? 0).toBeGreaterThan(10);
    expect(listo.ticket.insights?.lastAction.text?.length ?? 0).toBeGreaterThan(10);
    expect(listo.ticket.insights?.summary.language).toBe('es');
    expect(listo.ticket.insights?.lastAction.language).toBe('es');

    await entrarComo(page, soporte.email);
    await page.goto('/tickets?type=principal');
    await buscarEnLaLista(page, numero);
    const fila = page.locator('tr, li').filter({ hasText: numero }).last();
    await expect(fila).toContainText(listo.ticket.insights?.summary.text ?? '');
    await expect(fila).toContainText(listo.ticket.insights?.lastAction.text ?? '');

  });

  test('the «Motivo» of an internal ticket is the escalation one, and its last action is written by the engine', async ({
    page,
    request,
  }) => {
    test.setTimeout(200_000);
    const soporte = await crearCuentaLista(request, { role: 'support' });
    const ana = await crearCuentaLista(request);
    const { numero } = await ticketDePrueba(
      request,
      await tokenDe(request, ana.email),
      'Un caso para escalar',
    );

    // It is escalated from the screen, which is how Support does it.
    await entrarComo(page, soporte.email);
    await page.goto(`/tickets/${numero}`);
    await elegirEstado(page, numero, 'escalated');
    await page.getByLabel('Motivo').fill('Es un fallo del servidor de sesiones, no de la cuenta.');
    await page.getByRole('button', { name: 'Confirmar', exact: true }).click();
    await expect(page.getByText('Escalado').first()).toBeVisible();

    const interno = `INT-${numero}`;

    // In the internal one's side panel, the reason is **the escalation's** —it is not asked from the
    // engine— and the last action is written by the engine (decision 5). The global list no longer
    // mixes internal ones.
    await page.goto(`/tickets/${interno}`);
    await expect(page.getByText('Motivo del escalado:')).toBeVisible();
    await expect(page.getByText('Es un fallo del servidor de sesiones, no de la cuenta.').first()).toBeVisible();

    const suyo = await tokenDe(request, soporte.email);
    await expect
      .poll(async () => (await detalleDe(request, suyo, interno)).ticket.insights?.lastAction.state, {
        timeout: 30_000,
      })
      .toBe('ready');
    await expect
      .poll(async () => (await detalleDe(request, suyo, interno)).ticket.insights?.summary.state, {
        timeout: 30_000,
      })
      .toBe('ready');
    const trasPedir = await detalleDe(request, suyo, interno);

    expect(trasPedir.ticket.insights?.summary.state).toBe('ready');
    expect(trasPedir.ticket.insights?.summary.text).toContain(
      'Es un fallo del servidor de sesiones, no de la cuenta.',
    );
    expect(trasPedir.ticket.insights?.lastAction.state).toBe('ready');
  });
});

/**
 * **Tagging someone and the observers** (`docs/modules/tickets.md`, decisions 58 to 63).
 *
 * What is tested here is what is not seen in the backend: that the name goes **inside the comment and
 * highlighted**, that the side panel lists the observers —who **are not the assignee**—, that whoever
 * observes sees the ticket in their «Observo» chip, that **the user does not have the button** and
 * that removing someone leaves their trace on the timeline.
 */
test.describe('Mentions and observers', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se pueden crear cuentas');
    void page;
  });

  test('tagging another technician makes them an observer, and they can be removed', async ({
    page,
    request,
  }) => {
    // The case creates three accounts, publishes a mention and checks the observer's addition and removal.
    test.setTimeout(60_000);

    const soporte = await crearCuentaLista(request, { role: 'support' });
    // **With a name of its own**: the search for whom to tag shows names and all test accounts are
    // named the same, so one without a name of its own can neither be chosen nor checked.
    // The last name carries the moment's mark: otherwise, each run of this test leaves another person
    // with the same name and the button stops being unique.
    const desarrollo = await crearCuentaLista(request, {
      role: 'support',
      name: 'Etiquetada',
      lastName: `Desarrollo ${Date.now().toString(36)}`,
    });
    const ana = await crearCuentaLista(request);
    const { numero } = await ticketDePrueba(
      request,
      await tokenDe(request, ana.email),
      'Para etiquetar a un compañero',
    );

    await entrarComo(page, soporte.email);
    await page.goto(`/tickets/${numero}`);

    // **The tag button is there** for Support, and it opens the list of people.
    await page.getByRole('button', { name: 'Etiquetar' }).click();
    const lista = page.getByRole('group', { name: 'A quién llamas' });
    await expect(lista).toBeVisible();
    await lista
      .getByRole('button', { name: `${desarrollo.name} ${desarrollo.lastName}`, exact: true })
      .click();

    // The name stays **inside the comment**, as a real mention.
    const mencion = page.locator('[data-mencion]').last();
    await expect(mencion).toHaveText(`${desarrollo.name} ${desarrollo.lastName}`);

    await page.getByRole('button', { name: 'Comentar' }).click();
    await expect(page.getByText('Comentario escrito.')).toBeVisible();

    // And in the side panel it appears **in «Observadores»**, which is a line separate from the
    // assignee's: the ticket is carried by someone else —distribution assigns it on creation— and the
    // observer does not replace them.
    await expect(page.getByText('Observadores:')).toBeVisible();
    await expect(
      page.getByRole('button', {
        name: `Quitar de los observadores: ${desarrollo.name} ${desarrollo.lastName}`,
      }),
    ).toBeVisible();
    await expect(page.getByText('Responsable:')).toBeVisible();

    // Whoever observes has it in **their** «Observo», not among the assigned ones. The view chip now
    // lives **inside the search modal** (it is one of the criteria), so it is chosen there.
    await entrarComo(page, desarrollo.email);
    await page.goto('/my-tickets?view=watching');
    await expect(page.locator(`[aria-label="Abrir ticket: ${numero}"]`).first()).toBeVisible();

    // And removing them can be done by **any** technician or developer: here Support removes them,
    // who was not the one who tagged them... and was. It is removed from the side panel, and **stays
    // in the history**.
    await entrarComo(page, soporte.email);
    await page.goto(`/tickets/${numero}`);
    await page
      .getByRole('button', { name: `Quitar de los observadores: ${desarrollo.name} ${desarrollo.lastName}` })
      .click();
    await expect(page.getByText('ya no sigue el ticket.')).toBeVisible();

    await expect(page.getByText('Nadie más sigue este ticket.')).toBeVisible();
    await expect(page.getByText('de los observadores')).toBeVisible();

    // **And it does not come back** when saving the same comment again: removing rules over what is written.
    const suyo = await tokenDe(request, soporte.email);
    const detalles = await request.get(`/api/tickets/${numero}`, {
      headers: { Authorization: `Bearer ${suyo}` },
    });
    const antes = (await detalles.json()) as { comments: { id: number; body: string }[] };
    const conMencion = antes.comments.find((comentario) => comentario.body.includes('data-mencion'));

    if (conMencion) {
      await request.post(`/api/tickets/${numero}/comments/${conMencion.id}`, {
        headers: { Authorization: `Bearer ${suyo}` },
        data: { body: conMencion.body },
      });
    }

    await page.reload();
    await expect(page.getByText('Nadie más sigue este ticket.')).toBeVisible();
  });

  test('the user does not have the tag button', async ({ page, request }) => {
    const ana = await crearCuentaLista(request);
    const { numero } = await ticketDePrueba(
      request,
      await tokenDe(request, ana.email),
      'Un ticket de usuario, sin etiquetas',
    );

    await entrarComo(page, ana.email);
    await page.goto(`/tickets/${numero}`);

    await expect(page.getByLabel('Escribe un comentario')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Etiquetar' })).toHaveCount(0);
    // And the side panel tells them nobody else follows it, without offering anything.
    await expect(page.getByText('Nadie más sigue este ticket.')).toBeVisible();
  });
});

/**
 * **Categories and tags** (`docs/modules/tickets.md`, decisions 64 to 68).
 *
 * What is tested here is what is not seen in the backend: that **the sign-up does not allow creating
 * without a category**, that tags **are normalized while typing** —lowercase, spaces to hyphens,
 * without accents—, that the list shows them as chips, that **it filters and searches** by both, and
 * that the catalog is maintained by who should: **Support creates and renames, and removing is only
 * the Administrator's**.
 */
test.describe('Categories and tags', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se pueden crear cuentas');
    void page;
  });

  test('Categories: the Administrator maintains the catalog and Support cannot access that screen', async ({
    page,
    request,
  }) => {
    const soporte = await crearCuentaLista(request, { role: 'support' });
    const marca = Date.now().toString(36);
    const nombre = `Categoria ${marca}`;
    const renombrada = `Renombrada ${marca}`;

    await entrarComo(page, FABRICA.email, FABRICA.password);
    await abrirMenuSiEsCajon(page);
    await page.getByRole('link', { name: 'Categorías' }).click();
    await expect(page).toHaveURL(/\/tickets\/categories$/);
    await expect(page.getByRole('heading', { level: 1, name: 'Categorías' })).toBeVisible();

    // Tags live in their own module; Categories only maintains categories.
    await expect(page.getByRole('main').getByRole('link', { name: 'Etiquetas' })).toHaveCount(0);

    await page.getByRole('button', { name: 'Nueva categoría' }).click();
    await page.locator('#nueva-categoria').fill(nombre);
    await page.getByRole('dialog').getByRole('button', { name: 'Crear', exact: true }).click();
    await expect(page.getByText('Categoría creada.')).toBeVisible();

    // The catalog is a list: each category is a line with its name, its count and its buttons.
    const fila = page.locator('li').filter({ hasText: nombre }).last();
    await expect(fila).toBeVisible();

    // **And renames it**, in the row.
    await accionDeLaFila(fila, 'Renombrar');
    await page.getByRole('textbox', { name: 'Nombre' }).last().fill(renombrada);
    await page.getByRole('button', { name: 'Guardar', exact: true }).click();
    await expect(page.getByText('Categoría renombrada.')).toBeVisible();
    await expect(page.locator('li').filter({ hasText: renombrada })).toBeVisible();

    // **And removes it**: it stops being offered on creation, and tickets that have it keep it.
    const suya = page.locator('li').filter({ hasText: renombrada }).last();
    await accionDeLaFila(suya, 'Retirar');
    await expect(page.getByText(`¿Retirar «${renombrada}»?`)).toBeVisible();
    await page.getByRole('dialog').getByRole('button', { name: 'Retirar' }).click();
    await expect(page.getByText('Categoría retirada. Los tickets que la tienen la conservan.')).toBeVisible();
    await expect(page.locator('li').filter({ hasText: renombrada })).toContainText('Retirada');

    // It is left as it was: put back, so the catalog does not end up without it because of a test.
    await accionDeLaFila(
      page.locator('li').filter({ hasText: renombrada }).last(),
      'Volver a poner',
    );
    await expect(page.getByText('Categoría puesta otra vez.')).toBeVisible();

    await salir(page);
    await entrarComo(page, soporte.email);
    await page.goto('/tickets/categories');
    await expect(page).toHaveURL(/\/forbidden$/);
  });

  test('a category with subcategories requires choosing one when creating the ticket', async ({
    page,
    request,
  }) => {
    const token = await tokenDeFabrica(request);
    const marca = Date.now().toString(36);
    const categoria = `Subcats ${marca}`;
    const subcategoria = `Hija ${marca}`;

    const creada = await request.post('/api/tickets/categories', {
      headers: { Authorization: `Bearer ${token}` },
      data: { name: categoria },
    });
    expect(creada.status(), await creada.text()).toBe(201);
    const { category } = (await creada.json()) as { category: { id: number } };

    const hija = await request.post(`/api/tickets/categories/${category.id}/subcategories`, {
      headers: { Authorization: `Bearer ${token}` },
      data: { name: subcategoria },
    });
    expect(hija.status(), await hija.text()).toBe(201);
    const { subcategory } = (await hija.json()) as { subcategory: { id: number } };

    const persona = await crearCuentaLista(request);
    await entrarComo(page, persona.email);

    await page.goto('/tickets/new');
    const asunto = `Ticket con subcategoría ${marca}`;
    await page.getByLabel('Asunto', { exact: true }).fill(asunto);
    await page.getByLabel('Descripción').fill('La categoría tiene subcategorías.');
    await elegirOpcion(page.getByLabel('Categoría'), categoria);

    // **The subcategory appears and is required**: without it, it cannot be created.
    const selector = page.getByLabel('Subcategoría');
    await expect(selector).toBeVisible();
    await expect(page.getByRole('button', { name: 'Crear el ticket' })).toBeDisabled();

    await selector.selectOption({ label: subcategoria });
    await expect(page.getByRole('button', { name: 'Crear el ticket' })).toBeEnabled();
    await page.getByRole('button', { name: 'Crear el ticket' }).click();

    await expect(page).toHaveURL(/\/tickets\/[A-Z0-9-]+$/);
    const numero = await numeroEnPantalla(page);

    const guardado = await request.get(`/api/tickets/${numero}`, {
      headers: { Authorization: `Bearer ${token}` },
    });
    expect(guardado.status(), await guardado.text()).toBe(200);
    const { ticket } = (await guardado.json()) as {
      ticket: { subcategory?: { id: number; name: string } };
    };
    expect(ticket.subcategory?.id).toBe(subcategory.id);
  });

  test('the catalog creates, retires and restores a subcategory', async ({ page, request }) => {
    const token = await tokenDeFabrica(request);
    const marca = Date.now().toString(36);
    const categoria = `Con subcategorías ${marca}`;
    const subcategoria = `Subcategoría ${marca}`;

    const creada = await request.post('/api/tickets/categories', {
      headers: { Authorization: `Bearer ${token}` },
      data: { name: categoria },
    });
    expect(creada.status(), await creada.text()).toBe(201);
    const { category } = (await creada.json()) as { category: { id: number } };

    await entrarComo(page, FABRICA.email, FABRICA.password);
    await abrirMenuSiEsCajon(page);
    await page.getByRole('link', { name: 'Categorías' }).click();
    await expect(page).toHaveURL(/\/tickets\/categories$/);

    const fila = page.locator('li').filter({ hasText: categoria }).first();
    await expect(fila).toBeVisible();
    await fila.getByRole('button', { name: 'Nueva subcategoría' }).click();
    await page.locator('#nueva-subcategoria').fill(subcategoria);
    await page.getByRole('button', { name: 'Crear subcategoría' }).click();
    await expect(page.getByText('Subcategoría creada.')).toBeVisible();

    const hija = page.locator('li').filter({ hasText: subcategoria }).last();
    await expect(hija).toBeVisible();
    await accionDeLaFila(hija, 'Retirar');
    await expect(page.getByText(`¿Retirar «${subcategoria}»?`)).toBeVisible();
    await page.getByRole('dialog').getByRole('button', { name: 'Retirar' }).click();
    await expect(page.getByText('Subcategoría retirada. Los tickets que la tienen la conservan.')).toBeVisible();
    await expect(page.locator('li').filter({ hasText: subcategoria }).last()).toContainText('Retirada');

    await accionDeLaFila(
      page.locator('li').filter({ hasText: subcategoria }).last(),
      'Volver a poner',
    );
    await expect(page.getByText('Subcategoría puesta otra vez.')).toBeVisible();

    // The category was created through the API for this test and is left in place: there is no catalog deletion.
    expect(category.id).toBeGreaterThan(0);
  });

  test('Development tags from the internal ticket, and the tags stay on the main one', async ({
    page,
    request,
  }) => {
    test.setTimeout(60_000);

    const soporte = await crearCuentaLista(request, { role: 'support' });
    const desarrollo = await crearCuentaLista(request, { role: 'development' });
    const suyo = await tokenDe(request, soporte.email);
    const suyoDeDesarrollo = await tokenDe(request, desarrollo.email);
    const deFabrica = await tokenDeFabrica(request);

    // **The tag exists before the modal opens**: the catalog is curated and the tag is global.
    await request.post('/api/tickets/tags', {
      headers: { Authorization: `Bearer ${deFabrica}` },
      data: { tag: 'correo' },
    });

    const { numero } = await ticketDePrueba(request, suyo, 'Para etiquetar desde el interno', '<p>Prueba.</p>');

    // It is escalated to have the internal one, which is where Development works.
    await entrarComo(page, soporte.email);
    await page.goto(`/tickets/${numero}`);
    await elegirEstado(page, numero, 'escalated');
    await page.getByLabel('Motivo').fill('Es un fallo del servidor de sesiones, no de la cuenta.');
    await page.getByRole('button', { name: 'Confirmar', exact: true }).click();
    await expect(page.getByText('Escalado').first()).toBeVisible();

    // **Development enters through its view, which is the internal one** (decision of 2026-09-27), so
    // the main one's check is done **by switching to that view**, not by assuming what is seen.
    await salir(page);
    await entrarComo(page, desarrollo.email);
    await page.goto(`/tickets/${numero}`);

    const vista = page.getByRole('group', { name: 'Qué quieres ver' });
    await vista.getByRole('button', { name: 'Principal' }).click();
    await expect(page.getByText('La ficha')).toBeVisible();

    // **In the main one they do not have the control** (Development does not write the main one).
    await expect(page.getByRole('button', { name: 'Editar las etiquetas' })).toHaveCount(0);

    // **And in the internal one they do**: the tags are theirs too (decision 85).
    await vista.getByRole('button', { name: 'Interno' }).click();

    // **And the header shows their team's ticket first** (decision 87): for Development the title is
    // the **internal one**, and the main one goes next to it as a reference.
    await expect(page.getByRole('heading', { level: 1, name: `INT-${numero}` })).toBeVisible();
    await expect(page.getByText(numero, { exact: true })).toBeVisible();
    await expect(page.getByLabel('Categoría')).toHaveCount(0);
    await page.getByRole('button', { name: 'Editar las etiquetas' }).click();

    const ventana = page.getByRole('dialog');
    await expect(ventana).toBeVisible();
    await ventana.getByLabel('Buscar por etiqueta').fill('correo');
    await ventana.getByRole('checkbox', { name: 'correo' }).check();
    await ventana.getByRole('button', { name: 'Guardar', exact: true }).click();
    await expect(page.getByText('Etiquetas guardadas.')).toBeVisible();

    // **And they stay in the main one**, not in the internal one: the tag belongs to the main ticket (decision 67).
    const principal = await detalleDe(request, suyo, numero);
    expect(principal.ticket.tags, 'la etiqueta la lleva el principal').toContain('correo');

    const interno = await detalleDe(request, suyoDeDesarrollo, `INT-${numero}`);
    expect(interno.ticket.tags, 'y el interno la hereda').toContain('correo');
  });

  test('you tag by typing the at sign, and the email is shown so nobody is confused', async ({
    page,
    request,
  }) => {
    test.setTimeout(60_000);

    const soporte = await crearCuentaLista(request, { role: 'support' });
    const desarrollo = await crearCuentaLista(request, {
      role: 'development',
      name: 'Arroba',
      lastName: `Desarrollo ${Date.now().toString(36)}`,
    });
    const ana = await crearCuentaLista(request);
    const { numero } = await ticketDePrueba(
      request,
      await tokenDe(request, ana.email),
      'Para etiquetar escribiendo',
    );

    await entrarComo(page, soporte.email);
    await page.goto(`/tickets/${numero}`);

    // The comment is typed and, **inside the text**, the at sign with the part of the email that is
    // unique —the moment's mark—: it is how the owner asked for it («@soporte2@demo.com»), and
    // besides, the name repeats among accounts from other runs, so the mark is what distinguishes
    // this one.
    const marca = desarrollo.email!.split('@')[0]!.replace('e2e-', '');

    const comentario = page.getByLabel('Escribe un comentario');
    await comentario.click();
    await page.keyboard.type(`Por favor @${marca}`);

    // The filtered list appears, **with the email next to it**: it is what distinguishes two people
    // named the same (`docs/interface-and-experience.md`, decision 74).
    const sugerencia = page.getByRole('option').filter({ hasText: desarrollo.email! });
    await expect(sugerencia).toBeVisible();
    await expect(sugerencia).toContainText(`${desarrollo.name} ${desarrollo.lastName}`);

    // **And it appears next to the cursor** (decision 89): inside the comment being written, not over
    // the block nor at the end of the page. It is what the owner reported: they could not find it.
    const lista = page.getByRole('listbox');
    const cajaDeLaLista = (await lista.boundingBox())!;
    const cajaDelComentario = (await page.getByLabel('Escribe un comentario').boundingBox())!;

    expect(
      cajaDeLaLista.y,
      'la lista no puede quedarse por encima del comentario',
    ).toBeGreaterThanOrEqual(cajaDelComentario.y);
    expect(
      cajaDeLaLista.y - cajaDelComentario.y,
      'y tiene que estar cerca de donde se escribe',
    ).toBeLessThan(cajaDelComentario.height + 40);

    await sugerencia.click();

    // **The mention stays in the text with the name**, and what had been typed (`@Arroba`) is gone.
    const mencion = page.locator('[data-mencion]').last();
    await expect(mencion).toHaveText(`${desarrollo.name} ${desarrollo.lastName}`);
    await expect(page.getByLabel('Escribe un comentario')).not.toContainText(`@${marca}`);

    // **And it is seen as a mention** (owner's decision, 2026-09-29): with its at sign —which the
    // style adds, so that earlier mentions look the same— and with the theme color, not as normal
    // text. It is checked on what the browser paints, so it works with all eight themes.
    const comoSeVe = await mencion.evaluate((nodo) => ({
      arroba: getComputedStyle(nodo, '::before').content,
      color: getComputedStyle(nodo).color,
      fondo: getComputedStyle(nodo).backgroundColor,
      primario: getComputedStyle(document.documentElement).getPropertyValue('--primario').trim(),
    }));

    expect(comoSeVe.arroba, 'la mención lleva su arroba').toContain('@');
    expect(comoSeVe.color, 'y no se ve como el texto de al lado').not.toBe(
      await page.getByLabel('Escribe un comentario').evaluate((nodo) => getComputedStyle(nodo).color),
    );
    expect(comoSeVe.fondo, 'con su fondo, que la separa del texto').not.toBe('rgba(0, 0, 0, 0)');

    await page.getByRole('button', { name: 'Comentar' }).click();
    await expect(page.getByText('Comentario escrito.')).toBeVisible();

    // And that person is left observing the ticket, as if they had been tagged with the button.
    const suyo = await tokenDe(request, soporte.email);
    const detalle = await detalleDe(request, suyo, numero);
    expect(
      detalle.observers?.map((o) => o.account.id),
      'quien se etiqueta escribiendo tiene que quedar de observador',
    ).toContain(desarrollo.id);
  });

  test('the ticket is edited where it is shown: subject, description, category, tags and observers', async ({
    page,
    request,
  }) => {
    test.setTimeout(60_000);

    const soporte = await crearCuentaLista(request, { role: 'support' });
    const otro = await crearCuentaLista(request, {
      role: 'development',
      name: 'Observa',
      lastName: `Desarrollo ${Date.now().toString(36)}`,
    });
    const suyo = await tokenDe(request, soporte.email);

    const catalogo = (await request
      .get('/api/tickets/categories', { headers: { Authorization: `Bearer ${suyo}` } })
      .then((r) => r.json())) as {
      categories: { id: number; name: string; subcategories: { active: boolean }[] }[];
    };
    // The category being changed to **cannot have active subcategories**: with them, the side panel
    // waits to choose one and does not save the category alone.
    const sinSubcategorias = catalogo.categories.filter(
      (c) => !c.subcategories.some((s) => s.active),
    );
    const otraCategoria =
      sinSubcategorias.find((c) => c.name !== 'General') ?? sinSubcategorias[0]!;

    const { numero } = await ticketDePrueba(request, suyo, 'Un asunto que se cambia', '<p>Descripción original.</p>');

    // **The tag name is debuted by the Administrator** in the catalog (decision 84): Support and
    // Development choose from the existing ones.
    const estrenada = await request.post('/api/tickets/tags', {
      headers: { Authorization: `Bearer ${await tokenDeFabrica(request)}` },
      data: { tag: 'prueba-de-sitio' },
    });
    expect([201, 409], await estrenada.text()).toContain(estrenada.status());

    await entrarComo(page, soporte.email);
    await page.goto(`/tickets/${numero}`);

    // **The subject, with its pencil, in place**: it is changed and saved without leaving the screen.
    await page.getByRole('button', { name: 'Editar el asunto' }).click();
    await page.getByLabel('Asunto', { exact: true }).fill('Un asunto ya cambiado');
    await page.getByRole('button', { name: 'Guardar', exact: true }).click();
    await expect(page.getByText('Ticket actualizado.')).toBeVisible();
    await expect(page.getByText('Un asunto ya cambiado')).toBeVisible();

    // **The category, with its dropdown on its own line**: another is chosen and it saves itself.
    await elegirValor(page.getByLabel('Categoría'), String(otraCategoria.id));
    await expect(page.getByText('Categoría cambiada.')).toBeVisible();

    // **The tags, in their modal** (decision 82): it opens, searches, checks the ones that go and
    // saves. **The tag has to exist in the catalog** (decision 84), so this one was debuted by the
    // Administrator in the catalog before this check.
    await page.getByRole('button', { name: 'Editar las etiquetas' }).click();

    const ventanaDeEtiquetas = page.getByRole('dialog');
    await expect(ventanaDeEtiquetas).toBeVisible();

    await ventanaDeEtiquetas.getByLabel('Buscar por etiqueta').fill('prueba-de-sitio');
    await ventanaDeEtiquetas.getByRole('checkbox', { name: 'prueba-de-sitio' }).check();
    await ventanaDeEtiquetas.getByRole('button', { name: 'Guardar', exact: true }).click();
    await expect(page.getByText('Etiquetas guardadas.')).toBeVisible();
    await expect(page.getByText('prueba-de-sitio').first()).toBeVisible();

    // **And the observers**, with their «Añadir» and their search.
    await page.getByRole('button', { name: 'Añadir un observador' }).click();
    await page.getByRole('button', { name: `${otro.name} ${otro.lastName}`, exact: true }).click();
    await expect(page.getByText('Observador añadido.')).toBeVisible();

    // What has been saved, which is what really matters.
    const detalle = await detalleDe(request, suyo, numero);
    expect(detalle.ticket.subject).toBe('Un asunto ya cambiado');
    expect(detalle.ticket.category?.id).toBe(otraCategoria.id);
    expect(detalle.ticket.tags).toContain('prueba-de-sitio');
    expect(detalle.observers?.map((o) => o.account.id)).toContain(otro.id);

    // **And it can be removed** from where it is seen: the observer's cross and the tag's.
    await page
      .getByRole('button', { name: `Quitar de los observadores: ${otro.name} ${otro.lastName}` })
      .click();
    await expect(page.getByText('ya no sigue el ticket.')).toBeVisible();

    const sinObservador = await detalleDe(request, suyo, numero);
    expect(sinObservador.observers?.map((o) => o.account.id) ?? []).not.toContain(otro.id);

    // **Development does not write the main one**: no pencil is shown, nor the category dropdown, nor
    // the tags field. **The observers yes**: following a ticket belongs to both teams, and removing
    // them too (decision 63), so there they do have their buttons.
    await entrarComo(page, otro.email);
    await page.goto(`/tickets/${numero}`);
    await expect(page.getByRole('heading', { level: 1, name: numero })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Editar el asunto' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Editar la descripción' })).toHaveCount(0);
    await expect(page.getByLabel('Categoría')).toHaveCount(0);
    await expect(page.getByLabel('Añadir una etiqueta')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Añadir un observador' })).toBeVisible();
  });

  test('tags are created, renamed and retired, and apply to all their tickets', async ({
    page,
    request,
  }) => {
    // **The catalog is maintained only by the Administrator** (decision 83), so this case signs in
    // with the factory account; Support only uses it.
    const deFabrica = await tokenDeFabrica(request);
    const soporte = await crearCuentaLista(request, { role: 'support' });
    const suyo = await tokenDe(request, soporte.email);
    const marca = Date.now().toString(36);
    const nacida = `encargo-${marca}`;
    const renombrada = `renombrada-${marca}`;

    // A ticket with the tag set, so the rename has someone to reach and the removal has someone to
    // take it from. **The tag is set by the Administrator** since 2026-09-29 (decision 84): the
    // catalog is curated and **only they introduce new names**; Support and Development choose from
    // the existing ones, so the same `PATCH` with an invented tag answers 422.
    const catalogo = (await request
      .get('/api/tickets/categories', { headers: { Authorization: `Bearer ${suyo}` } })
      .then((r) => r.json())) as {
      categories: { id: number; name: string; subcategories: { active: boolean }[] }[];
    };
    const sinSubcategorias =
      catalogo.categories.find((c) => c.name === 'General') ??
      catalogo.categories.find((c) => !c.subcategories.some((s) => s.active)) ??
      catalogo.categories[0]!;
    const { numero } = await ticketDePrueba(request, suyo, 'Con etiqueta que se renombra', '<p>Prueba.</p>');

    const inventada = await request.patch(`/api/tickets/${numero}`, {
      headers: { Authorization: `Bearer ${suyo}` },
      data: { categoryId: sinSubcategorias.id, tags: [nacida] },
    });
    expect(
      inventada.status(),
      'Soporte no puede estrenar una etiqueta: el catálogo lo cura el Administrador',
    ).toBe(422);
    expect(await inventada.text()).toContain('tickets.etiqueta.desconocida');

    // **The new name is debuted by the Administrator** in the catalog (the Administrator does not
    // touch tickets, so they cannot do it by tagging), and from then on Support uses it like any
    // other.
    const estrenada = await request.post('/api/tickets/tags', {
      headers: { Authorization: `Bearer ${deFabrica}` },
      data: { tag: nacida },
    });
    expect(estrenada.status(), await estrenada.text()).toBe(201);

    const conLaEtiqueta = await request.patch(`/api/tickets/${numero}`, {
      headers: { Authorization: `Bearer ${suyo}` },
      data: { categoryId: sinSubcategorias.id, tags: [nacida] },
    });
    expect(conLaEtiqueta.status(), await conLaEtiqueta.text()).toBe(200);

    await entrar(page, FABRICA.email, FABRICA.password);
    await page.goto('/tickets/categories');

    // **The global tags show the one the ticket carries**, with its count.
    const mitadDeEtiquetas = page.locator('section').filter({
      has: page.getByRole('heading', { name: 'Etiquetas globales' }),
    });
    await expect(mitadDeEtiquetas.getByText(nacida)).toBeVisible();
    await expect(mitadDeEtiquetas.getByText(nacida).locator('..')).toContainText('1');

    // **The Administrator renames it**, and the change has to work for the ticket.
    await accionDeLaFila(
      mitadDeEtiquetas.locator('li').filter({ hasText: nacida }).last(),
      'Editar',
    );
    const campoRenombrado = page.locator('#etiqueta-global-nombre');
    await campoRenombrado.fill(renombrada);
    await campoRenombrado
      .locator('xpath=ancestor::li')
      .getByRole('button', { name: 'Guardar', exact: true })
      .click();
    await expect(page.getByText('Etiqueta actualizada.')).toBeVisible();
    await expect(
      mitadDeEtiquetas.locator('li').filter({ hasText: renombrada }).last(),
    ).toBeVisible();

    const trasRenombrar = await detalleDe(request, suyo, numero);
    expect(trasRenombrar.ticket.tags, 'el renombrado vale para los tickets').toContain(renombrada);
    expect(trasRenombrar.ticket.tags).not.toContain(nacida);

    const suya = page.locator('section').filter({
      has: page.getByRole('heading', { name: 'Etiquetas globales' }),
    });
    await accionDeLaFila(
      suya.locator('li').filter({ hasText: renombrada }).last(),
      'Retirar',
    );
    await expect(page.getByText(`¿Retirar «${renombrada}»?`)).toBeVisible();
    await expect(page.getByText('Se quitará de todos los tickets que la llevan (1).')).toBeVisible();
    await page.getByRole('dialog').getByRole('button', { name: 'Retirar' }).click();
    await expect(page.getByText('Etiqueta retirada.')).toBeVisible();

    const trasRetirar = await detalleDe(request, suyo, numero);
    expect(trasRetirar.ticket.tags ?? [], 'la etiqueta se va de sus tickets').not.toContain(renombrada);
  });

  test('ticket creation does not allow creating without a category, and does not ask for tags', async ({
    page,
    request,
  }) => {
    const ana = await crearCuentaLista(request);
    const categoria = (await request.get('/api/tickets/categories', {
      headers: { Authorization: `Bearer ${await tokenDe(request, ana.email)}` },
    }).then((r) => r.json())) as {
      categories: { id: number; name: string; subcategories: { active: boolean }[] }[];
    };
    // **General has no subcategories**: it is the one that serves to check that the sign-up does not ask for them.
    const elegida =
      categoria.categories.find((c) => c.name === 'General') ??
      categoria.categories.find((c) => !c.subcategories.some((s) => s.active)) ??
      categoria.categories[0]!;

    await entrarComo(page, ana.email);
    await page.goto('/tickets/new');

    // **The category is required**: the dropdown starts at «Elige una categoría» and does not count.
    const selector = page.getByLabel('Categoría');
    await expect(selector).toBeVisible();
    await expect(selector).toHaveValue('');

    await page.getByLabel('Asunto').fill('Con categoría');
    await page.getByLabel('Descripción').fill('Un ticket clasificado.');
    await elegirValor(selector, String(elegida.id));

    // **The sign-up does not ask for tags** (decision 82): tagging belongs to Support and Development,
    // and the field is not there —nor the suggestions one—, so whoever opens the ticket only chooses
    // the category.
    await expect(page.getByLabel('Etiquetas')).toHaveCount(0);
    await expect(page.getByLabel('Añadir una etiqueta')).toHaveCount(0);

    await page.getByRole('button', { name: 'Crear el ticket' }).click();
    await expect(page.getByRole('heading', { level: 1 })).toContainText('CS-');

    // And in the side panel are the category and the tags, just as the backend saved them. **The
    // category is a dropdown** since 2026-09-28 (it is changed where it is shown), so what is checked
    // is its value, not a text.
    await expect(page.getByLabel('Categoría')).toHaveValue(String(elegida.id));

    // **And the user does not see tags in their ticket** (decision 82): neither the ticket's nor the
    // control to set them. They see the category, which is what they chose.
    await expect(page.getByText('Etiquetas')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Etiquetas' })).toHaveCount(0);
  });

  test('it filters by category and by tag, and search finds them', async ({
    page,
    request,
  }, info) => {
    const soporte = await crearCuentaLista(request, { role: 'support' });
    const suyo = await tokenDe(request, soporte.email);

    const catalogo = (await request
      .get('/api/tickets/categories', { headers: { Authorization: `Bearer ${suyo}` } })
      .then((r) => r.json())) as {
      categories: {
        id: number;
        name: string;
        subcategories: { id: number; name: string; active: boolean }[];
      }[];
    };
    const categoria = catalogo.categories.find((c) => c.name === 'Red') ?? catalogo.categories[0]!;
    // Red has active subcategories: switching to it without choosing one would answer 422.
    const subcategoria = categoria.subcategories.find((s) => s.active);
    const marca = Date.now().toString(36);
    const etiqueta = `prueba-${marca}`;

    // **The tag name is debuted by the Administrator** in the catalog (decision 84), and whoever puts
    // it on the ticket is Support: the catalog is curated, but tagging belongs to both teams.
    const estrenada = await request.post('/api/tickets/tags', {
      headers: { Authorization: `Bearer ${await tokenDeFabrica(request)}` },
      data: { tag: etiqueta },
    });
    expect(estrenada.status(), await estrenada.text()).toBe(201);

    const { numero } = await ticketDePrueba(request, suyo, 'Clasificado y etiquetado', '<p>Prueba.</p>');
    const clasificado = await request.patch(`/api/tickets/${numero}`, {
      headers: { Authorization: `Bearer ${suyo}` },
      data: {
        categoryId: categoria.id,
        ...(subcategoria ? { subcategoryId: subcategoria.id } : {}),
        tags: [etiqueta],
      },
    });
    expect(clasificado.status(), await clasificado.text()).toBe(200);

    await entrarComo(page, soporte.email);
    await page.goto('/tickets?type=principal');
    await buscarEnLaLista(page, numero);

    // **The chips on the line**, below the number: the category and the tag.
    const renglon = page.locator('tr, li').filter({ hasText: numero }).last();
    await expect(renglon).toContainText(categoria.name);
    if (subcategoria) {
      await expect(renglon).toContainText(subcategoria.name);
    }
    await expect(renglon).toContainText(etiqueta);

    // **And it filters by both**, which is what they were asked for. Since 2026-09-27 the criteria
    // live **in the modal** (decision 69): it opens, both are set —the category chip and the text—
    // and it applies. Since nothing is repainting behind while the modal is open, the chip can be
    // pressed **at both widths**, which was not possible with the old filter row.
    const abrirLaBusqueda = () => page.getByRole('button', { name: 'Buscar', exact: true }).click();
    const elModal = () => page.getByRole('dialog');
    const aplicar = () =>
      elModal().getByRole('button', { name: 'Buscar', exact: true }).click();

    await page.goto('/tickets?type=principal');
    await abrirLaBusqueda();
    await elModal()
      .getByRole('group', { name: 'Categoría' })
      .getByRole('button', { name: categoria.name, exact: true })
      .click();
    await elModal().getByLabel('Buscar por número, asunto o texto').fill(numero);
    await aplicar();

    await expect(page.locator(`[aria-label="Abrir ticket: ${numero}"]`).first()).toBeVisible();

    // **With another category and the same number, it does not come out**: it is the filter that
    // leaves it out, not the search. (The modal opens with what was already filtered, so only the
    // chip is changed.)
    await abrirLaBusqueda();
    await elModal()
      .getByRole('group', { name: 'Categoría' })
      .getByRole('button', { name: 'Impresoras', exact: true })
      .click();
    await aplicar();
    await expect(page.locator(`[aria-label="Abrir ticket: ${numero}"]`)).toHaveCount(0);

    // **The tag filter**: the category and the search are removed, and only the tag is left —which is
    // unique to this test—, so the ticket comes out because of it and not because of something else.
    await abrirLaBusqueda();
    await elModal()
      .getByRole('group', { name: 'Categoría' })
      .getByRole('button', { name: 'Todas', exact: true })
      .click();
    await elModal().getByLabel('Buscar por número, asunto o texto').fill('');
    await elModal().getByLabel('Etiqueta').fill(etiqueta);
    await aplicar();
    await expect(page.locator(`[aria-label="Abrir ticket: ${numero}"]`).first()).toBeVisible();

    // **And the text search finds it**: with no filter set, searching the tag brings it.
    await abrirLaBusqueda();
    await elModal().getByLabel('Etiqueta').fill('');
    await elModal().getByLabel('Buscar por número, asunto o texto').fill(etiqueta);
    await aplicar();
    await expect(page.locator(`[aria-label="Abrir ticket: ${numero}"]`).first()).toBeVisible();

    // And the search also reaches **by category name**, which is the other half of decision 68. It is
    // checked against the API because on screen «Red» returns thirty and ours may fall on another
    // page; what is measured is that the search reaches it, not which page it puts it on.
    const porCategoria = await request.get('/api/tickets', {
      headers: { Authorization: `Bearer ${suyo}` },
      params: { type: 'principal', q: categoria.name, perPage: 100 },
    });
    const buscados = (await porCategoria.json()) as { tickets: { number: string }[] };
    expect(buscados.tickets.some((t) => t.number === numero)).toBe(true);
  });
});

/**
 * **The requester does not see what is private**, and does see what is public. It is checked from
 * the detail, which is where the conversation is read, and against the API, which is what keeps the
 * user's screen from receiving the private text even if the interface hid it.
 */
test.describe('Public and private comments', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se pueden crear cuentas');
    void page;
  });

  test('Support writes a private note and the user cannot see it; the public one they can', async ({
    page,
    request,
  }) => {
    test.setTimeout(60_000);
    const ana = await crearCuentaLista(request, { name: 'Ana', lastName: 'Privacidad' });
    const soporte = await crearCuentaLista(request, { role: 'support', name: 'Sofía', lastName: 'Privacidad' });
    const otroSoporte = await crearCuentaLista(request, { role: 'support', name: 'Bruno', lastName: 'Privacidad' });
    const tokenAna = await tokenDe(request, ana.email);
    const { numero } = await ticketDePrueba(request, tokenAna, 'Comentarios con visibilidad');

    await entrarComo(page, soporte.email);
    await page.goto(`/tickets/${numero}`);

    // The private notice goes to the staff following the ticket, not to the requester nor the author.
    // It is assigned to another Support person so there is a real recipient.
    await asignarA(page, otroSoporte.id);
    await expect(page.getByText('Ticket asignado.')).toBeVisible();
    await vaciarBuzon(request);

    // The switch is in the staff editor. «Privado» is chosen and it is sent.
    await page.getByLabel('Escribe un comentario').fill('Nota interna: no se le puede contar esto al usuario.');
    await page.getByRole('group', { name: 'Visibilidad' }).getByRole('button', { name: 'Privado' }).click();
    await page.getByRole('button', { name: 'Comentar', exact: true }).click();

    await expect(page.locator('.cuerpo-con-adjuntos').filter({ hasText: 'Nota interna: no se le puede contar esto al usuario.' }).last()).toBeVisible();
    await expect(page.locator('span').filter({ hasText: 'Privado' }).first()).toBeVisible();

    // The private email reaches the other Support person with the private text, and not the requester.
    const correoPrivado = await esperarMensaje(request, otroSoporte.email, `Nuevo comentario privado en ${numero}`);
    expect(correoPrivado).toContain('Nota interna: no se le puede contar esto al usuario.');
    const buzon = await request.get(`${BUZON}/api/v1/messages?limit=50`);
    const mensajes = (await buzon.json()) as { messages: { Subject: string; To: { Address: string }[] }[] };
    const privado = mensajes.messages.find((mensaje) => mensaje.Subject === `Nuevo comentario privado en ${numero}`);
    expect(privado, 'el aviso privado tiene que estar en el buzón').toBeTruthy();
    expect(privado!.To.map((destino) => destino.Address)).toEqual([otroSoporte.email]);

    // The user's detail does not receive the private body nor paint it.
    await entrarComo(page, ana.email);
    await page.goto(`/tickets/${numero}`);
    await expect(page.getByText('Nota interna: no se le puede contar esto al usuario.')).toHaveCount(0);
    await expect(page.getByText('Privado', { exact: true })).toHaveCount(0);

    const comoUsuario = await detalleDe(request, tokenAna, numero);
    expect(comoUsuario.comments.some((c) => c.visibility === 'private')).toBe(false);
    expect(comoUsuario.comments.some((c) => c.body.includes('Nota interna'))).toBe(false);

    // The user's conversation is still alive: a public comment does reach it.
    await entrarComo(page, soporte.email);
    await page.goto(`/tickets/${numero}`);
    await page.getByLabel('Escribe un comentario').fill('Respuesta pública para Ana.');
    await page.getByRole('button', { name: 'Comentar', exact: true }).click();
    await expect(page.locator('.cuerpo-con-adjuntos').filter({ hasText: 'Respuesta pública para Ana.' }).last()).toBeVisible();

    await entrarComo(page, ana.email);
    await page.goto(`/tickets/${numero}`);
    await expect(page.locator('.cuerpo-con-adjuntos').filter({ hasText: 'Respuesta pública para Ana.' }).last()).toBeVisible();

    // And nothing overflows horizontally in the side panel with the private note.
    const desborde = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(desborde, 'la ficha no puede desbordarse a lo ancho').toBeLessThanOrEqual(1);
  });
});

/**
 * The SLA countdown entered the side panel in 1.0 and has to fit on PC and mobile.
 * Expiry is not forced: the initial state, the green color and that the block does not push the page
 * wide are checked.
 */
test.describe('The SLA countdown', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se pueden crear cuentas');
    void page;
  });

  test('it is shown only on a main Incident and does not overflow the side panel', async ({ page, request }) => {
    const ana = await crearCuentaLista(request);
    const soporte = await crearCuentaLista(request, { role: 'support' });
    const { numero } = await ticketDePrueba(
      request,
      await tokenDe(request, ana.email),
      'SLA visible',
      '<p>Ticket con SLA.</p>',
      'critical',
    );

    await entrarComo(page, soporte.email);
    await page.goto(`/tickets/${numero}`);

    const cuenta = page.locator('app-sla-account');
    await expect(cuenta).toBeVisible();
    await expect(cuenta).toContainText(/\d+m/);
    await expect(cuenta.locator('[role="status"]')).toHaveClass(/border-exito/);

    const caja = await cuenta.boundingBox();
    const ancho = await page.evaluate(() => document.documentElement.clientWidth);
    expect(caja).not.toBeNull();
    expect(caja!.x).toBeGreaterThanOrEqual(0);
    expect(caja!.x + caja!.width).toBeLessThanOrEqual(ancho + 1);
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth),
    ).toBeLessThanOrEqual(1);

  });
});
