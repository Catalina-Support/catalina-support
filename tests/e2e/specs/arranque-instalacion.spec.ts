import { expect, test } from '@playwright/test';

import { FABRICA, tokenDeFabrica } from '../ayudas';

/**
 * The first start **on an already configured installation**.
 *
 * The test container does not talk to the database and the seal cannot be removed, so **the real
 * installation path cannot be walked here**: that is tested by hand. What can be done —and is the
 * most important part of the guard— is checking that a finished installation **does not show the
 * wizard again** and that its API answers that it is installed
 * (`docs/primer-arranque.md`, sections 2, 6 and 7).
 */
test.describe('The first start, on an already finished installation', () => {
  test('the status says it is installed and /setup leads to the sign-in screen, with its notice', async ({
    page,
    request,
  }) => {
    // First, what the backend says: this installation is sealed.
    const respuesta = await request.get('/api/setup');
    expect(respuesta.status(), await respuesta.text()).toBe(200);

    const estado = (await respuesta.json()) as { installed: boolean };
    expect(estado.installed).toBe(true);

    // And in the browser: /setup is not shown, it goes to the login screen.
    await page.goto('/setup');
    await expect(page).toHaveURL(/\/login/);

    // It explains why, instead of leaving whoever arrived with the address by hand not knowing what
    // happened.
    await expect(page.getByText('Esta instalación ya está terminada')).toBeVisible();

    // And the login screen is the login screen: its title and its form, not a half-built screen.
    await expect(page.getByRole('heading', { name: 'Entrar' })).toBeVisible();
    await expect(page.getByLabel('Correo electrónico')).toBeVisible();
  });

  test('the factory account is still the door to a finished installation', async ({
    request,
  }) => {
    // Without `ADMIN_PASSWORD` there is no door to test: nothing is invented.
    test.skip(!FABRICA.password, 'No hay ADMIN_PASSWORD en el entorno de las pruebas');

    // It is what allows changing the method again if it is ever chosen wrong: the installation still
    // has a door that does not depend on the saved configuration.
    const token = await tokenDeFabrica(request);
    expect(token.length).toBeGreaterThan(0);
  });
});
