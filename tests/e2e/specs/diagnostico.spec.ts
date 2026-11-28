import { test } from '@playwright/test';

/**
 * Diagnostic: dumps what is really there on the login screen.
 *
 * It is not a test of anything, it is the tool to look at what the browser has in front of it when
 * something does not look as it should: the painted HTML, the console errors and a screenshot.
 */
// It is a tool, not a test: it runs on purpose when something does not look as it should.
test.skip(!process.env['DIAGNOSTICO'], 'Herramienta: se ejecuta con DIAGNOSTICO=1');

test('dump of the sign-in screen', async ({ page }) => {
  const errores: string[] = [];
  page.on('console', (mensaje) => errores.push(`${mensaje.type()}: ${mensaje.text()}`));
  page.on('pageerror', (error) => errores.push(`pageerror: ${error.message}`));
  page.on('requestfailed', (peticion) =>
    errores.push(`requestfailed: ${peticion.url()} ${peticion.failure()?.errorText}`),
  );

  await page.goto('/');
  await page.waitForTimeout(1500);

  console.log('=== dirección ===', page.url());

  const formulario = await page.evaluate(() => {
    const form = document.querySelector('form');
    return form ? form.outerHTML : '(no hay ningún formulario en la página)';
  });

  console.log('=== formulario ===\n' + formulario);
  console.log('=== errores y peticiones fallidas ===\n' + (errores.join('\n') || '(ninguno)'));

  await page.screenshot({ path: 'test-results/diagnostico-login.png', fullPage: true });
});
