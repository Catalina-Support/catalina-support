import { expect, test, type Page } from '@playwright/test';

import {
  entrar,
  entrarComo,
  FABRICA,
  metodoDeEntrada,
  ponerElMetodo,
  respondeAlProbar,
  salir,
  tokenDeFabrica,
} from '../ayudas';

/**
 * Leaves the installation name at the factory one.
 *
 * **Starting from a known state is what makes a test that changes an installation setting
 * repeatable**: if another run was cut halfway with the name changed —or left it changed—, the field
 * would already have that value, the button would be disabled for having nothing to save, and the
 * test would fail for a reason that has nothing to do with what it tests.
 */
async function partirDelNombreDeFabrica(page: Page): Promise<void> {
  // **The name is exact**: the screen also has «Atributo del nombre» in the directory configuration,
  // and without `exact` the locator finds both.
  await page.getByLabel('Nombre', { exact: true }).fill('');

  const guardar = page.getByRole('button', { name: 'Guardar la instalación' });
  // The screen may take a moment to have the configuration; until then the button is disabled. It is
  // given margin so as not to confuse "loading" with "there is nothing to save".
  for (let intento = 0; intento < 10 && !(await guardar.isEnabled()); intento += 1) {
    await page.waitForTimeout(200);
  }
  if (!(await guardar.isEnabled())) {
    return;
  }

  // **It waits for the response, not only the toast**: a previous save's toast may still be visible
  // and make it look like this one already finished. That way the test does not continue with the old
  // name.
  const guardado = page.waitForResponse(
    (respuesta) =>
      respuesta.url().includes('/api/settings') && respuesta.request().method() === 'PUT',
  );
  await guardar.click();
  await guardado;
  await expect(page.getByText('La instalación se ha guardado.')).toBeVisible();
}

/**
 * The Configuración screen: the brand and the institutional color.
 *
 * It is tested **by using it**: a file is chosen in the field, uploaded, the preview is seen, it is
 * returned to the factory one and the color is changed with its preview. Leaving the installation as
 * it was is part of the test.
 */
test.describe('Settings', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!FABRICA.password, 'Falta ADMIN_PASSWORD: sin ella no se puede entrar');

    await entrar(page, FABRICA.email, FABRICA.password);
    await page.goto('/settings');
    await expect(page.getByRole('heading', { name: 'Configuración' })).toBeVisible();
  });

  test('it shows the name, the brand and the institutional color', async ({ page }) => {
    // The installation: the name, which is what is read throughout the application, and **the
    // language**, which goes with it since 2026-09-30.
    await expect(page.getByRole('heading', { name: 'La instalación' })).toBeVisible();
    await expect(page.getByLabel('Nombre', { exact: true })).toBeVisible();
    await expect(page.getByLabel('El idioma de la instalación')).toBeVisible();

    // The brand: the two slots, each with its labeled file field.
    await expect(page.getByRole('heading', { name: 'La marca' })).toBeVisible();
    await expect(page.getByText('Logo para los temas claros')).toBeVisible();
    await expect(page.getByText('Logo para los temas oscuros')).toBeVisible();
    await expect(page.getByLabel('Logo para los temas claros')).toHaveCount(1);
    await expect(page.getByLabel('Logo para los temas oscuros')).toHaveCount(1);
    await expect(page.getByLabel('Icono del sitio')).toHaveCount(1);

    // **The color goes inside the brand** since 2026-09-30: they are the same thing, the
    // institution's identity, and they were in two cards for no reason.
    await expect(page.getByLabel('Color', { exact: true })).toBeVisible();
    await expect(page.getByText('Vista previa')).toBeVisible();

    // And what does have its card, with its notice: the prefix and the distribution.
    await expect(page.getByRole('heading', { name: 'La numeración y el reparto' })).toBeVisible();
    await expect(page.getByLabel('Prefijo').first()).toBeVisible();
  });

  test('a logo is uploaded from the form and shown in the preview', async ({ page }) => {
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="240" height="120">
      <rect width="240" height="120" fill="#6a3fb0"/></svg>`;

    await page
      .getByLabel('Logo para los temas claros')
      .setInputFiles({ name: 'logo.svg', mimeType: 'image/svg+xml', buffer: Buffer.from(svg) });

    // Choosing the file saves it immediately. The slot is found **by its title**: the title is its
    // direct child, so its parent is the slot and not the card containing both.
    const huecoClaro = page
      .getByRole('heading', { name: 'Logo para los temas claros' })
      .locator('..');
    await expect(page.getByText('Logo subido. Ya se está usando.')).toBeVisible();

    // The light slot's preview shows what was just uploaded, for real.
    const previa = huecoClaro.locator('img');
    await expect
      .poll(() => previa.evaluate((nodo) => (nodo as HTMLImageElement).naturalWidth))
      .toBe(240);

    // And the logo also appears in the menu, without reloading anything.
    await expect
      .poll(() =>
        page
          .locator('aside app-logo img')
          .evaluate((nodo) => (nodo as HTMLImageElement).currentSrc.includes('/api/settings/brand/logo')),
      )
      .toBe(true);

    // It is returned to the factory one and it is checked that it really returns.
    await huecoClaro.getByRole('button', { name: 'Volver al de fábrica' }).click();
    await expect(page.getByText('Ese hueco ha vuelto al logo de fábrica.')).toBeVisible();
    await expect(page.getByText('Se está usando el logo de fábrica.').first()).toBeVisible();
  });

  test('the color has a preview before saving, and can be discarded', async ({ page }) => {
    const color = page.getByLabel('Color');

    // A pure yellow: it does not read on white, so the backend has to darken it.
    await color.evaluate((nodo) => {
      const entrada = nodo as HTMLInputElement;
      entrada.value = '#ffff00';
      entrada.dispatchEvent(new Event('input', { bubbles: true }));
    });

    // The preview says how it really ends up, already resolved: yellow does not read on white, so in
    // light themes it is darkened; and in dark ones it stays as is, which does read.
    const resumen = page.getByText(/En los temas claros queda/);
    await expect(resumen).toBeVisible();

    const texto = (await resumen.textContent()) ?? '';
    const claro = /claros queda: (#[0-9a-f]{6})/i.exec(texto)?.[1];
    const oscuro = /oscuros: (#[0-9a-f]{6})/i.exec(texto)?.[1];

    expect(claro, `El color de los temas claros debería haberse oscurecido (${texto})`).not.toBe('#ffff00');
    expect(oscuro).toBe('#ffff00');

    // And the save and discard buttons are only there when there is something to save.
    await expect(page.getByRole('button', { name: 'Guardar la marca' })).toBeVisible();
    await page.getByRole('button', { name: 'Descartar' }).click();
    await expect(page.getByRole('button', { name: 'Guardar la marca' })).toHaveCount(0);
  });

  /**
   * **The installation name**: what replaces «Catalina Support» on the login screen, in the sidebar
   * and in the browser tab (owner's decision, 2026-09-25).
   *
   * It is checked in all three places and **the installation is left as it was** at the end, emptying
   * the field: it is what the rest of the cases in this file do, and it also tests that emptying the
   * name returns the factory one.
   */
  test('the installation name appears across the application and returns to the factory one', async ({ page }) => {
    await partirDelNombreDeFabrica(page);

    await page.getByLabel('Nombre', { exact: true }).fill('Mesa de ayuda de Acme');

    await page.getByRole('button', { name: 'Guardar la instalación' }).click();
    await expect(page.getByText('La instalación se ha guardado.')).toBeVisible();

    // In the sidebar, which is where it is read next to the logo.
    await expect(page.getByRole('complementary').getByText('Mesa de ayuda de Acme')).toBeVisible();

    // And in the browser tab.
    await expect(page).toHaveTitle('Mesa de ayuda de Acme');

    // On the login screen, which is painted before anyone signs in. Sign-out happens the way a person
    // does —the menu, which on mobile is a drawer—, not with a manual click.
    await salir(page);
    await expect(page.getByText('Mesa de ayuda de Acme')).toBeVisible();
    await expect(page).toHaveTitle('Mesa de ayuda de Acme');

    // And it is left as it was: empty means "the factory name comes back".
    await entrar(page, FABRICA.email, FABRICA.password);
    await page.goto('/settings');
    await partirDelNombreDeFabrica(page);
    await expect(page.getByRole('complementary').getByText('Catalina Support')).toBeVisible();
    await expect(page).toHaveTitle('Catalina Support');
  });

  test('the language is applied only after manually reviewing the seventeen templates', async ({ page }) => {
    await page.locator('#idioma-instalacion').selectOption('en');
    await page.getByRole('button', { name: /Editar manualmente|Edit manually/ }).first().click();
    await expect(page.locator('textarea[id^="translation-body-"]')).toHaveCount(17);
    await page.getByRole('button', { name: /Aplicar idioma|Apply language/ }).click();
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');

    // The five role options are longer in English. At 412 px they used to force the document to
    // measure 424 px; the shared switch must wrap them without creating horizontal scrolling.
    await page.goto('/users');
    await expect(page.getByRole('group', { name: 'Role' })).toBeVisible();
    const ancho = await page.evaluate(() => ({
      contenido: document.documentElement.scrollWidth,
      ventana: document.documentElement.clientWidth,
    }));
    expect(ancho.contenido).toBeLessThanOrEqual(ancho.ventana);

    await page.goto('/settings');

    await page.locator('#idioma-instalacion').selectOption('es');
    await page.getByRole('button', { name: /Editar manualmente|Edit manually/ }).first().click();
    await expect(page.locator('textarea[id^="translation-body-"]')).toHaveCount(17);
    await page.getByRole('button', { name: /Aplicar idioma|Apply language/ }).click();
    await expect(page.locator('html')).toHaveAttribute('lang', 'es');
  });

  /**
   * **How sign-in works**: the method currently set and the two configurations, with their test
   * connection button (owner's decision, 2026-09-25).
   *
   * What is tested is what makes this useful: that the configuration is changed **from the screen**,
   * that **secrets do not leave** —the screen says whether one is set and never shows it— and that
   * the method can be set and left back where it was.
   */
  test('the sign-in method is changed from Settings', async ({ page, request }) => {
    // It starts from the local method, which is how the sample environment is left: if another run
    // was cut halfway, this returns it to a known state before starting.
    await ponerElMetodo(request, 'local');
    await page.reload();

    const metodo = page.getByLabel('Método de entrada');
    const autenticacion = page.locator('app-card').filter({
      has: page.getByRole('heading', { name: 'Método de autenticación' }),
    });
    await expect(metodo).toHaveValue('local');

    // **With «Cuentas de la aplicación» neither configuration is shown** (owner's decision,
    // 2026-09-27): each panel appears when its method is chosen, because the one not used is not work
    // to be done.
    await expect(autenticacion.getByLabel('Servidor', { exact: true })).toHaveCount(0);
    await expect(autenticacion.getByLabel('Emisor del reino')).toHaveCount(0);

    // AD is chosen and **its** configuration appears —the isolated suite prepares it—, without its
    // secret.
    await metodo.selectOption('ad');
    await expect(autenticacion.getByLabel('Servidor', { exact: true })).toHaveValue('ldap');
    // **The secret never arrives**: the field is empty and what is reported is that one is saved.
    await expect(page.getByLabel('Contraseña de la cuenta de servicio')).toHaveValue('');
    await expect(page.getByText('Hay una contraseña guardada. Déjalo vacío para no cambiarla.')).toBeVisible();
    // And Keycloak's is still not shown: each method shows its own and no other.
    await expect(autenticacion.getByLabel('Emisor del reino')).toHaveCount(0);

    // With Keycloak, the other way around: its panel appears and the directory's leaves.
    await metodo.selectOption('keycloak');
    const token = await tokenDeFabrica(request);
    const ajustes = await (
      await request.get('/api/settings', { headers: { Authorization: `Bearer ${token}` } })
    ).json();
    await expect(autenticacion.getByLabel('Emisor del reino')).toHaveValue(
      ajustes.keycloak.issuer,
    );
    await expect(page.getByLabel('Dirección interna del reino (opcional)')).toHaveValue(
      ajustes.keycloak.internalIssuer,
    );
    await expect(autenticacion.getByLabel('Servidor', { exact: true })).toHaveCount(0);

    // And it goes back to AD to save: it works from the next sign-in, without restarting anything.
    await metodo.selectOption('ad');
    await expect(
      page.getByText('Se entra con la cuenta de la organización, contra el directorio.'),
    ).toBeVisible();
    await page.getByRole('button', { name: 'Guardar cómo se entra' }).click();
    await expect(page.getByText('Guardado. Vale desde la próxima entrada, sin reiniciar nada.')).toBeVisible();

    expect(await metodoDeEntrada(request)).toBe('ad');

    // And it is left as it was: the rest of the tests sign in with local accounts.
    await ponerElMetodo(request, 'local');
    await page.reload();
    await expect(metodo).toHaveValue('local');
    expect(await metodoDeEntrada(request)).toBe('local');
  });

  /**
   * The methods' two «Probar la conexión» buttons test **what is on screen**, before saving it: it is
   * what prevents being left unable to sign in by saving something that does not work. The AI engine
   * card has its own, and that test is separate.
   *
   * They need both test services up, so they skip if they are not, instead of failing for something
   * that is not the product's.
   */
  test('both connections are tested from the screen', async ({ page, request }) => {
    test.skip(
      !(await respondeAlProbar(request, 'directory')),
      'El directorio no responde: levántalo con `docker compose -f active-directory.yml up -d`',
    );
    test.skip(
      !(await respondeAlProbar(request, 'keycloak')),
      'Keycloak no responde: levántalo con `docker compose -f keycloak.yml up -d`',
    );

    // **Each button comes with its panel**: the method is chosen, tested, and changed. Before, both
    // were there at once, and since 2026-09-27 each configuration is shown only with its method.
    // `first()` because since 2026-09-30 the AI engine card has **its** test button, and the chosen
    // method's is the first on the screen.
    const metodo = page.getByLabel('Método de entrada');

    await metodo.selectOption('ad');
    await page.getByRole('button', { name: 'Probar la conexión' }).first().click();
    await expect(page.getByText('El directorio ha contestado y la cuenta de servicio entra.')).toBeVisible();

    await metodo.selectOption('keycloak');
    await page.getByRole('button', { name: 'Probar la conexión' }).first().click();
    await expect(
      page.getByText('El reino ha contestado y dice dónde está su pantalla de entrada.'),
    ).toBeVisible();

    // And what does not work is reported: with the server changed to one that does not exist, the
    // test fails.
    await metodo.selectOption('ad');
    await page.locator('#dir-servidor').fill('no-existe-de-verdad');
    await page.getByRole('button', { name: 'Probar la conexión' }).first().click();
    await expect(page.getByText('No se ha podido conectar con el directorio')).toBeVisible();

    // It is left as it was, without saving anything: the connection test **does not touch the
    // database**. After reloading the saved method —local— returns, so there is no panel and **nothing
    // was saved**: to see that the directory keeps its values, AD has to be chosen again.
    await page.reload();
    await expect(page.getByLabel('Método de entrada')).toHaveValue('local');
    await expect(page.getByLabel('Servidor', { exact: true })).toHaveCount(0);

    await page.getByLabel('Método de entrada').selectOption('ad');
    await expect(page.getByLabel('Servidor', { exact: true })).toHaveValue('ldap');
  });
  test('the time zone and the public address are configured, and warn when there is no https', async ({
    page,
    request,
  }) => {
    test.setTimeout(120_000);

    // **It starts from an address different from the one to be written**, so the field has something
    // to change: the save button is disabled while there are no changes, and a test that depends on
    // what was saved before stops being a test. The real one is noted down, to return it at the end.
    const peticion = await tokenDeFabrica(request);
    const antes = (await (
      await request.get('/api/settings', { headers: { Authorization: `Bearer ${peticion}` } })
    ).json()) as Record<string, unknown>;
    await request.put('/api/settings', {
      headers: { Authorization: `Bearer ${peticion}` },
      data: { ...antes, publicAppUrl: 'https://antes.example.org' },
    });

    // Sign-in is with the factory account, which is the only one that sees Configuración.
    // `entrarComo` **signs out first** of whatever session the browser brings: the suite stores an
    // account's state.
    await entrarComo(page, FABRICA.email, FABRICA.password);
    await page.goto('/settings');

    const guardar = page.getByRole('button', { name: 'Guardar la región y la dirección' });
    const direccion = page.getByLabel('Dirección pública');
    const zonaSeleccionada = page.getByLabel('Región horaria seleccionada');

    await expect(zonaSeleccionada).toHaveValue(String(antes.timeZone));
    await expect(zonaSeleccionada).toHaveAttribute('readonly', '');

    // **The notice that there is no https** (decision 13): it appears with `http://` and **blocks
    // nothing**, which is what allows testing the installation locally.
    await direccion.fill('http://soporte.local:8080');
    await expect(page.getByText('no está sirviendo por https')).toBeVisible();
    await guardar.click();
    await expect(page.getByText('La región y la dirección se han guardado.')).toBeVisible();

    // With `https://` it disappears: it is how the session travels encrypted.
    await direccion.fill('https://soporte.example.org');
    await expect(page.getByText('no está sirviendo por https')).toHaveCount(0);

    // **And the time zone is chosen from the list and reaches the public brand**, which is where the
    // whole interface reads it from to paint its dates (decision 15).
    await page.getByLabel('Buscar una ciudad o una zona').fill('guayaquil');
    await page.getByRole('option', { name: 'America/Guayaquil', exact: true }).click();
    await expect(zonaSeleccionada).toHaveValue('America/Guayaquil');
    await guardar.click();
    await expect(page.getByText('La región y la dirección se han guardado.')).toBeVisible();

    const marca = await request.get('/api/settings/brand');
    expect(((await marca.json()) as { timeZone: string }).timeZone).toBe('America/Guayaquil');

    // And the chosen zone's time explains itself, with its offset.
    await expect(page.getByText(/Ahora son las .*GMT-5/)).toBeVisible();

    // The previous address is returned. It goes here, and not in a `finally`, because at the end of a
    // failed test the context is already closed and the `PUT` does not arrive: a new run creates a
    // disposable installation.
    await request.put('/api/settings', {
      headers: { Authorization: `Bearer ${peticion}` },
      data: { ...antes, publicAppUrl: antes.publicAppUrl },
    });
  });
  /**
   * **The AI engine**: its address and model are configured from here, with its connection test,
   * instead of living in the environment (`docs/modules/ai.md`).
   *
   * What makes it useful is tested: that what is saved is shown, that the save arrives, that the test
   * says yes when the engine answers and says no when the address does not exist. The development
   * engine has to be up, so the test skips if it is not.
   */
  test('the configured AI engine is tested from the screen', async ({ page }) => {
    test.setTimeout(120_000);

    await entrarComo(page, FABRICA.email, FABRICA.password);
    await page.goto('/settings');

    await expect(page.getByRole('heading', { name: 'El motor de IA' })).toBeVisible();
    const direccion = page.getByLabel('Dirección del motor');
    const modelo = page.getByLabel('Modelo');
    await expect(direccion).toHaveValue('http://ai-test:8080');
    await expect(modelo).toHaveValue('modelo-de-prueba');

    await page.getByRole('button', { name: 'Probar la conexión' }).last().click();
    await expect(page.getByText('El motor de IA se ha guardado.')).toBeVisible();

    await direccion.fill('http://no-existe-de-verdad:8080');
    await page.getByRole('button', { name: 'Probar la conexión' }).last().click();
    await expect(page.getByText(/El motor de IA no ha contestado/)).toBeVisible();

    await direccion.fill('');
    await page.getByRole('button', { name: 'Probar la conexión' }).last().click();
    await expect(page.getByText(/no hay ninguna que probar/)).toBeVisible();

    await direccion.fill('http://ai-test:8080');
    await modelo.fill('modelo-de-prueba');
  });

  test('a connection result stays visible in a toast', async ({ page }) => {
    const direccion = page.getByLabel('Dirección del motor');
    await direccion.fill('http://no-existe-de-verdad:8080');
    await page.getByRole('button', { name: 'Probar la conexión' }).last().click();

    const toast = page.locator('app-toast');
    await expect(toast).toContainText('El motor de IA no ha contestado');
    expect(await toast.evaluate((elemento) => getComputedStyle(elemento).position)).toBe('fixed');

    const caja = await toast.boundingBox();
    const ventana = page.viewportSize();
    expect(caja).not.toBeNull();
    expect(ventana).not.toBeNull();
    expect(caja!.x).toBeGreaterThanOrEqual(0);
    expect(caja!.y).toBeGreaterThanOrEqual(0);
    expect(caja!.x + caja!.width).toBeLessThanOrEqual(ventana!.width);

    // It is an error: five seconds do not remove it. It stays until the person closes it.
    await page.waitForTimeout(5_500);
    await expect(toast).toBeVisible();
    await toast.getByRole('button', { name: 'Cerrar' }).click();
    await expect(toast).toHaveCount(0);
  });

  test('the Settings cards are in order and each thing in its own card', async ({ page }) => {
    // **The screen was ordered on 2026-09-30** (owner's decision): each card carries what its title
    // says. Before, «La numeración y el reparto» had the language inside, and the prefix and
    // distribution lived in «Región horaria y dirección pública». This test is the stop that keeps it
    // from getting out of place again: it looks at the titles in order and where each field is.
    await entrarComo(page, FABRICA.email, FABRICA.password);
    await page.goto('/settings');

    const tarjetas = page.locator('app-card');
    await expect(tarjetas).toHaveCount(10);

    // The titles, in order: from what the installation **is** to how sign-in works, how it works and
    // how it notifies.
    for (const [i, titulo] of [
      'La instalación',
      'La marca',
      'Método de autenticación',
      'La numeración y el reparto',
      'Tipos de solicitud',
      'SLA y avisos',
      'Región horaria y dirección pública',
      'El motor de IA',
      'El correo',
      'Los correos',
    ].entries()) {
      await expect(tarjetas.nth(i).getByRole('heading').first()).toHaveText(titulo);
    }

    // **The name and the language, together**: both are what the installation is.
    await expect(tarjetas.nth(0).getByLabel('Nombre')).toBeVisible();
    await expect(tarjetas.nth(0).getByLabel('El idioma de la instalación')).toBeVisible();

    // **The logo and the color, together**: both are the brand.
    await expect(tarjetas.nth(1).locator('input[type="color"]')).toBeVisible();
    await expect(tarjetas.nth(1).getByText('Logo para los temas claros')).toBeVisible();

    // **The prefix and the distribution, in the numbering**, which is what its title says.
    await expect(tarjetas.nth(4).getByLabel('Prefijo').first()).toBeVisible();
    await expect(tarjetas.nth(3).getByLabel('Reparto').first()).toBeVisible();

    // **And the region and the address go together**, without the numbering inside.
    await expect(tarjetas.nth(6).getByLabel('Región horaria seleccionada')).toBeVisible();
    await expect(tarjetas.nth(6).getByLabel('Buscar una ciudad o una zona')).toBeVisible();
    await expect(tarjetas.nth(6).getByLabel('Dirección pública')).toBeVisible();
    await expect(tarjetas.nth(6).getByLabel('Prefijo')).toHaveCount(0);

    // **And the AI engine has its own**, with its address and model, which no longer live in the
    // environment.
    await expect(tarjetas.nth(7).getByLabel('Dirección del motor')).toBeVisible();
    await expect(tarjetas.nth(7).getByLabel('Modelo')).toBeVisible();
    await expect(tarjetas.nth(7).getByRole('button', { name: 'Probar la conexión' })).toBeVisible();
  });
});
