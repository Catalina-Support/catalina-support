import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { SessionService } from '../services/session.service';
import { SetupService } from '../services/setup.service';

/**
 * No session, no entry: to the entry screen.
 *
 * The guard **does not decide permissions**, only whether someone is signed in: hiding a button is
 * not a security measure, and what each role may do is decided by the backend
 * (docs/users-and-permissions.md, section 10).
 *
 * Before deciding, it checks the session against the backend: an expired token in the browser is not
 * a session, and letting someone through only for the backend to reject them on the first call shows
 * them an empty screen for a second before throwing them out.
 */
export const sessionActive: CanActivateFn = async (_route, state) => {
  const session = inject(SessionService);
  const setup = inject(SetupService);
  const router = inject(Router);

  if (!session.thereAreToken()) {
    return router.createUrlTree(['/login']);
  }

  if (!session.checkedTheSession()) {
    const user = await session.check();
    if (!user) {
      return router.createUrlTree(['/login']);
    }
  }

  const user = session.user();
  const route = routeWithoutQuery(state.url);
  if (
    (await setup.stateOfInstallation()).aiRequired &&
    route !== '/settings' &&
    route !== '/forbidden'
  ) {
    return user?.isAdmin
      ? router.createUrlTree(['/settings'], { queryParams: { ai: 'required' } })
      : router.createUrlTree(['/forbidden'], { queryParams: { ai: 'required' } });
  }

  return true;
};

/**
 * The path of a URL, without query or fragment.
 *
 * **It compares the path, not the full URL**: the AI redirect adds `?ai=required` and, if compared
 * against `/settings`, the next pass does not match and an infinite loop begins.
 */
export function routeWithoutQuery(url: string): string {
  return url.split('?')[0].split('#')[0] || '/';
}

/**
 * Only for someone who is signed in **and** has one of those roles.
 *
 * It is convenience, not security: anyone arriving on their own meets the backend's 403.
 */
export const withRole = (...roles: readonly string[]): CanActivateFn => {
  return async () => {
    const session = inject(SessionService);
    const router = inject(Router);

    if (!session.thereAreToken()) {
      return router.createUrlTree(['/login']);
    }

    const user = session.user() ?? (await session.check());
    if (!user) {
      return router.createUrlTree(['/login']);
    }

    return roles.includes(user.role) || (user.isAdmin && roles.includes('administrator'))
      ? true
      : router.createUrlTree(['/forbidden']);
  };
};

/**
 * Where each role enters: **the root is not a screen, it is a dispatch**.
 *
 * The Administrator lands on the user list, which is what they will work with
 * (`docs/interface-and-experience.md`, section 4.4), and the other three on their inbox. There used to
 * be a temporary home screen; it disappeared with the product screens, which were what all four
 * roles were missing.
 */
export const startAccordingRole: CanActivateFn = async () => {
  const session = inject(SessionService);
  const router = inject(Router);

  if (!session.thereAreToken()) {
    return router.createUrlTree(['/login']);
  }

  const user = session.user() ?? (await session.check());
  if (!user) {
    return router.createUrlTree(['/login']);
  }

  // Teams and any Administrator land on the panel; the User keeps My tickets.
  return router.createUrlTree([
    user.role === 'user' && !user.isAdmin ? '/my-tickets' : '/dashboard',
  ]);
};

/**
 * Only for someone who is signed in **and has an account in the table**.
 *
 * **The factory account has no profile** (`docs/modules/users.md`, section 8): it is not in the
 * accounts table, so there is no row to change and the backend returns 404. Here it is sent to the
 * screen that explains this is not theirs, instead of showing a form that cannot be saved.
 */
export const withAccountOwn: CanActivateFn = async () => {
  const session = inject(SessionService);
  const router = inject(Router);

  if (!session.thereAreToken()) {
    return router.createUrlTree(['/login']);
  }

  const user = session.user() ?? (await session.check());
  if (!user) {
    return router.createUrlTree(['/login']);
  }

  return user.factory ? router.createUrlTree(['/forbidden']) : true;
};
/**
 * The pure Administrator has no inbox of their own: their list is `/tickets`.
 *
 * Support and Development with Admin capability **do keep** `/my-tickets`, because they still have
 * assigned operational work. Only the `administrator` role is redirected.
 */
export const withoutInboxOfAdministrator: CanActivateFn = async () => {
  const session = inject(SessionService);
  const router = inject(Router);

  const user = session.user() ?? (await session.check());
  if (!user) {
    return router.createUrlTree(['/login']);
  }

  return user.role === 'administrator' ? router.createUrlTree(['/tickets']) : true;
};
