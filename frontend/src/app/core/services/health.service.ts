import { HttpClient } from '@angular/common/http';
import { Injectable, computed, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';

/** Status of the backend health check. */
export type StateService = 'comprobando' | 'ok' | 'error';

/**
 * Checks that the backend responds and that its database answers.
 *
 * It belongs to no module: it is an operational check of the shell, and it serves two purposes: see
 * at a glance that the browser → nginx → backend → PostgreSQL chain is intact, and give the "server
 * down" notice a retry button that does not force a page reload or lose whatever was being written
 * (`docs/modules/auth.md`, section 9).
 */
@Injectable({ providedIn: 'root' })
export class HealthService {
  private readonly http = inject(HttpClient);

  private readonly stateCurrent = signal<StateService>('comprobando');

  /** What the last check said. */
  readonly state = this.stateCurrent.asReadonly();

  /** Whether a check is in progress: it is what puts the button in the "working" state. */
  readonly checking = computed(() => this.stateCurrent() === 'comprobando');

  /**
   * Asks the backend how it is and returns the result.
   *
   * It returns the status instead of leaving it only in the signal because the caller almost always
   * has to decide something with the response (clear the notice, keep waiting).
   */
  async check(): Promise<StateService> {
    this.stateCurrent.set('comprobando');

    try {
      const response = await firstValueFrom(
        this.http.get<{ status: string; database: string }>('/api/health'),
      );
      const healthy = response.status === 'ok' && response.database === 'ok';
      this.stateCurrent.set(healthy ? 'ok' : 'error');
    } catch {
      this.stateCurrent.set('error');
    }

    return this.stateCurrent();
  }
}
