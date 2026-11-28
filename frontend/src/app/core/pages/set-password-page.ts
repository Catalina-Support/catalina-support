import { HttpErrorResponse } from '@angular/common/http';
import { Component, OnDestroy, computed, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { NavigationEnd, Router, RouterLink } from '@angular/router';
import { Subscription, filter } from 'rxjs';

import { TranslationService } from '../../core/i18n/translation.service';
import { SessionService } from '../../core/services/session.service';
import { Notice } from '../../shared/components/notice';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import { Card } from '../../shared/components/card';

/**
 * Screen for setting the password: the one from the email link, both the account-creation and the
 * recovery link. In both cases the user arrives without knowing the password and leaves with one set.
 *
 * **The token arrives in the URL fragment** (`#token=…`), which the browser does not send to the
 * server: it does not end up in nginx access logs. Here it is read once and **removed from the
 * address bar**, so it is not left in view or in history (docs/modules/auth.md, decision 22).
 */
@Component({
  selector: 'app-set-password-page',
  imports: [FormsModule, RouterLink, Notice, Button, Field, Card],
  template: `
    <main class="flex min-h-dvh items-center justify-center p-4">
      <div class="w-full max-w-sm">
        <app-card [title]="t().establecer.titulo" [description]="t().establecer.explicacion">
          @if (done()) {
            <div class="flex flex-col gap-4">
              <app-notice variant="exito" [text]="t().establecer.hecha" />
              <a routerLink="/login" class="text-center text-sm text-primario underline">
                {{ t().entrada.titulo }}
              </a>
            </div>
          } @else if (!thereAreToken()) {
            <app-notice variant="atencion" [text]="t().establecer.sinToken" />
          } @else {
            <form class="flex flex-col gap-4" (ngSubmit)="save()">
              <app-field
                identificador="nueva"
                type="password"
                autocomplete="new-password"
                [label]="t().establecer.nueva"
                [help]="t().establecer.ayuda"
                [(value)]="password"
              />

              <app-field
                identificador="repetir"
                type="password"
                autocomplete="new-password"
                [label]="t().establecer.repetir"
                [(value)]="repeat"
              />

              @if (errorMessage(); as error) {
                <app-notice variant="error" [text]="error" />
              }

              <app-button
                type="submit"
                [width]="true"
                [text]="t().establecer.guardar"
                [textWorking]="t().establecer.guardando"
                [working]="saving()"
              />
            </form>
          }
        </app-card>
      </div>
    </main>
  `,
})
export class SetPasswordPage implements OnDestroy {
  private readonly texts = inject(TranslationService);
  private readonly session = inject(SessionService);
  private readonly router = inject(Router);

  private readonly token = signal('');

  protected readonly password = signal('');
  protected readonly repeat = signal('');
  protected readonly saving = signal(false);
  protected readonly done = signal(false);
  protected readonly errorMessage = signal('');
  private readonly changesOfNavigation: Subscription;

  protected readonly thereAreToken = computed(() => this.token() !== '');

  constructor() {
    this.adoptToken();
    this.changesOfNavigation = this.router.events
      .pipe(filter((event): event is NavigationEnd => event instanceof NavigationEnd))
      .subscribe(() => this.adoptToken());
  }

  ngOnDestroy(): void {
    this.changesOfNavigation.unsubscribe();
  }

  private adoptToken(): void {
    const token = readTokenOfFragment();
    if (!token) return;
    this.token.set(token);
    this.password.set('');
    this.repeat.set('');
    this.saving.set(false);
    this.done.set(false);
    this.errorMessage.set('');
  }

  protected t() {
    return this.texts.texts();
  }

  protected async save(): Promise<void> {
    this.errorMessage.set('');

    // The only thing checked here is what the backend cannot know: whether the two passwords match.
    // **The minimum length is not copied here**: the backend states it with its key
    // (`auth.password.tooShort`), and keeping it in two places is the sure way for them to disagree
    // some day.
    if (this.password() !== this.repeat()) {
      this.errorMessage.set(this.t().establecer.noCoinciden);
      return;
    }

    this.saving.set(true);
    try {
      await this.session.setPassword(this.token(), this.password());
      // The token is already spent: it is removed from the address in case someone reloads the screen.
      await this.router.navigate(['/set-password'], { replaceUrl: true });
      this.done.set(true);
    } catch (error) {
      this.errorMessage.set(this.errorText(error));
    } finally {
      this.saving.set(false);
    }
  }

  private errorText(error: unknown): string {
    if (error instanceof HttpErrorResponse && typeof error.error?.error === 'string') {
      return this.texts.error(error.error.error);
    }
    return this.texts.error('error interno');
  }
}

/**
 * Takes the token out of the URL fragment and **removes it**.
 *
 * It uses `history.replaceState` rather than the router because the fragment is not a route: it is a
 * value read once and it should not remain written in the address bar.
 */
function readTokenOfFragment(): string {
  const fragment = window.location.hash.startsWith('#') ? window.location.hash.slice(1) : '';
  if (!fragment) {
    return '';
  }

  const params = new URLSearchParams(fragment);
  const token = params.get('token')?.trim() ?? '';

  if (token) {
    window.history.replaceState(null, '', window.location.pathname + window.location.search);
  }

  return token;
}
