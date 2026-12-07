import { expect, test, type Page } from '@playwright/test';

import { elegirOpcion } from '../ayudas';

/**
 * The theme, tested **by looking at the colors**: that it follows the system, that the selector really
 * changes it, that the choice is remembered, and —most importantly— that **all eight themes read**.
 *
 * The last one is what makes this worth it: contrast is measured **on what the browser paints**, not
 * on the color table. It is measured that way on purpose: in the factory themes colors are declared
 * with `light-dark()`, and reading the variable returns the text `light-dark(…)` **unresolved**,
 * because CSS variables are inherited as is. What decides whether something reads is the painted
 * color.
 *
 * **«Automático» is neither shown nor chosen** (owner's decision, 2026-09-23): following the system
 * is not having chosen, and the selector shows the theme being seen.
 */
test.describe('The theme', () => {
  /** The eight, as seen in the selector: grouped, and the factory ones first in their group. */
  const TEMAS_POR_GRUPO: Record<string, string[]> = {
    Claros: ['Claro', 'Papel', 'Niebla', 'Alto contraste'],
    Oscuros: ['Oscuro', 'Grafito', 'Noche', 'Sepia'],
  };

  const TEMAS = Object.values(TEMAS_POR_GRUPO).flat();

  /**
   * Chooses a theme and **waits for the colors to stop moving**.
   *
   * Buttons have `transition`, so measuring right after changing the theme gives the color **halfway
   * through the animation**, which is not any palette's. It waits for two consecutive measurements
   * to match, which is when the browser has finished.
   */
  async function elegirTema(page: Page, nombre: string): Promise<void> {
    await elegirOpcion(page.getByLabel('Tema'), nombre);
    await expect(page.getByLabel('Tema')).toHaveValue(/\S/);

    await expect
      .poll(
        async () => {
          const antes = await colorDelBoton(page);
          await page.waitForTimeout(120);
          const despues = await colorDelBoton(page);
          return antes === despues;
        },
        { message: `Los colores del tema «${nombre}» no se estabilizan` },
      )
      .toBe(true);
  }

  /** The main button's background, which is the one with the transition. */
  async function colorDelBoton(page: Page): Promise<string> {
    return page.evaluate(
      () => getComputedStyle(document.querySelector('button[type="submit"]')!).backgroundColor,
    );
  }

  /** The page background color, as the browser paints it. */
  async function fondo(page: Page): Promise<string> {
    return page.evaluate(() => getComputedStyle(document.body).backgroundColor);
  }

  test('there is no «automático» option, and the eight themes are there', async ({ page }) => {
    await page.goto('/login');

    const selector = page.getByLabel('Tema');
    await expect(selector).toBeVisible();

    // The eight, grouped into light and dark, and **the factory ones first in each group**.
    const etiquetas = (await selector.locator('option').allTextContents()).map((t) => t.trim());
    expect(etiquetas).toEqual(TEMAS);

    const grupos = await selector.locator('optgroup').evaluateAll((nodos) =>
      nodos.map((nodo) => ({
        nombre: (nodo as HTMLOptGroupElement).label.trim(),
        opciones: [...nodo.querySelectorAll('option')].map((opcion) => opcion.textContent!.trim()),
      })),
    );
    expect(grupos).toEqual(
      Object.entries(TEMAS_POR_GRUPO).map(([nombre, opciones]) => ({ nombre, opciones })),
    );

    // And no option offering «automático»: that is not having chosen, not an option.
    expect(etiquetas.join(' ')).not.toMatch(/automátic|automatic/i);
  });

  test('by default it follows the system, and the selector shows what is seen', async ({ browser }) => {
    const claro = await browser.newContext({ colorScheme: 'light' });
    const paginaClara = await claro.newPage();
    await paginaClara.goto('/login');
    const fondoClaro = await fondo(paginaClara);
    // Without an attribute on `html`: the factory ones decide according to the system.
    expect(await paginaClara.evaluate(() => document.documentElement.hasAttribute('data-theme'))).toBe(
      false,
    );
    await expect(paginaClara.getByLabel('Tema')).toHaveValue('light');
    await claro.close();

    const oscuro = await browser.newContext({ colorScheme: 'dark' });
    const paginaOscura = await oscuro.newPage();
    await paginaOscura.goto('/login');
    const fondoOscuro = await fondo(paginaOscura);
    expect(await paginaOscura.evaluate(() => document.documentElement.hasAttribute('data-theme'))).toBe(
      false,
    );
    await expect(paginaOscura.getByLabel('Tema')).toHaveValue('dark');
    await oscuro.close();

    expect(fondoClaro).not.toBe(fondoOscuro);
    expect(tono(fondoOscuro)).toBeLessThan(80);
    expect(tono(fondoClaro)).toBeGreaterThan(180);
  });

  test('the selector changes the theme and remembers it on reload', async ({ page }) => {
    await page.goto('/login');

    await elegirTema(page, 'Sepia');
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'sepia');
    expect(tono(await fondo(page))).toBeLessThan(80);

    await elegirTema(page, 'Niebla');
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'fog');
    expect(tono(await fondo(page))).toBeGreaterThan(180);

    // It is remembered: whoever chose Grafito does not go back to their system theme on reload.
    await elegirTema(page, 'Grafito');
    await page.reload();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'graphite');
  });

  test('each of the eight themes really changes the look', async ({ page }) => {
    await page.goto('/login');

    const fondos = new Set<string>();
    for (const nombre of TEMAS) {
      await elegirTema(page, nombre);
      fondos.add(await fondo(page));
    }

    // Eight themes with the same background would be eight names and a single theme.
    expect(fondos.size, `Fondos repetidos entre los ocho temas: ${[...fondos].join(', ')}`).toBe(8);
  });

  test('all eight themes read: contrast measured on what is painted', async ({ page }) => {
    await page.goto('/login');

    for (const nombre of TEMAS) {
      await elegirTema(page, nombre);

      // What the browser paints is measured: the body background, the real text, the field, the
      // button and the three notices, created on the fly with the inventory classes.
      const medidas = await page.evaluate(() => {
        const pintar = (clases: string) => {
          const caja = document.createElement('div');
          caja.className = clases;
          caja.textContent = 'medida';
          document.body.appendChild(caja);
          const estilo = getComputedStyle(caja);
          const resultado = { color: estilo.color, fondo: estilo.backgroundColor };
          caja.remove();
          return resultado;
        };

        const cuerpo = getComputedStyle(document.body);
        const tarjeta = document.querySelector('app-card section');
        const campo = document.querySelector('input[type="email"]');
        const boton = document.querySelector('button[type="submit"]');

        return {
          fondo: cuerpo.backgroundColor,
          texto: cuerpo.color,
          tarjeta: tarjeta ? getComputedStyle(tarjeta).backgroundColor : cuerpo.backgroundColor,
          apagado: pintar('text-apagado').color,
          acento: pintar('text-primario').color,
          botonTexto: boton ? getComputedStyle(boton).color : cuerpo.color,
          botonFondo: boton ? getComputedStyle(boton).backgroundColor : cuerpo.backgroundColor,
          campoBorde: campo ? getComputedStyle(campo).borderTopColor : cuerpo.color,
          campoFondo: campo ? getComputedStyle(campo).backgroundColor : cuerpo.backgroundColor,
          peligro: pintar('text-peligro bg-peligro-suave'),
          exito: pintar('text-exito bg-exito-suave'),
          aviso: pintar('text-aviso bg-aviso-suave'),
        };
      });

      const fallos: string[] = [];
      const exigir = (que: string, razon: number, minimo: number) => {
        if (razon < minimo) {
          fallos.push(`${que}: ${razon.toFixed(2)} (mínimo ${minimo})`);
        }
      };

      exigir('texto sobre fondo', contraste(medidas.texto, medidas.fondo), 4.5);
      exigir('texto sobre la tarjeta', contraste(medidas.texto, medidas.tarjeta), 4.5);
      exigir('texto apagado sobre fondo', contraste(medidas.apagado, medidas.fondo), 4.5);
      exigir('acento sobre fondo', contraste(medidas.acento, medidas.fondo), 4.5);
      exigir('texto del botón sobre su fondo', contraste(medidas.botonTexto, medidas.botonFondo), 4.5);
      exigir('borde del campo contra su fondo', contraste(medidas.campoBorde, medidas.campoFondo), 3);
      exigir('peligro sobre su fondo', contraste(medidas.peligro.color, medidas.peligro.fondo), 4.5);
      exigir('éxito sobre su fondo', contraste(medidas.exito.color, medidas.exito.fondo), 4.5);
      exigir('aviso sobre su fondo', contraste(medidas.aviso.color, medidas.aviso.fondo), 4.5);

      expect(fallos, `El tema «${nombre}» no se lee:\n${fallos.join('\n')}`).toEqual([]);
    }
  });

  test('it follows the system until someone chooses, and the system changes the page live', async ({
    page,
  }) => {
    await page.goto('/login');
    await expect(page.getByLabel('Tema')).toHaveValue('light');

    // The system switches to dark with the page open: the application changes with it, without
    // reloading.
    await page.emulateMedia({ colorScheme: 'dark' });
    await expect(page.getByLabel('Tema')).toHaveValue('dark');
    expect(tono(await fondo(page))).toBeLessThan(80);
  });

  test('the selector can be used with the keyboard', async ({ page }) => {
    await page.goto('/login');

    await page.getByLabel('Tema').focus();
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('Enter');

    // The keyboard changes it just like the mouse: it is not an ornament that looks like a control.
    const elegido = await page.getByLabel('Tema').inputValue();
    await expect(page.locator('html')).toHaveAttribute('data-theme', elegido);
  });
});

/** The lightness of an `rgb(r, g, b)` color, from 0 to 255. */
function tono(color: string): number {
  const numeros = componentes(color);
  return (numeros[0]! + numeros[1]! + numeros[2]!) / 3;
}

/** The contrast between two painted colors, as the standard defines it (WCAG 2.1). */
function contraste(uno: string, otro: string): number {
  const luminancia = (color: string) => {
    const [r, g, b] = componentes(color).map((valor) => {
      const canal = valor / 255;
      return canal <= 0.03928 ? canal / 12.92 : ((canal + 0.055) / 1.055) ** 2.4;
    });

    return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
  };

  const a = luminancia(uno);
  const b = luminancia(otro);

  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
}

/** The three numbers of a painted color: `rgb(...)` or `rgba(...)`. */
function componentes(color: string): number[] {
  const numeros = color.match(/[\d.]+/g)?.map(Number) ?? [];
  if (numeros.length < 3) {
    throw new Error(`No se pudo leer el color pintado: ${color}`);
  }

  return numeros.slice(0, 3);
}
