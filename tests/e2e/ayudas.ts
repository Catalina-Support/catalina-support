import { expect, type APIRequestContext, type Locator, type Page } from '@playwright/test';

/**
 * What the tests that need an email or an account share.
 *
 * This is the part that makes these tests worth it: instead of assuming the link arrived, **it is
 * read from the test mailbox**, which is exactly what a person would do.
 */

/**
 * Chooses an option by its visible label in a native select or in the searchable modal.
 *
 * The shared Select uses a native control up to four options and a dialog above that threshold.
 */
export async function elegirOpcion(control: Locator, opcion: string): Promise<void> {
  if ((await control.evaluate((element) => element.tagName)) === 'SELECT') {
    await control.selectOption({ label: opcion });
    return;
  }

  await control.click();
  const dialogo = control.page().getByRole('dialog');
  await dialogo.getByRole('option', { name: opcion }).click();
  await dialogo.getByRole('button', { name: /Seleccionar|Select/ }).click();
}

/** Chooses an option by its technical value, for controls whose labels are localized. */
export async function elegirValor(control: Locator, valor: string): Promise<void> {
  if ((await control.evaluate((element) => element.tagName)) === 'SELECT') {
    await control.selectOption(valor);
    return;
  }

  await control.click();
  const dialogo = control.page().getByRole('dialog');
  await dialogo.locator(`[data-value="${valor}"]`).click();
  await dialogo.getByRole('button', { name: /Seleccionar|Select/ }).click();
}

/** The test mailbox address, from inside the container network. */
export const BUZON = process.env['MAILPIT_URL'] ?? 'http://mail:8025';

/** The factory account: the only one that always exists, without creating anything. */
export const FABRICA = {
  email: 'admin',
  password: process.env['ADMIN_PASSWORD'] ?? '',
};

interface Mensaje {
  ID: string;
  Subject: string;
  To: { Address: string }[];
}

/**
 * Waits for an email to arrive at that address and returns its HTML.
 *
 * It really waits instead of sleeping: sending runs in the background on purpose, so the email
 * may take a moment to appear.
 */
export async function esperarMensaje(
  peticion: APIRequestContext,
  destinatario: string,
  asunto: string,
): Promise<string> {
  await expect
    .poll(
      async () => {
        const respuesta = await peticion.get(`${BUZON}/api/v1/messages?limit=50`);
        const cuerpo = (await respuesta.json()) as { messages: Mensaje[] };
        return cuerpo.messages.some(
          (mensaje) => mensaje.To[0]?.Address === destinatario && mensaje.Subject === asunto,
        );
      },
      { message: `No llegó a ${destinatario} ningún correo con el asunto «${asunto}»`, timeout: 15_000 },
    )
    .toBe(true);

  const respuesta = await peticion.get(`${BUZON}/api/v1/messages?limit=50`);
  const cuerpo = (await respuesta.json()) as { messages: Mensaje[] };
  const mensaje = cuerpo.messages.find(
    (candidato) => candidato.To[0]?.Address === destinatario && candidato.Subject === asunto,
  );

  const detalle = await peticion.get(`${BUZON}/api/v1/message/${mensaje!.ID}`);
  const correo = (await detalle.json()) as { HTML: string; Text: string };

  return correo.HTML;
}

/** Same as above, but returning the link the email carries. */
export async function esperarEnlaceDelCorreo(
  peticion: APIRequestContext,
  destinatario: string,
  asunto: string,
): Promise<string> {
  const html = await esperarMensaje(peticion, destinatario, asunto);
  const enlace = /href="([^"]+)"/.exec(html)?.[1];
  expect(enlace, `El correo «${asunto}» no traía ningún enlace`).toBeTruthy();

  return enlace!;
}

/** Empties the mailbox so a test does not read the previous test's email. */
export async function vaciarBuzon(peticion: APIRequestContext): Promise<void> {
  await peticion.delete(`${BUZON}/api/v1/messages`);
}

/** The account used to test the local path, different on every run. */
export function cuentaDePrueba(): { name: string; lastName: string; email: string } {
  const marca = Date.now().toString(36);
  return { name: 'Prueba', lastName: 'Automática', email: `e2e-${marca}@demo.com` };
}

/** The password set on test accounts: long, and always the same. */
export const CONTRASENA_DE_PRUEBA = 'una-contraseña-larga';

/** The subject of the sign-up email: it carries the link, and it is the one to look for. */
export const ASUNTO_DEL_ALTA = 'Establece tu contraseña de Catalina Support';

/** A finished test account: it exists, has a password and can be signed in with. */
export interface CuentaListaDePrueba {
  readonly id: number;
  readonly name: string;
  readonly lastName: string;
  readonly email: string;
  readonly password: string;
}

/** Signs in through the API with an account and returns its token, to set up a test's data. */
export async function tokenDe(
  peticion: APIRequestContext,
  email: string,
  password = CONTRASENA_DE_PRUEBA,
): Promise<string> {
  const respuesta = await peticion.post('/api/auth/login', { data: { email, password } });
  const cuerpo = (await respuesta.json()) as { token?: string };
  expect(cuerpo.token, await respuesta.text()).toBeTruthy();

  return cuerpo.token!;
}

/** Signs in through the API with the factory account and returns its token, to set up a test's data. */
export async function tokenDeFabrica(peticion: APIRequestContext): Promise<string> {
  const respuesta = await peticion.post('/api/auth/login', {
    data: { email: FABRICA.email, password: FABRICA.password },
  });

  const cuerpo = (await respuesta.json()) as { token?: string };
  expect(cuerpo.token, await respuesta.text()).toBeTruthy();

  return cuerpo.token!;
}

/**
 * Leaves an account ready to sign in: **signed up and with its password set**.
 *
 * It is done through the API and **by reading the email from the test mailbox**, which is the same
 * path a person follows: no password is invented behind the scenes and the database is not touched.
 */
export async function crearCuentaLista(
  peticion: APIRequestContext,
  opciones: {
    role?: string;
    isAdmin?: boolean;
    token?: string;
    /**
     * The first and last name can be set by the test.
     *
     * It is needed when the test has to **recognize that person on screen** among the others —the
     * search for whom to tag shows names, and all test accounts are named the same—: with a name of
     * its own, that person's button is the only one named like that.
     */
    name?: string;
    lastName?: string;
  } = {},
): Promise<CuentaListaDePrueba> {
  const token = opciones.token ?? (await tokenDeFabrica(peticion));
  const cuenta = { ...cuentaDePrueba(), name: opciones.name ?? '', lastName: opciones.lastName ?? '' };
  cuenta.name = opciones.name ?? 'Prueba';
  cuenta.lastName = opciones.lastName ?? 'Automática';

  const alta = await peticion.post('/api/users', {
    headers: { Authorization: `Bearer ${token}` },
    data: {
      ...cuenta,
      role: opciones.role ?? 'user',
      isAdmin: opciones.isAdmin ?? false,
      origin: 'local',
    },
  });
  expect(alta.status(), await alta.text()).toBe(201);

  const cuerpo = (await alta.json()) as { user: { id: number } };

  const enlace = await esperarEnlaceDelCorreo(peticion, cuenta.email, ASUNTO_DEL_ALTA);
  const conPassword = await peticion.post('/api/auth/password/reset', {
    data: { token: enlace.split('#token=')[1], password: CONTRASENA_DE_PRUEBA },
  });
  expect(conPassword.status(), await conPassword.text()).toBe(200);

  return { ...cuenta, id: cuerpo.user.id, password: CONTRASENA_DE_PRUEBA };
}

/** Signs in with that account through the login screen. */
export async function entrar(
  page: Page,
  email: string,
  password: string,
  esperarExito = true,
): Promise<void> {
  await page.goto('/login');

  // **With the method set to Keycloak there is no form**, and the factory account has its discreet
  // door: it is the only one that always gets in, whatever the method (docs/users-and-permissions.md,
  // section 8).
  //
  // **It waits for one of the two things to be there**, and does not ask right after arriving: the
  // screen requests its paths from the backend when it mounts, so asking before it paints returned
  // "there is no form" while the form was about to appear, and the click was left waiting for a
  // button that does not exist in a `local` installation. It is the same race that already showed
  // up with the menu drawer.
  const correo = page.getByLabel('Correo electrónico');
  const puerta = page.getByRole('button', { name: 'Entrar como administrador' });
  await expect(correo.or(puerta).first()).toBeVisible();

  if (!(await correo.isVisible())) {
    await puerta.click();
  }

  await correo.fill(email);
  await page.getByLabel('Contraseña', { exact: true }).fill(password);
  // **The name is exact**: the login screen button is called «Entrar» and the Keycloak one «Entrar
  // con Keycloak», and without `exact` the locator finds both and the click does not know which one
  // to go to.
  await page.getByRole('button', { name: 'Entrar', exact: true }).click();
  // **It waits for the sign-in to finish**. Without this, the next call (`goto('/settings')`) can
  // get ahead of the login response and stay on the login screen; that is how Configuración tests
  // that had nothing to do with the change being measured used to fail.
  // Tests that expect a rejection pass `esperarExito = false`.
  if (esperarExito) {
    await expect(page).not.toHaveURL(/\/login(?:\?.*)?$/, { timeout: 15_000 });
  }
}

/** Signs out the way a person does: the sidebar button. */
export async function salir(page: Page): Promise<void> {
  await abrirMenuSiEsCajon(page);
  await page.getByRole('button', { name: 'Salir' }).click();

  // **Signing out is confirmed** (owner's decision, 2026-09-29): the button opens its window and it
  // must be confirmed. The «Salir» inside the window is the only one that ends the session.
  await page.getByRole('dialog').getByRole('button', { name: 'Salir' }).click();
  await expect(page).toHaveURL(/\/login$/);
}

/**
 * Signs in with a local account, signing out of any previous one first.
 *
 * With a session in place the login screen is not shown, so the first step is to sign out: that is
 * what a person about to sign in with another account would do.
 */
export async function entrarComo(
  page: Page,
  email: string,
  password = CONTRASENA_DE_PRUEBA,
): Promise<void> {
  const salirBoton = page.getByRole('button', { name: 'Salir' });

  if ((await salirBoton.count()) > 0) {
    await salir(page);
  }

  await entrar(page, email, password);

  // Signing in is navigating: it waits to be inside before touching anything in the shell.
  await expect(page).not.toHaveURL(/\/login$/);
}

/** The token the frontend stores in the browser, read the way the interceptor would read it. */
export async function tokenGuardado(page: Page): Promise<string | null> {
  return page.evaluate(() => localStorage.getItem('catalina-support.token'));
}

/**
 * The sign-out button, the profile and the controls live in the sidebar, which **on mobile is a
 * drawer**: it has to be opened to reach them, just as a person would do.
 *
 * It decides by looking at whether the open button is visible, not by the project's width: that way
 * the same test works for PC and mobile without asking which project it runs in.
 *
 * **It waits for the drawer to finish sliding in.** It slides in (200 ms) and, while it moves,
 * pressing anything inside is a race: the click point is computed on a box that is moving, and the
 * click ends where the button no longer is. Playwright reports it as «another element intercepts the
 * click», which is a misleading message that says nothing about the real problem.
 */
export async function abrirMenuSiEsCajon(page: Page): Promise<void> {
  const abrir = page.getByRole('button', { name: 'Abrir el menú' });
  const menu = page.locator('aside');

  // **It waits for the shell to be mounted before deciding anything.** `isVisible()` does not wait:
  // calling it right after navigating returned "not visible" with the menu still to be painted, so
  // the drawer did not open and the next click was left waiting —thirty seconds— for a button that
  // existed but was off screen. It happened in two consecutive runs of the whole suite and not in a
  // single test, which is exactly the signature of a race.
  await expect(menu).toBeAttached();
  await expect(menu.getByRole('navigation', { name: 'Opciones' })).toBeAttached();

  if (!(await abrir.isVisible())) {
    return;
  }

  await abrir.click();

  await expect
    .poll(async () => (await menu.boundingBox())?.x, {
      message: 'El cajón del menú no ha terminado de abrirse',
      timeout: 5_000,
    })
    .toBe(0);
}

/**
 * The entry method the installation has set: `local`, `ad` or `keycloak`.
 *
 * It is reported by the public endpoint for the entry paths, the same one the screen reads.
 */
export async function metodoDeEntrada(peticion: APIRequestContext): Promise<string> {
  const caminos = (await (await peticion.get('/api/auth/methods')).json()) as { method?: string };

  return caminos.method ?? 'local';
}

/**
 * Searches a ticket list: **opens the modal, types and applies**.
 *
 * This is how searching works since 2026-09-27 (owner's decision): the criteria live in **a modal**
 * opened by the «Buscar» button, and the list keeps only the summary of what is filtered. Before,
 * there were three rows of visible filters, and the category one overflowed the screen as soon as
 * the catalog grew.
 *
 * Both buttons are called «Buscar» —the one that opens and the one that applies—, so the inner one
 * is looked up **inside the dialog**: that is what a person does, seeing one first and the other
 * afterwards.
 */
/** Opens a ticket from the list: the row opens the quick view and the modal button navigates to the detail. */
export async function abrirDesdeLaLista(page: Page, numero: string): Promise<void> {
  // The row is the control: since 1.0 there is no quick view and no separate «Abrir ticket» link.
  const fila = page.locator(`[aria-label="Abrir ticket: ${numero}"]`).last();
  await expect(fila).toBeVisible();
  await fila.click();
}

export async function buscarEnLaLista(page: Page, texto: string): Promise<void> {
  await page.getByRole('button', { name: 'Buscar', exact: true }).click();

  const modal = page.getByRole('dialog');

  await modal.getByLabel('Buscar por número, asunto o texto').fill(texto);
  await modal.getByRole('button', { name: 'Buscar', exact: true }).click();
}

/**
 * Sets one criterion in the search modal and applies it: it is for the chips (type, state, category…).
 *
 * `grupo` is the name of the switch group —«Tipo», «Estado», «Categoría»— and `opcion` is the name
 * of the button pressed inside it.
 */
export async function filtrarEnLaLista(page: Page, grupo: string, opcion: string): Promise<void> {
  await page.getByRole('button', { name: 'Buscar', exact: true }).click();

  const modal = page.getByRole('dialog');

  await modal.getByRole('group', { name: grupo }).getByRole('button', { name: opcion }).click();
  await modal.getByRole('button', { name: 'Buscar', exact: true }).click();
}

/**
 * Sets the installation's entry method, **the way an administrator would from Configuración**.
 *
 * These tests need it because **the installation enters through one method at a time**: the AD path
 * and the Keycloak path cannot be tested with the method set to `local`, so each one sets it at the
 * start and **returns it to `local` at the end**.
 *
 * It is saved with the factory account, which **always gets in**, whatever the method: that is what
 * keeps a test that fails halfway from leaving the environment without a door.
 */
export async function ponerElMetodo(peticion: APIRequestContext, metodo: string): Promise<void> {
  const token = await tokenDeFabrica(peticion);

  const ajustes = await peticion.get('/api/settings', { headers: { Authorization: `Bearer ${token}` } });
  expect(ajustes.status(), await ajustes.text()).toBe(200);

  const configuracion = (await ajustes.json()) as Record<string, unknown>;

  const guardado = await peticion.put('/api/settings', {
    headers: { Authorization: `Bearer ${token}` },
    data: { ...configuracion, entryMethod: metodo },
  });
  expect(guardado.status(), await guardado.text()).toBe(200);
}

/**
 * Is the test service up? It asks **through the Configuración button**, which is what a person asks:
 * the saved configuration is sent —without the password and without the secret, which never leave
 * through the API— and it checks whether it answers yes.
 *
 * It is what allows skipping the directory path tests when their service is not up —`active-directory.yml` or `keycloak.yml`—, **without depending on the method currently set**, and the AI engine tests when its container is not up.
 */
export async function respondeAlProbar(
  peticion: APIRequestContext,
  camino: 'directory' | 'keycloak' | 'ai',
): Promise<boolean> {
  const token = await tokenDeFabrica(peticion);

  const ajustes = await peticion.get('/api/settings', { headers: { Authorization: `Bearer ${token}` } });
  if (ajustes.status() !== 200) {
    return false;
  }

  const configuracion = (await ajustes.json()) as Record<string, unknown>;

  // The AI engine does not have its configuration nested: its address lives at the root and its test
  // receives it as `url`. The other two paths send their object as is (docs/modules/ai.md).
  const ai = configuracion['ai'] as Record<string, unknown> | undefined;
  const cuerpo =
    camino === 'ai'
      ? { url: ai?.['baseUrl'] ?? configuracion['aiUrl'] }
      : configuracion[camino];

  const prueba = await peticion.post(`/api/settings/${camino}/test`, {
    headers: { Authorization: `Bearer ${token}` },
    data: cuerpo,
  });

  return prueba.status() === 200;
}

/**
 * Chooses a state in the ticket dropdown (decisions 80 and 81).
 *
 * The control **changes the state**, it does not run standalone actions: its options are the states
 * the ticket can move to —`in_progress`, `waiting`, `escalated`, `resolved`, `closed`— and each
 * one opens its confirmation window. There is one control per ticket: `#acciones-<número>`.
 */
export async function elegirEstado(page: Page, numero: string, estado: string): Promise<void> {
  await elegirValor(page.locator(`#acciones-${numero}`), estado);
}

/**
 * Reassigns the ticket to an account (decision 50): **the button next to the assignee opens the
 * modal** and the choice is made inside it (owner's decision, 2026-09-29). The «Asignar a» field no
 * longer lives loose in the side panel.
 */
export async function asignarA(page: Page, cuenta: number): Promise<void> {
  await page.getByRole('button', { name: 'Asignar a', exact: true }).click();

  const ventana = page.getByRole('dialog');
  await elegirValor(ventana.getByLabel('Asignar a'), String(cuenta));
  await ventana.getByRole('button', { name: 'Asignar', exact: true }).click();
}
