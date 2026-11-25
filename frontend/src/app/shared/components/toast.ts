import { Component, Injectable, effect, input, output, signal } from '@angular/core';

import { Aviso, type MensajeDePantalla } from './aviso';

/**
 * El resultado transitorio de una acción, en un solo sitio para todo el producto.
 *
 * Las pantallas no crean su propio toast: piden el mensaje y el host del armazón lo pinta. Así el
 * comportamiento —uno a la vez, diez segundos, cierre manual— es el mismo en todas.
 */
@Injectable({ providedIn: 'root' })
export class ToastService {
  private readonly actual = signal<MensajeDePantalla | null>(null);

  readonly mensaje = this.actual.asReadonly();

  mostrar(mensaje: MensajeDePantalla): void {
    this.actual.set(mensaje);
  }

  cerrar(): void {
    this.actual.set(null);
  }
}

/**
 * Un resultado transitorio que permanece visible aunque la acción ocurra al final de una pantalla.
 *
 * Todos los resultados admiten cierre manual y desaparecen como máximo a los diez segundos
 * (`docs/interfaz-y-experiencia.md`, secciones 15 y 24).
 */
@Component({
  selector: 'app-toast',
  imports: [Aviso],
  host: {
    class:
      'fixed inset-x-4 top-4 z-50 block sm:left-auto sm:right-4 sm:w-full sm:max-w-md',
  },
  template: `
    <app-aviso
      [forma]="mensaje().forma"
      [texto]="mensaje().texto"
      [etiquetaCerrar]="etiquetaCerrar()"
      (cerrado)="cerrar()"
    />
  `,
})
export class Toast {
  readonly mensaje = input.required<MensajeDePantalla>();
  readonly etiquetaCerrar = input.required<string>();
  readonly cerrado = output<void>();

  constructor() {
    /** Cada mensaje nuevo sustituye al anterior y estrena sus diez segundos. */
    effect((limpiar) => {
      this.mensaje();
      const temporizador = window.setTimeout(() => this.cerrar(), 10_000);
      limpiar(() => window.clearTimeout(temporizador));
    });
  }

  protected cerrar(): void {
    this.cerrado.emit();
  }
}
