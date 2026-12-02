import { isDevMode } from '@angular/core';
import { bootstrapApplication } from '@angular/platform-browser';

import { appConfig } from './app/app.config';
import { App } from './app/app';
import { BrandService } from './app/core/services/brand.service';
import { applyThemeInitial } from './app/core/services/theme.service';

// Theme initialization happens before bootstrap: anyone who chose a theme different from the
// system one must not see the wrong theme flash while loading. It lives here instead of an
// inline script in `index.html` because the production CSP is `script-src 'self'`
// (docs/interface-and-experience.md, section 6.2).
applyThemeInitial();

if (isDevMode() && 'serviceWorker' in navigator) {
  void navigator.serviceWorker.register('/dev-sw.js');
}

bootstrapApplication(App, appConfig)
  .then((application) => {
    // The installation brand (logo and institutional color) is requested **as soon as the app
    // starts**, without waiting: if it is slow or fails, the factory assets are shown and the
    // application keeps working (docs/modules/settings.md, section 5.4).
    void application.injector.get(BrandService).load();
  })
  .catch((err) => console.error(err));
