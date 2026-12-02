import { Component, Injectable, effect, input, output, signal } from '@angular/core';

import { Notice, type ScreenMessage } from './notice';

/**
 * The transient result of an action, in one place for the whole product.
 *
 * Screens do not create their own toast: they request the message and the shell host paints it. This
 * way the behavior —one at a time, ten seconds, manual close— is the same everywhere.
 */
@Injectable({ providedIn: 'root' })
export class ToastService {
  private readonly current = signal<ScreenMessage | null>(null);

  readonly message = this.current.asReadonly();

  show(message: ScreenMessage): void {
    this.current.set(message);
  }

  close(): void {
    this.current.set(null);
  }
}

/**
 * A transient result that stays visible even when the action happens at the end of a screen.
 *
 * All results can be closed manually and disappear after ten seconds at most
 * (`docs/interface-and-experience.md`, sections 15 and 24).
 */
@Component({
  selector: 'app-toast',
  imports: [Notice],
  host: {
    class:
      'fixed inset-x-4 top-20 z-50 block sm:left-auto sm:right-4 sm:top-4 sm:w-full sm:max-w-md',
  },
  template: `
    <app-notice
      [variant]="message().variant"
      [text]="message().text"
      [labelClose]="labelClose()"
      (closed)="close()"
    />
  `,
})
export class Toast {
  readonly message = input.required<ScreenMessage>();
  readonly labelClose = input.required<string>();
  readonly closed = output<void>();

  constructor() {
    /** Each new message replaces the previous one and starts its own ten seconds. */
    effect((clean) => {
      this.message();
      const timer = window.setTimeout(() => this.close(), 10_000);
      clean(() => window.clearTimeout(timer));
    });
  }

  protected close(): void {
    this.closed.emit();
  }
}
