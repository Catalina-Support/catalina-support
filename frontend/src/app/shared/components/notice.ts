import { Component, input, output } from '@angular/core';

import { Icon } from './icon';

/** The four forms of a notice. */
export type NoticeVariant = 'informacion' | 'exito' | 'error' | 'atencion';

/**
 * What a screen shows when something happened: a notice and its form.
 *
 * It is a type and not a pair of loose fields because **everything an action answers is shown the same
 * way** —creation, a saved change, a backend error or a notice about something that did happen— so no
 * screen invents its own way of saying it.
 */
export interface ScreenMessage {
  readonly variant: NoticeVariant;
  readonly text: string;
}

/**
 * Notice: success, error or information (`docs/interface-and-experience.md`, section 6.3).
 *
 * **It never says anything with color alone**: each form carries its icon and its text, because color
 * is not seen the same by everyone (section 8). Error and warning announce themselves with
 * `role="alert"`; success and information use `role="status"`.
 */
@Component({
  selector: 'app-notice',
  imports: [Icon],
  template: `
    <div [class]="classes()" [attr.role]="role()">
      <span aria-hidden="true">{{ icon() }}</span>
      <span class="min-w-0 flex-1">{{ text() }}</span>
      @if (labelClose(); as label) {
        <button
          type="button"
          class="-m-1 ml-auto inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-md hover:bg-fondo focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primario"
          [attr.aria-label]="label"
          (click)="closed.emit()"
        >
          <app-icon name="cerrar" />
        </button>
      }
    </div>
  `,
})
export class Notice {
  readonly text = input.required<string>();
  readonly variant = input<NoticeVariant>('informacion');
  readonly labelClose = input<string | null>(null);
  readonly closed = output<void>();

  protected role(): 'alert' | 'status' {
    return this.variant() === 'error' || this.variant() === 'atencion' ? 'alert' : 'status';
  }

  protected icon(): string {
    const icons: Record<string, string> = {
      informacion: 'ℹ',
      exito: '✓',
      error: '✕',
      atencion: '!',
    };
    return icons[this.variant()] ?? 'ℹ';
  }

  protected classes(): string {
    const base = 'flex items-start gap-2 rounded-md border px-3 py-2 text-sm';

    const variants: Record<string, string> = {
      informacion: 'border-borde bg-superficie-suave text-texto',
      exito: 'border-exito bg-exito-suave text-exito',
      error: 'border-peligro bg-peligro-suave text-peligro',
      atencion: 'border-aviso bg-aviso-suave text-aviso',
    };

    return [base, variants[this.variant()]].join(' ');
  }
}
