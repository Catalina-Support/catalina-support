import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { SetupService } from '../services/setup.service';

/**
 * The two first-start guards, and they are **the most important piece of the whole wizard**.
 *
 * The installation has **a seal**: until it is set, the application has no door —there is no account
 * to sign in with and no configuration to show— and the only sensible thing to do is configure it.
 * Once the seal is set, the wizard never returns: configuration is changed from Settings, not by
 * repeating first start (`docs/primer-arranque.md`, sections 2 and 6).
 *
 * Both ask **the same question** —whether the installation is sealed— through `SetupService`, which
 * asks the backend **once and remembers it**. A normal navigation therefore does not fire a request
 * per screen.
 */

/**
 * Without a sealed installation, **any application screen leads to the wizard**.
 *
 * It sits on the parent route of everything: entry, forgot password, set password and the whole shell.
 * Not even the entry screen is left out, because before configuring the door there is nobody to let
 * in.
 */
export const installationChecked: CanActivateFn = async () => {
  const setup = inject(SetupService);
  const router = inject(Router);

  return (await setup.isInstalled()) ? true : router.createUrlTree(['/setup']);
};

/**
 * With the installation already sealed, **`/setup` leads to entry**.
 *
 * It redirects to the right and leaves the notice that setup is already complete, so anyone arriving
 * with the address typed by hand knows why the wizard is not shown instead of finding an entry screen
 * with no explanation.
 */
export const installationWithoutSeal: CanActivateFn = async () => {
  const setup = inject(SetupService);
  const router = inject(Router);

  return (await setup.isInstalled())
    ? router.createUrlTree(['/login'], { queryParams: { installed: '1' } })
    : true;
};
