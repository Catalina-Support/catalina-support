import { HttpErrorResponse, HttpInterceptorFn, HttpResponse } from '@angular/common/http';
import { inject } from '@angular/core';
import { Router } from '@angular/router';
import { catchError, tap, throwError } from 'rxjs';

import { AvailabilityService } from '../services/availability.service';
import { SessionService } from '../services/session.service';
import { TranslationService } from '../i18n/translation.service';

/**
 * Everything done to every request, in one place.
 *
 * Three things, none of them in the screens:
 *
 * 1. **Adds the `Authorization` header** with the token. The browser sends nothing on its own: the
 *    session travels in an explicit header (docs/users-and-permissions.md, section 6).
 * 2. **Handles 401**: clears the session and leads to the entry screen. Only when the request
 *    carried a token —otherwise the 401 means "those credentials are invalid" and the screen that
 *    owns the form must report it—.
 * 3. **Marks whether the server is down**: a request with no response or a 502/503 sets the shell's
 *    "server down" state.
 *
 * It is registered as a functional interceptor, Angular's modern form: no classes and no `NgModule`
 * (docs/architecture.md, section 6).
 */
/**
 * Requests that may answer 401 without the session being involved.
 *
 * Signing in, requesting the link and setting the password answer 401 when the credentials or the
 * email link are invalid —"those credentials are invalid", "that link is no longer valid"—, and the
 * screen that asked must report it. **A 401 here must not sign anyone out**: if someone with a
 * session opens an expired link, the link expired, not their session.
 */
const PUBLIC_ROUTES = [
  '/api/auth/login',
  '/api/auth/password/forgot',
  '/api/auth/password/reset',
];

/** A failure of an AI dependency describes that dependency, not backend health. */
function isDependencyOfIA(url: string): boolean {
  return /\/api\/(?:(?:setup|settings)\/ai\/models|mail\/language\/drafts)(?:\?.*)?$/.test(url);
}

export const apiInterceptor: HttpInterceptorFn = (request, next) => {
  const session = inject(SessionService);
  const router = inject(Router);
  const availability = inject(AvailabilityService);
  const texts = inject(TranslationService);

  const token = session.token();
  const withSession = token !== null;
  const canCast = !PUBLIC_ROUTES.some((route) => request.url.includes(route));

  const withHeader = withSession
    ? request.clone({ setHeaders: { Authorization: `Bearer ${token}` } })
    : request;

  return next(withHeader).pipe(
    // A good response is news that the server is up: it clears the notice, if there was one.
    tap((response) => {
      availability.available();
      if (response instanceof HttpResponse) {
        const language = response.headers.get('X-Catalina-Language');
        const version = Number(response.headers.get('X-Catalina-Settings-Version'));
        if (language && Number.isFinite(version)) {
          texts.adoptGlobal(language, version);
        }
      }
    }),
    catchError((error: unknown) => {
      if (error instanceof HttpErrorResponse) {
        // No response from the server (connection cut) or a 502/503 from nginx: there is nobody to talk to.
        if (
          error.status === 0 ||
          error.status === 502 ||
          (error.status === 503 && !isDependencyOfIA(request.url))
        ) {
          availability.noAvailable();
        }

        if (error.status === 401 && withSession && canCast) {
          // It expired or the account was deactivated: clear the session and lead to entry, which is
          // where what happened is explained.
          session.forget(true);
          void router.navigate(['/login']);
        }

        // A 403 is not redirected on its own: the caller knows whether it was a whole
        // screen (and shows the "no permission" one) or a single action (and reports it alongside).
      }

      return throwError(() => error);
    }),
  );
};
