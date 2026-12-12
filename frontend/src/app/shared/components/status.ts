import { Component, input } from '@angular/core';

/**
 * Status label: the state of a ticket, with its color **and its text**
 * (`docs/interface-and-experience.md`, section 6.3).
 *
 * **It never says anything with color alone** (section 8): color helps scan a list, and the text says
 * what it is. Anyone who cannot distinguish colors —or who uses a screen reader— must be able to read
 * the state all the same.
 *
 * Colors come from the theme, like all of them: there is no hand-written color here.
 */
@Component({
  selector: 'app-status',
  template: ` <span [class]="classes()">{{ text() }}</span> `,
})
export class Status {
  /** The real state, which determines the color: `new`, `waiting`… */
  readonly state = input.required<string>();
  /** What is read, which is not always the real state: the user reads "In progress", not "escalated". */
  readonly text = input.required<string>();

  protected classes(): string {
    const base =
      'inline-flex items-center rounded-md border px-2 py-0.5 text-xs font-medium whitespace-nowrap';

    const variants: Record<string, string> = {
      nuevo: 'border-primario text-primario',
      assigned: 'border-primario bg-primario/5 text-primario',
      'in_progress': 'border-aviso bg-aviso-suave text-aviso',
      'waiting': 'border-borde bg-superficie-suave text-apagado',
      escalado: 'border-peligro bg-peligro-suave text-peligro',
      resuelto: 'border-exito bg-exito-suave text-exito',
      cerrado: 'border-borde bg-superficie text-apagado',
    };

    return [base, variants[this.state()] ?? 'border-borde bg-superficie-suave text-apagado'].join(
      ' ',
    );
  }
}
