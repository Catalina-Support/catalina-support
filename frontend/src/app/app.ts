import { Component, inject } from '@angular/core';
import { RouterOutlet } from '@angular/router';

import { SinServidor } from './core/components/sin-servidor';
import { TranslationService } from './core/i18n/translation.service';
import { AvailabilityService } from './core/services/availability.service';
import { Toast, ToastService } from './shared/components/toast';

/**
 * El armazón de la aplicación.
 *
 * Aquí **no hay ninguna regla de negocio**: es el sitio donde se pone el aviso de que el servidor
 * no responde, que puede pasar en cualquier pantalla y por eso no es de ninguna
 * (`docs/interfaz-y-experiencia.md`, sección 9), y **el único host del toast** del producto. Las
 * pantallas piden su resultado a `ToastService` y no crean su propia ventana.
 */
@Component({
  selector: 'app-root',
  imports: [RouterOutlet, SinServidor, Toast],
  templateUrl: './app.html',
  styleUrl: './app.css',
})
export class App {
  private readonly disponibilidad = inject(AvailabilityService);
  private readonly textos = inject(TranslationService);

  protected readonly sinServidor = this.disponibilidad.sinServidor;
  protected readonly toast = inject(ToastService);

  protected t() {
    return this.textos.textos();
  }
}
