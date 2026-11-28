import { Injectable, signal } from '@angular/core';

/**
 * Whether the backend is responding.
 *
 * It exists because "server down" is one of the six screens of the shell and belongs to no one in
 * particular: any request, from any module, can discover there is nobody to talk to
 * (docs/modules/auth.md, section 9). The interceptor raises and lowers it, since it is the only one
 * that sees every response.
 */
@Injectable({ providedIn: 'root' })
export class AvailabilityService {
  private readonly down = signal(false);

  /** Whether the server is not responding. */
  readonly withoutServer = this.down.asReadonly();

  /** The backend answered: the notice is cleared. */
  available(): void {
    if (this.down()) {
      this.down.set(false);
    }
  }

  /** No response, or the response says the server cannot serve. */
  noAvailable(): void {
    if (!this.down()) {
      this.down.set(true);
    }
  }
}
