import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { TranslationService } from '../i18n/translation.service';
import { SessionService } from './session.service';

const USER = {
  id: 7,
  name: 'Ana',
  lastName: 'Pérez',
  email: 'ana@ejemplo.com',
  role: 'user',
  origin: 'local',
  factory: false,
};

describe('SessionService', () => {
  let session: SessionService;
  let http: HttpTestingController;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });

    session = TestBed.inject(SessionService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    http.verify();
    localStorage.clear();
  });

  it('stores the token on login and remembers who it belongs to', async () => {
    const entry = session.signIn('ana@ejemplo.com', 'una-contraseña-larga');

    const request = http.expectOne('/api/auth/login');
    expect(request.request.body).toEqual({
      email: 'ana@ejemplo.com',
      password: 'una-contraseña-larga',
    });
    request.flush({ token: 'un-token', expiresAt: '2026-09-24T04:00:00Z', user: USER });
    await entry;

    expect(session.thereAreToken()).toBe(true);
    expect(localStorage.getItem('catalina-support.token')).toBe('un-token');
    expect(session.user()?.name).toBe('Ana');
    // Signing in does not change the global language because of an account's old value.
    expect(TestBed.inject(TranslationService).language()).toBe('en');
  });

  it('leaves no token if login fails', async () => {
    const entry = session.signIn('ana@ejemplo.com', 'mal');
    http
      .expectOne('/api/auth/login')
      .flush({ error: 'auth.invalidCredentials' }, { status: 401, statusText: 'Unauthorized' });

    await expect(entry).rejects.toBeTruthy();
    expect(session.thereAreToken()).toBe(false);
    expect(session.user()).toBeNull();
  });

  it('on logout, clears the session and notifies the backend', async () => {
    localStorage.setItem('catalina-support.token', 'un-token');

    const exit = session.exit();
    http.expectOne('/api/auth/logout').flush({ status: 'ok' });
    await exit;

    expect(session.thereAreToken()).toBe(false);
    expect(session.user()).toBeNull();
    // Signing out on purpose is not "your session expired": there is nothing to explain.
    expect(session.sessionExpired()).toBe(false);
  });

  it('logs out even if the backend does not answer: the session belongs to the browser', async () => {
    localStorage.setItem('catalina-support.token', 'un-token');

    const exit = session.exit();
    http
      .expectOne('/api/auth/logout')
      .flush(null, { status: 503, statusText: 'Service Unavailable' });
    await exit;

    expect(session.thereAreToken()).toBe(false);
  });

  it('check() without a token asks nothing and considers the session checked', async () => {
    await expect(session.check()).resolves.toBeNull();

    expect(session.checkedTheSession()).toBe(true);
    expect(session.user()).toBeNull();
  });

  it('check() with a token that is no longer valid forgets the session', async () => {
    localStorage.setItem('catalina-support.token', 'caducado');

    const comprobacion = session.check();
    http
      .expectOne('/api/auth/me')
      .flush({ error: 'auth.session.invalid' }, { status: 401, statusText: 'Unauthorized' });

    await expect(comprobacion).resolves.toBeNull();
    expect(session.thereAreToken()).toBe(false);
    expect(session.sessionExpired()).toBe(true);
  });

  it('asking whether there is a session before login does not leave the answer stuck', async () => {
    // This was a real bug: `hayToken` was computed by reading storage without depending
    // on anything, so it kept the first "no" forever, and after signing in successfully the
    // guard kept sending the user back to the entry screen.
    expect(session.thereAreToken()).toBe(false);

    const entry = session.signIn('ana@ejemplo.com', 'una-contraseña-larga');
    http
      .expectOne('/api/auth/login')
      .flush({ token: 'un-token', expiresAt: '2026-09-24T04:00:00Z', user: USER });
    await entry;

    expect(session.thereAreToken()).toBe(true);
  });

  it('the token is read from storage every time, not kept in memory', () => {
    expect(session.token()).toBeNull();

    // Another tab (or anyone) writes the token: this tab sees it without being told.
    localStorage.setItem('catalina-support.token', 'puesto-desde-fuera');
    expect(session.token()).toBe('puesto-desde-fuera');
    expect(session.thereAreToken()).toBe(true);
  });

  it('the adopted profile keeps what the users module does not know: the identifier and the factory account', async () => {
    // The `users` module returns only accounts from the table, and the factory account is not in it: if
    // the session adopted its whole response, that account would stop being recognized as factory.
    localStorage.setItem('catalina-support.token', 'un-token');
    const comprobacion = session.check();
    http.expectOne('/api/auth/me').flush({ user: { ...USER, factory: true, id: 1 } });
    await comprobacion;

    session.update({
      name: 'Administrador',
      lastName: 'de fábrica',
      email: '',
      role: 'administrator',
      origin: 'local',
    });

    expect(session.user()?.id).toBe(1);
    expect(session.user()?.factory).toBe(true);
    expect(session.user()?.name).toBe('Administrador');
    // And the new language takes over inside the application from that moment.
    expect(TestBed.inject(TranslationService).language()).toBe('en');
  });
  // The entry paths: the entry screen offers the Keycloak button only if this
  // installation has it, and the backend says so (docs/modules/auth.md, decision 27).
  describe('the login paths', () => {
    it('asks the backend which paths exist', async () => {
      expect(session.paths().keycloak).toBe(false);

      const load = session.loadPaths();
      http
        .expectOne('/api/auth/methods')
        .flush({ method: 'ad', local: false, ad: true, keycloak: false });
      await load;

      // **One method at a time**: the name of the one in place arrives, along with which of the three paths
      // is open. The screen must not know the names: what it looks at is which path to offer
      // (`docs/modules/settings.md`, section 5.8).
      expect(session.paths()).toEqual({ method: 'ad', local: false, ad: true, keycloak: false });
    });

    it('without a response, keeps the local path: it does not offer what it cannot verify', async () => {
      const load = session.loadPaths();
      http
        .expectOne('/api/auth/methods')
        .flush({ error: 'error interno' }, { status: 500, statusText: 'Server Error' });
      await load;

      expect(session.paths().keycloak).toBe(false);
      expect(session.paths().local).toBe(true);
      expect(session.paths().method).toBe('local');
    });

    // The Keycloak return carries the token in the fragment: the screen reads it and adopts it here,
    // without going through the form (docs/modules/auth.md, decisions 13 and 30).
    it('adopts the token returned by Keycloak', () => {
      session.adoptToken('el-token-de-la-vuelta');

      expect(session.thereAreToken()).toBe(true);
      expect(localStorage.getItem('catalina-support.token')).toBe('el-token-de-la-vuelta');
    });
  });
});
