import { Component, computed, inject } from '@angular/core';

import { TranslationService } from '../i18n/translation.service';
import { BrandService } from '../services/brand.service';
import { AvailabilityService } from '../services/availability.service';
import { HealthService } from '../services/health.service';
import { Notice } from '../../shared/components/notice';
import { Button } from '../../shared/components/button';
import { Card } from '../../shared/components/card';

/**
 * "Server down" notice: the sixth screen of the shell.
 *
 * **It has no route of its own**: it is placed over whatever is on screen, because it can happen at
 * any moment and on any screen (docs/modules/auth.md, section 9). The interceptor raises it when a
 * request gets no response or the server answers that it cannot serve.
 *
 * "Retry" asks about backend health again: if it answers, the notice goes away and work continues
 * where it was, without reloading anything or losing what was written.
 */
@Component({
  selector: 'app-server-down',
  imports: [Notice, Button, Card],
  template: `
    <div class="fixed inset-0 z-50 flex items-center justify-center bg-fondo/90 p-4">
      <div class="w-full max-w-sm">
        <app-card [title]="t().servidor.titulo">
          <div class="flex flex-col gap-4">
            <app-notice variant="error" [text]="explanation()" />

            <app-button
              [width]="true"
              [text]="t().servidor.reintentar"
              [textWorking]="t().comun.cargando"
              [working]="checking()"
              (clicked)="retry()"
            />
          </div>
        </app-card>
      </div>
    </div>
  `,
})
export class ServerDown {
  private readonly texts = inject(TranslationService);
  private readonly brand = inject(BrandService);
  private readonly health = inject(HealthService);
  private readonly availability = inject(AvailabilityService);

  /**
   * The notice, with the installation name inside.
   *
   * The name may not be known here —this screen appears precisely when the server does not answer—,
   * so if it has not arrived the factory name is used: that is what `BrandService.nombre` does, and
   * why the text never has a gap.
   */
  protected readonly explanation = computed(() =>
    this.texts.texts().servidor.explicacion.replace('{instalacion}', this.brand.name()),
  );

  protected readonly checking = this.health.checking;

  protected t() {
    return this.texts.texts();
  }

  protected async retry(): Promise<void> {
    await this.health.check();
    if (this.health.state() === 'ok') {
      this.availability.available();
    }
  }
}
