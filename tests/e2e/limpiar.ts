import { request } from '@playwright/test';

import { FABRICA } from './ayudas';

/**
 * **When the run ends, the test accounts are switched off.**
 *
 * Each case signs up the accounts it needs —that is what makes it test the real path and not an
 * assumption—, and until now **they stayed switched on in the development environment**: measured on
 * 2026-09-28, six hundred active support and development people **all named the same**, and the
 * search for whom to tag and the «Asignar a» dropdown turned into a useless list for anyone looking
 * at the environment with their own eyes (the owner reported it).
 *
 * They are switched off —**not deleted**, which is the rule for accounts— by asking **through the
 * API**, which is what the application itself uses: the test container does not talk to the database
 * or know its tables. Switched off, they leave the active filter, so it is enough to request the
 * remaining ones and repeat until there are none.
 *
 * The test **tickets** are not touched: a ticket is not deleted (product decision), and the
 * environment is left as new with `./scripts/dev-seed-en.sh` or `./scripts/dev-seed-es.sh`, which
 * deletes the tickets and test accounts and puts the eleven sample ones back
 * (`docs/environments.md`, section 9).
 */
export default async function limpiar(): Promise<void> {
  const base = process.env['BASE_URL'] ?? 'http://frontend.localhost:11001';
  const peticion = await request.newContext({ baseURL: base });

  try {
    const entrada = await peticion.post('/api/auth/login', {
      data: { email: FABRICA.email, password: FABRICA.password },
    });

    const { token } = (await entrada.json()) as { token?: string };

    if (!token) {
      // Without the factory account nothing can be cleaned. It is reported and the run is not
      // brought down: the test result is already in.
      console.warn('No se ha podido entrar con la cuenta de fábrica: no se apagan las cuentas de prueba.');

      return;
    }

    const cabecera = { Authorization: `Bearer ${token}` };

    // Each round switches off a batch; since switched-off accounts leave the filter, the loop ends on
    // its own. The round cap is there to avoid spinning forever if something goes wrong.
    for (let vueltas = 0; vueltas < 40; vueltas++) {
      const listado = await peticion.get('/api/users?q=e2e-&active=true&perPage=50', {
        headers: cabecera,
      });

      const { users } = (await listado.json()) as { users?: { id: number }[] };

      if (!users?.length) {
        return;
      }

      await Promise.all(
        users.map((cuenta) =>
          peticion.post(`/api/users/${cuenta.id}/deactivate`, { headers: cabecera, data: {} }),
        ),
      );
    }
  } finally {
    await peticion.dispose();
  }
}
