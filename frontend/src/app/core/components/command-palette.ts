import {
  Component,
  ElementRef,
  effect,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { Router } from '@angular/router';

import { HttpClient } from '@angular/common/http';
import { firstValueFrom } from 'rxjs';

import { TranslationService } from '../i18n/translation.service';

interface UserResult {
  readonly id: number;
  readonly name: string;
  readonly email: string;
}

interface TicketResult {
  readonly number: string;
  readonly subject: string;
}

export interface PaletteLink {
  readonly route: string;
  readonly label: string;
}

/** Global keyboard entry point: navigate and find tickets without leaving the keyboard. */
@Component({
  selector: 'app-command-palette',
  template: `
    @if (open()) {
      <div class="fixed inset-0 z-[80] bg-black/40 p-4" (click)="close.emit()">
        <div
          class="mx-auto mt-20 w-full max-w-xl overflow-hidden rounded-lg border border-borde bg-superficie shadow-2xl"
          role="dialog"
          aria-modal="true"
          [attr.aria-label]="texts().tickets.buscarTitulo"
          (click)="$event.stopPropagation()"
        >
          <div class="border-b border-borde p-3">
            <label for="palette-search" class="sr-only">{{ texts().tickets.buscar }}</label>
            <input
              #search
              id="palette-search"
              type="search"
              class="min-h-11 w-full rounded-md border border-borde-fuerte bg-superficie px-3 text-sm text-texto"
              [placeholder]="texts().tickets.buscar"
              [value]="query()"
              (input)="write($any($event.target).value)"
              (keydown)="onKey($event)"
            />
          </div>

          <div class="max-h-[60vh] overflow-y-auto p-2">
            @if (!query().trim()) {
              @for (link of links(); track link.route) {
                <button
                  type="button"
                  class="block w-full rounded-md px-3 py-2 text-left text-sm text-texto hover:bg-superficie-suave"
                  (click)="go(link.route)"
                >
                  {{ link.label }}
                </button>
              }
            } @else {
              @if (loading()) {
                <p class="px-3 py-2 text-sm text-apagado">{{ texts().comun.cargando }}</p>
              } @else if (!results().length) {
                <p class="px-3 py-2 text-sm text-apagado">{{ texts().tickets.sinResultados }}</p>
              } @else {
                @for (ticket of results(); track ticket.number) {
                  <button
                    type="button"
                    class="block w-full rounded-md px-3 py-2 text-left text-sm hover:bg-superficie-suave"
                    (click)="go('/tickets/' + ticket.number)"
                  >
                    <span class="font-medium text-texto">{{ ticket.number }}</span>
                    <span class="ml-2 text-apagado">{{ ticket.subject }}</span>
                  </button>
                }
                @for (user of users(); track user.id) {
                  <button
                    type="button"
                    class="block w-full rounded-md px-3 py-2 text-left text-sm hover:bg-superficie-suave"
                    (click)="go('/users/' + user.id)"
                  >
                    <span class="font-medium text-texto">{{ user.name }}</span>
                    <span class="ml-2 text-apagado">{{ user.email }}</span>
                  </button>
                }
                @for (section of settingsLinks(); track section.route) {
                  <button
                    type="button"
                    class="block w-full rounded-md px-3 py-2 text-left text-sm hover:bg-superficie-suave"
                    (click)="go(section.route)"
                  >
                    {{ section.label }}
                  </button>
                }
              }
            }
          </div>
        </div>
      </div>
    }
  `,
})
export class CommandPalette {
  readonly open = input(false);
  readonly links = input<readonly PaletteLink[]>([]);
  readonly close = output<void>();

  private readonly http = inject(HttpClient);
  private readonly textsService = inject(TranslationService);
  private readonly router = inject(Router);
  private readonly search = viewChild<ElementRef<HTMLInputElement>>('search');

  protected readonly query = signal('');
  protected readonly results = signal<readonly TicketResult[]>([]);
  protected readonly users = signal<readonly UserResult[]>([]);
  protected readonly loading = signal(false);
  private timer: ReturnType<typeof setTimeout> | null = null;

  protected settingsLinks(): readonly PaletteLink[] {
    if (!this.links().some((link) => link.route === '/settings')) return [];
    return [
      { route: '/settings#settings-brand', label: this.texts().configuracion.marca },
      { route: '/settings#settings-entry', label: this.texts().configuracion.entrada },
      { route: '/settings#settings-numbering', label: this.texts().configuracion.numeracion },
      {
        route: '/settings#settings-request-types',
        label: this.texts().configuracion.tiposDeSolicitud,
      },
      { route: '/settings#settings-reporting', label: this.texts().configuracion.reporteria },
      { route: '/settings#settings-region', label: this.texts().configuracion.regionYDireccion },
      { route: '/settings#settings-ai', label: this.texts().configuracion.motorDeIA },
      { route: '/settings#settings-mail', label: this.texts().correos.titulo },
    ].filter((section) => section.label.toLowerCase().includes(this.query().trim().toLowerCase()));
  }

  protected texts() {
    return this.textsService.texts();
  }

  constructor() {
    effect(() => {
      if (this.open()) {
        this.query.set('');
        this.results.set([]);
        queueMicrotask(() => this.search()?.nativeElement.focus());
      }
    });
  }

  protected write(value: string): void {
    this.query.set(value);
    if (this.timer) clearTimeout(this.timer);
    const q = value.trim();
    if (!q) {
      this.results.set([]);
      this.loading.set(false);
      return;
    }
    this.loading.set(true);
    this.timer = setTimeout(() => {
      const tickets = firstValueFrom(
        this.http.get<{ tickets: TicketResult[] }>('/api/tickets', {
          params: { page: 1, perPage: 5, q, order: 'updated' },
        }),
      )
        .then((page) => this.results.set(page.tickets ?? []))
        .catch(() => this.results.set([]));
      const users = this.links().some((link) => link.route === '/users')
        ? firstValueFrom(
            this.http.get<{ users: UserResult[] }>('/api/users', {
              params: { page: 1, perPage: 5, q },
            }),
          )
            .then((page) => this.users.set(page.users ?? []))
            .catch(() => this.users.set([]))
        : Promise.resolve(this.users.set([]));
      void Promise.all([tickets, users]).finally(() => this.loading.set(false));
    }, 250);
  }

  protected onKey(event: KeyboardEvent): void {
    if (event.key === 'Escape') this.close.emit();
  }

  protected go(route: string): void {
    this.close.emit();
    void this.router.navigateByUrl(route);
  }
}
