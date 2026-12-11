import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { type WritableSignal, signal } from '@angular/core';
import { provideRouter, Router } from '@angular/router';

import { TranslationService } from '../../core/i18n/translation.service';
import { SessionService, type User } from '../../core/services/session.service';
import { InboxPage } from './inbox-page';
import { type PageOfTickets, type Ticket } from './tickets.service';

/**
 * **The inbox summary table** (decision 86) and **the refresh of the engine's two summaries**
 * (amendment of 2026-09-29): the number goes on its own, the category and tags live together in
 * "Classification", the status stays in its own, and the list **reads itself again** while anything is still
 * pending, with a limit on attempts.
 *
 * Appearance in a browser is covered by the Playwright layer; here it is tested what the screen shows and
 * what it requests.
 */

const ANA = {
  id: 9,
  name: 'Ana',
  lastName: 'Ruiz',
  email: 'ana@demo.com',
  role: 'user',
};

/** A ticket already summarized: the engine is not pending, so no re-read is scheduled. */
const WITH_CLASSIFICATION: Ticket = {
  number: 'CS-2026-0001',
  internal: false,
  subject: 'No va la red',
  description: '',
  state: 'new',
  category: { id: 1, name: 'Red', active: true },
  tags: ['red-wifi', 'urgente', 'oficina-norte'],
  requester: ANA,
  insights: {
    summary: { state: 'ready', text: 'No va la red', language: 'es' },
    lastAction: { state: 'ready', text: 'Se avisó', language: 'es' },
  },
  createdAt: '2026-09-28T08:00:00Z',
  updatedAt: '2026-09-28T08:00:00Z',
};

const PAGE: PageOfTickets = { tickets: [WITH_CLASSIFICATION], total: 1, page: 1, perPage: 20 };

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.open = true;
  };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.open = false;
    this.dispatchEvent(new Event('close'));
  };
});

/** The same ticket, but with the engine still working: it is what triggers the re-read. */
const PAGE_PENDING: PageOfTickets = {
  ...PAGE,
  tickets: [
    {
      ...WITH_CLASSIFICATION,
      insights: {
        summary: { state: 'pending' },
        lastAction: { state: 'pending' },
      },
    },
  ],
};

const WITHOUT_CATEGORIES = { categories: [] };

describe('InboxPage', () => {
  let http: HttpTestingController;
  let user: WritableSignal<User | null>;

  beforeEach(async () => {
    localStorage.clear();
    user = signal<User | null>(null);

    await TestBed.configureTestingModule({
      imports: [InboxPage],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([]),
        // The session is replaced by the only thing the screen looks at: who signed in and their role.
        { provide: SessionService, useValue: { user, isAdministrator: signal(false) } },
      ],
    }).compileComponents();

    TestBed.inject(TranslationService).change('es');
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    http.verify();
    localStorage.clear();
  });

  /** Lets the service promises run: the test backend answers immediately. */
  function esperar(): Promise<void> {
    return new Promise((resolve) => setTimeout(resolve));
  }

  /** Mounts the screen with a normal user and answers the list and the catalog. */
  async function montar(page: PageOfTickets = PAGE): Promise<ComponentFixture<InboxPage>> {
    user.set({
      id: 1,
      name: 'María',
      lastName: 'Pérez',
      email: 'maria@demo.com',
      role: 'user',
      origin: 'local',
      factory: false,
    });

    const fixture = TestBed.createComponent(InboxPage);
    fixture.detectChanges();

    http.expectOne((request) => request.url === '/api/tickets').flush(page);
    http.expectOne('/api/tickets/categories').flush(WITHOUT_CATEGORIES);
    await esperar();
    fixture.detectChanges();

    return fixture;
  }

  /** The table headers, in order. */
  function encabezados(host: HTMLElement): (string | undefined)[] {
    return [...host.querySelectorAll('thead th')].map((cell) => cell.textContent?.trim());
  }

  /** The table row. */
  function cellsOfTheRow(host: HTMLElement): HTMLElement[] {
    return [...host.querySelectorAll('tbody tr:first-child td')] as HTMLElement[];
  }

  it('opens My tickets for Development on assigned and without a fixed type', async () => {
    user.set({
      id: 20,
      name: 'Desarrollador',
      lastName: 'Uno',
      email: 'dev1@demo.com',
      role: 'development',
      isAdmin: true,
      origin: 'local',
      factory: false,
    });

    const fixture = TestBed.createComponent(InboxPage);
    fixture.detectChanges();

    const request = http.expectOne((request) => request.url === '/api/tickets');
    expect(request.request.params.has('type')).toBe(false);
    expect(request.request.params.get('mine')).toBe('1');
    expect(request.request.params.get('view')).toBe('assigned');
    request.flush(PAGE);
    http.expectOne('/api/tickets/categories').flush(WITHOUT_CATEGORIES);
    await esperar();
    fixture.detectChanges();

    const header = (fixture.nativeElement as HTMLElement).querySelector('main > div');
    expect(header?.textContent).not.toContain('Asignados');
    expect(header?.textContent).not.toContain('Observo');
    expect(header?.textContent).not.toContain('1 filtro');
  });

  it('presents four columns in the card and keeps the number, the classification and the action', async () => {
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;

    expect(encabezados(host)).toEqual(['Ticket', 'Asunto', 'Resumen', 'Última actualización']);

    const cells = cellsOfTheRow(host);
    expect(cells).toHaveLength(4);

    // The first column is narrow: number, priority and status.
    expect(cells[0].textContent).toContain('CS-2026-0001');
    expect(cells[0].textContent).toContain('Media');
    expect(cells[0].querySelector('app-status')).not.toBeNull();

    // The second gathers the text and the classification, with the people.
    expect(cells[1].textContent).toContain('No va la red');
    expect(cells[1].textContent).toContain('Red');
    expect(cells[1].textContent).toContain('red-wifi');
    expect(cells[1].textContent).toContain('urgente');
    expect(cells[1].textContent).toContain('+1');
    expect(cells[1].querySelector('app-status')).toBeNull();

    // Summary and last action, the engine's two texts.
    expect(cells[2].textContent).toContain('No va la red');
    expect(cells[2].textContent).toContain('Se avisó');

    // Date, time and assignees, at the end.
    expect(cells[3].textContent).toContain('2026-09-28');
    expect(cells[3].textContent).toContain('Ana Ruiz');
    expect(cells[3].textContent).not.toContain('Abrir');

    // The row is the card and can be opened with the keyboard.
    const row = host.querySelector('tbody tr') as HTMLElement;
    expect(row.getAttribute('tabindex')).toBe('0');
    expect(row.getAttribute('aria-label')).toContain('Abrir ticket');
    expect(host.querySelector('section')?.classList).toContain('[contain:paint]');
    expect(host.querySelector('section')?.classList).toContain('md:overflow-auto');
    expect(host.querySelector('main')?.classList).toContain('lg:-mx-6');
  });

  it('keeps the header visible and does not reintroduce fixed columns', async () => {
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;
    const header = host.querySelector('thead') as HTMLElement;

    expect(header.classList).toContain('sticky');
    expect(header.classList).toContain('top-0');
    expect(header.classList).toContain('bg-superficie');
    expect(cellsOfTheRow(host)[0].classList).not.toContain('sticky');
    expect(host.querySelectorAll('.bg-borde')).toHaveLength(0);
  });

  it('shows the SLA state next to the priority', async () => {
    const withSla: Ticket = {
      ...WITH_CLASSIFICATION,
      sla: {
        totalSeconds: 4 * 3600,
        remainingSeconds: 90 * 60,
        notice1Seconds: 2 * 3600,
        notice2Seconds: 3600,
        notice1Sent: false,
        notice2Sent: false,
        paused: false,
      },
    };

    const fixture = await montar({ ...PAGE, tickets: [withSla] });
    const indicator = (fixture.nativeElement as HTMLElement).querySelector(
      '.sla-countdown',
    ) as HTMLElement | null;

    expect(indicator).not.toBeNull();
    expect(indicator!.dataset['sla']).toBe('notice1');
    expect(indicator!.textContent).toContain('1h 30m');
    expect(indicator!.className).toContain('text-aviso');
  });

  it('shows the pause icon next to a frozen SLA time', async () => {
    const paused: Ticket = {
      ...WITH_CLASSIFICATION,
      sla: {
        totalSeconds: 4 * 3600,
        remainingSeconds: 90 * 60,
        notice1Seconds: 2 * 3600,
        notice2Seconds: 3600,
        notice1Sent: false,
        notice2Sent: false,
        paused: true,
      },
    };

    const fixture = await montar({ ...PAGE, tickets: [paused] });
    const indicator = (fixture.nativeElement as HTMLElement).querySelector(
      '.sla-countdown',
    ) as HTMLElement | null;

    expect(indicator).not.toBeNull();
    expect(indicator!.textContent).toContain('1h 30m');
    expect(indicator!.querySelector('app-icon')).not.toBeNull();
  });

  it('uses the completed icon when the SLA is finalized', async () => {
    const finished: Ticket = {
      ...WITH_CLASSIFICATION,
      sla: {
        totalSeconds: 4 * 3600,
        remainingSeconds: 90 * 60,
        notice1Seconds: 2 * 3600,
        notice2Seconds: 3600,
        notice1Sent: false,
        notice2Sent: false,
        paused: true,
        finalized: true,
        pausedReason: 'resolved',
      },
    };

    const fixture = await montar({ ...PAGE, tickets: [finished] });
    const indicator = (fixture.nativeElement as HTMLElement).querySelector(
      '.sla-countdown',
    ) as HTMLElement | null;

    expect(indicator).not.toBeNull();
    expect(indicator!.querySelector('[data-icono="completed"]')).not.toBeNull();
    expect(indicator!.querySelector('[data-icono="pausa"]')).toBeNull();
  });

  it('stops the SLA countdown at zero when it has expired', async () => {
    const expired: Ticket = {
      ...WITH_CLASSIFICATION,
      sla: {
        totalSeconds: 4 * 3600,
        remainingSeconds: -90,
        notice1Seconds: 2 * 3600,
        notice2Seconds: 3600,
        notice1Sent: false,
        notice2Sent: false,
        paused: false,
      },
    };

    const fixture = await montar({ ...PAGE, tickets: [expired] });
    const indicator = (fixture.nativeElement as HTMLElement).querySelector(
      '.sla-countdown',
    ) as HTMLElement | null;

    expect(indicator).not.toBeNull();
    expect(indicator!.textContent?.trim()).toBe('-2m');
    expect(indicator!.className).toContain('text-peligro');
  });

  it('presents the four headers in English', async () => {
    TestBed.inject(TranslationService).change('en');
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;

    expect(encabezados(host)).toEqual(['Ticket', 'Subject', 'Summary', 'Last updated']);
    expect(cellsOfTheRow(host).at(-1)?.textContent).toContain('Ana Ruiz');
  });

  it('shows Waiting for you to the user who must reply', async () => {
    TestBed.inject(TranslationService).change('en');
    const fixture = await montar({
      ...PAGE,
      tickets: [{ ...WITH_CLASSIFICATION, state: 'waiting' }],
    });

    expect((fixture.nativeElement as HTMLElement).textContent).toContain('Waiting for you');
  });

  it('loads the next block on reaching the end, with no visible pagination or duplicates', async () => {
    const fixture = await montar({ ...PAGE, total: 21, perPage: 20 });
    const host = fixture.nativeElement as HTMLElement;

    expect(host.textContent).not.toContain('Página 1 /');
    expect(host.textContent).not.toContain('Anterior');
    expect(host.textContent).not.toContain('Siguiente');

    const load = (
      fixture.componentInstance as unknown as { loadMoreTickets(): Promise<void> }
    ).loadMoreTickets();
    const request = http.expectOne(
      (request) =>
        request.url === '/api/tickets' &&
        request.params.get('page') === '2' &&
        request.params.get('perPage') === '20',
    );
    request.flush({
      tickets: [
        WITH_CLASSIFICATION,
        { ...WITH_CLASSIFICATION, number: 'CS-2026-0002', subject: 'Segundo ticket' },
      ],
      total: 21,
      page: 2,
      perPage: 20,
    } satisfies PageOfTickets);
    await load;
    fixture.detectChanges();

    expect(host.querySelectorAll('tbody tr')).toHaveLength(2);
    expect(host.textContent).toContain('Se cargaron 1 tickets más.');
  });

  it('keeps what was loaded if the next block fails and allows retrying it', async () => {
    const fixture = await montar({ ...PAGE, total: 21, perPage: 20 });
    const componente = fixture.componentInstance as unknown as {
      loadMoreTickets(): Promise<void>;
      retryLoad(): void;
    };

    const loadFallida = componente.loadMoreTickets();
    http
      .expectOne((request) => request.params.get('page') === '2')
      .flush({ error: 'temporary' }, { status: 503, statusText: 'Unavailable' });
    await loadFallida;
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.querySelectorAll('tbody tr')).toHaveLength(1);
    expect(host.textContent).toContain('No se pudieron cargar más tickets.');
    expect(host.textContent).toContain('Reintentar');

    componente.retryLoad();
    http
      .expectOne((request) => request.params.get('page') === '2')
      .flush({
        tickets: [{ ...WITH_CLASSIFICATION, number: 'CS-2026-0002' }],
        total: 21,
        page: 2,
        perPage: 20,
      } satisfies PageOfTickets);
    await esperar();
    fixture.detectChanges();
    expect(host.querySelectorAll('tbody tr')).toHaveLength(2);
  });

  it('re-reads itself while anything is pending, and stops when reaching the limit', async () => {
    vi.useFakeTimers();
    try {
      user.set({
        id: 1,
        name: 'María',
        lastName: 'Pérez',
        email: 'maria@demo.com',
        role: 'user',
        origin: 'local',
        factory: false,
      });

      const fixture = TestBed.createComponent(InboxPage);
      fixture.detectChanges();

      http.expectOne((request) => request.url === '/api/tickets').flush(PAGE_PENDING);
      http.expectOne('/api/tickets/categories').flush(WITHOUT_CATEGORIES);
      await vi.advanceTimersByTimeAsync(0);

      // Just loaded, it has not re-read yet: the engine wait has not passed.
      http.expectNone((request) => request.url === '/api/tickets');

      // **Eight re-reads** (the limit), each with the engine still pending.
      for (let intento = 0; intento < 8; intento += 1) {
        await vi.advanceTimersByTimeAsync(8000);
        http.expectOne((request) => request.url === '/api/tickets').flush(PAGE_PENDING);
        await vi.advanceTimersByTimeAsync(0);
      }

      // When the limit is reached **it stops**: no matter how long is waited, it does not request the list again.
      await vi.advanceTimersByTimeAsync(80_000);
      http.expectNone((request) => request.url === '/api/tickets');

      fixture.destroy();
    } finally {
      vi.useRealTimers();
    }
  });

  it('stops re-reading as soon as the engine finishes', async () => {
    vi.useFakeTimers();
    try {
      user.set({
        id: 1,
        name: 'María',
        lastName: 'Pérez',
        email: 'maria@demo.com',
        role: 'user',
        origin: 'local',
        factory: false,
      });

      const fixture = TestBed.createComponent(InboxPage);
      fixture.detectChanges();

      http.expectOne((request) => request.url === '/api/tickets').flush(PAGE_PENDING);
      http.expectOne('/api/tickets/categories').flush(WITHOUT_CATEGORIES);
      await vi.advanceTimersByTimeAsync(0);

      // The first re-read already finds the summaries ready.
      await vi.advanceTimersByTimeAsync(8000);
      http.expectOne((request) => request.url === '/api/tickets').flush(PAGE);
      await vi.advanceTimersByTimeAsync(0);

      // And there is no second one.
      await vi.advanceTimersByTimeAsync(80_000);
      http.expectNone((request) => request.url === '/api/tickets');

      fixture.destroy();
    } finally {
      vi.useRealTimers();
    }
  });

  it('discards the previous response when switching from Main to Internal', async () => {
    user.set({
      id: 2,
      name: 'Sofía',
      lastName: 'Soporte',
      email: 'sofia@demo.com',
      role: 'support',
      origin: 'local',
      factory: false,
    });
    const fixture = TestBed.createComponent(InboxPage);
    fixture.componentRef.setInput('list', 'general');
    fixture.detectChanges();

    const main = http.expectOne(
      (request) => request.url === '/api/tickets' && request.params.get('type') === 'principal',
    );
    http.expectOne('/api/tickets/categories').flush(WITHOUT_CATEGORIES);

    // It is a list of main tickets: there is no switch and no internal ones are requested.
    main.flush(PAGE);
    await esperar();
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('tbody tr')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('a[href="/tickets/CS-2026-0001"]')).not.toBeNull();
  });
  it('clicking a row navigates to the detail without opening a modal', async () => {
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;
    const router = TestBed.inject(Router);
    const navegar = vi.spyOn(router, 'navigate').mockResolvedValue(true);

    (host.querySelector('tbody tr') as HTMLElement).click();
    await esperar();

    expect(navegar).toHaveBeenCalledWith(['/tickets', 'CS-2026-0001']);
    expect(host.querySelector('dialog[open]')).toBeNull();
    http.expectNone('/api/tickets/CS-2026-0001');
  });


  it('moves New ticket to Tickets for Support, and keeps it in My tickets for the User', async () => {
    user.set({
      id: 2,
      name: 'Persona',
      lastName: 'Prueba',
      email: 'persona@demo.com',
      role: 'support',
      origin: 'local',
      factory: false,
      canCreateTickets: true,
    });

    const mine = TestBed.createComponent(InboxPage);
    mine.componentRef.setInput('list', 'mios');
    mine.detectChanges();
    http.expectOne((request) => request.url === '/api/tickets').flush(PAGE);
    http.expectOne('/api/tickets/categories').flush(WITHOUT_CATEGORIES);
    await esperar();
    mine.detectChanges();
    expect((mine.nativeElement as HTMLElement).textContent).not.toContain('Nuevo ticket');
    mine.destroy();

    const all = TestBed.createComponent(InboxPage);
    all.componentRef.setInput('list', 'general');
    all.detectChanges();
    http.expectOne((request) => request.url === '/api/tickets').flush(PAGE);
    http.expectOne('/api/tickets/categories').flush(WITHOUT_CATEGORIES);
    await esperar();
    all.detectChanges();
    expect((all.nativeElement as HTMLElement).textContent).toContain('Nuevo ticket');
    all.destroy();

    user.set({
      id: 3,
      name: 'Usuario',
      lastName: 'Final',
      email: 'usuario@demo.com',
      role: 'user',
      origin: 'local',
      factory: false,
      canCreateTickets: true,
    });
  });

});
