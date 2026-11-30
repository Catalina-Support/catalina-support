import { ApplicationConfig, isDevMode, provideBrowserGlobalErrorListeners } from '@angular/core';
import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { TitleStrategy, provideRouter, withComponentInputBinding } from '@angular/router';
import { provideServiceWorker } from '@angular/service-worker';

import { routes } from './app.routes';
import { apiInterceptor } from './core/interceptors/api.interceptor';
import { InstallationTitle } from './core/services/title.strategy';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    // The frontend ALWAYS calls relative routes (/api/**): nginx is what routes to the
    // backend, so there is no URL to configure and no CORS to solve
    // (docs/arquitectura.md, sections 4 and 9).
    //
    // The interceptor is the only place where the session header is set and where the
    // 401 is handled: screens do not know that a token exists (docs/modules/auth.md, section 9).
    provideHttpClient(withInterceptors([apiInterceptor])),
    provideRouter(routes, withComponentInputBinding()),
    // The browser tab is named after the installation, not the factory product
    // (docs/modules/settings.md).
    { provide: TitleStrategy, useClass: InstallationTitle },
    provideServiceWorker('ngsw-worker.js', {
      enabled: !isDevMode(),
      registrationStrategy: 'registerWhenStable:30000',
    }),
  ],
};
