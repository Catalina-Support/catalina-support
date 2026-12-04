import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

import {
  ASUNTO_DEL_ALTA,
  CONTRASENA_DE_PRUEBA,
  FABRICA,
  entrar,
  entrarComo,
  esperarEnlaceDelCorreo,
  esperarMensaje,
  ponerElMetodo,
  respondeAlProbar,
  salir,
  tokenDeFabrica,
  tokenGuardado,
} from '../ayudas';

/**
 * The AD path, from the browser (`docs/modules/auth.md`, sections 5.2 and 5.4).
 *
 * What is tested here is what the owner asked for: **a person from the directory gets in directly,
 * without anyone signing them up for anything**. Nobody creates their account, nobody sends them a
 * link and nobody sets a password: they sign in with the company one and the account appears —or is
 * brought up to date— on its own.
 *
 * **These tests need the directory up**, which the isolated instance starts with the `directory`
 * profile in `tests.yml`:
 *
 * ```bash
 * docker compose -f tests.yml --profile directory down -v
 * docker compose -f tests.yml --profile directory up -d --build database backend frontend mail ldap keycloak
 * docker compose -f tests.yml run --rm e2e
 * ```
 *
 * Without it they skip instead of failing: the whole suite has to be able to run without the
 * directory, which is what an installation without AD does (`docs/modules/auth.md`, decision 28).
 *
 * **The three people are in `config/ldap/01-personas.ldif`** and their accounts are not created by
 * hand: this is the only place where a test password lives outside the database, and that is because
 * it lives in the directory.
 */
const ANA = { email: 'ana.directorio@demo.com', password: 'una-contraseña-larga' };
const LUIS = { email: 'luis.directorio@demo.com', password: 'otra-contraseña-larga' };
const MARTA = { email: 'marta.directorio@demo.com', password: 'la-de-marta-larga' };
const PEDRO = { email: 'pedro.directorio@demo.com', username: 'pedro.directorio' };

/**
 * Does the directory answer? It asks **through Configuración's «Probar la conexión» button**, which
 * is what a person asks before saving it: it connects with the service account and does not sign in
 * as anyone, so the question signs nobody up and spends no password.
 *
 * It is what allows skipping the case when the directory is not there —or is halfway starting—
 * instead of failing for something that is not the product's, **and it no longer depends on the entry
 * method**.
 */
async function respondeElDirectorio(request: APIRequestContext): Promise<boolean> {
  return respondeAlProbar(request, 'directory');
}

/** The accounts the user list shows with that email, seen through the API. */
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

test.describe('The AD path', () => {
  /**
   * **The installation enters through one method at a time**, so this path has to be set: with the
   * method set to `local` —which is how the sample environment is left— the directory is not even
   * looked at.
   *
   * It is set once for the whole suite and **left at `local` at the end**, whatever happens: the
   * rest of the tests sign in with local accounts, and leaving it at `ad` would leave them without a
   * door. It is returned with the factory account, which always gets in.
   */
  test.beforeAll(async ({ request }) => {
    test.skip(
      !(await respondeElDirectorio(request)),
      'LDAP no responde: incluye el perfil directory de tests.yml para probar AD',
    );
    await ponerElMetodo(request, 'ad');
  });

  test.afterAll(async ({ request }) => {
    await ponerElMetodo(request, 'local');
  });

  test.beforeEach(async ({ page, request }) => {
    // And the login screen says it: with the method set to AD the form is the same, but it tells
    // where the expected password comes from (docs/modules/settings.md, section 5.8).
    await page.goto('/login');
    await expect(
      page.getByText('Esta instalación entra con las cuentas de la organización'),
    ).toBeVisible();
  });

  /**
   * Automatic sign-up: a person from the directory **with no account at all** signs in with their
   * company password and reaches their tickets. Nobody signed them up.
   */
  test('a person from the directory signs in without anyone creating their account', async ({
    page,
    request,
  }, info) => {
    // It is tested once, not at both widths: what it checks —that the account is born on its own—
    // does not depend on screen size, and both projects share the same database.
    test.skip(info.project.name !== 'pc', 'El alta automática no depende del ancho: se prueba en PC');

    const token = await tokenDeFabrica(request);
    const antes = await cuentasConEseCorreo(request, LUIS.email, token);

    // If an account already exists, it is from a previous run and this case cannot tell sign-up from
    // linking: it says what to clean instead of accepting what has not been tested.
    test.skip(
      antes.length > 0,
      `Queda la cuenta de ${LUIS.email} de otra ejecución: limpia los datos de desarrollo ` +
        '(docs/environments.md, sección 9.3) y vuelve a correr',
    );

    await entrar(page, LUIS.email, LUIS.password);

    // Inside: the root routes, and a `usuario` goes to their inbox (docs/interface-and-experience, 4.4).
    await expect(page).toHaveURL(/\/my-tickets$/);
    await expect(page.getByRole('heading', { name: 'Mis tickets' })).toBeVisible();

    // And the account exists, with the role of a first-time entrant and **without a local password**:
    // its password is the directory's (docs/modules/auth.md, section 5.4).
    const despues = await cuentasConEseCorreo(request, LUIS.email, token);
    expect(despues).toHaveLength(1);
    expect(despues[0]!.origin).toBe('ad');
    expect(despues[0]!.role).toBe('user');
    expect(despues[0]!.isActive).toBe(true);
  });

  /**
   * Someone who already has a directory account signs in again, and **the directory rules their
   * data**: if the last name changes there, it finds out here on its own (section 5.4).
   */
  test('an account that already belongs to the directory signs in again', async ({ page, request }) => {
    await entrar(page, ANA.email, ANA.password);
    await expect(page).toHaveURL(/\/my-tickets$/);

    // The name shown in the menu is the directory's.
    await expect(page.getByText('Ana Pérez').first()).toBeVisible();
  });

  /** With the wrong password, the directory says so and no one gets in. */
  test('the directory rejects the wrong password', async ({ page, request }) => {
    await entrar(page, ANA.email, 'la-que-no-es', false);

    await expect(page).toHaveURL(/\/login$/);
    await expect(page.getByText('El directorio ha rechazado esas credenciales.')).toBeVisible();
    expect(await tokenGuardado(page)).toBeNull();
  });

  /**
   * **Linking**: an account that was born local, with the email of someone who is in the directory,
   * becomes the directory's when signing in through its path, and from that moment **its local
   * password no longer works** (section 5.4).
   *
   * The local account is set up by the test itself, through the API and by reading the email from
   * the mailbox: it is the same path a real sign-up follows.
   */
  test('a local account with the email of someone from the directory is linked on sign-in', async ({
    page,
    request,
  }, info) => {
    test.skip(info.project.name !== 'pc', 'El vínculo no depende del ancho: se prueba en PC');

    const token = await tokenDeFabrica(request);
    const antes = await cuentasConEseCorreo(request, MARTA.email, token);

    test.skip(
      antes.length > 0,
      `Queda la cuenta de ${MARTA.email} de otra ejecución: limpia los datos de desarrollo ` +
        '(docs/environments.md, sección 9.3) y vuelve a correr',
    );

    // A local account with that email, with its password set from the email link.
    const alta = await request.post('/api/users', {
      headers: { Authorization: `Bearer ${token}` },
      data: {
        name: 'Marta',
        lastName: 'Local',
        email: MARTA.email,
        role: 'user',
        origin: 'local',
      },
    });
    expect(alta.status(), await alta.text()).toBe(201);

    const enlace = await esperarEnlaceDelCorreo(request, MARTA.email, ASUNTO_DEL_ALTA);
    const conPassword = await request.post('/api/auth/password/reset', {
      data: { token: enlace.split('#token=')[1], password: CONTRASENA_DE_PRUEBA },
    });
    expect(conPassword.status(), await conPassword.text()).toBe(200);

    // They sign in with the directory password, which is not their local one.
    await entrar(page, MARTA.email, MARTA.password);
    await expect(page).toHaveURL(/\/my-tickets$/);

    const despues = await cuentasConEseCorreo(request, MARTA.email, token);
    expect(despues[0]!.origin).toBe('ad');

    // And their local password no longer works: the account is the directory's and its password
    // rules there.
    await salir(page);
    await entrar(page, MARTA.email, CONTRASENA_DE_PRUEBA, false);
    await expect(page).toHaveURL(/\/login$/);
    await expect(page.getByText('El directorio ha rechazado esas credenciales.')).toBeVisible();
  });

  /**
   * **Reactivating an AD account asks the directory**, which is what the document asked for from the
   * start: giving access back to someone who is no longer there would give back an access they
   * cannot use, because their password is from there (section 5.4 of `auth.md` and point 4 of
   * section 5 of `users.md`).
   *
   * It is checked in both places: the record offers the button —which is what the administrator
   * does— and the result is read in the account, not in what the screen says.
   */
  test('a deactivated AD account is reactivated by asking the directory', async ({
    page,
    request,
  }, info) => {    test.skip(info.project.name !== 'pc', 'No depende del ancho: se prueba en PC');

    // The account has to exist: sign in through AD (or sign in again).
    await entrar(page, ANA.email, ANA.password);
    await expect(page).not.toHaveURL(/\/login$/);
    await salir(page);

    const token = await tokenDeFabrica(request);
    const cuentas = await cuentasConEseCorreo(request, ANA.email, token);
    expect(cuentas).toHaveLength(1);
    const id = cuentas[0]!.id;

    // It is deactivated, as an administrator would do.
    const baja = await request.post(`/api/users/${id}/deactivate`, {
      headers: { Authorization: `Bearer ${token}` },
    });
    expect(baja.status(), await baja.text()).toBe(200);

    // And its record **does offer reactivation**: in AD it can be checked with the directory.
    await entrarComo(page, FABRICA.email, FABRICA.password);
    await page.goto(`/users/${id}`);
    await expect(page.getByRole('button', { name: 'Reactivar' })).toBeVisible();

    await page.getByRole('button', { name: 'Reactivar' }).click();
    await expect(page.getByText('Cuenta reactivada. Puede entrar otra vez.')).toBeVisible();

    // And the account is really active, not only on screen.
    const despues = await cuentasConEseCorreo(request, ANA.email, token);
    expect(despues[0]!.isActive).toBe(true);
  });

  /**
   * **An Administrator creates an AD account from Users**, and the person receives the welcome with
   * the help desk address. The email carries no password and no token: they sign in with the
   * company account.
   */
  test('an AD account created from Users receives the welcome with the address', async ({
    request,
  }, info) => {
    test.skip(info.project.name !== 'pc', 'No depende del ancho: se prueba en PC');

    const token = await tokenDeFabrica(request);
    const antes = await cuentasConEseCorreo(request, PEDRO.email, token);
    test.skip(
      antes.length > 0,
      `Queda la cuenta de ${PEDRO.email} de otra ejecución: limpia los datos de desarrollo`,
    );

    const alta = await request.post('/api/users/directory', {
      headers: { Authorization: `Bearer ${token}` },
      data: { username: PEDRO.username, role: 'user', confirmLink: false },
    });
    expect(alta.status(), await alta.text()).toBe(201);

    const correo = await esperarMensaje(
      request,
      PEDRO.email,
      'Tu cuenta en la mesa de ayuda',
    );
    expect(correo).toMatch(/https?:\/\//);
    expect(correo.toLowerCase()).not.toContain('set-password');
    expect(correo.toLowerCase()).not.toContain('token=');
  });
});
