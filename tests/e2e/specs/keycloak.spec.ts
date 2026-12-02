import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

import {
  ASUNTO_DEL_ALTA,
  CONTRASENA_DE_PRUEBA,
  FABRICA,
  entrarComo,
  esperarEnlaceDelCorreo,
  ponerElMetodo,
  respondeAlProbar,
  salir,
  tokenDeFabrica,
  tokenGuardado,
} from '../ayudas';

/**
 * The Keycloak path, from the browser (`docs/modules/auth.md`, sections 5.3 and 5.4).
 *
 * What is tested is what this path was asked for: **a person with a Keycloak account gets in
 * directly, without anyone signing them up for anything** —it is the same owner's correction as in
 * AD— and **the browser does not see the token anywhere except in the fragment**, which is what does
 * not travel to the server.
 *
 * **These tests need Keycloak up**, which in development lives in its own file with the `directory`
 * profile of the isolated instance (`tests.yml`):
 *
 * ```bash
 * docker compose -f tests.yml --profile directory down -v
 * docker compose -f tests.yml --profile directory up -d --build database backend frontend mail ldap keycloak
 * docker compose -f tests.yml run --rm e2e
 * ```
 *
 * Without it they skip instead of failing: the whole suite has to be able to run on an installation
 * that does not have Keycloak (`docs/modules/auth.md`, decision 28).
 *
 * The three people are in `config/keycloak/realm-catalina-support.json`, which is the repository's
 * test realm: here a test password lives in the realm, and not in the database, because that is where
 * it comes from.
 */
const SARA = { email: 'sara.keycloak@demo.com', password: 'la-de-keycloak-larga' };
const NURIA = { email: 'nuria.keycloak@demo.com', password: 'la-de-nuria-larga' };
const PABLO = { email: 'pablo.keycloak@demo.com', password: 'la-de-pablo-larga' };

/**
 * Does Keycloak answer? It asks **through Configuración's «Probar la conexión» button**, which is what
 * a person asks: it reads the realm document and does not sign in as anyone.
 *
 * That way the question **does not depend on the method currently set**, which is what is needed to
 * be able to skip these tests when Keycloak is not up.
 */
async function hayKeycloak(request: APIRequestContext): Promise<boolean> {
  return respondeAlProbar(request, 'keycloak');
}

/** The accounts the list shows with that email, seen through the administration API. */
async function cuentasConEseCorreo(
  request: APIRequestContext,
  email: string,
  token: string,
): Promise<{ id: number; origin: string; role: string; isActive: boolean }[]> {
  const respuesta = await request.get(`/api/users?q=${encodeURIComponent(email)}&perPage=100`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  const cuerpo = (await respuesta.json()) as {
    users: { id: number; email: string; origin: string; role: string; isActive: boolean }[];
  };

  return cuerpo.users.filter((cuenta) => cuenta.email === email);
}

/**
 * Signs in through Keycloak the way a person would: from the login screen, through its button.
 *
 * **Keycloak may ask nothing**, and it is not a failure: if that person already has a session there
 * —which is normal when they have just signed in within the same test—, Keycloak comes back on its
 * own with the code and the application lets them in without showing its form. That is Keycloak's
 * SSO, and **there is no sign-out in Keycloak** (`docs/modules/auth.md`, section 5.3), so the test has
 * to accept both things: the form, or already being inside.
 */
async function entrarPorKeycloak(page: Page, persona: { email: string; password: string }): Promise<void> {
  await page.goto('/login');

  const boton = page.getByRole('button', { name: 'Entrar con Keycloak' });
  await expect(boton).toBeVisible();
  await boton.click();

  // Either the Keycloak form —which is theirs and lives at their address— or the application, already
  // inside.
  const formulario = page.locator('#username');
  const dentro = page.getByRole('heading', { name: 'Mis tickets' });
  await expect(formulario.or(dentro).first()).toBeVisible();

  if (!(await formulario.isVisible())) {
    return;
  }

  await expect(page).toHaveURL(/\/sso\/realms\/catalina-support\/protocol\/openid-connect\/auth/);

  await formulario.fill(persona.email);
  await page.locator('#password').fill(persona.password);
  await page.locator('#kc-login').click();
}

test.describe('The Keycloak path', () => {
  /**
   * **The installation enters through one method at a time**: with the method set to `local` —which
   * is how the sample environment is left— the Keycloak button is not even shown. So this path is
   * set, and the method is returned to `local` at the end, whatever happens.
   */
  test.beforeAll(async ({ request }) => {
    test.skip(
      !(await hayKeycloak(request)),
      'Keycloak no responde: incluye el perfil directory de tests.yml',
    );

    await ponerElMetodo(request, 'keycloak');
  });

  test.afterAll(async ({ request }) => {
    await ponerElMetodo(request, 'local');
  });

  /**
   * With the method set to Keycloak **there is no form**: sign-in happens on their screen, and that
   * is why the only thing the login screen offers is the button. It is the other half of «un método a
   * la vez».
   */
  test('the sign-in screen has no form when the method is Keycloak', async ({ page }) => {
    await page.goto('/login');

    await expect(
      page.getByText('Esta instalación entra con Keycloak: se entra desde su pantalla, no desde aquí.'),
    ).toBeVisible();
    await expect(page.getByLabel('Correo electrónico')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Entrar', exact: true })).toHaveCount(0);
    // And «he olvidado mi contraseña» is not offered: the password is not from here.
    await expect(page.getByRole('link', { name: 'He olvidado mi contraseña' })).toHaveCount(0);
  });

  /**
   * The button is **only there if the installation has that path**, and it really leads to Keycloak:
   * that is what decision 27 says, and what prevents offering a button that leads to an error.
   */
  test('the sign-in screen offers Keycloak and leads there', async ({ page }) => {
    await page.goto('/login');

    await expect(page.getByRole('button', { name: 'Entrar con Keycloak' })).toBeVisible();

    await page.getByRole('button', { name: 'Entrar con Keycloak' }).click();
    await expect(page).toHaveURL(/\/sso\/realms\/catalina-support\/protocol\/openid-connect\/auth/);

    // And their form is there, which is theirs and not ours.
    await expect(page.locator('#username')).toBeVisible();
    await expect(page.locator('#password')).toBeVisible();
  });

  /**
   * Automatic sign-up, as in AD: someone from the Keycloak directory signs in with their organization
   * account and **their account is born on its own**, with the `usuario` role and no password of ours.
   */
  test('a person from Keycloak signs in without anyone creating their account', async ({ page, request }, info) => {
    // It is tested once: the path does not depend on width, and both projects share the database.
    test.skip(info.project.name !== 'pc', 'El alta automática no depende del ancho: se prueba en PC');

    const token = await tokenDeFabrica(request);
    const antes = await cuentasConEseCorreo(request, SARA.email, token);
    test.skip(
      antes.length > 0,
      `Queda la cuenta de ${SARA.email} de otra ejecución: limpia los datos de desarrollo ` +
        '(docs/environments.md, sección 9.3) y vuelve a correr',
    );

    await entrarPorKeycloak(page, SARA);

    // It returns to the application, already inside: a `usuario` goes to their tickets.
    await expect(page).toHaveURL(/\/my-tickets$/);
    await expect(page.getByRole('heading', { name: 'Mis tickets' })).toBeVisible();

    // **The fragment is removed as soon as it is used**: the token is not left in the address bar.
    expect(page.url()).not.toContain('#token=');

    // And the session was stored, which is what makes the above a real sign-in.
    expect(await tokenGuardado(page)).toBeTruthy();

    // The account exists with what Keycloak said: `keycloak` origin and the role of a self entrant.
    const despues = await cuentasConEseCorreo(request, SARA.email, token);
    expect(despues).toHaveLength(1);
    expect(despues[0]!.origin).toBe('keycloak');
    expect(despues[0]!.role).toBe('user');
    expect(despues[0]!.isActive).toBe(true);

    // The menu name is the directory's, which is what rules the data.
    await expect(page.getByText('Sara Núñez').first()).toBeVisible();

    await salir(page);
  });

  /** Someone who is already from Keycloak signs in again, without leaving extra accounts along the way. */
  test('an account that already belongs to Keycloak signs in again', async ({ page, request }, info) => {
    test.skip(info.project.name !== 'pc', 'No depende del ancho: se prueba en PC');

    await entrarPorKeycloak(page, PABLO);

    await expect(page).toHaveURL(/\/my-tickets$/);
    await expect(page.getByRole('heading', { name: 'Mis tickets' })).toBeVisible();

    const token = await tokenDeFabrica(request);
    const cuentas = await cuentasConEseCorreo(request, PABLO.email, token);
    expect(cuentas).toHaveLength(1);
    expect(cuentas[0]!.origin).toBe('keycloak');

    await salir(page);
  });

  /**
   * **Linking**, as in AD: an account that was born local, with the email of someone who is in
   * Keycloak, becomes Keycloak's when signing in through its path, and **its local password no longer
   * works** (section 5.4).
   */
  test('a local account with the email of someone from Keycloak is linked on sign-in', async ({
    page,
    request,
  }, info) => {
    test.skip(info.project.name !== 'pc', 'El vínculo no depende del ancho: se prueba en PC');

    const token = await tokenDeFabrica(request);
    const antes = await cuentasConEseCorreo(request, NURIA.email, token);
    test.skip(
      antes.length > 0,
      `Queda la cuenta de ${NURIA.email} de otra ejecución: limpia los datos de desarrollo ` +
        '(docs/environments.md, sección 9.3) y vuelve a correr',
    );

    // A local account with that email, with its password set from the email link.
    const alta = await request.post('/api/users', {
      headers: { Authorization: `Bearer ${token}` },
      data: {
        name: 'Nuria',
        lastName: 'Local',
        email: NURIA.email,
        role: 'user',
        origin: 'local',
      },
    });
    expect(alta.status(), await alta.text()).toBe(201);

    const enlace = await esperarEnlaceDelCorreo(request, NURIA.email, ASUNTO_DEL_ALTA);
    const conPassword = await request.post('/api/auth/password/reset', {
      data: { token: enlace.split('#token=')[1], password: CONTRASENA_DE_PRUEBA },
    });
    expect(conPassword.status(), await conPassword.text()).toBe(200);

    // They sign in through Keycloak, with the password from there, which is not their local one.
    await entrarPorKeycloak(page, NURIA);
    await expect(page).toHaveURL(/\/my-tickets$/);

    const despues = await cuentasConEseCorreo(request, NURIA.email, token);
    expect(despues[0]!.origin).toBe('keycloak');

    // And their local password no longer works: the account is Keycloak's. With the method set to
    // Keycloak there is no form to fill in —sign-in happens on their screen—, so it is checked
    // through the API, which is where the rule is.
    await salir(page);
    const intento = await request.post('/api/auth/login', {
      data: { email: NURIA.email, password: CONTRASENA_DE_PRUEBA },
    });
    expect(((await intento.json()) as { error?: string }).error).toBe('auth.invalidCredentials');
  });

  /**
   * A return that is not valid is reported on the login screen and **the fragment is removed**: if
   * someone opens an address with `#error=…` by hand, it does not stay there forever.
   */
  test('an invalid return is reported and leaves no fragment', async ({ page }) => {
    await page.goto('/login#error=auth.oidc.state');

    await expect(page.getByText('La vuelta del acceso no vale o ha caducado. Prueba a entrar otra vez.')).toBeVisible();
    expect(page.url()).not.toContain('#error=');
  });

  /**
   * **A Keycloak account is not reactivated by hand, and it says why.** Its path has no way of asking
   * «do you still know this person?» without a service account in the realm, so the interface **does
   * not offer the button** and explains what happens: that account signs itself in and is reactivated
   * on sign-in (docs/modules/users.md, section 5, point 4).
   *
   * What is checked is not the message: it is that access **really comes back** on sign-in, which is
   * what has been told to whoever looks at the record.
   */
  test('a deactivated Keycloak account is not reactivated by hand, and comes back on sign-in', async ({
    page,
    request,
  }, info) => {
    test.skip(info.project.name !== 'pc', 'No depende del ancho: se prueba en PC');

    // The account has to exist: sign in through Keycloak (or sign in again).
    await entrarPorKeycloak(page, PABLO);
    await expect(page).toHaveURL(/\/my-tickets$/);
    await salir(page);

    const token = await tokenDeFabrica(request);
    const cuentas = await cuentasConEseCorreo(request, PABLO.email, token);
    expect(cuentas).toHaveLength(1);
    const id = cuentas[0]!.id;

    const baja = await request.post(`/api/users/${id}/deactivate`, {
      headers: { Authorization: `Bearer ${token}` },
    });
    expect(baja.status(), await baja.text()).toBe(200);

    // Its record has no reactivation button, and it tells what happens.
    await entrarComo(page, FABRICA.email, FABRICA.password);
    await page.goto(`/users/${id}`);
    await expect(page.getByRole('button', { name: 'Reactivar' })).toHaveCount(0);
    await expect(
      page.getByText(
        'Es una cuenta de Keycloak: se reactivará sola cuando esa persona entre por su camino, sin que nadie haga nada aquí.',
      ),
    ).toBeVisible();

    // And the API rejects it with its reason, in case someone requests it by hand.
    const intento = await request.post(`/api/users/${id}/activate`, {
      headers: { Authorization: `Bearer ${token}` },
    });
    expect(intento.status(), await intento.text()).toBe(422);
    expect(((await intento.json()) as { error: string }).error).toBe('users.directory.activatesItself');

    // What has been told is true: when signing in through its path, the account comes back on its
    // own. One has to sign out first, because the current session is the administrator's and with a
    // session the login screen is not shown.
    await salir(page);
    await entrarPorKeycloak(page, PABLO);
    await expect(page).toHaveURL(/\/my-tickets$/);

    const despues = await cuentasConEseCorreo(request, PABLO.email, token);
    expect(despues[0]!.isActive).toBe(true);

    await salir(page);
  });
});
