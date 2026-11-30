import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Title } from '@angular/platform-browser';

import {
  BrandService,
  FACTORY_LOGO_LIGHT,
  FACTORY_LOGO_DARK,
  FACTORY_NAME,
} from './brand.service';
import { InstallationTitle } from './title.strategy';

/** The brand the backend answers with, using whatever name is given to it. */
function brandWithName(name: string, version = '1.0', timeZone = 'America/Guayaquil') {
  return {
    name,
    version,
    license: 'AGPL-3.0-only',
    sourceUrl: 'https://github.com/Catalina-Support/catalina-support',
    development: false,
    timeZone,
    primaryColor: '#1d4ed8',
    colors: {
      light: '#1d4ed8',
      dark: '#93b4f5',
      onLight: '#ffffff',
      onDark: '#101828',
      isDefault: false,
    },
    logo: {
      light: { filled: false },
      dark: { filled: false },
      siteIcon: { filled: false },
    },
    logoVersion: '',
  };
}

/**
 * What the backend answers when touching the logo: **the whole configuration document**, not only the
 * brand. The service returns it as is, because that is what the screen needs to refresh itself.
 */
const CONFIGURATION_WITH_LOGO = {
  name: 'Ayuntamiento de Ejemplo',
  brand: {
    light: { filled: true },
    dark: { filled: false },
    siteIcon: { filled: false },
  },
};

describe('BrandService', () => {
  let brand: BrandService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting(), InstallationTitle],
    });

    brand = TestBed.inject(BrandService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  // **The installation name replaces "Catalina Support"**: it is what is read on the
  // entry screen, in the side menu and in the tab (docs/modules/settings.md).
  it('the name is the one configured by the installation', async () => {
    expect(brand.name()).toBe(FACTORY_NAME);

    const load = brand.load();
    http.expectOne('/api/settings/brand').flush(brandWithName('Ayuntamiento de Ávila'));
    await load;

    expect(brand.name()).toBe('Ayuntamiento de Ávila');
  });

  it('updates the manifest and Apple metadata from the brand', async () => {
    const load = brand.load();
    http.expectOne('/api/settings/brand').flush({
      ...brandWithName('Ayuntamiento de Ávila'),
      language: 'es',
      environmentDevelopment: true,
      settingsVersion: 7,
      siteIconRaster: true,
      logo: {
        light: { filled: true },
        dark: { filled: false },
        siteIcon: { filled: true },
      },
      logoVersion: 'stamp',
    });
    await load;

    const manifest = document.head.querySelector<HTMLLinkElement>('link[rel="manifest"]');
    const apple = document.head.querySelector<HTMLLinkElement>('link[rel="apple-touch-icon"]');
    const title = document.head.querySelector<HTMLMetaElement>(
      'meta[name="apple-mobile-web-app-title"]',
    );
    expect(manifest?.getAttribute('href')).toBe('/api/settings/manifest.webmanifest?v=7');
    expect(apple?.getAttribute('href')).toBe(
      '/api/settings/brand/site-icon?size=180&v=stamp',
    );
    expect(title?.content).toBe('Mesa de ayuda (dev)');
  });

  // Without a backend —or with an installation that does not answer— the application keeps working and
  // the tab does not go blank: the factory name is shown.
  it('without branding, the factory name remains', async () => {
    const load = brand.load();
    http
      .expectOne('/api/settings/brand')
      .flush({ error: 'error interno' }, { status: 500, statusText: 'Server Error' });
    await load;

    expect(brand.name()).toBe(FACTORY_NAME);
    expect(brand.thereAreLogoOwn()).toBe(false);
    expect(brand.urlOfLogo(false)).toBe(FACTORY_LOGO_LIGHT);
    expect(brand.urlOfLogo(true)).toBe(FACTORY_LOGO_DARK);
  });

  // A blank name —which the backend does not accept, but which may arrive from a hand-edited database—
  // does not leave the tab blank: the factory name returns.
  it('a blank name does not leave the tab empty', async () => {
    const load = brand.load();
    http.expectOne('/api/settings/brand').flush(brandWithName('   '));
    await load;

    expect(brand.name()).toBe(FACTORY_NAME);
  });

  // **The system version**, which is what is read in the menu sign-out row and in the
  // entry screen footer (docs/modules/settings.md, section 5.9). The interface adds the `v`.
  it('the system version is shown with its "v"', async () => {
    expect(brand.versionOfSystem()).toBe('');

    const load = brand.load();
    http.expectOne('/api/settings/brand').flush(brandWithName('Catalina Support', '2.3.1'));
    await load;

    expect(brand.versionOfSystem()).toBe('v2.3.1');
  });

  // And without a brand —or if it is empty— **no number is shown**: inventing one would be worse than
  // saying none, and this is exactly what is checked when something goes wrong.
  it('without a version, no number is shown', async () => {
    const load = brand.load();
    http.expectOne('/api/settings/brand').flush(brandWithName('Catalina Support', '  '));
    await load;

    expect(brand.versionOfSystem()).toBe('');

    const otra = brand.reload();
    http
      .expectOne('/api/settings/brand')
      .flush({ error: 'error interno' }, { status: 500, statusText: 'Server Error' });
    await otra;

    expect(brand.versionOfSystem()).toBe('');
  });

  it('identifies a development build and exposes its HTTPS source', async () => {
    const load = brand.load();
    http.expectOne('/api/settings/brand').flush({
      ...brandWithName('Catalina Support'),
      development: true,
    });
    await load;

    expect(brand.versionOfSystem()).toBe('v1.0 · dev');
    expect(brand.source()).toEqual({
      url: 'https://github.com/Catalina-Support/catalina-support',
      license: 'AGPL-3.0-only',
    });
  });

  it('does not invent a link if the source is missing or not HTTPS', async () => {
    const load = brand.load();
    http.expectOne('/api/settings/brand').flush({
      ...brandWithName('Catalina Support'),
      sourceUrl: 'javascript:alert(1)',
    });
    await load;

    expect(brand.source()).toBeNull();
  });

  // **The installation time zone travels in the brand**: it decides how all dates are read,
  // and the first ticket list already needs it. Without a brand it stays empty, and the formatter
  // falls back to the browser zone.
  it('the installation time zone is read from the brand', async () => {
    expect(brand.zoneTime()).toBe('');

    const load = brand.load();
    http
      .expectOne('/api/settings/brand')
      .flush(brandWithName('Catalina Support', '1.0', 'Europe/Madrid'));
    await load;

    expect(brand.zoneTime()).toBe('Europe/Madrid');
  });

  it('a blank zone does not leave the brand without a usable zone', async () => {
    const load = brand.load();
    http.expectOne('/api/settings/brand').flush(brandWithName('Catalina Support', '1.0', '  '));
    await load;

    // Empty: the formatter decides, and reads with the browser zone (shared/fechas.ts).
    expect(brand.zoneTime()).toBe('');
  });

  // **The logo belongs to the brand**: it is uploaded to its slot (`variant`) in a `FormData`, and what
  // the backend answers is the whole configuration document (docs/modules/settings.md).
  it('uploadLogo uploads the file to its slot by POST', async () => {
    const file = new File(['logo'], 'marca.png', { type: 'image/png' });
    const subida = brand.uploadLogo(true, file);

    const request = http.expectOne('/api/settings/brand/logo?variant=dark');
    expect(request.request.method).toBe('POST');
    const data = request.request.body as FormData;
    expect(data).toBeInstanceOf(FormData);
    expect((data.get('logo') as File).name).toBe('marca.png');
    request.flush(CONFIGURATION_WITH_LOGO);

    await expect(subida).resolves.toEqual(CONFIGURATION_WITH_LOGO);
  });

  it('uploadLogo distinguishes the light slot from the dark one', async () => {
    const file = new File(['logo'], 'marca.png', { type: 'image/png' });
    const subida = brand.uploadLogo(false, file);

    const request = http.expectOne('/api/settings/brand/logo?variant=light');
    request.flush(CONFIGURATION_WITH_LOGO);

    await subida;
  });

  // **Resetting the logo**: the same slot, but through `DELETE`.
  it('resetLogo removes the custom logo from its slot by DELETE', async () => {
    const restablecido = brand.resetLogo(true);

    const request = http.expectOne('/api/settings/brand/logo?variant=dark');
    expect(request.request.method).toBe('DELETE');
    request.flush(CONFIGURATION_WITH_LOGO);

    await expect(restablecido).resolves.toEqual(CONFIGURATION_WITH_LOGO);
  });

  it('uploads and resets the site icon through its own routes', async () => {
    const file = new File(['icono'], 'icono.png', { type: 'image/png' });
    const subida = brand.uploadIcon(file);
    const post = http.expectOne('/api/settings/brand/site-icon');
    expect(post.request.method).toBe('POST');
    expect(((post.request.body as FormData).get('icon') as File).name).toBe('icono.png');
    post.flush(CONFIGURATION_WITH_LOGO);
    await subida;

    const restauracion = brand.resetIcon();
    const remove = http.expectOne('/api/settings/brand/site-icon');
    expect(remove.request.method).toBe('DELETE');
    remove.flush(CONFIGURATION_WITH_LOGO);
    await restauracion;
  });

  it('applies the custom icon and falls back to the effective light logo with a version', async () => {
    const load = brand.load();
    http.expectOne('/api/settings/brand').flush({
      ...brandWithName('Catalina Support'),
      logo: {
        light: { filled: true },
        dark: { filled: false },
        siteIcon: { filled: true },
      },
      logoVersion: '20261020T134700',
    });
    await load;

    expect(document.head.querySelector('link[rel~="icon"]')?.getAttribute('href')).toBe(
      '/api/settings/brand/site-icon?v=20261020T134700',
    );
  });

  it('without an icon or light logo, uses the factory light logo as the favicon', async () => {
    const load = brand.load();
    http.expectOne('/api/settings/brand').flush(brandWithName('Catalina Support'));
    await load;

    expect(document.head.querySelector('link[rel~="icon"]')?.getAttribute('href')).toBe(
      FACTORY_LOGO_LIGHT,
    );
  });

  // **The color preview**: the backend is asked without saving it, the color travels escaped and
  // **the whole brand** comes back, which is what the screen reads.
  it('previewColor requests the brand with the color and returns what it receives', async () => {
    const view = brand.previewColor('#1d4ed8');

    const request = http.expectOne('/api/settings/brand?color=%231d4ed8');
    expect(request.request.method).toBe('GET');
    const esperada = brandWithName('Catalina Support');
    request.flush(esperada);

    await expect(view).resolves.toEqual(esperada);
  });
});

describe('InstallationTitle', () => {
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting(), InstallationTitle],
    });

    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  // The tab is named after the installation, and **changes when the new name is saved** without a reload.
  it('the tab takes the installation name, and changes when it is saved', async () => {
    const title = TestBed.inject(Title);
    const brand = TestBed.inject(BrandService);

    TestBed.inject(InstallationTitle).updateTitle();
    expect(title.getTitle()).toBe(FACTORY_NAME);

    const load = brand.load();
    http.expectOne('/api/settings/brand').flush(brandWithName('Mesa de ayuda de Acme'));
    await load;
    TestBed.flushEffects();

    expect(title.getTitle()).toBe('Mesa de ayuda de Acme');
  });
});
