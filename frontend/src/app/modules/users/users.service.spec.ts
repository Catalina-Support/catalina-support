import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { UsersService } from './users.service';

const ACCOUNT = {
  id: 7,
  name: 'Ana',
  lastName: 'Pérez',
  email: 'ana@ejemplo.com',
  role: 'user',
  origin: 'local',
  isActive: true,
  hasPassword: true,
};

/**
 * The module service, which is **the only thing that calls `/api/users/**`**
 * (`docs/architecture.md`, section 4): here it is checked that each thing goes to its route and that the filters
 * travel as the backend expects them.
 */
describe('UsersService', () => {
  let users: UsersService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });

    users = TestBed.inject(UsersService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    http.verify();
  });

  it('the list carries its filters and page, and does not send the empty ones', async () => {
    const request = users.list({
      role: '',
      origin: 'local',
      active: 'false',
      q: '  ana ',
      page: 2,
    });

    const asking = http.expectOne((request) => request.url === '/api/users');
    expect(asking.request.method).toBe('GET');
    expect(asking.request.params.get('page')).toBe('2');
    expect(asking.request.params.get('origin')).toBe('local');
    expect(asking.request.params.get('active')).toBe('false');
    // The search goes without the outer spaces: that is what is written when searching.
    expect(asking.request.params.get('q')).toBe('ana');
    // An empty filter does not travel: the backend understands "no filter" by its absence.
    expect(asking.request.params.has('role')).toBe(false);

    asking.flush({ users: [ACCOUNT], total: 1, page: 2, perPage: 25 });
    await expect(request).resolves.toEqual({ users: [ACCOUNT], total: 1, page: 2, perPage: 25 });
  });

  it('each action goes to its route: state actions have their own, not a `PATCH`', async () => {
    // It is decision 14 of `users.md`: deactivating cannot go through the general `PATCH`.
    void users.deactivate(7);
    http.expectOne({ url: '/api/users/7/deactivate', method: 'POST' }).flush({ user: ACCOUNT });

    void users.activate(7);
    http.expectOne({ url: '/api/users/7/activate', method: 'POST' }).flush({ user: ACCOUNT });

    void users.sendLink(7);
    http.expectOne({ url: '/api/users/7/reset-password', method: 'POST' }).flush({ user: ACCOUNT });

    void users.changeOrigin(7, 'local');
    const origin = http.expectOne({ url: '/api/users/7/origin', method: 'POST' });
    expect(origin.request.body).toEqual({ origin: 'local', externalId: '' });
    origin.flush({ user: ACCOUNT });
  });

  it('the record and changes go to the right account, and the personal profile to `/me`', async () => {
    void users.record(7);
    http.expectOne({ url: '/api/users/7', method: 'GET' }).flush({ user: ACCOUNT });

    void users.change(7, { name: 'Ana', lastName: 'Pérez Gómez' });
    const changes = http.expectOne({ url: '/api/users/7', method: 'PATCH' });
    expect(changes.request.body).toEqual({ name: 'Ana', lastName: 'Pérez Gómez' });
    changes.flush({ user: ACCOUNT });

    // **The own profile is changed at `/me`**, and only with what anyone can change: the
    // email and role do not travel from here (docs/modules/users.md, section 8).
    void users.changeProfile({ name: 'Ana María' });
    const profile = http.expectOne({ url: '/api/users/me', method: 'PATCH' });
    expect(profile.request.body).toEqual({ name: 'Ana María' });
    profile.flush({ user: ACCOUNT });
  });

  it('the create form sends what the backend expects, and the link notice comes back with it', async () => {
    const creation = users.create({
      name: 'Ana',
      lastName: 'Pérez',
      email: 'ana@ejemplo.com',
      role: 'user',
      origin: 'local',
    });

    const request = http.expectOne({ url: '/api/users', method: 'POST' });
    expect(request.request.body).toEqual({
      name: 'Ana',
      lastName: 'Pérez',
      email: 'ana@ejemplo.com',
      role: 'user',
      origin: 'local',
    });

    // `invited` is what distinguishes "account created and link sent" from "account created without a link".
    request.flush({ user: ACCOUNT, invited: true });
    await expect(creation).resolves.toEqual({ user: ACCOUNT, invited: true });
  });

  it('searches the directory and prepares only the selected identity', async () => {
    const searching = users.searchDirectory('jce');
    const request = http.expectOne(
      (request) => request.url === '/api/users/directory' && request.params.get('q') === 'jce',
    );
    expect(request.request.method).toBe('GET');
    request.flush({
      users: [
        { username: 'jcestevez', name: 'Juan', lastName: 'Estevez', email: 'juan@ejemplo.com' },
      ],
    });
    await expect(searching).resolves.toEqual({
      users: [
        { username: 'jcestevez', name: 'Juan', lastName: 'Estevez', email: 'juan@ejemplo.com' },
      ],
    });

    const creation = users.createFromDirectory('jcestevez', 'user', false, true);
    const create = http.expectOne({ url: '/api/users/directory', method: 'POST' });
    expect(create.request.body).toEqual({
      username: 'jcestevez',
      role: 'user',
      isAdmin: false,
      confirmLink: true,
    });
    create.flush({ user: { ...ACCOUNT, origin: 'ad', hasPassword: false } });
    await expect(creation).resolves.toEqual({ user: { ...ACCOUNT, origin: 'ad', hasPassword: false } });
  });
});
