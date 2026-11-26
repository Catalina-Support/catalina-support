import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { TranslationService } from '../i18n/translation.service';
import { SettingsPage } from './settings-page';

/**
 * **La región horaria y la dirección pública de la instalación.** Lo que se prueba aquí es lo que la
 * pantalla enseña y lo que manda al guardar: que el buscador filtre la lista de zonas, que la elegida
 * viaje en el `PUT`, que el aviso de que no hay https salga y se calle cuando toca, y que al cargar se
 * vea lo guardado. El aspecto y el teclado, en un navegador, los cubre la capa de Playwright.
 */
const CONFIGURACION = {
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
  primaryColor: '#1d4ed8',
  timeZone: 'UTC',
  publicAppUrl: 'https://soporte.demo.com',
  numberPrefix: 'CS',
  mainAssignment: 'por_turnos',
  mainNotification: 'al_asignado',
  internalAssignment: 'ninguna',
  internalNotification: 'a_nadie',
  aiUrl: 'http://catalina_support_ai:8080',
  aiModel: 'qwen2.5-1.5b-instruct',
  updatedAt: '2026-09-29T00:00:00Z',
  brand: {
    light: { filled: false },
    dark: { filled: false },
    siteIcon: { filled: false },
  },
};

/** La marca que se contesta cuando la pantalla la relee al guardar. */
const MARCA = {
  name: CONFIGURACION.name,
  version: '1.0.1',
  timeZone: 'America/Guayaquil',
  primaryColor: '#1d4ed8',
  colors: {
    light: '#1d4ed8',
    dark: '#1d4ed8',
    onLight: '#ffffff',
    onDark: '#0d0f12',
    isDefault: true,
  },
  logo: {
    light: { filled: false },
    dark: { filled: false },
    siteIcon: { filled: false },
  },
  logoVersion: '',
};

const CATALOGO = {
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

describe('SettingsPage: la región horaria y la dirección pública', () => {
  let http: HttpTestingController;

  beforeEach(async () => {
    localStorage.clear();

    await TestBed.configureTestingModule({
      imports: [SettingsPage],
      providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter([])],
    }).compileComponents();

    // La pantalla se prueba en español, que es el idioma con el que se lee en el documento.
    TestBed.inject(TranslationService).cambiar('es');
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    http.verify();
    localStorage.clear();
  });

  /** Deja correr las promesas: el backend de prueba contesta en el acto. */
  function esperar(): Promise<void> {
    return new Promise((resolve) => setTimeout(resolve));
  }

  /** Monta la pantalla y responde lo primero que pide: la configuración. */
  async function montar(
    semilla: typeof CONFIGURACION = CONFIGURACION,
  ): Promise<ComponentFixture<SettingsPage>> {
    const fixture = TestBed.createComponent(SettingsPage);
    fixture.detectChanges();
    http.expectOne('/api/settings').flush(semilla);
    await esperar();
    http.expectOne('/api/tickets/types').flush({
      types: [
        { code: 'incidente', prefix: 'CS', active: true, isDefault: true },
        { code: 'desarrollo', prefix: 'DEV', active: true, isDefault: false },
      ],
    });
    await esperar();
    http.expectOne('/api/settings/ai/models').flush(CATALOGO);
    await esperar();
    fixture.detectChanges();
    return fixture;
  }

  function opciones(fixture: ComponentFixture<SettingsPage>): HTMLElement[] {
    return Array.from(fixture.nativeElement.querySelectorAll('[role="option"]')) as HTMLElement[];
  }

  function botonDeGuardar(fixture: ComponentFixture<SettingsPage>): HTMLButtonElement {
    const botones = Array.from(
      fixture.nativeElement.querySelectorAll('button'),
    ) as HTMLButtonElement[];
    // **La región y la dirección tienen su propio botón** (decisión del responsable, 2026-09-29): se
    // prefiere el suyo, que es el que está encendido cuando lo que ha cambiado es la zona o la
    // dirección. El de la numeración sigue valiendo para lo suyo.
    const boton =
      botones.find((candidato) =>
        candidato.textContent?.includes('Guardar la región y la dirección'),
      ) ?? botones.find((candidato) => candidato.textContent?.includes('Guardar la numeración'));

    if (!boton) {
      throw new Error('No se encontró ningún botón de guardar');
    }

    return boton;
  }

  /** El texto del aviso de que la dirección no va cifrada, o vacío si no está. */
  function avisoInseguro(fixture: ComponentFixture<SettingsPage>): string {
    const avisos = Array.from(fixture.nativeElement.querySelectorAll('app-aviso')) as HTMLElement[];
    return (
      avisos.find((aviso) => aviso.textContent?.includes('sin cifrar'))?.textContent?.trim() ?? ''
    );
  }

  /** Escribe en un campo como lo haría alguien: valor y evento `input`. */
  function escribir(
    fixture: ComponentFixture<SettingsPage>,
    selector: string,
    valor: string,
  ): void {
    const campo = fixture.nativeElement.querySelector(selector) as HTMLInputElement;
    campo.value = valor;
    campo.dispatchEvent(new Event('input'));
    fixture.detectChanges();
  }

  it('permite configurar métodos vacíos y conserva local si el guardado es rechazado', async () => {
    const fixture = await montar();
    const selector = fixture.nativeElement.querySelector('#metodo-entrada') as HTMLSelectElement;
    for (const metodo of ['ad', 'keycloak']) {
      const opcion = selector.querySelector(`option[value="${metodo}"]`) as HTMLOptionElement;
      expect(opcion.disabled).toBe(false);
      selector.value = metodo;
      selector.dispatchEvent(new Event('change'));
      fixture.detectChanges();
      expect(
        fixture.nativeElement.querySelector(metodo === 'ad' ? '#dir-servidor' : '#kc-emisor'),
      ).not.toBeNull();
    }
    http.expectNone((peticion) => peticion.method === 'PUT');
    const guardar = Array.from(fixture.nativeElement.querySelectorAll('button')).find((boton) =>
      (boton as HTMLButtonElement).textContent?.includes('Guardar cómo se entra'),
    ) as HTMLButtonElement;
    expect(guardar).toBeTruthy();
    guardar.click();
    await esperar();
    const peticion = http.expectOne((r) => r.method === 'PUT' && r.url === '/api/settings');
    expect(peticion.request.body.entryMethod).toBe('keycloak');
    peticion.flush(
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

  it('el buscador filtra la lista de zonas', async () => {
    const fixture = await montar();
    expect(opciones(fixture).length).toBeGreaterThan(1);

    escribir(fixture, '#zona-busqueda', 'guayaquil');

    const filtradas = opciones(fixture);
    expect(filtradas.length).toBe(1);
    expect(filtradas[0].textContent).toContain('America/Guayaquil');
  });

  it('elegir una zona la manda en el PUT', async () => {
    const fixture = await montar();

    escribir(fixture, '#zona-busqueda', 'guayaquil');
    opciones(fixture)[0].click();
    fixture.detectChanges();

    const zonaSeleccionada = fixture.nativeElement.querySelector(
      '#zona-seleccionada',
    ) as HTMLInputElement;
    expect(zonaSeleccionada.value).toBe('America/Guayaquil');
    expect(zonaSeleccionada.readOnly).toBe(true);

    // Elegir una zona distinta de la guardada ya pide guardar.
    const guardar = botonDeGuardar(fixture);
    expect(guardar.disabled).toBe(false);

    guardar.click();
    await esperar();

    const peticion = http.expectOne(
      (candidata) => candidata.method === 'PUT' && candidata.url === '/api/settings',
    );
    const cuerpo = peticion.request.body as { timeZone: string; publicAppUrl: string };
    expect(cuerpo.timeZone).toBe('America/Guayaquil');
    expect(cuerpo.publicAppUrl).toBe(CONFIGURACION.publicAppUrl);
    peticion.flush({ ...CONFIGURACION, timeZone: 'America/Guayaquil' });
    await esperar();

    // Al guardar, la pantalla relee la marca: se contesta para no dejar la petición colgada.
    http.expectOne('/api/settings/brand').flush(MARCA);
    await esperar();
  });

  it('el aviso de seguridad sale con http y no sale con https ni con el campo vacío', async () => {
    const fixture = await montar();

    // La dirección guardada es https: no hay nada que avisar.
    expect(avisoInseguro(fixture)).toBe('');

    escribir(fixture, '#direccion-publica', '');
    expect(avisoInseguro(fixture)).toBe('');

    escribir(fixture, '#direccion-publica', 'http://soporte.local:8080');
    expect(avisoInseguro(fixture)).toContain('sin cifrar');
    // **No bloquea nada**: se puede guardar igual.
    expect(botonDeGuardar(fixture).disabled).toBe(false);

    escribir(fixture, '#direccion-publica', 'https://soporte.demo.com');
    expect(avisoInseguro(fixture)).toBe('');
  });

  it('al cargar se enseñan la zona y la dirección guardadas', async () => {
    const fixture = await montar({
      ...CONFIGURACION,
      timeZone: 'America/Guayaquil',
      publicAppUrl: 'http://soporte.local:8080',
    });

    const elegida = fixture.nativeElement.querySelector(
      '[role="option"][aria-selected="true"]',
    ) as HTMLElement | null;
    expect(elegida?.textContent).toContain('America/Guayaquil');

    const zonaSeleccionada = fixture.nativeElement.querySelector(
      '#zona-seleccionada',
    ) as HTMLInputElement;
    expect(zonaSeleccionada.value).toBe('America/Guayaquil');
    expect(zonaSeleccionada.readOnly).toBe(true);

    const campo = fixture.nativeElement.querySelector('#direccion-publica') as HTMLInputElement;
    expect(campo.value).toBe('http://soporte.local:8080');

    // La zona elegida se explica sola: la hora que es en ella y su desfase.
    const texto = fixture.nativeElement.textContent as string;
    expect(texto).toContain('Ahora son las');
    expect(texto).toMatch(/GMT[+-]\d/);
  });

  // **La vista previa del color la sirve la marca**: la pantalla usa `BrandService` para preguntar
  // cómo quedaría el color, sin guardarlo, y la petición va con el color escapado.
  it('elegir un color pide la vista previa a la marca', async () => {
    const fixture = await montar();

    const campo = fixture.nativeElement.querySelector('input[type="color"]') as HTMLInputElement;
    campo.value = '#123456';
    campo.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    const peticion = http.expectOne('/api/settings/brand?color=%23123456');
    expect(peticion.request.method).toBe('GET');
    peticion.flush({ ...MARCA, primaryColor: '#123456' });
    await esperar();
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent as string).toContain('#123456');
  });

  it('refresca sin ocultar el catálogo ni permitir dos peticiones simultáneas', async () => {
    const fixture = await montar();
    expect(fixture.nativeElement.textContent as string).toContain('Qwen 1.5B');

    const boton = Array.from(fixture.nativeElement.querySelectorAll('button')).find((candidato) =>
      (candidato as HTMLButtonElement).textContent?.includes('Refrescar catálogo'),
    ) as HTMLButtonElement;
    boton.click();
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent as string).toContain('Qwen 1.5B');
    expect(boton.disabled).toBe(true);
    expect(boton.textContent).toContain('Refrescando');
    const solicitud = http.expectOne('/api/settings/ai/models');
    boton.click();
    http.expectNone('/api/settings/ai/models');

    solicitud.flush({
      ...CATALOGO,
      diskAvailableBytes: 2048,
    });
    await esperar();
    fixture.detectChanges();
    expect(boton.disabled).toBe(false);
  });

  it('muestra el fallo del catálogo dentro de la tarjeta y permite reintentar', async () => {
    const fixture = await montar();
    const boton = Array.from(fixture.nativeElement.querySelectorAll('button')).find((candidato) =>
      (candidato as HTMLButtonElement).textContent?.includes('Refrescar catálogo'),
    ) as HTMLButtonElement;

    boton.click();
    http
      .expectOne('/api/settings/ai/models')
      .flush({ error: 'error interno' }, { status: 503, statusText: 'Unavailable' });
    await esperar();
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent as string).toContain('Algo ha fallado por nuestra parte.');
    expect(boton.textContent).toContain('Reintentar');

    boton.click();
    http.expectOne('/api/settings/ai/models').flush(CATALOGO);
    await esperar();
    fixture.detectChanges();
    expect(boton.textContent).toContain('Refrescar catálogo');
  });
});
