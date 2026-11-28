import { HttpErrorResponse } from '@angular/common/http';
import { Component, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';

import { TranslationService } from '../../core/i18n/translation.service';
import { SessionService } from '../../core/services/session.service';
import { BrandService } from '../../core/services/brand.service';
import { Notice } from '../../shared/components/notice';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import { Card } from '../../shared/components/card';

/**
 * Screen for changing your own password from inside the application.
 *
 * It asks for the current one, which prevents someone sitting at an unattended computer from changing
 * the password and keeping the account (docs/modules/auth.md, section 4).
 */
@Component({
  selector: 'app-change-password-page',
  imports: [FormsModule, Notice, Button, Field, Card],
  template: `
    <main class="flex min-h-dvh items-center justify-center p-4">
      <div class="w-full max-w-sm">
        <app-card [title]="t().cambio.titulo">
          @if (environmentShared()) {
            <app-notice variant="informacion" [text]="noticeShared()" />
          } @else {
            <form class="flex flex-col gap-4" (ngSubmit)="change()">
              <app-field
                identificador="actual"
                type="password"
                autocomplete="current-password"
                [label]="t().cambio.actual"
                [(value)]="current"
              />

              <app-field
                identificador="nueva-cambio"
                type="password"
                autocomplete="new-password"
                [label]="t().cambio.nueva"
                [help]="t().cambio.ayuda"
                [(value)]="newValue"
              />

              <app-field
                identificador="repetir-cambio"
                type="password"
                autocomplete="new-password"
                [label]="t().cambio.repetir"
                [(value)]="repeat"
              />

              @if (errorMessage(); as error) {
                <app-notice variant="error" [text]="error" />
              }

              @if (done()) {
                <app-notice variant="exito" [text]="t().cambio.hecha" />
              }

              <app-button
                type="submit"
                [width]="true"
                [text]="t().cambio.guardar"
                [textWorking]="t().cambio.guardando"
                [working]="changing()"
              />
            </form>
          }
        </app-card>
      </div>
    </main>
  `,
})
export class ChangePasswordPage {
  private readonly texts = inject(TranslationService);
  private readonly session = inject(SessionService);
  private readonly brand = inject(BrandService);
  protected readonly environmentShared = this.brand.environmentShared;
  protected readonly noticeShared = this.brand.noticeShared;

  protected readonly current = signal('');
  protected readonly newValue = signal('');
  protected readonly repeat = signal('');
  protected readonly changing = signal(false);
  protected readonly done = signal(false);
  protected readonly errorMessage = signal('');

  protected t() {
    return this.texts.texts();
  }

  protected async change(): Promise<void> {
    this.errorMessage.set('');
    this.done.set(false);

    // The only thing checked here is what the backend cannot know: that the two new
    // passwords match. The backend states the minimum with its key.
    if (this.newValue() !== this.repeat()) {
      this.errorMessage.set(this.t().cambio.noCoinciden);
      return;
    }

    this.changing.set(true);
    try {
      await this.session.changePassword(this.current(), this.newValue());
      this.done.set(true);
      this.current.set('');
      this.newValue.set('');
      this.repeat.set('');
    } catch (error) {
      this.errorMessage.set(this.errorText(error));
    } finally {
      this.changing.set(false);
    }
  }

  private errorText(error: unknown): string {
    if (error instanceof HttpErrorResponse && typeof error.error?.error === 'string') {
      return this.texts.error(error.error.error);
    }
    return this.texts.error('error interno');
  }
}
