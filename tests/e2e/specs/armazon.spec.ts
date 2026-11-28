import { expect, test, type TestInfo } from '@playwright/test';

import { cuentaDePrueba, entrar, esperarEnlaceDelCorreo, FABRICA, vaciarBuzon } from '../ayudas';

/**
 * The shell: the sidebar and what is inside it.
 *
 * It is tested **with the session in place**, which is when the shell exists: without a session, the
 * session screens go full screen and there is no menu.
 */
/**
 * Some shell things only make sense in one place: the menu **collapses on PC** and on mobile **is a
 * drawer** that has to be opened. Each test says where it runs, instead of assuming the browser is
 * large.
 */
const esPc = (info: TestInfo) => info.project.name === 'pc';

/**
 * On mobile the menu is a drawer: to look at what is inside it has to be opened, as a person would.
 */
async function abrirCajonSiHaceFalta(page: import('@playwright/test').Page, info: TestInfo) {
  if (!esPc(info)) {
    await page.getByRole('button', { name: 'Abrir el menú' }).click();
  }
}

test.describe('The shell', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se puede entrar');
    await entrar(page, FABRICA.email, FABRICA.password);
    // The Dashboard is the Administrator's current home.
    await expect(page).toHaveURL(/\/dashboard$/);
  });

  test('the menu has its three zones, with the logo at the top and the controls at the bottom', async ({
    page,
    request,
  }, info) => {
    await abrirCajonSiHaceFalta(page, info);
    const menu = page.locator('aside');

    // Just wide enough for the module names: 13 rem.
    const caja = await menu.boundingBox();
    expect(Math.round(caja?.width ?? 0)).toBe(208);

    // Zone 1: the product, with the installation's logo and **its name**. The name is not written
    // here: it is read from the installation, because it is configurable and the test does not have
    // to know what it is called today (docs/modules/settings.md).
    await expect(menu.locator('app-logo img')).toBeVisible();

    const marca = (await (await request.get('/api/settings/brand')).json()) as { name: string };
    await expect(menu.getByText(marca.name)).toBeVisible();

    // Zone 2: the options, with their labeled navigation. **«Nuevo ticket» is no longer there**
    // (owner's decision, 2026-09-26): it was confused with a module and lives in the inbox button.
    const opciones = menu.getByRole('navigation', { name: 'Opciones' });
    await expect(opciones).toBeVisible();
    await expect(opciones.getByRole('link', { name: 'Nuevo ticket' })).toHaveCount(0);

    // Zone 3: the personal controls. The language is no longer here: it is global and an
    // Administrator changes it in Configuración.
    await expect(menu.getByText('Administrador').first()).toBeVisible();
    await expect(menu.getByLabel('Tema')).toBeVisible();
    await expect(menu.getByLabel('Cambiar idioma')).toHaveCount(0);
    await expect(menu.getByRole('button', { name: 'Salir' })).toBeVisible();
  });

  test('the menu does not offer a personal language', async ({ page }, info) => {
    await abrirCajonSiHaceFalta(page, info);
    const menu = page.locator('aside');
    await expect(menu.getByLabel('Tema')).toBeVisible();
    await expect(menu.getByLabel('Cambiar idioma')).toHaveCount(0);
  });

  test('the menu collapses to icons and remembers it', async ({ page }, info) => {
    if (!esPc(info)) {
      await expect(page.getByRole('button', { name: 'Abrir el menú' })).toBeVisible();
      await expect(page.locator('aside')).not.toBeInViewport();
      return;
    }

    const menu = page.locator('aside');

    // **The width before collapsing**, which is what is checked at the end to come back. It is
    // measured instead of asking for the class: the exact width is a design decision that changes
    // —it was 16 rem and is 15—, and a test that says `w-64` breaks every time someone adjusts it.
    const anchoDesplegado = await menu.evaluate((nodo) => nodo.getBoundingClientRect().width);
    expect(anchoDesplegado).toBeGreaterThan(200);

    // **The names are exact**: «Desplegar el menú» contains «plegar el menú», so without `exact` the
    // expand button locator also finds the collapse one, and the resulting error —«resolved to 2
    // elements»— talks about something else.
    await menu.getByRole('button', { name: 'Plegar el menú', exact: true }).click();

    // Collapsed: without the product name in view, but with the options (as icons) and the text link
    // for those who cannot see the screen.
    await expect(menu.getByRole('link', { name: 'Configuración' })).toBeAttached();

    // **It waits for the collapse to be applied**, not just for the click: the width is decided by
    // Angular when it repaints, and measuring before it repaints is measuring the previous menu.
    await expect(menu).toHaveClass(/w-14/);
    const anchoPlegado = await menu.evaluate((nodo) => nodo.getBoundingClientRect().width);

    await page.reload();
    const trasRecargar = page.locator('aside');
    await expect(trasRecargar).toHaveClass(/w-14/);
    const anchoTrasRecargar = await trasRecargar.evaluate((nodo) => nodo.getBoundingClientRect().width);
    expect(anchoTrasRecargar).toBe(anchoPlegado);
    expect(anchoPlegado).toBeLessThan(100);

    // And it expands again, from the header button (collapsed there are two: the header one and the
    // bottom one, and both expand, but the header one is the one seen first).
    await trasRecargar.getByRole('button', { name: 'Desplegar el menú', exact: true }).first().click();

    // **And it is the previous menu again**: the same width it started with, measured.
    await expect
      .poll(async () => (await trasRecargar.boundingBox())?.width, {
        message: 'el menú no volvió a su ancho',
      })
      .toBe(anchoDesplegado);
    await expect(trasRecargar.getByRole('button', { name: 'Plegar el menú', exact: true })).toBeVisible();
  });

  test('the Administrator has no duplicate inbox', async ({ page }, info) => {
    await abrirCajonSiHaceFalta(page, info);
    const menu = page.locator('aside');

    await expect(menu.getByRole('link', { name: 'Bandeja' })).toHaveCount(0);
    await expect(menu.getByRole('link', { name: 'Tickets', exact: true })).toBeVisible();

    // The old route does not leave a hidden screen: it redirects to the single list.
    await page.goto('/my-tickets');
    await expect(page).toHaveURL(/\/tickets$/);
    await expect(page.getByRole('heading', { name: 'Tickets', exact: true })).toBeVisible();
  });

  test('the Dashboard uses the freed width and does not overflow', async ({ page }, info) => {
    if (info.project.name === 'pc') await page.setViewportSize({ width: 1554, height: 1000 });
    await page.goto('/dashboard');
    await expect(page.getByRole('heading', { name: 'Panel' })).toBeVisible();

    const medidas = await page.locator('app-dashboard-page main').evaluate((nodo) => {
      const estilo = getComputedStyle(nodo);
      return {
        ancho: nodo.getBoundingClientRect().width,
        paddingIzquierdo: estilo.paddingLeft,
        paddingDerecho: estilo.paddingRight,
        ventana: window.innerWidth,
        desborde: document.documentElement.scrollWidth - document.documentElement.clientWidth,
      };
    });

    // 16 px per side, not the 24 the screen had plus the shell's 40.
    expect(medidas.paddingIzquierdo).toBe('16px');
    expect(medidas.paddingDerecho).toBe('16px');
    expect(medidas.ancho).toBeGreaterThan(medidas.ventana * 0.7);
    expect(medidas.desborde).toBeLessThanOrEqual(1);

    const filtros = await page.locator('app-dashboard-page form label').evaluateAll((etiquetas) =>
      etiquetas.map((etiqueta) => {
        const control = etiqueta.querySelector('input, select')!;
        return {
          ancho: Math.round(control.getBoundingClientRect().width),
          izquierdaEtiqueta: Math.round(etiqueta.getBoundingClientRect().left),
          izquierdaControl: Math.round(control.getBoundingClientRect().left),
        };
      }),
    );

    // Dates and selects share exactly the same width and start where their label does; the 160 px
    // cap keeps the native date from growing wider than the other filters on wide screens.
    expect(new Set(filtros.map((filtro) => filtro.ancho)).size).toBe(1);
    for (const filtro of filtros) {
      expect(filtro.izquierdaControl).toBe(filtro.izquierdaEtiqueta);
    }
    if (info.project.name === 'pc') {
      expect(Math.max(...filtros.map((filtro) => filtro.ancho))).toBeLessThanOrEqual(160);
    }
  });

  test('the menu leads to Settings and marks where you are', async ({ page }, info) => {
    await abrirCajonSiHaceFalta(page, info);

    await page.getByRole('link', { name: 'Configuración' }).click();

    await expect(page).toHaveURL(/\/settings$/);
    await expect(page.getByRole('heading', { name: 'Configuración' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Configuración' })).toHaveClass(/bg-superficie-suave/);
  });

  test('it marks a single entry in each list and keeps the module for auxiliary screens', async ({
    page,
  }) => {
    const menu = page.locator('aside');
    const activa = menu.locator('nav a[aria-current="page"]');

    for (const [ruta, etiqueta] of [
      ['/dashboard', 'Panel'],
      ['/tickets', 'Tickets'],
      ['/tickets/categories', 'Clasificación'],
      ['/users', 'Usuarios'],
      ['/settings', 'Configuración'],
    ] as const) {
      await page.goto(ruta);
      await expect(activa).toHaveCount(1);
      await expect(activa).toHaveText(etiqueta);
      await expect(activa).toHaveClass(/bg-superficie-suave/);
    }

    await page.goto('/users/00000000-0000-0000-0000-000000000000');
    await expect(activa).toHaveCount(1);
    await expect(activa).toHaveText('Usuarios');

    await page.goto('/mail');
    await expect(activa).toHaveCount(1);
    await expect(activa).toHaveText('Configuración');
  });

  test('the sign-in screen has no menu', async ({ page }, info) => {
    await abrirCajonSiHaceFalta(page, info);

    // Signing out is confirmed in its window (owner's decision, 2026-09-29).
    await page.getByRole('button', { name: 'Salir' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Salir' }).click();

    await expect(page).toHaveURL(/\/login$/);
    await expect(page.locator('aside')).toHaveCount(0);
    await expect(page.locator('header')).toHaveCount(0);
  });

  test('on mobile the menu is a drawer: it opens, is visible and closes', async ({ page }, info) => {
    if (esPc(info)) {
      await expect(page.locator('aside')).toBeInViewport();
      await expect(page.getByRole('banner')).toHaveCount(0);
      return;
    }

    // The top strip only exists on small screens.
    const tira = page.getByRole('banner');
    await expect(tira).toBeVisible();

    const menu = page.locator('aside');
    await expect(menu).not.toBeInViewport();

    await page.getByRole('button', { name: 'Abrir el menú' }).click();
    await expect(menu).toBeInViewport();
    await expect(menu.getByRole('link', { name: 'Configuración' })).toBeVisible();

    await menu.getByRole('button', { name: 'Cerrar el menú' }).click();
    await expect(menu).not.toBeInViewport();
  });
});

/**
 * Permissions, which decide what each role sees: the menu does not show what cannot be done, and the
 * backend rejects it even if someone types the address by hand.
 */
test.describe('The menu, by role', () => {
  test('a user does not see Settings, and typing the address by hand is refused', async ({
    page,
    request,
  }, info) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se puede dar de alta nada');

    await vaciarBuzon(request);

    const admin = await request.post('/api/auth/login', {
      data: { email: FABRICA.email, password: FABRICA.password },
    });
    const { token } = (await admin.json()) as { token: string };

    // A user account, created and activated as in real life: through the email.
    const cuenta = cuentaDePrueba();
    const alta = await request.post('/api/users', {
      headers: { Authorization: `Bearer ${token}` },
      data: { ...cuenta, role: 'user', origin: 'local' },
    });
    expect(alta.status(), await alta.text()).toBe(201);

    const enlace = await esperarEnlaceDelCorreo(
      request,
      cuenta.email,
      'Establece tu contraseña de Catalina Support',
    );
    await request.post('/api/auth/password/reset', {
      data: { token: enlace.split('#token=')[1], password: 'una-contraseña-larga' },
    });

    await entrar(page, cuenta.email, 'una-contraseña-larga');
    // A user lands in **their tickets**: the provisional home disappeared with the product screens,
    // which was what was missing.
    await expect(page).toHaveURL(/\/my-tickets$/);
    await abrirCajonSiHaceFalta(page, info);

    // The menu does not show them what they cannot do…
    await expect(page.locator('aside').getByRole('link', { name: 'Configuración' })).toHaveCount(0);
    // …and shows their role, not someone else's.
    await expect(page.locator('aside').getByText('Usuario')).toBeVisible();

    // And if they type the address by hand, the guard takes them to «sin permiso».
    await page.goto('/settings');
    await expect(page).toHaveURL(/\/forbidden$/);
    await expect(page.getByRole('heading', { name: 'No puedes ver esta pantalla' })).toBeVisible();
  });
});
