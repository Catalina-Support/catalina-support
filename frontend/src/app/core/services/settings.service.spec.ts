import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { SettingsService, type Configuration } from './settings.service';

/**
 * The configuration the backend answers with. It is **a whole document**: what is tested here is that
 * the service calls the right route with the right body and returns what it receives, not what the
 * screen does with it (docs/modules/settings.md).
 */
const CONFIGURATION: Configuration = {
  reportOverdueCriticalHours: 4,
  reportOverdueHighHours: 24,
  reportOverdueMediumHours: 72,
  reportOverdueLowHours: 120,
  name: 'Ayuntamiento de Ejemplo',
  entryMethod: 'local',
  directory: {
    host: 'ldap.ejemplo.com',
    port: '389',
    useTls: false,
    bindDn: 'cn=servicio,dc=ejemplo,dc=com',
    searchBase: 'dc=ejemplo,dc=com',
    userFilter: '(uid={0})',
    attrEmail: 'mail',
    attrName: 'givenName',
    attrLastName: 'sn',
    attrId: 'uid',
    passwordSet: true,
  },
  keycloak: {
    issuer: 'https://keycloak.ejemplo.com/realms/catalina',
    clientId: 'catalina-support',
    redirectUri: 'https://soporte.demo.com/login',
    secretSet: true,
  },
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
  timeZone: 'America/Guayaquil',
  publicAppUrl: 'https://soporte.demo.com',
  numberPrefix: 'CS',
  mainAssignment: 'round_robin',
  mainNotification: 'assignee',
  internalAssignment: 'none',
  internalNotification: 'nobody',
  developmentAssignment: 'round_robin',
  developmentNotification: 'whole_team',
  updatedAt: '2026-09-29T00:00:00Z',
  aiUrl: 'http://catalina_support_ai:8080',
  aiModel: 'qwen2.5-1.5b-instruct',
  brand: {
    light: { filled: false },
    dark: { filled: false },
    siteIcon: { filled: false },
  },
};

describe('SettingsService', () => {
  let settings: SettingsService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });

    settings = TestBed.inject(SettingsService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  // **Listing**: the screen reads the whole document at once, and the service returns what arrives.
  it('load requests the configuration and returns what it receives', async () => {
    const load = settings.load();

    const request = http.expectOne('/api/settings');
    expect(request.request.method).toBe('GET');
    request.flush(CONFIGURATION);

    await expect(load).resolves.toEqual(CONFIGURATION);
  });

  // **Saving each block is the same `PUT`**: the document travels whole and the service sends it
  // exactly as the screen composes it.
  it('save sends the whole document by PUT and returns what it receives', async () => {
    const newValue = { ...CONFIGURATION, name: 'Otro nombre' };
    const saved = settings.save(newValue);

    const request = http.expectOne('/api/settings');
    expect(request.request.method).toBe('PUT');
    expect(request.request.body).toEqual(newValue);
    request.flush(newValue);

    await expect(saved).resolves.toEqual(newValue);
  });

  // Integration tests save nothing; what matters is that each one goes to its route with what
  // is on screen.
  it('testDirectory sends what was entered to its route', async () => {
    const written = {
      host: 'ldap.ejemplo.com',
      searchBase: 'dc=ejemplo,dc=com',
      bindPassword: 'x',
    };
    const test = settings.testDirectory(written);

    const request = http.expectOne('/api/settings/directory/test');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual(written);
    request.flush(null);

    await test;
  });

  it('testKeycloak sends what was entered to its route', async () => {
    const written = { issuer: 'https://keycloak.ejemplo.com/realms/catalina', clientSecret: 'x' };
    const test = settings.testKeycloak(written);

    const request = http.expectOne('/api/settings/keycloak/test');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual(written);
    request.flush(null);

    await test;
  });

  it('testMail sends the ephemeral recipient and returns the acceptance', async () => {
    const written = {
      host: 'smtp.ejemplo.com',
      port: '587',
      securityMode: 'starttls' as const,
      insecureAccepted: false,
      user: 'mesa',
      password: '',
      fromName: 'Mesa',
      fromEmail: 'mesa@ejemplo.com',
      testRecipient: 'destino@ejemplo.com',
    };
    const test = settings.testEmail(written);
    const request = http.expectOne('/api/settings/mail/test');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual(written);
    request.flush({ status: 'ok', recipient: 'destino@ejemplo.com' });
    await expect(test).resolves.toEqual({ status: 'ok', recipient: 'destino@ejemplo.com' });
  });

  it('testEngine sends the engine address to its route', async () => {
    const test = settings.testEngine('http://catalina_support_ai:8080');

    const request = http.expectOne('/api/settings/ai/test');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ url: 'http://catalina_support_ai:8080' });
    request.flush(null);

    await test;
  });
});
