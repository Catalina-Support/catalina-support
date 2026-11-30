import { HttpErrorResponse } from '@angular/common/http';
import { Component, OnInit, computed, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';

import { Controls } from '../components/controls';
import { Logo } from '../components/logo';
import { TranslationService } from '../../core/i18n/translation.service';
import { BrandService } from '../../core/services/brand.service';
import { SessionService } from '../../core/services/session.service';
import { Notice } from '../../shared/components/notice';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import { Card } from '../../shared/components/card';

/**
 * Entry screen: email and password, "I forgot my password" and the language switcher.
 *
 * It is one of the six screens of the shell and lives in `core` because the session does not belong
 * to any module (docs/modules/auth.md, section 9).
 */
@Component({
  selector: 'app-login-page',
  imports: [FormsModule, RouterLink, Notice, Button, Field, Card, Controls, Logo],
  template: `
    <main class="min-h-dvh p-4">
      <div
        class="mx-auto flex min-h-[calc(100dvh-2rem)] w-full max-w-6xl flex-col items-center justify-center gap-6 lg:grid lg:grid-cols-[minmax(0,1fr)_minmax(22rem,28rem)] lg:items-center lg:gap-16"
      >
        <section class="flex w-full max-w-md flex-col items-center gap-1 lg:gap-4">
          <!--
          The installation brand above the form (interfaz-y-experiencia, 6.4).

          **Width is requested on the element, not only inside it** (owner's decision, 2026-09-28):
          this column centers its children, so a component shrinks to its content —measured: logo
          136 px, form 329 px— even when it fills 100% internally. Width is requested here, where
          the decision lives, so the logo, card and controls line up.
        -->
          <app-logo class="w-full max-w-md" size="entrada" [withoutFrame]="true" />
          <p class="text-center text-2xl font-semibold text-texto lg:text-3xl">
            {{ name() }}
          </p>
        </section>

        <section
          class="flex w-full max-w-md flex-col items-center justify-self-center gap-6 lg:mr-10 lg:justify-self-end xl:mr-12"
        >
          @if (noticeShared(); as notice) {
            <app-notice class="w-full" variant="informacion" [text]="notice" />
          }

          <!-- Width here too: otherwise the card shrinks to its content and ends up narrower than
             the logo and controls (measured: 329 versus 380). -->
          <app-card class="w-full" [title]="t().entrada.titulo" [description]="t().entrada.acceso">
            <form class="flex flex-col gap-4" (ngSubmit)="signIn()">
              <!--
              Con el método en AD **el formulario es el mismo** —correo y contraseña— y lo que cambia
              es quién lo contesta, así que se dice de dónde es la contraseña que se espera. Con el
              método en Keycloak no hay formulario: se entra desde su pantalla.
            -->
              @if (byDirectory()) {
                <app-notice variant="informacion" [text]="t().entrada.porDirectorio" />
              } @else if (!thereAreForm()) {
                <app-notice variant="informacion" [text]="t().entrada.soloKeycloak" />
              }

              @if (thereAreForm()) {
                <app-field
                  identificador="correo"
                  type="email"
                  autocomplete="username"
                  [label]="t().entrada.correo"
                  [help]="t().entrada.correoAyuda"
                  [(value)]="email"
                />

                <div class="flex flex-col gap-1">
                  <label for="contrasena" class="text-sm font-medium text-texto">{{
                    t().entrada.contrasena
                  }}</label>
                  <div class="relative">
                    <input
                      id="contrasena"
                      [type]="passwordVisible() ? 'text' : 'password'"
                      autocomplete="current-password"
                      class="min-h-11 w-full rounded-md border border-borde-fuerte bg-superficie px-3 py-2 pr-12 text-sm text-texto"
                      [value]="password()"
                      (input)="password.set($any($event.target).value)"
                    />
                    <button
                      type="button"
                      class="absolute inset-y-0 right-0 inline-flex w-11 items-center justify-center text-apagado hover:text-texto"
                      [attr.aria-label]="
                        passwordVisible() ? t().entrada.ocultar : t().entrada.mostrar
                      "
                      [attr.title]="passwordVisible() ? t().entrada.ocultar : t().entrada.mostrar"
                      (click)="passwordVisible.set(!passwordVisible())"
                    >
                      <span aria-hidden="true">{{ passwordVisible() ? '🙈' : '👁' }}</span>
                    </button>
                  </div>
                </div>
              }

              @if (errorMessage(); as error) {
                <app-notice variant="error" [text]="error" />
              }

              <!--
              Quien llega aquí desde /setup con la instalación ya terminada tiene que saber por qué
              no ve el asistente, en vez de encontrarse la entrada sin explicación
              (docs/primer-arranque.md, sección 6).
            -->
              @if (alreadyInstalled()) {
                <app-notice variant="informacion" [text]="t().instalacion.terminada" />
              }

              @if (sessionExpired()) {
                <app-notice variant="informacion" [text]="t().sesion.caducada" />
              }

              @if (thereAreForm()) {
                <app-button
                  type="submit"
                  [width]="true"
                  [text]="t().entrada.entrar"
                  [textWorking]="t().entrada.entrando"
                  [working]="entering()"
                />
              }

              <!--
              El enlace de recuperar la contraseña **sólo con el método local**: con AD o Keycloak la
              contraseña no es de aquí, y un enlace que manda un correo para cambiarla sería mentira
              (docs/modules/auth.md, sección 5.2).
            -->
              @if (paths().local && !environmentShared()) {
                <a
                  routerLink="/forgot-password"
                  class="text-center text-sm text-primario underline"
                >
                  {{ t().entrada.olvidada }}
                </a>
              }

              <!--
              El botón de Keycloak **sólo si esta instalación entra por ahí**: lo dice el backend, y
              ofrecer un botón que lleva a un error es peor que no ofrecerlo (decisión 27). No es un
              envío del formulario: es irse a Keycloak, así que es un enlace con pinta de botón
              secundario y con la navegación del navegador, que es la que tiene que llevarse las
              cookies de Keycloak.
            -->
              @if (paths().keycloak) {
                <div class="flex flex-col gap-4 border-t border-borde pt-4">
                  <p class="text-center text-xs text-apagado">{{ t().entrada.oCon }}</p>
                  <app-button
                    [width]="true"
                    variant="secundario"
                    [text]="t().entrada.conKeycloak"
                    (clicked)="signInWithKeycloak()"
                  />
                </div>
              }

              <!--
              **The factory-account door.** With the Keycloak method there is no form, and without
              this exit an installation whose method was chosen wrongly would have nobody able to
              change it again. It is intentionally discreet: it is not offered to everyday users,
              but it sits where it can be found (docs/usuarios-y-permisos.md, section 8).
            -->
              @if (!paths().local && !paths().ad && !doorOfFactory()) {
                <button
                  type="button"
                  class="text-center text-xs text-apagado underline"
                  (click)="doorOfFactory.set(true)"
                >
                  {{ t().entrada.comoAdministrador }}
                </button>
              }

              @if (doorOfFactory()) {
                <app-notice variant="informacion" [text]="t().entrada.cuentaDeFabrica" />
              }
            </form>
          </app-card>

          <div class="mt-4 flex w-full flex-col items-center gap-3">
            <app-controls class="w-full" />

            <!--
            **The system version, in the footer of the sign-in screen** (owner's decision,
            2026-09-25): it is where someone who cannot sign in looks to report the version they
            are using, and this screen is all they see. It is not a link: it is read and that is all.
          -->
            @if (versionOfSystem(); as version) {
              <p class="text-xs text-apagado">{{ version }}</p>
            }
            @if (source(); as source) {
              <a
                class="text-xs text-apagado underline hover:text-texto"
                [href]="source.url"
                target="_blank"
                rel="noopener noreferrer"
                >{{ t().entrada.codigoFuente }} · {{ source.license }}</a
              >
            }
          </div>
        </section>
      </div>
    </main>
  `,
})
export class LoginPage implements OnInit {
  protected readonly texts = inject(TranslationService);
  private readonly session = inject(SessionService);
  private readonly brand = inject(BrandService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  protected readonly noticeShared = this.brand.noticeShared;
  protected readonly environmentShared = this.brand.environmentShared;

  protected readonly email = signal('');
  protected readonly password = signal('');
  protected readonly passwordVisible = signal(false);
  protected readonly entering = signal(false);
  protected readonly errorMessage = signal('');
  protected readonly sessionExpired = this.session.sessionExpired;
  protected readonly paths = this.session.paths;

  /**
   * Whether this screen was reached **from `/setup` with the installation already complete**.
   *
   * The first-start guard sets it with `?installed=1`: it explains why this installation no longer
   * shows the wizard (`docs/primer-arranque.md`, section 6).
   */
  protected readonly alreadyInstalled = signal(false);

  /**
   * Whether the factory account door was requested.
   *
   * **It is the only door that cannot be closed**: with the Keycloak method there is no form, and
   * without this exit an installation whose method was chosen wrongly would be left with nobody able
   * to change it back. The factory account always signs in, and its password lives in configuration
   * (docs/usuarios-y-permisos.md, section 8).
   */
  protected readonly doorOfFactory = signal(false);

  /**
   * Whether the email and password form is shown.
   *
   * It is shown with the local method and **also with AD**: it is the same form, and what changes is
   * who answers. With Keycloak it is not there —sign-in happens on its screen— and appears only when
   * the factory account door is requested.
   */
  protected readonly thereAreForm = computed(
    () => this.paths().local || this.paths().ad || this.doorOfFactory(),
  );

  /** Whether the expected password is the organization one rather than the local one. */
  protected readonly byDirectory = computed(() => this.paths().ad);

  /**
   * The installation name, which is shown below the title.
   *
   * It comes from the brand and **not from the text dictionary**: it belongs to the installation, not
   * to the language, and a company with one name has the same name in both languages
   * (docs/modules/settings.md).
   */
  protected readonly name = this.brand.name;

  /** The system version, with its `v`, in the screen footer. */
  protected readonly versionOfSystem = this.brand.versionOfSystem;
  protected readonly source = this.brand.source;

  /**
   * If there is already a session, this screen has nothing to do: return to the home route.
   *
   * It happens when reloading right after signing in, or when opening a `/login` link while signed
   * in: showing the form there would ask for the same thing twice.
   */
  async ngOnInit(): Promise<void> {
    // Someone arriving from `/setup` with the installation already sealed brings the marker in the
    // address: it is read here and reported, instead of leaving them at entry without knowing why.
    this.alreadyInstalled.set(this.route.snapshot.queryParamMap.get('installed') === '1');

    // The Keycloak return arrives here with whatever happened **in the fragment**: the token if sign-in
    // succeeded, and the error key if not. It is read before anything else and removed from the address
    // at once, so it does not remain in history or survive a reload (decisions 13 and 30).
    const keycloakReturn = readKeycloakReturn();
    if (keycloakReturn) {
      this.applyKeycloakReturn(keycloakReturn);
    }

    // And the entry paths, which determine whether the Keycloak button is offered.
    if (!this.paths().keycloak) {
      void this.session.loadPaths();
    }

    if (!this.session.thereAreToken()) {
      // With a newly adopted token there is a session: the backend will say who it is and with which role.
      if (keycloakReturn?.token) {
        await this.session.check();
        await this.router.navigate(['/']);
      }
      return;
    }

    if (await this.session.check()) {
      await this.router.navigate(['/']);
    }
  }

  /**
   * Applies what the Keycloak return carried: the token, or the reason sign-in did not happen.
   *
   * **The key is not shown, it is translated** (`textos.error`), and if the key is one the entry
   * screen does not know, the generic message appears instead of odd text.
   */
  private applyKeycloakReturn(keycloakReturn: KeycloakReturn): void {
    if (keycloakReturn.token) {
      this.session.adoptToken(keycloakReturn.token);
      return;
    }

    this.errorMessage.set(this.texts.error(keycloakReturn.error ?? 'error interno'));
  }

  /**
   * Signs in through Keycloak.
   *
   * **It is not an HTTP service call**: it takes the browser to the route that redirects to Keycloak,
   * because authentication happens there and real navigation is required.
   */
  protected signInWithKeycloak(): void {
    window.location.href = '/api/auth/keycloak/start';
  }

  /** The current texts, to avoid repeating `textos.textos()` on every line. */
  protected t() {
    return this.texts.texts();
  }

  protected async signIn(): Promise<void> {
    this.errorMessage.set('');

    if (!this.email().trim() || !this.password()) {
      this.errorMessage.set(this.t().entrada.obligatorios);
      return;
    }

    this.entering.set(true);
    try {
      await this.session.signIn(this.email().trim(), this.password());
      // With a session in place, to the root: the guard decides where each role may go.
      await this.router.navigate(['/']);
    } catch (error) {
      this.errorMessage.set(this.errorText(error));
    } finally {
      this.entering.set(false);
    }
  }

  /**
   * A sign-in failure **clears nothing and leads nowhere**: it is reported on the screen itself, where
   * the form is. The interceptor only acts when the request carried a session.
   */
  private errorText(error: unknown): string {
    if (error instanceof HttpErrorResponse && typeof error.error?.error === 'string') {
      return this.texts.error(error.error.error);
    }
    return this.texts.error('error interno');
  }
}

/**
 * What the Keycloak return may carry in the URL fragment.
 *
 * `token` when sign-in succeeded and `error` when it did not, with the key the screen translates. Both
 * travel in the fragment rather than the query: **the fragment is not sent to the server**, so the
 * token does not end up in nginx logs (docs/modules/auth.md, decision 13).
 */
interface KeycloakReturn {
  token?: string;
  error?: string;
}

/**
 * Reads the Keycloak return from the fragment and **removes it from the address**.
 *
 * It is always removed, even when there is nothing to read, and with `replaceState` so no extra step
 * is left in history: what was read is already in memory, and going back must not apply it again.
 */
function readKeycloakReturn(): KeycloakReturn | null {
  const fragment = window.location.hash.replace(/^#/, '');
  if (!fragment) {
    return null;
  }

  const params = new URLSearchParams(fragment);
  const keycloakReturn: KeycloakReturn = {};
  if (params.get('token')) {
    keycloakReturn.token = params.get('token')!;
  }
  if (params.get('error')) {
    keycloakReturn.error = params.get('error')!;
  }

  window.history.replaceState(null, '', window.location.pathname + window.location.search);

  return keycloakReturn.token || keycloakReturn.error ? keycloakReturn : null;
}
