import { expect, test } from '@playwright/test';

/**
 * The installable contract: a public manifest, installable icons and a service worker.
 * Actual installation prompts are browser UI and are verified manually on each platform.
 */
test.describe('Installable application', () => {
  test('serves the manifest and registers the development service worker', async ({
    page,
    request,
  }) => {
    const response = await request.get('/api/settings/manifest.webmanifest');
    expect(response.status()).toBe(200);
    expect(response.headers()['content-type']).toContain('application/manifest+json');
    const manifest = await response.json();

    expect(manifest.name).toMatch(/^(Mesa de ayuda|Help desk) \(dev\)$/);
    expect(manifest.short_name).toBe(manifest.name);
    expect(manifest.lang).toMatch(/^(es|en)$/);
    expect(manifest.start_url).toBe('/');
    expect(manifest.scope).toBe('/');
    expect(manifest.display).toBe('standalone');
    expect(manifest.icons.length).toBeGreaterThanOrEqual(3);
    expect(manifest.icons.some((icon: { sizes: string }) => icon.sizes === '192x192')).toBe(true);
    expect(manifest.icons.some((icon: { sizes: string }) => icon.sizes === '512x512')).toBe(true);

    await page.goto('/login');
    await expect(page.locator('link[rel="manifest"]')).toHaveAttribute(
      'href',
      /^\/api\/settings\/manifest\.webmanifest\?v=/,
    );
    await expect(page.locator('meta[name="apple-mobile-web-app-title"]')).toHaveAttribute(
      'content',
      /^(Mesa de ayuda|Help desk) \(dev\)$/,
    );

    await page.waitForFunction(async () => {
      const registration = await navigator.serviceWorker.getRegistration();
      return registration?.active?.scriptURL.endsWith('/dev-sw.js') === true;
    });
  });
});
