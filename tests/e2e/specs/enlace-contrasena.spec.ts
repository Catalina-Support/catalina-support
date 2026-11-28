import { expect, test } from '@playwright/test';

import {
  BUZON,
  cuentaDePrueba,
  entrar,
  esperarEnlaceDelCorreo,
  ASUNTO_DEL_ALTA,
  FABRICA,
  tokenGuardado,
  vaciarBuzon,
} from '../ayudas';

/**
 * The whole local path, with the real email: **sign-up, link, password and sign-in**.
 *
 * It is the journey that cannot be taken for granted with unit tests: the link has to come out of the
 * test mailbox, the browser has to open it with its token in the fragment, and the password has to
 * work for signing in afterwards.
 */
test.describe('The email link', () => {
  test('sign-up sends a link that works to set the password and sign in', async ({
    page,
    request,
  }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se puede dar de alta nada');

    await vaciarBuzon(request);

    // The sign-up is requested through the API because the accounts screen does not exist yet (it
    // belongs to the `users` module): what is tested here is the link and the screen, not the sign-up
    // form.
    const entrarComoAdmin = await request.post('/api/auth/login', {
      data: { email: FABRICA.email, password: FABRICA.password },
    });
    expect(entrarComoAdmin.ok(), 'No se pudo entrar como administrador').toBeTruthy();
    const { token } = (await entrarComoAdmin.json()) as { token: string };

    const cuenta = cuentaDePrueba();
    const alta = await request.post('/api/users', {
      headers: { Authorization: `Bearer ${token}` },
      data: { ...cuenta, role: 'user', origin: 'local' },
    });
    expect(alta.status(), await alta.text()).toBe(201);

    // The email arrives at the test mailbox, and the link comes out of there: that is what a person
    // would do.
    const enlace = await esperarEnlaceDelCorreo(
      request,
      cuenta.email,
      'Establece tu contraseña de Catalina Support',
    );
    expect(enlace).toContain('#token=');

    // The screen reads the token from the fragment, removes it from the address and asks for the
    // password.
    await page.goto(enlace);
    await expect(page).toHaveURL(/\/set-password$/);
    await expect(page.getByRole('heading', { name: 'Establece tu contraseña' })).toBeVisible();

    // The token is not left written in the address bar.
    expect(page.url()).not.toContain('token');

    await page.getByLabel('Contraseña nueva').fill('una-contraseña-larga');
    await page.getByLabel('Repite la contraseña').fill('una-contraseña-larga');
    await page.getByRole('button', { name: 'Guardar la contraseña' }).click();

    await expect(page.getByText('Tu contraseña ya está puesta. Entra con ella.')).toBeVisible();

    // And that password really signs in.
    await entrar(page, cuenta.email, 'una-contraseña-larga');
    await expect(page).toHaveURL(/\/my-tickets$/);
    // A user lands in their tickets, and this person has just signed in: they have none yet.
    await expect(page.getByRole('heading', { name: 'Mis tickets' })).toBeVisible();
    await expect(page.getByText('Todavía no hay ningún ticket.')).toBeVisible();
    expect(await tokenGuardado(page)).toBeTruthy();

    // The same link cannot be used to set it again: one link, one use.
    await page.goto(enlace);
    await expect(page.getByRole('heading', { name: 'Establece tu contraseña' })).toBeVisible();
    await page.getByLabel('Contraseña nueva').fill('otra-contraseña-larga');
    await page.getByLabel('Repite la contraseña').fill('otra-contraseña-larga');
    await page.getByRole('button', { name: 'Guardar la contraseña' }).click();
    await expect(page.getByText(/ya no vale/)).toBeVisible();
  });

  test('both passwords must match', async ({ page }) => {
    await page.goto('/set-password#token=un-token-cualquiera-de-cuarenta-y-tres-caracter');

    await page.getByLabel('Contraseña nueva').fill('una-contraseña-larga');
    await page.getByLabel('Repite la contraseña').fill('otra-distinta-larga');
    await page.getByRole('button', { name: 'Guardar la contraseña' }).click();

    await expect(page.getByText('Las dos contraseñas no son iguales.')).toBeVisible();
  });

  test('without a token in the address, the screen says so', async ({ page }) => {
    await page.goto('/set-password');

    await expect(
      page.getByText('Este enlace no trae la información necesaria. Pide otro desde la pantalla de entrada.'),
    ).toBeVisible();
  });

  test('the test mailbox is reachable from the tests', async ({ request }) => {
    // Without this, the rest of the cases in this file could not read any email, and would fail with
    // a message that explains nothing.
    const respuesta = await request.get(`${BUZON}/api/v1/messages`);
    expect(respuesta.ok(), `El buzón no responde en ${BUZON}`).toBeTruthy();
  });

  /**
   * **The password policy and the link, in the same case**, because they go together: the password
   * has to reach **8 characters**, and **one that does not reach it cannot spend the link**.
   *
   * The second was discovered while testing the first (2026-09-25): the link was spent before
   * checking the password, so whoever typed a short one —and read «al menos 8 caracteres»— was left
   * without a link and had to request another. A one-use link that is spent when the password is not
   * valid leaves the person in a loop.
   */
  test('a short password is rejected and does not spend the link; one of eight works', async ({
    page,
    request,
  }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se puede dar de alta nada');

    await vaciarBuzon(request);

    const entrarComoAdmin = await request.post('/api/auth/login', {
      data: { email: FABRICA.email, password: FABRICA.password },
    });
    expect(entrarComoAdmin.ok(), 'No se pudo entrar como administrador').toBeTruthy();
    const { token } = (await entrarComoAdmin.json()) as { token: string };

    const cuenta = cuentaDePrueba();
    const alta = await request.post('/api/users', {
      headers: { Authorization: `Bearer ${token}` },
      data: { ...cuenta, role: 'user', origin: 'local' },
    });
    expect(alta.status(), await alta.text()).toBe(201);

    const enlace = await esperarEnlaceDelCorreo(request, cuenta.email, ASUNTO_DEL_ALTA);
    const delEnlace = enlace.split('#token=')[1];

    // Seven characters: it is rejected, and the screen says so with the required minimum.
    await page.goto(`/set-password#token=${delEnlace}`);
    await page.getByLabel('Contraseña nueva').fill('1234567');
    await page.getByLabel('Repite la contraseña').fill('1234567');
    await page.getByRole('button', { name: 'Guardar la contraseña' }).click();

    await expect(page.getByText('La contraseña tiene que tener al menos 8 caracteres.')).toBeVisible();
    await expect(page).toHaveURL(/set-password/);

    // **And the link still works**: the password is set with eight characters, on the same screen
    // and without requesting another email. That is what did not happen before: the link was spent
    // on the short attempt and one had to start over.
    await page.getByLabel('Contraseña nueva').fill('12345678');
    await page.getByLabel('Repite la contraseña').fill('12345678');
    await page.getByRole('button', { name: 'Guardar la contraseña' }).click();

    await expect(page.getByText('Tu contraseña ya está puesta. Entra con ella.')).toBeVisible();

    // And that password really signs in.
    await entrar(page, cuenta.email, '12345678');
    await expect(page).toHaveURL(/\/my-tickets$/);
    expect(await tokenGuardado(page)).toBeTruthy();
  });

  test('two consecutive links in the same tab do not share state', async ({ page, request }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se puede dar de alta nada');
    await vaciarBuzon(request);

    const entrada = await request.post('/api/auth/login', {
      data: { email: FABRICA.email, password: FABRICA.password },
    });
    expect(entrada.ok()).toBeTruthy();
    const { token } = (await entrada.json()) as { token: string };
    const primera = cuentaDePrueba();
    const cuentas = [primera, { ...cuentaDePrueba(), email: `segunda-${primera.email}` }];
    const enlaces: string[] = [];

    for (const cuenta of cuentas) {
      const alta = await request.post('/api/users', {
        headers: { Authorization: `Bearer ${token}` },
        data: { ...cuenta, role: 'user', origin: 'local' },
      });
      expect(alta.status(), await alta.text()).toBe(201);
      enlaces.push(await esperarEnlaceDelCorreo(request, cuenta.email, ASUNTO_DEL_ALTA));
    }

    await page.goto(enlaces[0]);
    await page.getByLabel('Contraseña nueva').fill('primera-contraseña');
    await page.getByLabel('Repite la contraseña').fill('primera-contraseña');
    await page.getByRole('button', { name: 'Guardar la contraseña' }).click();
    await expect(page.getByText('Tu contraseña ya está puesta. Entra con ella.')).toBeVisible();

    await page.goto(enlaces[1]);
    await expect(page).toHaveURL(/\/set-password$/);
    await expect(page.getByLabel('Contraseña nueva')).toHaveValue('');
    await expect(page.getByText('Tu contraseña ya está puesta. Entra con ella.')).toHaveCount(0);
    await page.getByLabel('Contraseña nueva').fill('segunda-contraseña');
    await page.getByLabel('Repite la contraseña').fill('segunda-contraseña');
    await page.getByRole('button', { name: 'Guardar la contraseña' }).click();
    await expect(page.getByText('Tu contraseña ya está puesta. Entra con ella.')).toBeVisible();
  });
});
