import { request } from '@playwright/test';
import { FABRICA, ponerElMetodo } from './ayudas';
import { instalar } from './instalar';

/**
 * What is done **once, before the first test**.
 *
 * And it is a single thing, but an important one: **leave the installation entering through
 * application accounts**. Almost all cases sign in with local test accounts, and the installation
 * **enters through one method at a time** (`docs/users-and-permissions.md`): if a previous run was cut
 * halfway with the method set to `ad` or `keycloak`, the next one starts with fifty cases failing
 * with «invalid credentials», which says nothing about what really happened. It happened on
 * 2026-09-27, and it cost an hour of confusion.
 *
 * It is done with the **factory account**, which always gets in whatever the method: it is the door
 * that allows changing it back, and that is why it is the only one that can do this.
 *
 * If there is no `ADMIN_PASSWORD`, nothing is done: without it nothing can be entered or changed, and
 * the cases that need it skip on their own.
 */
export default async function preparar(): Promise<void> {
  // It allows repeating a case against the already installed disposable instance after a complete
  // run. Normal execution does not define this variable and keeps the installation from scratch.
  if (process.env['ISOLATED_TESTS'] === '1' && process.env['SKIP_ISOLATED_INSTALL'] !== '1') {
    await instalar();
  }
  if (!FABRICA.password) {
    return;
  }

  const peticion = await request.newContext({
    baseURL: process.env['BASE_URL'] ?? 'http://frontend.localhost:11001',
  });

  try {
    await ponerElMetodo(peticion, 'local');
    console.log('preparación: la instalación entra por cuentas de la aplicación');
  } catch (error) {
    if (process.env["ISOLATED_TESTS"] === "1") throw error;
    // **The run is not brought down for this**: it may be testing against an installation that is not
    // the development one, and then what fails is the preparation, not the product. It is reported and
    // the run continues.
    console.warn('preparación: no se ha podido dejar el método en local:', error);
  } finally {
    await peticion.dispose();
  }
}
