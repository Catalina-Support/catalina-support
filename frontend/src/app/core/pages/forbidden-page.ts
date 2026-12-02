import { Component, inject } from '@angular/core';
import { Router } from '@angular/router';

import { TranslationService } from '../i18n/translation.service';
import { Notice } from '../../shared/components/notice';
import { Button } from '../../shared/components/button';
import { Card } from '../../shared/components/card';

/**
 * "No permission" screen: the fifth screen of the shell.
 *
 * It exists because reaching something that is not yours must **be said**, not left blank
 * (`docs/interface-and-experience.md`, section 9). It is reached from a guard —when the role does not
 * allow it— or from a screen that receives a 403 from the backend.
 */
@Component({
  selector: 'app-forbidden-page',
  imports: [Notice, Button, Card],
  template: `
    <main class="flex min-h-dvh items-center justify-center p-4">
      <div class="w-full max-w-sm">
        <app-card [title]="t().sinPermiso.titulo">
          <div class="flex flex-col gap-4">
            <app-notice variant="atencion" [text]="t().sinPermiso.explicacion" />
            <app-button [width]="true" [text]="t().sinPermiso.volver" (clicked)="goBack()" />
          </div>
        </app-card>
      </div>
    </main>
  `,
})
export class ForbiddenPage {
  private readonly texts = inject(TranslationService);
  private readonly router = inject(Router);

  protected t() {
    return this.texts.texts();
  }

  protected goBack(): void {
    void this.router.navigate(['/']);
  }
}
