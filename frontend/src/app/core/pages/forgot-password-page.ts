import { HttpErrorResponse } from '@angular/common/http';
import { Component, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';

import { TranslationService } from '../../core/i18n/translation.service';
import { BrandService } from '../../core/services/brand.service';
import { SessionService } from '../../core/services/session.service';
import { Notice } from '../../shared/components/notice';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import { Card } from '../../shared/components/card';

/**
 * Forgot-password screen: the email is requested and sending it is confirmed.
 *
 * **It never says whether that account exists**: the backend answers the same in both cases, and the
 * screen does not hint at it either (docs/modules/auth.md, section 8). Whoever reads the message
 * cannot deduce whether someone with that email works here.
 */
@Component({
  selector: 'app-forgot-password-page',
  imports: [FormsModule, RouterLink, Notice, Button, Field, Card],
  template: `
    <main class="flex min-h-dvh items-center justify-center p-4">
      <div class="w-full max-w-sm">
        <app-card [title]="t().olvido.titulo" [description]="t().olvido.explicacion">
          @if (environmentShared()) {
            <div class="flex flex-col gap-4">
              <app-notice variant="informacion" [text]="noticeShared()" />
              <a routerLink="/login" class="text-center text-sm text-primario underline">{{
                t().olvido.volver
              }}</a>
            </div>
          } @else if (sent()) {
            <div class="flex flex-col gap-4">
              <app-notice variant="exito" [text]="t().olvido.enviado" />
              <a routerLink="/login" class="text-center text-sm text-primario underline">
                {{ t().olvido.volver }}
              </a>
            </div>
          } @else {
            <form class="flex flex-col gap-4" (ngSubmit)="send()">
              <app-field
                identificador="correo-olvido"
                type="email"
                autocomplete="username"
                [label]="t().olvido.correo"
                [(value)]="email"
              />

              @if (errorMessage(); as error) {
                <app-notice variant="error" [text]="error" />
              }

              <app-button
                type="submit"
                [width]="true"
                [text]="t().olvido.enviar"
                [textWorking]="t().olvido.enviando"
                [working]="sending()"
              />

              <a routerLink="/login" class="text-center text-sm text-primario underline">
                {{ t().olvido.volver }}
              </a>
            </form>
          }
        </app-card>
      </div>
    </main>
  `,
})
export class ForgotPasswordPage {
  private readonly texts = inject(TranslationService);
  private readonly session = inject(SessionService);
  private readonly brand = inject(BrandService);
  protected readonly environmentShared = this.brand.environmentShared;
  protected readonly noticeShared = this.brand.noticeShared;

  protected readonly email = signal('');
  protected readonly sending = signal(false);
  protected readonly sent = signal(false);
  protected readonly errorMessage = signal('');

  protected t() {
    return this.texts.texts();
  }

  protected async send(): Promise<void> {
    this.errorMessage.set('');

    if (!this.email().trim()) {
      this.errorMessage.set(this.t().entrada.obligatorios);
      return;
    }

    this.sending.set(true);
    try {
      await this.session.requestLink(this.email().trim());
      this.sent.set(true);
    } catch (error) {
      // An email that is not sent is not reported here: if the backend could process the request, the
      // answer is deliberately the same. A failure is only shown when the request itself did not arrive.
      if (error instanceof HttpErrorResponse && error.status >= 400 && error.status < 500) {
        this.sent.set(true);
        return;
      }
      this.errorMessage.set(this.texts.error('error interno'));
    } finally {
      this.sending.set(false);
    }
  }
}
