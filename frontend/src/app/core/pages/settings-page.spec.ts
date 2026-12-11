import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { TranslationService } from '../i18n/translation.service';
import { SettingsPage } from './settings-page';

/**
 * **The installation time zone and public address.** What is tested here is what the screen shows and
 * what it sends on save: that the search field filters the zone list, that the chosen zone travels in
 * the `PUT`, that the warning about missing https appears and stays quiet when it should, and that
 * what is stored is visible on load. Appearance and keyboard are covered by the Playwright layer in a
 * browser.
 */
const CONFIGURATION = {
  name: 'Ayuntamiento de Ejemplo',
  entryMethod: 'local',
  directory: {
    host: '',
    port: '',
    useTls: false,
    bindDn: '',
    searchBase: '',
    userFilter: '',
    attrEmail: '',
    attrName: '',
    attrLastName: '',
    attrId: '',
    passwordSet: false,
  },
  keycloak: { issuer: '', clientId: '', redirectUri: '', secretSet: false },
  mail: {
    host: 'smtp.ejemplo.com',
    port: '587',
    securityMode: 'starttls',
    insecureAccepted: false,
    user: 'mesa',
    fromName: 'Mesa',
    fromEmail: 'mesa@ejemplo.com',
    passwordSet: true,
  },
  language: 'es',
  timeZone: 'UTC',
  publicAppUrl: 'https://soporte.demo.com',
  numberPrefix: 'CS',
  mainAssignment: 'round_robin',
  mainNotification: 'assignee',
  internalAssignment: 'none',
  internalNotification: 'nobody',
  developmentAssignment: 'round_robin',
  developmentNotification: 'whole_team',
  aiUrl: 'http://catalina_support_ai:8080',
  aiModel: 'qwen2.5-1.5b-instruct',
  updatedAt: '2026-09-29T00:00:00Z',
  brand: {
    light: { filled: false },
    dark: { filled: false },
    siteIcon: { filled: false },
  },
};

/** The brand answered when the screen reads it again on save. */
const BRAND = {
  name: CONFIGURATION.name,
  version: '1.0',
  timeZone: 'America/Guayaquil',
  logo: {
    light: { filled: false },
    dark: { filled: false },
    siteIcon: { filled: false },
  },
  logoVersion: '',
};

const CATALOG = {
  diskAvailableBytes: 1024,
  models: [
    {
      id: 'qwen2.5-1.5b-instruct',
      name: 'Qwen 1.5B',
      downloadBytes: 512,
      ramBytes: 1024,
      checksum: 'abc',
      source: 'https://example.com/model',
      license: 'Apache-2.0',
      licenseUrl: '',
      installed: true,
      partial: false,
      downloading: false,
      downloadedBytes: 512,
      phase: 'active',
      active: true,
      healthy: true,
      error: '',
    },
  ],
};

describe('SettingsPage: the time zone and the public address', () => {
  let http: HttpTestingController;

  beforeEach(async () => {
    localStorage.clear();

    await TestBed.configureTestingModule({
      imports: [SettingsPage],
      providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter([])],
    }).compileComponents();

    // The screen is tested in Spanish, which is the language used in the document.
    TestBed.inject(TranslationService).change('es');
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    http.verify();
    localStorage.clear();
  });

  /** Lets promises run: the test backend answers immediately. */
  function esperar(): Promise<void> {
    return new Promise((resolve) => setTimeout(resolve));
  }

  /** Mounts the screen and answers the first thing it requests: the configuration. */
  async function montar(
    semilla: typeof CONFIGURATION = CONFIGURATION,
  ): Promise<ComponentFixture<SettingsPage>> {
    const fixture = TestBed.createComponent(SettingsPage);
    fixture.detectChanges();
    http.expectOne('/api/settings').flush(semilla);
    await esperar();
    http.expectOne('/api/tickets/types').flush({
      types: [
        { code: 'incident', prefix: 'CS', active: true, isDefault: true },
        { code: 'development', prefix: 'DEV', active: true, isDefault: false },
      ],
    });
    await esperar();
    http.expectOne('/api/settings/ai/models').flush(CATALOG);
    await esperar();
    fixture.detectChanges();
    return fixture;
  }

  function options(fixture: ComponentFixture<SettingsPage>): HTMLElement[] {
    return Array.from(fixture.nativeElement.querySelectorAll('[role="option"]')) as HTMLElement[];
  }

  function buttonOfSave(fixture: ComponentFixture<SettingsPage>): HTMLButtonElement {
    const buttons = Array.from(
      fixture.nativeElement.querySelectorAll('button'),
    ) as HTMLButtonElement[];
    // **Region and address have their own button** (owner's decision, 2026-09-29):
    // theirs is preferred, since it is the one enabled when the zone or address changed.
    // The numbering one still applies to its own part.
    const button =
      buttons.find((candidato) =>
        candidato.textContent?.includes('Guardar la región y la dirección'),
      ) ?? buttons.find((candidato) => candidato.textContent?.includes('Guardar la numeración'));

    if (!button) {
      throw new Error('No se encontró ningún botón de guardar');
    }

    return button;
  }

  /** The warning text that the address is not encrypted, or empty if it is not shown. */
  function noticeInsecure(fixture: ComponentFixture<SettingsPage>): string {
    const notices = Array.from(
      fixture.nativeElement.querySelectorAll('app-notice'),
    ) as HTMLElement[];
    return (
      notices.find((notice) => notice.textContent?.includes('sin cifrar'))?.textContent?.trim() ??
      ''
    );
  }

  /** Types into a field as a person would: value and `input` event. */
  function write(fixture: ComponentFixture<SettingsPage>, selector: string, value: string): void {
    const field = fixture.nativeElement.querySelector(selector) as HTMLInputElement;
    field.value = value;
    field.dispatchEvent(new Event('input'));
    fixture.detectChanges();
  }

  it('hides the Incident distribution when Incident is disabled and keeps the other flow active', async () => {
    const fixture = await montar();
    const incident = fixture.nativeElement.querySelector(
      '#tipo-activo-incident',
    ) as HTMLInputElement;
    incident.checked = false;
    incident.dispatchEvent(new Event('change'));
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('#reparto-principal')).toBeNull();
    expect(fixture.nativeElement.querySelector('#reparto-interno')).toBeNull();
    expect(fixture.nativeElement.querySelector('#reparto-desarrollo')).not.toBeNull();
  });

  it('hides the Development distribution when Development is disabled', async () => {
    const fixture = await montar();
    const development = fixture.nativeElement.querySelector(
      '#tipo-activo-development',
    ) as HTMLInputElement;
    development.checked = false;
    development.dispatchEvent(new Event('change'));
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('#reparto-desarrollo')).toBeNull();
    expect(fixture.nativeElement.querySelector('#reparto-principal')).not.toBeNull();
  });

  it('does not allow disabling the last active flow', async () => {
    const fixture = await montar();
    const incident = fixture.nativeElement.querySelector(
      '#tipo-activo-incident',
    ) as HTMLInputElement;
    incident.checked = false;
    incident.dispatchEvent(new Event('change'));
    fixture.detectChanges();

    const development = fixture.nativeElement.querySelector(
      '#tipo-activo-development',
    ) as HTMLInputElement;
    development.checked = false;
    development.dispatchEvent(new Event('change'));
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain(
      'Debe quedar al menos un tipo de solicitud activo.',
    );
    expect(fixture.nativeElement.querySelector('#reparto-desarrollo')).not.toBeNull();
    expect(
      (fixture.nativeElement.querySelector('#tipo-activo-development') as HTMLInputElement).checked,
    ).toBe(true);
  });

  it('allows configuring empty methods and keeps local when saving is rejected', async () => {
    const fixture = await montar();
    const selector = fixture.nativeElement.querySelector('#metodo-entrada') as HTMLSelectElement;
    for (const method of ['ad', 'keycloak']) {
      const option = selector.querySelector(`option[value="${method}"]`) as HTMLOptionElement;
      expect(option.disabled).toBe(false);
      selector.value = method;
      selector.dispatchEvent(new Event('change'));
      fixture.detectChanges();
      expect(
        fixture.nativeElement.querySelector(method === 'ad' ? '#dir-servidor' : '#kc-emisor'),
      ).not.toBeNull();
    }
    http.expectNone((request) => request.method === 'PUT');
    const save = Array.from(fixture.nativeElement.querySelectorAll('button')).find((button) =>
      (button as HTMLButtonElement).textContent?.includes('Guardar cómo se entra'),
    ) as HTMLButtonElement;
    expect(save).toBeTruthy();
    save.click();
    await esperar();
    const request = http.expectOne((r) => r.method === 'PUT' && r.url === '/api/settings');
    expect(request.request.body.entryMethod).toBe('keycloak');
    request.flush(
      { error: 'settings.keycloak.incomplete' },
      { status: 422, statusText: 'Unprocessable Entity' },
    );
    await esperar();
    fixture.detectChanges();
    http.expectNone((r) => r.method === 'PUT');
    fixture.destroy();
    const recargada = await montar();
    expect(
      (recargada.nativeElement.querySelector('#metodo-entrada') as HTMLSelectElement).value,
    ).toBe('local');
  });

  it('the search filters the list of zones', async () => {
    const fixture = await montar();
    expect(options(fixture).length).toBeGreaterThan(1);

    write(fixture, '#zona-busqueda', 'guayaquil');

    const filtered = options(fixture);
    expect(filtered.length).toBe(1);
    expect(filtered[0].textContent).toContain('America/Guayaquil');
  });

  it('choosing a zone sends it in the PUT', async () => {
    const fixture = await montar();

    write(fixture, '#zona-busqueda', 'guayaquil');
    options(fixture)[0].click();
    fixture.detectChanges();

    const zoneSelected = fixture.nativeElement.querySelector(
      '#zona-seleccionada',
    ) as HTMLInputElement;
    expect(zoneSelected.value).toBe('America/Guayaquil');
    expect(zoneSelected.readOnly).toBe(true);

    // Choosing a zone different from the stored one already calls for saving.
    const save = buttonOfSave(fixture);
    expect(save.disabled).toBe(false);

    save.click();
    await esperar();

    const request = http.expectOne(
      (candidate) => candidate.method === 'PUT' && candidate.url === '/api/settings',
    );
    const body = request.request.body as { timeZone: string; publicAppUrl: string };
    expect(body.timeZone).toBe('America/Guayaquil');
    expect(body.publicAppUrl).toBe(CONFIGURATION.publicAppUrl);
    request.flush({ ...CONFIGURATION, timeZone: 'America/Guayaquil' });
    await esperar();

    // On save, the screen reads the brand again: it is answered so the request is not left hanging.
    http.expectOne('/api/settings/brand').flush(BRAND);
    await esperar();
  });

  it('the security warning appears with http and not with https or an empty field', async () => {
    const fixture = await montar();

    // The stored address is https: there is nothing to warn about.
    expect(noticeInsecure(fixture)).toBe('');

    write(fixture, '#direccion-publica', '');
    expect(noticeInsecure(fixture)).toBe('');

    write(fixture, '#direccion-publica', 'http://soporte.local:8080');
    expect(noticeInsecure(fixture)).toContain('sin cifrar');
    // **It blocks nothing**: it can still be saved.
    expect(buttonOfSave(fixture).disabled).toBe(false);

    write(fixture, '#direccion-publica', 'https://soporte.demo.com');
    expect(noticeInsecure(fixture)).toBe('');
  });

  it('on load, the saved zone and address are shown', async () => {
    const fixture = await montar({
      ...CONFIGURATION,
      timeZone: 'America/Guayaquil',
      publicAppUrl: 'http://soporte.local:8080',
    });

    const chosen = fixture.nativeElement.querySelector(
      '[role="option"][aria-selected="true"]',
    ) as HTMLElement | null;
    expect(chosen?.textContent).toContain('America/Guayaquil');

    const zoneSelected = fixture.nativeElement.querySelector(
      '#zona-seleccionada',
    ) as HTMLInputElement;
    expect(zoneSelected.value).toBe('America/Guayaquil');
    expect(zoneSelected.readOnly).toBe(true);

    const field = fixture.nativeElement.querySelector('#direccion-publica') as HTMLInputElement;
    expect(field.value).toBe('http://soporte.local:8080');

    // The chosen zone explains itself: the current time there and its offset.
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Ahora son las');
    expect(text).toMatch(/GMT[+-]\d/);
  });

  it('refreshes without hiding the catalog or allowing two simultaneous requests', async () => {
    const fixture = await montar();
    expect(fixture.nativeElement.textContent as string).toContain('Qwen 1.5B');

    const button = Array.from(fixture.nativeElement.querySelectorAll('button')).find((candidato) =>
      (candidato as HTMLButtonElement).textContent?.includes('Refrescar catálogo'),
    ) as HTMLButtonElement;
    button.click();
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent as string).toContain('Qwen 1.5B');
    expect(button.disabled).toBe(true);
    expect(button.textContent).toContain('Refrescando');
    const request = http.expectOne('/api/settings/ai/models');
    button.click();
    http.expectNone('/api/settings/ai/models');

    request.flush({
      ...CATALOG,
      diskAvailableBytes: 2048,
    });
    await esperar();
    fixture.detectChanges();
    expect(button.disabled).toBe(false);
  });

  it('shows the catalog failure inside the card and allows retrying', async () => {
    const fixture = await montar();
    const button = Array.from(fixture.nativeElement.querySelectorAll('button')).find((candidato) =>
      (candidato as HTMLButtonElement).textContent?.includes('Refrescar catálogo'),
    ) as HTMLButtonElement;

    button.click();
    http
      .expectOne('/api/settings/ai/models')
      .flush({ error: 'error interno' }, { status: 503, statusText: 'Unavailable' });
    await esperar();
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent as string).toContain(
      'Algo ha fallado por nuestra parte.',
    );
    expect(button.textContent).toContain('Reintentar');

    button.click();
    http.expectOne('/api/settings/ai/models').flush(CATALOG);
    await esperar();
    fixture.detectChanges();
    expect(button.textContent).toContain('Refrescar catálogo');
  });
});

describe('SettingsPage: Development distribution', () => {
  let http: HttpTestingController;

  beforeEach(async () => {
    localStorage.clear();
    await TestBed.configureTestingModule({
      imports: [SettingsPage],
      providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter([])],
    }).compileComponents();
    TestBed.inject(TranslationService).change('es');
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    http.verify();
    localStorage.clear();
  });

  it('offers the Development assignment and notification controls', async () => {
    const fixture = TestBed.createComponent(SettingsPage);
    fixture.detectChanges();
    http.expectOne('/api/settings').flush(CONFIGURATION);
    await new Promise((resolve) => setTimeout(resolve));
    http.expectOne('/api/tickets/types').flush({ types: [] });
    await new Promise((resolve) => setTimeout(resolve));
    http.expectOne('/api/settings/ai/models').flush(CATALOG);
    await new Promise((resolve) => setTimeout(resolve));
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('#reparto-desarrollo')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('#aviso-desarrollo')).not.toBeNull();
  });
});
