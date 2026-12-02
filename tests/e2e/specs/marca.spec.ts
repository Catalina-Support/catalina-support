import { expect, test, type APIRequestContext, type Page } from '@playwright/test';

import { abrirMenuSiEsCajon, entrar, FABRICA } from '../ayudas';

/**
 * The installation's brand: the logo.
 *
 * It is tested **in the browser and with the real API**: a custom logo is uploaded, the login screen
 * is checked to really show it —that the image loads, not only that there is an `<img>`—, and it is
 * returned to the factory one. Leaving the installation as it was is part of the test.
 */
test.describe('The brand', () => {
  /** Uploads a small logo through the API, as the Configuración screen would. */
  async function subirLogo(peticion: APIRequestContext, token: string, svg: string, variante: string) {
    const respuesta = await peticion.post(`/api/settings/brand/logo?variant=${variante}`, {
      headers: { Authorization: `Bearer ${token}` },
      multipart: {
        logo: { name: 'logo.svg', mimeType: 'image/svg+xml', buffer: Buffer.from(svg) },
      },
    });

    expect(respuesta.ok(), await respuesta.text()).toBeTruthy();
  }

  /** Removes a variant's custom logo. */
  async function quitarLogo(peticion: APIRequestContext, token: string, variante: string) {
    const respuesta = await peticion.delete(`/api/settings/brand/logo?variant=${variante}`, {
      headers: { Authorization: `Bearer ${token}` },
    });

    expect(respuesta.ok(), await respuesta.text()).toBeTruthy();
  }

  async function entrarComoAdmin(peticion: APIRequestContext): Promise<string> {
    const respuesta = await peticion.post('/api/auth/login', {
      data: { email: FABRICA.email, password: FABRICA.password },
    });
    expect(respuesta.ok(), 'No se pudo entrar como administrador').toBeTruthy();

    const { token } = (await respuesta.json()) as { token: string };
    return token;
  }

  /** Waits for the logo image to be loaded and returns what the browser sees. */
  async function logoPintado(page: Page) {
    const imagen = page.locator('app-logo img');
    await expect(imagen).toBeVisible();
    await expect
      .poll(() => imagen.evaluate((nodo) => (nodo as HTMLImageElement).naturalWidth))
      .toBeGreaterThan(0);

    return imagen.evaluate((nodo) => {
      const img = nodo as HTMLImageElement;
      const marco = img.parentElement!;
      return {
        src: img.getAttribute('src') ?? '',
        ancho: img.naturalWidth,
        alto: img.naturalHeight,
        // The box measures 128 px on mobile and 160 from tablet up, and the image goes inside with
        // its padding (docs/interface-and-experience.md, section 6.4).
        altoDelRecuadro: marco.getBoundingClientRect().height,
        altoEnPantalla: img.getBoundingClientRect().height,
        marcoConBorde: getComputedStyle(marco).borderTopWidth,
      };
    });
  }

  test('the theme selector does not show the word «Tema», but still has it', async ({ page }) => {
    await page.goto('/login');

    // The label **is still on the page** —it is the control's accessible name—, but it is not
    // visible: it is checked that it takes up what hidden text takes up, not that it does not exist.
    const etiqueta = page.locator('label[for="tema"]');
    await expect(etiqueta).toHaveCount(1);
    await expect(etiqueta).toHaveClass(/sr-only/);

    const ancho = await etiqueta.evaluate((nodo) => nodo.getBoundingClientRect().width);
    expect(ancho, 'la etiqueta del tema no debería verse').toBeLessThanOrEqual(2);

    // And the control still has a name: someone using a screen reader knows what it belongs to.
    await expect(page.getByLabel('Tema')).toBeVisible();
  });

  /**
   * **The system version** (owner's decision, 2026-09-25): it is read in the sidebar's sign-out row,
   * right-aligned, and **also in the login screen footer**, which is where it helps to say which
   * version is being looked at when reporting a bug.
   *
   * It is checked against what the API says, not against a number written in the test: **the day a
   * version is closed, this still works** without touching the case.
   */
  test('the system version is shown on the sign-in screen and in the menu', async ({ page, request }, info) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se puede entrar al menú');

    const marca = (await (await request.get('/api/settings/brand')).json()) as {
      version?: string;
      license?: string;
      sourceUrl?: string;
      development?: boolean;
    };
    expect(marca.version, 'la marca pública tiene que decir la versión').toBeTruthy();
    expect(marca.license).toBe('AGPL-3.0-only');
    expect(marca.sourceUrl).toMatch(/^https:\/\//);
    const esperada = `v${marca.version}${marca.development ? ' · dev' : ''}`;

    // In the login screen footer, before signing in.
    await page.goto('/login');
    const enLaEntrada = page.getByText(esperada, { exact: true });
    await expect(enLaEntrada).toBeVisible();

    // The version is a text; the separate link identifies the source and the license.
    await expect(page.getByRole('link', { name: esperada })).toHaveCount(0);
    const fuenteEnEntrada = page.getByRole('link', { name: /Código fuente y licencia/ });
    await expect(fuenteEnEntrada).toHaveAttribute('href', marca.sourceUrl!);
    await expect(fuenteEnEntrada).toContainText('AGPL-3.0-only');

    // In the sidebar, in the sign-out row. On mobile the menu is a drawer and has to be opened, which
    // is how a person would do it.
    await entrar(page, FABRICA.email, FABRICA.password);
    await abrirMenuSiEsCajon(page);

    const enElMenu = page.getByText(esperada, { exact: true });
    await expect(enElMenu).toBeVisible();
    // The link is kept on the login screen, but is not repeated in the sidebar.
    await expect(page.getByRole('link', { name: /Código fuente y licencia/ })).toHaveCount(0);

    // **Right-aligned**: it starts further right than the sign-out button, and ends inside the menu.
    // That is what distinguishes it from one more control.
    const salir = await page.getByRole('button', { name: 'Salir' }).boundingBox();
    const version = await enElMenu.boundingBox();
    const menu = await page.locator('aside').boundingBox();

    expect(version!.x).toBeGreaterThan(salir!.x + salir!.width - 1);
    expect(version!.x + version!.width).toBeLessThanOrEqual(menu!.x + menu!.width);

    // And it reads: it cannot use the muted color so faint that it is not seen.
    const color = await enElMenu.evaluate((nodo) => getComputedStyle(nodo).color);
    const fondo = await page.locator('aside').evaluate((nodo) => getComputedStyle(nodo).backgroundColor);
    expect(color).not.toBe(fondo);

    // **Collapsed it is not shown**: a loose number next to an icon says nothing. Only on PC, which
    // is where the menu collapses: on mobile it is a drawer and there is nothing to collapse.
    if (info.project.name === 'pc') {
      await page.getByRole('button', { name: 'Plegar el menú' }).click();
      await expect(enElMenu).toHaveCount(0);
    }
  });

  /**
   * **The two factory logos, one per theme** (owner's decision, 2026-09-25): a logo made for a light
   * background does not read on a dark one, so the application brings both and shows the right one.
   * It is checked **by changing the theme and looking at which file really loads**: if the dark
   * theme's factory logo did not exist, `naturalWidth` would be 0.
   */
  test('the factory logo changes with the theme', async ({ page, request }) => {
    // Without a custom logo: if the installation had one, neither factory logo would be seen. The
    // one in both slots is removed and **left as it was** at the end.
    if (FABRICA.password) {
      const token = await entrarComoAdmin(request);
      await quitarLogo(request, token, 'light');
      await quitarLogo(request, token, 'dark');
    }

    await page.goto('/login');

    // With a light theme, the light factory one, really loaded.
    await page.getByLabel('Tema').selectOption({ label: 'Claro' });
    const claro = await logoPintado(page);
    expect(claro.src).toContain('logo-catalina-support-light');
    expect(claro.ancho, 'el logo de fábrica claro tiene que cargar').toBeGreaterThan(0);

    // And with a dark one, the other.
    await page.getByLabel('Tema').selectOption({ label: 'Oscuro' });
    const oscuro = await logoPintado(page);
    expect(oscuro.src).toContain('logo-catalina-support-dark');
    expect(oscuro.ancho, 'el logo de fábrica oscuro tiene que cargar').toBeGreaterThan(0);

    // They are two different files, not the same one under another name.
    expect(oscuro.src).not.toBe(claro.src);
  });

  test('the sign-in screen shows the logo large and without a frame', async ({ page }) => {
    await page.goto('/login');

    const logo = await logoPintado(page);

    // The image really loaded: if the file returned 404, `naturalWidth` would be 0.
    expect(logo.ancho).toBeGreaterThan(0);
    // Large enough —it is the first thing seen— and without exceeding the space.
    expect(logo.altoDelRecuadro).toBeGreaterThanOrEqual(128);
    expect(logo.altoDelRecuadro).toBeLessThanOrEqual(256);
    expect(logo.altoEnPantalla).toBeGreaterThanOrEqual(100);
    // The login screen shows it without the theme frame.
    expect(logo.marcoConBorde).toBe('0px');
  });

  test('a custom logo replaces the factory one, and removing it brings it back', async ({ page, request }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se puede probar la subida');

    const token = await entrarComoAdmin(request);
    // The variant is `claro` or `oscuro`: the application sets the file name.
    const propio = 'light';

    try {
      await quitarLogo(request, token, propio);

      // Without a custom logo: the factory one, which comes with the application.
      await page.goto('/login');
      const deFabrica = await logoPintado(page);
      expect(deFabrica.src).toContain('logo-catalina-support');

      // A custom one is uploaded: the screen shows it without reloading the installation.
      await subirLogo(
        request,
        token,
        '<svg xmlns="http://www.w3.org/2000/svg" width="200" height="80"><rect width="200" height="80" fill="#6a3fb0"/></svg>',
        propio,
      );

      await page.reload();
      const subido = await logoPintado(page);
      expect(subido.src).toContain('/api/settings/brand/logo');
      expect(subido.src).toContain('theme=light');
      // And the version stamp: it is what keeps the browser from still showing the old one.
      expect(subido.src).toContain('v=');
      // The measurements of the SVG that was uploaded.
      expect(subido.ancho).toBe(200);
      expect(subido.alto).toBe(80);
    } finally {
      // The installation is left as it was: the test cannot leave its logo in place.
      await quitarLogo(request, token, propio);
    }

    await page.reload();
    const devuelta = await logoPintado(page);
    expect(devuelta.src).toContain('logo-catalina-support');
  });

  test('the institutional color of the installation is applied to both factory themes', async ({
    page,
    request,
  }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se puede probar el color');

    const token = await entrarComoAdmin(request);
    const leerConfiguracion = await request.get('/api/settings', {
      headers: { Authorization: `Bearer ${token}` },
    });
    const original = (await leerConfiguracion.json()) as Record<string, string>;

    try {
      // A color that does not read by itself on white: the backend has to darken it for the light
      // theme and leave it as is for the dark one.
      const cambio = await request.put('/api/settings', {
        headers: { Authorization: `Bearer ${token}` },
        data: { ...original, primaryColor: '#ffff00' },
      });
      expect(cambio.ok(), await cambio.text()).toBeTruthy();

      await page.goto('/login');
      const claro = await page.evaluate(() =>
        getComputedStyle(document.documentElement).getPropertyValue('--institucional-claro').trim(),
      );
      const oscuro = await page.evaluate(() =>
        getComputedStyle(document.documentElement).getPropertyValue('--institucional-oscuro').trim(),
      );

      expect(claro, 'el color del tema claro debería haberse oscurecido').not.toBe('#ffff00');
      expect(oscuro).toBe('#ffff00');

      // And it still reads: the button text over its color.
      const boton = await page.locator('button[type="submit"]').evaluate((nodo) => {
        const estilo = getComputedStyle(nodo);
        return { color: estilo.color, fondo: estilo.backgroundColor };
      });
      expect(boton.color).not.toBe(boton.fondo);
    } finally {
      await request.put('/api/settings', {
        headers: { Authorization: `Bearer ${token}` },
        data: { ...original, primaryColor: original['primaryColor'] },
      });
    }
  });
});
