import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

import {
  ASUNTO_DEL_ALTA,
  CONTRASENA_DE_PRUEBA,
  abrirMenuSiEsCajon,
  crearCuentaLista,
  entrar,
  entrarComo,
  esperarEnlaceDelCorreo,
  FABRICA,
  salir,
  tokenDe,
  tokenDeFabrica,
} from '../ayudas';

/**
 * The user screens: the list, the record and the profile
 * (`docs/interface-and-experience.md`, section 3.6).
 *
 * They are complete journeys: an account is really signed up, the email is read from the test mailbox
 * and the person signs in with the password they set from their link. Nothing is taken for granted
 * behind the scenes, which is what makes this layer find what unit tests do not see.
 */

/**
 * An account's row: on PC it is a table row and on mobile a card.
 *
 * **It is looked up by email and not by position**: the list is paginated and filtered, so the row
 * number says nothing.
 */
function filaDe(page: Page, email: string) {
  return page.locator('li, tr').filter({ hasText: email }).first();
}

test.describe('The user list', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se puede entrar');

    await entrar(page, FABRICA.email, FABRICA.password);
    await page.goto('/users');
    await expect(page).toHaveURL(/\/users$/);
  });

  test('the list shows the accounts, with their filters in view and nothing hidden', async ({
    page,
    request,
  }) => {
    const ana = await crearCuentaLista(request);

    await page.goto('/users');
    await expect(page.getByRole('heading', { name: 'Usuarios' })).toBeVisible();

    // The filters are chips in view, not a form hidden behind a button.
    await expect(page.getByRole('group', { name: 'Rol' })).toBeVisible();
    await expect(page.getByRole('group', { name: 'Origen' })).toBeVisible();
    await expect(page.getByRole('group', { name: 'Estado' })).toBeVisible();

    // The search narrows by email, and the account is there, with its role, origin and state written:
    // never only a color.
    await page.getByLabel('Buscar por nombre o correo').fill(ana.email);

    const fila = filaDe(page, ana.email);
    await expect(fila).toBeVisible();
    await expect(fila).toContainText('Usuario');
    await expect(fila).toContainText('Local');
    await expect(fila).toContainText('Activa');

    // And a search that finds nothing says so, with the way out at hand.
    await page.getByLabel('Buscar por nombre o correo').fill('no-existe-esta-cuenta');
    await expect(page.getByText('No hay ninguna cuenta que coincida con esos filtros.')).toBeVisible();

    // Removing the filters leaves them as they were: the chips go back to «Todos» and the search
    // empties. **It is not checked that the account is visible**: in development there are accounts
    // from many runs —deletion does not exist— and a freshly created one may fall on the next page.
    // What is tested here is the filter, so it searches again.
    await page.getByRole('button', { name: 'Quitar los filtros' }).first().click();
    await expect(
      page.getByRole('group', { name: 'Estado' }).getByRole('button', { name: 'Todos' }),
    ).toHaveAttribute('aria-pressed', 'true');
    await expect(page.getByLabel('Buscar por nombre o correo')).toHaveValue('');

    await page.getByLabel('Buscar por nombre o correo').fill(ana.email);
    await expect(filaDe(page, ana.email)).toBeVisible();

    // The state filter hides it when deactivated ones are requested, which is what makes the filter
    // useful: looking only at what is switched off.
    await page.getByRole('group', { name: 'Estado' }).getByRole('button', { name: 'Desactivadas' }).click();
    await expect(filaDe(page, ana.email)).toHaveCount(0);

    await page.getByRole('group', { name: 'Estado' }).getByRole('button', { name: 'Activas' }).click();
    await expect(filaDe(page, ana.email)).toBeVisible();
  });

  test('it separates the operational role from the administrative capability', async ({ page, request }) => {
    const desarrolloAdmin = await crearCuentaLista(request, {
      role: 'development',
      isAdmin: true,
    });
    await page.getByLabel('Buscar por nombre o correo').fill(desarrolloAdmin.email);

    const fila = filaDe(page, desarrolloAdmin.email);
    const papel = fila.locator('[data-user-role]');
    const insignia = papel.locator('[data-admin-badge]');

    await expect(fila).toBeVisible();
    await expect(papel).toContainText('Desarrollo');
    await expect(insignia).toHaveText('Administrador');
    await expect(papel).toHaveCSS('flex-direction', 'column');
    await expect(papel).toHaveCSS('align-items', 'flex-start');
  });

  test('sign-up from the screen creates the account, sends the link and the person signs in', async ({
    page,
    request,
  }) => {
    await page.getByRole('button', { name: 'Nueva cuenta' }).click();

    const alta = page.getByRole('dialog');
    await expect(alta).toBeVisible();

    const marca = Date.now().toString(36);
    const correo = `e2e-alta-${marca}@demo.com`;

    await alta.getByLabel('Nombre').fill('Marta');
    await alta.getByLabel('Apellidos').fill('Ruiz');
    await alta.getByLabel('Correo electrónico').fill(correo);
    // The role is chosen in the sign-up: it is what an Administrator assigns.
    await alta.getByLabel('Rol').selectOption('support');
    await alta.getByRole('button', { name: 'Crear la cuenta' }).click();

    // The dialog closes and what happened is reported.
    await expect(alta).toBeHidden();
    await expect(page.getByText('Cuenta creada. Se le ha mandado el enlace')).toBeVisible();

    // The account is in the list: it is searched by its email, which is what whoever just signed it
    // up would do (and that way the test does not depend on which page it fell on by last-name order).
    await page.getByLabel('Buscar por nombre o correo').fill(correo);
    await expect(filaDe(page, correo)).toContainText('Soporte técnico');

    // The link really arrived at the test mailbox: it is not taken for granted.
    const enlace = await esperarEnlaceDelCorreo(request, correo, ASUNTO_DEL_ALTA);

    // And with it, the new person signs in: it is the whole journey, from sign-up to first sign-in.
    await request.post('/api/auth/password/reset', {
      data: { token: enlace.split('#token=')[1], password: CONTRASENA_DE_PRUEBA },
    });

    await entrarComo(page, correo);
    // The Dashboard is the current home for operational accounts.
    await expect(page).toHaveURL(/\/dashboard$/);
  });

  test('deactivating asks first, keeps the person out, and reactivating brings them back', async ({
    page,
    request,
  }) => {
    const ana = await crearCuentaLista(request);
    const token = await tokenDeFabrica(request);

    // It is searched by its email before looking at the row: in development there are accounts from
    // many runs —deletion does not exist— and a freshly created one may fall on the next page.
    await page.goto('/users');
    await page.getByLabel('Buscar por nombre o correo').fill(ana.email);
    await filaDe(page, ana.email).getByRole('link', { name: 'Abrir la ficha' }).click();

    // The record is the requested account's, and only an Administrator can reach it.
    await expect(page).toHaveURL(new RegExp(`/users/${ana.id}$`));
    await expect(page.getByRole('heading', { name: 'Prueba Automática' })).toBeVisible();

    // Deactivating **is not a single click**: first it says what is going to happen.
    await page.getByRole('button', { name: 'Desactivar' }).click();
    await expect(page.getByText('¿Desactivar esta cuenta?')).toBeVisible();
    await page.getByRole('button', { name: 'Sí, desactivar' }).click();

    await expect(page.getByText('Cuenta desactivada. Ya no puede entrar.')).toBeVisible();
    await expect(page.getByText('Desactivada').first()).toBeVisible();

    // And they are really out: the account exists and the password is right, and still they do not
    // get in.
    await salir(page);
    await entrar(page, ana.email, ana.password, false);
    await expect(page.getByText('Tu cuenta está desactivada')).toBeVisible();

    // Reactivating brings them back: it is done through the API, because the screen has already been
    // tested.
    const reactivar = await request.post(`/api/users/${ana.id}/activate`, {
      headers: { Authorization: `Bearer ${token}` },
    });
    expect(reactivar.status(), await reactivar.text()).toBe(200);

    await entrar(page, ana.email, ana.password);
    await expect(page).toHaveURL(/\/my-tickets$/);
  });
});

/**
 * What changes from one role to another: what each one sees and what the screen does **not** offer.
 */
test.describe('Users, by role', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se puede entrar');
  });

  test('Support without administrative capability cannot access user management', async ({
    page,
    request,
  }) => {
    const soporte = await crearCuentaLista(request, { role: 'support' });

    await entrarComo(page, soporte.email);
    await expect(page).toHaveURL(/\/dashboard$/);
    await abrirMenuSiEsCajon(page);
    await expect(page.getByRole('link', { name: 'Usuarios' })).toHaveCount(0);

    await page.goto('/users');
    await expect(page).toHaveURL(/\/forbidden$/);
    await expect(page.getByRole('heading', { name: 'No puedes ver esta pantalla' })).toBeVisible();
  });

  test('your own profile changes the name and does not allow touching the email', async ({
    page,
    request,
  }) => {
    const ana = await crearCuentaLista(request);

    await entrarComo(page, ana.email);
    // A user lands in their tickets.
    await expect(page).toHaveURL(/\/my-tickets$/);

    // The profile opens from your name, in the menu's controls area.
    await abrirMenuSiEsCajon(page);
    await page.getByRole('link', { name: 'Mi perfil' }).click();
    await expect(page).toHaveURL(/\/profile$/);
    await expect(page.getByRole('heading', { name: 'Mi perfil' })).toBeVisible();

    // The email and role are shown, but there is no field: they are an Administrator's decisions.
    await expect(page.getByText(ana.email)).toBeVisible();
    await expect(page.getByLabel('Correo electrónico')).toHaveCount(0);

    await page.getByLabel('Nombre').fill('Ana María');
    await page.getByRole('button', { name: 'Guardar' }).click();
    await expect(page.getByText('Tu perfil está guardado.')).toBeVisible();

    // The menu shows the new name without signing in again.
    await expect(page.locator('aside').getByText('Ana María')).toBeVisible();

    // The profile no longer offers a personal language: interface, AI and emails use the global one.
    await expect(page.getByLabel('Idioma de los correos')).toHaveCount(0);
  });

  test('nobody deactivates themselves, and the factory account has no profile', async ({
    page,
    request,
  }) => {
    const jefa = await crearCuentaLista(request, { role: 'support', isAdmin: true });

    await entrarComo(page, jefa.email);
    await expect(page).toHaveURL(/\/dashboard$/);

    // Their own record: it opens, and does **not** offer deactivating themselves (users.md, section 7).
    await page.goto(`/users/${jefa.id}`);
    await expect(page.getByRole('heading', { name: 'Prueba Automática' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Desactivar' })).toHaveCount(0);
    // What they can do: **change their own password** —the button is named by what it does since
    // 2026-09-29—, which leaves nobody out. And it appears because their account is **local**: on a
    // directory one it is not shown (the directory checks the password).
    await expect(page.getByRole('button', { name: 'Cambiar contraseña' })).toBeVisible();

    // The factory account is not in the table: its profile does not exist, and the screen is not
    // shown to it.
    await salir(page);
    await entrar(page, FABRICA.email, FABRICA.password);
    await page.goto('/profile');
    await expect(page).toHaveURL(/\/forbidden$/);

    // And in the menu its name leads nowhere: no profile is promised when there is none.
    await abrirMenuSiEsCajon(page);
    await expect(page.locator('aside').getByRole('link', { name: 'Mi perfil' })).toHaveCount(0);
  });

  test('sending the link asks first, and the confirmation comes out centered', async ({
    page,
    request,
  }, info) => {
    // **The account being looked at has a password**, so the link is the **recovery** one: the
    // current one will stop working. That is what has to be said before sending it (owner's decision,
    // 2026-09-28), and that is why it asks.
    //
    // Another account's record is seen by **the Administrator** (the distribution in section 8 of
    // `docs/users-and-permissions.md`), so here sign-in is with the factory account.
    const cuenta = await crearCuentaLista(request, { name: 'Usuario', lastName: 'Uno' });

    await entrar(page, FABRICA.email, FABRICA.password);
    await page.goto(`/users/${cuenta.id}`);
    await expect(page.getByRole("heading", { level: 1, name: "Usuario Uno" })).toBeVisible();

    // The record's is the first in the document; the modal's comes later, inside the window.
    const elDeLaFicha = page.getByRole('button', { name: 'Cambiar contraseña' }).first();

    await elDeLaFicha.click();

    const ventana = page.getByRole('dialog');
    await expect(ventana).toBeVisible();
    await expect(ventana).toContainText('contraseña nueva');

    // **And the window comes out centered**: the native `<dialog>` is centered with the browser
    // sheet's `margin: auto`, and Tailwind's preflight sets `margin: 0` on everything, so it came out
    // in the corner —measured: `x: 0, y: 0`—. It is measured here, which is where the owner saw it.
    if (info.project.name === 'pc') {
      const caja = (await ventana.boundingBox())!;
      const vista = page.viewportSize()!;
      const centroDeLaVentana = caja.x + caja.width / 2;
      const centroDeLaPantalla = vista.width / 2;

      expect(
        Math.abs(centroDeLaVentana - centroDeLaPantalla),
        'la ventana tiene que salir centrada en la pantalla',
      ).toBeLessThan(8);
    }

    // Cancelar sends nothing.
    await ventana.getByRole('button', { name: 'Cancelar' }).click();
    await expect(page.getByText('Enlace mandado otra vez')).toHaveCount(0);

    // And confirming does, with its warning that it expires.
    await elDeLaFicha.click();
    await ventana.getByRole('button', { name: 'Cambiar contraseña' }).click();
    await expect(page.getByText('Enlace mandado otra vez. Caduca en 24 horas.')).toBeVisible();
  });

});
