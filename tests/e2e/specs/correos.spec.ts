import { expect, test } from '@playwright/test';

import { crearCuentaLista, entrarComo, esperarMensaje, vaciarBuzon } from '../ayudas';

/**
 * The email editor: the `mail` module screen that Configuración links to
 * (`docs/modules/mail.md`, decision 15, and `docs/interfaz-y-experiencia.md`, section 3.8).
 *
 * The journey is the real one: sign in as Administrator, arrive from Configuración, change the text,
 * **see the preview rendered by the backend** and send a test that is read in the mailbox. And the
 * text is left as it was, because templates belong to the installation and not to the test.
 */

/** The unique mark of this run: in development, templates are shared between runs. */
const marca = () => Date.now().toString(36);

test.describe('The email editor', () => {
  test.use({ permissions: ['clipboard-read', 'clipboard-write'] });

  test('the Administrator arrives from Settings, edits, sees the preview and sends a test', async ({
    page,
    request,
  }, info) => {
    // **An administrator account and not the factory one**: the test is sent to the email of whoever
    // requests it, and the factory account is the only one without an email (it answers
    // `mail.test.noEmail`).
    const jefa = await crearCuentaLista(request, { role: 'support', isAdmin: true });
    await vaciarBuzon(request);

    await entrarComo(page, jefa.email);

    // It is reached from Configuración, which is where the link lives: the screen belongs to another
    // module.
    await page.goto('/settings');
    await page.getByRole('link', { name: 'Editar los correos' }).click();
    await expect(page).toHaveURL(/\/mail$/);
    await expect(page.getByRole('heading', { name: 'Los correos' })).toBeVisible();

    // **And going back to Configuración is the back button** (owner's decision, 2026-09-29): the
    // arrow on the left, as in the ticket lists, with its accessible name.
    const volver = page.getByRole('link', { name: 'Volver' });
    const titulo = page.getByRole('heading', { name: 'Los correos' });
    await expect(volver).toBeVisible();
    expect(
      await volver.evaluate((enlace) => enlace.parentElement?.firstElementChild === enlace),
    ).toBe(true);
    const [cajaDeVolver, cajaDelTitulo] = await Promise.all([
      volver.boundingBox(),
      titulo.boundingBox(),
    ]);
    expect(cajaDeVolver).not.toBeNull();
    expect(cajaDelTitulo).not.toBeNull();
    expect(cajaDeVolver!.x).toBeLessThan(cajaDelTitulo!.x);
    await volver.click();
    await expect(page).toHaveURL(/\/settings$/);
    await page.getByRole('link', { name: 'Editar los correos' }).click();
    await expect(page).toHaveURL(/\/mail$/);

    // The **seventeen** emails, including the private comments template, and both languages of the
    // chosen one.
    await expect(page.getByRole('navigation', { name: 'Qué correo' }).getByRole('button')).toHaveCount(17);

    const texto = marca();
    const asunto = `Aviso de prueba ${texto}: {{number}}`;
    const cuerpo = `<p>Hola {{name}}, esto es una prueba ${texto}.</p>`;

    // The «Ticket resuelto» email is chosen and both things are written.
    await page.getByRole('button', { name: 'Ticket resuelto, al usuario' }).click();
    await page.getByLabel('Asunto').first().fill(asunto);
    await page.getByLabel('Cuerpo').first().fill(cuerpo);

    // Markers are inserted **when pressed**, at the point where the cursor is.
    await page.getByRole('button', { name: '{{link}}' }).first().click();

    // The preview is on its own tab, still rendered by the backend.
    await page.getByRole('tab', { name: 'Vista previa' }).first().click();
    await expect(page.getByText(`esto es una prueba ${texto}`)).toBeVisible();
    await expect(page.getByText('Ana', { exact: false }).first()).toBeVisible();

    await page.getByRole('button', { name: 'Guardar' }).first().click();
    await expect(page.getByText('Guardado. La vista previa ya enseña el texto nuevo.')).toBeVisible();

    // And the test really goes out: it is read in the mailbox, with the test subject in front.
    await page.getByRole('button', { name: 'Enviarme una prueba' }).first().click();
    await expect(page.getByText(`Prueba enviada a ${jefa.email}`)).toBeVisible();

    const correo = await esperarMensaje(request, jefa.email, `[prueba] Aviso de prueba ${texto}: ACME-2026-0042`);
    expect(correo).toContain(`esto es una prueba ${texto}`);
    // The marker link is composed by the backend, not written in the text.
    expect(correo).toContain('http');

    // And it is left as it was: templates belong to the installation, not to the test.
    await page.getByRole('button', { name: 'Volver al de fábrica' }).first().click();
    await expect(page.getByText('¿Volver al texto de fábrica?')).toBeVisible();
    await page.getByRole('button', { name: 'Sí, volver' }).click();
    await expect(page.getByText('Este correo ha vuelto al texto de fábrica.')).toBeVisible();

    // The two columns: side by side on PC and stacked on mobile, which is what section 3.8 says.
    const espanol = await page.getByRole('region', { name: 'Español' }).boundingBox();
    const ingles = await page.getByRole('region', { name: 'English' }).boundingBox();

    expect(espanol).not.toBeNull();
    expect(ingles).not.toBeNull();

    if (info.project.name === 'pc') {
      expect(ingles!.x).toBeGreaterThan(espanol!.x + espanol!.width - 1);
    } else {
      expect(ingles!.y).toBeGreaterThan(espanol!.y + espanol!.height - 1);
    }
  });

  test('a marker that email does not support is reported **before** saving', async ({
    page,
    request,
  }) => {
    const jefa = await crearCuentaLista(request, { role: 'support', isAdmin: true });
    await entrarComo(page, jefa.email);
    await page.goto('/mail');

    await page.getByRole('button', { name: 'Ticket resuelto, al usuario' }).click();

    // The marker that does not exist: the preview reports it with the translated key, without having
    // saved anything (docs/modules/mail.md, section 4).
    await page.getByLabel('Cuerpo').first().fill('<p>Hola {{inventado}}</p>');

    await expect(page.getByText('El texto usa un marcador que ese correo no admite.')).toBeVisible();

    // And nothing was saved: the backend text is still the one that was there.
    const plantilla = await request.get('/api/mail/templates', {
      headers: { Authorization: `Bearer ${await tokenDe(request, jefa.email)}` },
    });
    const { templates } = (await plantilla.json()) as {
      templates: readonly { key: string; language: string; body: string }[];
    };
    const original = templates.find((t) => t.key === 'ticket.resolved' && t.language === 'es');

    expect(original?.body).not.toContain('inventado');
  });
});

/** An account's token, to check through the API what the screen has done. */
async function tokenDe(
  request: Parameters<typeof crearCuentaLista>[0],
  email: string,
): Promise<string> {
  const respuesta = await request.post('/api/auth/login', {
    data: { email, password: 'una-contraseña-larga' },
  });
  const cuerpo = (await respuesta.json()) as { token: string };

  return cuerpo.token;
}
