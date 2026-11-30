import { inject } from '@angular/core';

import { PendingChanges } from '../services/pending-changes.service';

/** Asks for confirmation when the screen has registered unsaved changes. */
export function pendingChangesGuard(): boolean | Promise<boolean> {
  const pending = inject(PendingChanges);
  return pending.dirty() ? pending.ask() : true;
}
