import { expect, test } from '@playwright/test';

/**
 * The most basic case of all: the application opens.
 *
 * It exists because a frontend that does not start passes every unit test and is useless: this looks
 * at what a person sees in the browser, including **console errors**, which are what reveal a startup
 * failure that is not visible on screen.
 */
test.describe('The application opens', () => {
  test('the root leads to the sign-in screen and the form is visible', async ({ page }) => {
    const errores: string[] = [];
    page.on('console', (mensaje) => {
      if (mensaje.type() === 'error') {
        errores.push(mensaje.text());
      }
    });
    page.on('pageerror', (error) => errores.push(error.message));

    await page.goto('/');

    // Without a session, the root has to end on the login screen.
    await expect(page).toHaveURL(/\/login$/);

    // And the screen has to be painted, not blank: title, both fields and the button.
    await expect(page.getByRole('heading', { name: 'Entrar' })).toBeVisible();
    await expect(page.getByLabel('Correo electrónico')).toBeVisible();
    await expect(page.getByLabel('Contraseña')).toBeVisible();
    // The name is exact: the login screen has «Entrar» and, if the installation has it, «Entrar con
    // Keycloak», and without `exact` the locator finds both.
    await expect(page.getByRole('button', { name: 'Entrar', exact: true })).toBeVisible();

    expect(errores, `La consola del navegador tiene errores:\n${errores.join('\n')}`).toEqual([]);
  });

  test('no screen repeats an id', async ({ page }) => {
    // A repeated `id` leaves the label pointing at the wrong element and the field without an
    // accessible name: it shows in the browser and not in unit tests (it happened with `app-field`).
    for (const ruta of ['/login', '/forgot-password', '/set-password', '/forbidden']) {
      await page.goto(ruta);
      await page.waitForLoadState('networkidle');

      const repetidos = await page.evaluate(() => {
        const cuenta = new Map<string, number>();
        for (const elemento of document.querySelectorAll('[id]')) {
          const id = elemento.id;
          cuenta.set(id, (cuenta.get(id) ?? 0) + 1);
        }
        return [...cuenta.entries()].filter(([, cuantos]) => cuantos > 1).map(([id]) => id);
      });

      expect(repetidos, `En ${ruta} hay ids repetidos: ${repetidos.join(', ')}`).toEqual([]);
    }
  });

  test('the fields have accessible names and can be used with the keyboard', async ({ page }) => {
    await page.goto('/login');

    // It is what makes a screen reader say what is being typed.
    await expect(page.getByLabel('Correo electrónico')).toBeVisible();
    await expect(page.getByLabel('Contraseña')).toBeVisible();

    // And they are reached with the Tab key, without touching the mouse.
    await page.keyboard.press('Tab');
    await expect(page.getByLabel('Correo electrónico')).toBeFocused();
  });

  test('the CSS arrives and is really applied', async ({ page }) => {
    // This is the check that was missing: the page can have all the text, fields and buttons in
    // place and still **come out without styles**, because the CSS does not arrive. It happened: the
    // development server had been up for a day and served the Tailwind sheet without any generated
    // utility. Structure tests do not see it; looking at the color does.
    const fallos: string[] = [];
    page.on('requestfailed', (peticion) => fallos.push(peticion.url()));

    await page.goto('/login');

    const aspecto = await page.evaluate(() => {
      const boton = document.querySelector('button[type="submit"]');
      const campo = document.querySelector('input[type="email"]');
      const fondo = getComputedStyle(document.body).backgroundColor;

      return {
        colorBoton: boton ? getComputedStyle(boton).backgroundColor : 'sin botón',
        bordeCampo: campo ? getComputedStyle(campo).borderTopWidth : 'sin campo',
        fondoPagina: fondo,
        hojas: document.styleSheets.length,
        // If Tailwind generated no utilities, no rule mentions one of the classes we use.
        tieneUtilidades: [...document.styleSheets].some((hoja) => {
          try {
            return [...hoja.cssRules].some((regla) => regla.cssText.includes('.min-h-dvh'));
          } catch {
            return false;
          }
        }),
      };
    });

    expect(fallos, `Hay peticiones que fallaron: ${fallos.join(', ')}`).toEqual([]);
    expect(aspecto.hojas, 'No se cargó ninguna hoja de estilos').toBeGreaterThan(0);
    expect(aspecto.tieneUtilidades, 'Tailwind no generó ninguna utilidad: la hoja llega sin clases').toBe(true);

    // And it shows in what is seen: the button has color and the field has a border.
    expect(aspecto.colorBoton).not.toBe('rgba(0, 0, 0, 0)');
    expect(aspecto.colorBoton).not.toBe('transparent');
    expect(aspecto.bordeCampo).not.toBe('0px');
    expect(aspecto.fondoPagina).not.toBe('rgba(0, 0, 0, 0)');
  });

  test('the startup language is the global one even if the browser changes', async ({ browser }) => {
    for (const locale of ['es-CO', 'en-GB', 'fr-FR']) {
      const context = await browser.newContext({ locale });
      const pagina = await context.newPage();
      await pagina.goto('/login');
      await expect(pagina.getByRole('heading', { name: 'Entrar' })).toBeVisible();
      await context.close();
    }
  });

  test('the sign-in screen does not offer a personal language selector', async ({ page }) => {
    await page.goto('/login');
    await expect(page.getByRole('heading', { name: 'Entrar' })).toBeVisible();
    await expect(page.getByLabel('Cambiar idioma')).toHaveCount(0);
  });

  test('it shows the forgot-password and set-password screens', async ({ page }) => {
    await page.goto('/forgot-password');
    await expect(page.getByRole('heading', { name: 'Recuperar la contraseña' })).toBeVisible();

    await page.goto('/set-password');
    await expect(page.getByRole('heading', { name: 'Establece tu contraseña' })).toBeVisible();
  });

  test('inner screens ask you to sign in: without a session you cannot get in', async ({ page }) => {
    // «Sin permiso» is an inner screen: without a session nobody's role is known, so what is due is
    // asking to sign in. With a session and no permission it is tested by `armazon.spec.ts`.
    for (const ruta of ['/forbidden', '/settings', '/change-password']) {
      await page.goto(ruta);
      await expect(page, `Desde ${ruta} debería pedir entrar`).toHaveURL(/\/login$/);
    }
  });
});
