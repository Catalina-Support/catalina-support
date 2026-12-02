import { expect, test } from '@playwright/test';

import { abrirMenuSiEsCajon, cuentaDePrueba, entrar, FABRICA, tokenGuardado } from '../ayudas';

/**
 * The first case in the table of `docs/environments.md`, section 8.3: **signing in and out**.
 *
 * It is a complete journey and not twenty detail checks: a real person signs in in a real browser,
 * against the development environment, and what happens underneath is checked —the session header,
 * `GET /api/auth/me` and the stored token—.
 */
test.describe('Signing in and out', () => {
  test('signing out asks first, and cancelling keeps the session', async ({ page }) => {
    // **Signing out is confirmed** (owner's decision, 2026-09-29): the session is lost and one has to
    // sign in again —and with the directory, go through it again—, so the menu button asks.
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no hay cuenta con la que entrar');

    await entrar(page, FABRICA.email, FABRICA.password);
    await expect(page).toHaveURL(/\/dashboard$/);

    await abrirMenuSiEsCajon(page);
    await page.getByRole('button', { name: 'Salir' }).click();

    const ventana = page.getByRole('dialog');
    await expect(ventana).toBeVisible();
    await expect(ventana).toContainText('Tendrás que volver a entrar');

    // The footer goes to the right and Cancelar stays to the left of the confirming action.
    const cancelar = await ventana.getByRole('button', { name: 'Cancelar' }).boundingBox();
    const confirmar = await ventana.getByRole('button', { name: 'Salir' }).boundingBox();
    const caja = await ventana.boundingBox();
    expect(cancelar).not.toBeNull();
    expect(confirmar).not.toBeNull();
    expect(caja).not.toBeNull();
    expect(cancelar!.x + cancelar!.width).toBeLessThan(confirmar!.x);
    expect(caja!.x + caja!.width - (confirmar!.x + confirmar!.width)).toBeLessThanOrEqual(30);

    // Cancelar does not sign out: one stays inside, and the window closes.
    await ventana.getByRole('button', { name: 'Cancelar' }).click();
    await expect(ventana).toHaveCount(0);
    await expect(page).toHaveURL(/\/dashboard$/);
    await expect(page.getByRole('heading', { name: 'Panel' })).toBeVisible();

    // And confirming does: it returns to the login screen.
    await abrirMenuSiEsCajon(page);
    await page.getByRole('button', { name: 'Salir' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Salir' }).click();
    await expect(page).toHaveURL(/\/login$/);
  });

  test('the sign-in screen is squared up: logo, form and controls of the same width', async ({
    page,
  }) => {
    // **Owner's request, 2026-09-28**: the logo box did not measure the same as the form, and the
    // language and theme each measured their own thing —104 and 140 px—. Here it is measured, not
    // eyeballed: it is the only way to keep it from bending again, because an off-center screen
    // passes any text test.
    await page.goto('/login');
    await page.waitForLoadState('networkidle');

    const ancho = async (selector: string) => {
      const caja = (await page.locator(selector).first().boundingBox())!;

      return Math.round(caja.width);
    };

    const logo = await ancho('app-logo > span');
    const tarjeta = await ancho('app-card');
    const controles = await ancho('app-controls > div');

    expect(logo, 'el logo tiene que medir lo mismo que el formulario').toBe(tarjeta);
    expect(controles, 'los controles también').toBe(tarjeta);

    // Only the theme remains as a browser preference; the language is global.
    await expect(page.locator('#idioma')).toHaveCount(0);
    expect(await ancho('#tema')).toBeLessThanOrEqual(controles);
  });

  test('the factory account signs in, is recognised and signs out', async ({ page }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no hay cuenta con la que entrar');

    // On sign-in, the frontend asks who it is with the session header in place.
    const quienSoy = page.waitForRequest(
      (peticion) =>
        peticion.url().endsWith('/api/auth/me') &&
        (peticion.headers()['authorization'] ?? '').startsWith('Bearer '),
    );

    await entrar(page, FABRICA.email, FABRICA.password);

    // Sign-in is real: the root stops being the login screen and **what belongs to the role** appears.
    // An Administrator lands on the Dashboard, their current home
    // (docs/interface-and-experience.md, section 4.4).
    await expect(page).toHaveURL(/\/dashboard$/);
    await expect(page.getByRole('heading', { name: 'Panel' })).toBeVisible();

    await quienSoy;
    expect(await tokenGuardado(page)).toBeTruthy();

    // With a session, the login screen has nothing left to do: it takes you where sign-in belongs.
    await page.goto('/login');
    await expect(page).toHaveURL(/\/dashboard$/);

    // And from inside one reaches the password change, which belongs to `auth` and not to the users
    // module.
    await page.goto('/change-password');
    await expect(page).toHaveURL(/\/change-password$/);
    await expect(page.getByRole('heading', { name: 'Cambiar mi contraseña' })).toBeVisible();

    // Sign-out happens from the menu, which is where the button is, and **signing out is confirmed**
    // (2026-09-29).
    await page.goto('/');
    await abrirMenuSiEsCajon(page);
    await page.getByRole('button', { name: 'Salir' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Salir' }).click();
    await expect(page).toHaveURL(/\/login$/);
    expect(await tokenGuardado(page)).toBeNull();

    // Returning to the root, without a session, the guard sends to the login screen again.
    await page.goto('/');
    await expect(page).toHaveURL(/\/login$/);
  });

  test('a wrong password does not get you in and it says why', async ({ page }) => {
    await entrar(page, FABRICA.email, 'esta-no-es-la-contraseña', false);

    // The message is the translated one, not the backend key.
    await expect(page.getByText('El correo o la contraseña no son correctos.')).toBeVisible();
    await expect(page).toHaveURL(/\/login$/);
    expect(await tokenGuardado(page)).toBeNull();
  });

  test('without a session the password change cannot be reached', async ({ page }) => {
    await page.goto('/change-password');
    await expect(page).toHaveURL(/\/login$/);
  });

  test('the «he olvidado mi contraseña» notice does not say whether the account exists', async ({ page }) => {
    await page.goto('/forgot-password');
    await page.getByLabel('Correo electrónico').fill('quien-sea@demo.com');
    await page.getByRole('button', { name: 'Mandar el enlace' }).click();

    await expect(page.getByText('Si esa dirección tiene cuenta, te ha llegado un enlace.')).toBeVisible();
  });

  test('the greeting depends on the account, not on the browser', async ({ page }) => {
    // Any account does not get in if it does not exist: what is checked here is that the error is
    // the same as with a wrong password, without saying whether the account exists.
    const cuenta = cuentaDePrueba();
    await entrar(page, cuenta.email, 'una-contraseña-larga', false);

    await expect(page.getByText('El correo o la contraseña no son correctos.')).toBeVisible();
  });
});
