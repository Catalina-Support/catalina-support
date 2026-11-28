import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { UrlTree, provideRouter, type CanActivateFn } from '@angular/router';

import { SetupService, type InstallationState } from '../services/setup.service';
import { installationChecked, installationWithoutSeal } from './installation.guard';

/**
 * **The two first-start guards**, which decide whether the wizard or the entry screen is shown.
 *
 * What is tested here is the whole rule, in both directions and with the case that matters most: a
 * network failure **must not leave the application without a door**. That is the test that prevents
 * a downed backend from turning the application into a setup screen that leads nowhere
 * (`docs/primer-arranque.md`, sections 2 and 6).
 */
describe('Installation guards', () => {
  let http: HttpTestingController;

  /** A setup state with the bare minimum: what the guard decides on is `installed`. */
  function state(installed: boolean): InstallationState {
    return {
      installed,
      aiRequired: false,
      name: 'Ayuntamiento de Ejemplo',
      language: 'es',
      primaryColor: '#1d4ed8',
      entryMethod: 'local',
      timeZone: 'UTC',
      publicAppUrl: '',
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
        host: '',
        port: '',
        securityMode: 'starttls',
        insecureAccepted: false,
        user: '',
        fromName: '',
        fromEmail: '',
        passwordSet: false,
      },
      aiAvailable: false,
    };
  }

  beforeEach(async () => {
    localStorage.clear();

    await TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter([])],
    }).compileComponents();

    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    http.verify();
    localStorage.clear();
  });

  /** Runs a guard the way the router would: inside the injection context. */
  function execute(guarda: CanActivateFn): Promise<boolean | UrlTree> {
    return TestBed.runInInjectionContext(() =>
      (guarda as unknown as () => Promise<boolean | UrlTree>)(),
    );
  }

  it('without a sealed installation, any screen leads to the wizard', async () => {
    const result = execute(installationChecked);

    http.expectOne('/api/setup').flush(state(false));

    const target = await result;
    expect(target).toBeInstanceOf(UrlTree);
    expect(String(target)).toBe('/setup');
  });

  it('with a sealed installation, the app continues where it was', async () => {
    const result = execute(installationChecked);

    http.expectOne('/api/setup').flush(state(true));

    expect(await result).toBe(true);
  });

  it('with a sealed installation, /setup leads to the login', async () => {
    const result = execute(installationWithoutSeal);

    http.expectOne('/api/setup').flush(state(true));

    const target = await result;
    expect(target).toBeInstanceOf(UrlTree);
    // It carries the notice that setup is already complete, so it is clear why the wizard is not shown.
    expect(String(target)).toContain('/login');
    expect((target as UrlTree).queryParams['installed']).toBe('1');
  });

  it('without a sealed installation, /setup can be viewed', async () => {
    const result = execute(installationWithoutSeal);

    http.expectOne('/api/setup').flush(state(false));

    expect(await result).toBe(true);
  });

  it('if the status does not respond, the app is not blocked: it continues through the login', async () => {
    const result = execute(installationChecked);

    http.expectOne('/api/setup').error(new ProgressEvent('error'));

    // **A network failure must not leave the application without a door**: it passes, and entry is the
    // usual path. The opposite would turn an outage into a setup screen.
    expect(await result).toBe(true);
  });

  it('if the status does not respond, /setup also leads to the login', async () => {
    const result = execute(installationWithoutSeal);

    http.expectOne('/api/setup').error(new ProgressEvent('error'));

    expect(String(await result)).toContain('/login');
  });

  it('the status is requested only once, even when the guard runs several times', async () => {
    const setup = TestBed.inject(SetupService);

    const first = execute(installationChecked);
    const segunda = execute(installationWithoutSeal);

    // Both calls share the same request: only once per start.
    http.expectOne('/api/setup').flush(state(true));

    expect(await first).toBe(true);
    expect(String(await segunda)).toContain('/login');
    http.expectNone('/api/setup');
    expect(await setup.isInstalled()).toBe(true);
    http.expectNone('/api/setup');
  });
});
