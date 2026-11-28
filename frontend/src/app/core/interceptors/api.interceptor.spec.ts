import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { AvailabilityService } from '../services/availability.service';
import { SessionService } from '../services/session.service';
import { apiInterceptor } from './api.interceptor';

describe('apiInterceptor', () => {
  let http: HttpClient;
  let control: HttpTestingController;
  let session: SessionService;
  let availability: AvailabilityService;
  let router: Router;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([apiInterceptor])),
        provideHttpClientTesting(),
        provideRouter([]),
      ],
    });

    http = TestBed.inject(HttpClient);
    control = TestBed.inject(HttpTestingController);
    session = TestBed.inject(SessionService);
    availability = TestBed.inject(AvailabilityService);
    router = TestBed.inject(Router);
  });

  afterEach(() => {
    control.verify();
    localStorage.clear();
  });

  it('sets the session header when there is a token', async () => {
    localStorage.setItem('catalina-support.token', 'un-token');

    const llamada = firstValueFrom(http.get('/api/users'));
    const request = control.expectOne('/api/users');
    expect(request.request.headers.get('Authorization')).toBe('Bearer un-token');
    request.flush({});
    await llamada;
  });

  it('sets no header when there is no session', async () => {
    const llamada = firstValueFrom(http.get('/api/health'));
    const request = control.expectOne('/api/health');
    expect(request.request.headers.has('Authorization')).toBe(false);
    request.flush({});
    await llamada;
  });

  it('on a 401 from a request with a session, forgets it and leads to the login', async () => {
    localStorage.setItem('catalina-support.token', 'caducado');
    const navegar = vi.spyOn(router, 'navigate').mockResolvedValue(true);

    const llamada = firstValueFrom(http.get('/api/auth/me'));
    control
      .expectOne('/api/auth/me')
      .flush({ error: 'auth.session.invalid' }, { status: 401, statusText: 'Unauthorized' });
    await expect(llamada).rejects.toBeTruthy();

    expect(session.thereAreToken()).toBe(false);
    expect(session.sessionExpired()).toBe(true);
    expect(navegar).toHaveBeenCalledWith(['/login']);
  });

  it('on a 401 at login, deletes nothing and leads nowhere', async () => {
    const navegar = vi.spyOn(router, 'navigate').mockResolvedValue(true);

    // Signing in carries no token: a 401 means "those credentials are invalid", and the screen reports it.
    const llamada = firstValueFrom(
      http.post('/api/auth/login', { email: 'a@b.com', password: 'x' }),
    );
    control
      .expectOne('/api/auth/login')
      .flush({ error: 'auth.invalidCredentials' }, { status: 401, statusText: 'Unauthorized' });
    await expect(llamada).rejects.toBeTruthy();

    expect(navegar).not.toHaveBeenCalled();
    expect(session.sessionExpired()).toBe(false);
  });

  it('a 401 when setting the password does not log anyone out of their session', async () => {
    localStorage.setItem('catalina-support.token', 'una-sesion-viva');
    const navegar = vi.spyOn(router, 'navigate').mockResolvedValue(true);

    // Someone with a session opens a link from an email that was already used: what expired is the link,
    // not their session, and the screen must be able to report it.
    const llamada = firstValueFrom(
      http.post('/api/auth/password/reset', { token: 'gastado', password: 'una-contraseña-larga' }),
    );
    control
      .expectOne('/api/auth/password/reset')
      .flush({ error: 'auth.token.used' }, { status: 401, statusText: 'Unauthorized' });
    await expect(llamada).rejects.toBeTruthy();

    expect(session.thereAreToken()).toBe(true);
    expect(navegar).not.toHaveBeenCalled();
  });

  it('neither does a 401 at login, even when another account has a session', async () => {
    localStorage.setItem('catalina-support.token', 'una-sesion-viva');
    const navegar = vi.spyOn(router, 'navigate').mockResolvedValue(true);

    const llamada = firstValueFrom(
      http.post('/api/auth/password/forgot', { email: 'quien@sea.com' }),
    );
    control
      .expectOne('/api/auth/password/forgot')
      .flush({ error: 'error interno' }, { status: 401, statusText: 'Unauthorized' });
    await expect(llamada).rejects.toBeTruthy();

    expect(session.thereAreToken()).toBe(true);
    expect(navegar).not.toHaveBeenCalled();
  });

  it('marks "server down" when there is no response or the server cannot handle the request', async () => {
    const first = firstValueFrom(http.get('/api/health'));
    control.expectOne('/api/health').error(new ProgressEvent('error'));
    await expect(first).rejects.toBeTruthy();
    expect(availability.withoutServer()).toBe(true);

    // And it goes away as soon as the backend answers again.
    const segunda = firstValueFrom(http.get('/api/health'));
    control.expectOne('/api/health').flush({ status: 'ok', database: 'ok' });
    await segunda;
    expect(availability.withoutServer()).toBe(false);
  });

  it('does not mistake a down AI dependency for a backend outage', async () => {
    for (const url of [
      '/api/setup/ai/models',
      '/api/settings/ai/models',
      '/api/mail/language/drafts',
    ]) {
      const llamada = firstValueFrom(http.get(url));
      control
        .expectOne(url)
        .flush({ error: 'settings.ai.managerUnavailable' }, { status: 503, statusText: 'Unavailable' });
      await expect(llamada).rejects.toBeTruthy();
      expect(availability.withoutServer()).toBe(false);
    }
  });
});
