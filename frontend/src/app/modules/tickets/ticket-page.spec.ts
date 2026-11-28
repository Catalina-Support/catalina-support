import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { type WritableSignal, signal } from '@angular/core';
import { By } from '@angular/platform-browser';
import { Router, provideRouter } from '@angular/router';
import { vi } from 'vitest';

import { TranslationService } from '../../core/i18n/translation.service';
import { SessionService, type User } from '../../core/services/session.service';
import { TicketPage } from './ticket-page';
import { TicketView } from './ticket-view';
import { type DetailOfTicket } from './tickets.service';

/**
 * **Where the actions dropdown lives** (decision 78), which is what is tested here: with a single
 * ticket in sight there is **one control** in the top row; with both, **one per column**, because
 * each ticket has its status and from a single control it would not be known which one is being changed.
 *
 * The rest of the screen —what each control sends, the dual view— is tested in the other suites.
 */

const ANA = {
  id: 9,
  name: 'Ana',
  lastName: 'Ruiz',
  email: 'ana@demo.com',
  role: 'user',
};

const MAIN: DetailOfTicket = {
  ticket: {
    number: 'CS-2026-0001',
    internal: false,
    subject: 'No va la red',
    description: '',
    state: 'new',
    child: 'INT-CS-2026-0001',
    requester: ANA,
    createdAt: '2026-09-28T08:00:00Z',
    updatedAt: '2026-09-28T08:00:00Z',
  },
  comments: [],
  attachments: [],
  history: [],
};

const INTERNAL: DetailOfTicket = {
  ticket: {
    number: 'INT-CS-2026-0001',
    internal: true,
    subject: 'No va la red',
    description: '',
    state: 'in_progress',
    parent: 'CS-2026-0001',
    requester: ANA,
    createdAt: '2026-09-28T08:00:00Z',
    updatedAt: '2026-09-28T08:00:00Z',
  },
  comments: [],
  attachments: [],
  history: [],
};

/**
 * jsdom does not bring the native `<dialog>` that `app-dialog` uses. The screen mounts two —the delete a
 * comment one and the viewer—, so it is enough that opening and closing do not crash.
 */
beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
    this.open = true;
  };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.open = false;
    this.dispatchEvent(new Event('close'));
  };
});

describe('TicketPage', () => {
  let http: HttpTestingController;
  let user: WritableSignal<User | null>;

  beforeEach(async () => {
    localStorage.clear();
    user = signal<User | null>(null);

    await TestBed.configureTestingModule({
      imports: [TicketPage],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([]),
        // The session is replaced by the only thing the screen looks at: who signed in and their role.
        {
          provide: SessionService,
          useValue: { user, isAdministrator: signal(false) },
        },
      ],
    }).compileComponents();

    TestBed.inject(TranslationService).change('es');
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    http.verify();
    localStorage.clear();
  });

  /** Lets the promises run: the test backend answers immediately. */
  function esperar(): Promise<void> {
    return new Promise((resolve) => setTimeout(resolve));
  }

  /** Mounts the screen with a main ticket that has an internal one, which is when the dual view exists. */
  async function montar(
    role = 'support',
    internalDetail: DetailOfTicket = INTERNAL,
  ): Promise<ComponentFixture<TicketPage>> {
    user.set({
      id: 1,
      name: 'María',
      lastName: 'Pérez',
      email: 'maria@demo.com',
      role: role,
      origin: 'local',
      factory: false,
    });

    const fixture = TestBed.createComponent(TicketPage);
    fixture.componentRef.setInput('number', 'CS-2026-0001');
    // `ngOnInit` starts loading: the main one, its internal one, the assignees and the categories.
    fixture.detectChanges();

    http.expectOne('/api/tickets/CS-2026-0001').flush(MAIN);
    await esperar();
    fixture.detectChanges();

    http.expectOne('/api/tickets/INT-CS-2026-0001').flush(internalDetail);
    await esperar();
    fixture.detectChanges();

    http.expectOne('/api/tickets/assignees').flush({ main: [], internal: [] });
    await esperar();
    fixture.detectChanges();

    http.expectOne('/api/tickets/categories').flush({ categories: [] });
    await esperar();
    fixture.detectChanges();

    return fixture;
  }

  /** Presses the view switch by its text. */
  function viewTheDos(host: HTMLElement, fixture: ComponentFixture<TicketPage>): void {
    const button = [...host.querySelectorAll<HTMLButtonElement>('button')].find(
      (candidato) => candidato.textContent?.trim() === 'Los dos',
    );
    expect(button).toBeTruthy();
    button!.click();
    fixture.detectChanges();
  }

  it('with a single ticket there is one dropdown, in the top row', async () => {
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;

    // Only one, and **outside** the ticket views: it lives in the page header.
    expect(host.querySelectorAll('app-ticket-actions').length).toBe(1);
    expect(host.querySelector('app-ticket-view app-ticket-actions')).toBeNull();
  });

  it('the header chip belongs to the ticket whose number is shown, not the main one', async () => {
    const resolved: DetailOfTicket = {
      ...INTERNAL,
      ticket: { ...INTERNAL.ticket, state: 'resolved' },
    };
    const fixture = await montar('development', resolved);
    const host = fixture.nativeElement as HTMLElement;

    // Development enters through the internal one: the header shows the `INT-…` and its chip has to say
    // "Resolved", not the main one's "In progress".
    expect(host.querySelector('h1')?.textContent?.trim()).toBe('INT-CS-2026-0001');
    expect(host.querySelector('app-status')?.textContent).toContain('Resuelto');
  });

  it('with both tickets there is one per column, in each column header', async () => {
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;

    viewTheDos(host, fixture);

    const columns = [...host.querySelectorAll('app-ticket-view')];
    expect(columns.length).toBe(2);

    const page = host.querySelector('main');
    expect(page?.className).toContain('max-w-none');
    expect(page?.className).toContain('overflow-hidden');

    // **One in each column**: there is no single control above from which it would not be known whom it changes.
    for (const column of columns) {
      expect(column.querySelectorAll('header app-ticket-actions').length).toBe(1);
      expect(column.className).toContain('overflow-y-auto');
      expect(column.getAttribute('role')).toBe('region');
      expect(column.getAttribute('tabindex')).toBe('0');
    }

    expect(host.querySelectorAll('app-ticket-actions').length).toBe(2);
  });

  it('the back button is an icon to the left of the number and still leads to the inbox', async () => {
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;
    const router = TestBed.inject(Router);
    const navegar = vi.spyOn(router, 'navigate').mockResolvedValue(true);

    const backButton = host.querySelector<HTMLButtonElement>('button[aria-label="Volver"]');
    expect(backButton).toBeTruthy();

    // **To the left of the number**: the button goes before the `h1` in the header.
    const header = host.querySelector('main > div');
    const primero = header?.firstElementChild;
    expect(primero?.querySelector('button[aria-label="Volver"]')).toBeTruthy();
    expect(primero?.querySelector('h1')).toBeTruthy();

    backButton!.click();
    fixture.detectChanges();

    expect(navegar).toHaveBeenCalledWith(['/my-tickets']);
  });

  it('keeps the internal view when reloading after a change', async () => {
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;

    // Support chooses the internal one by hand: it is not their default view, but it is where they are working.
    const internal = [...host.querySelectorAll<HTMLButtonElement>('button')].find(
      (candidato) => candidato.textContent?.trim() === 'Interno',
    );
    expect(internal).toBeTruthy();
    internal!.click();
    fixture.detectChanges();

    const view = fixture.debugElement.query(By.directive(TicketView))
      .componentInstance as TicketView;
    expect(view.detail().ticket.internal).toBe(true);

    // And a ticket change reloads the data: **the view cannot go back to the main one**.
    view.change.emit();

    http.expectOne('/api/tickets/CS-2026-0001').flush(MAIN);
    await esperar();
    fixture.detectChanges();

    http.expectOne('/api/tickets/INT-CS-2026-0001').flush(INTERNAL);
    await esperar();
    fixture.detectChanges();

    http.expectOne('/api/tickets/assignees').flush({ main: [], internal: [] });
    await esperar();
    fixture.detectChanges();

    http.expectOne('/api/tickets/categories').flush({ categories: [] });
    await esperar();
    fixture.detectChanges();

    const recargada = fixture.debugElement.query(By.directive(TicketView))
      .componentInstance as TicketView;
    expect(recargada.detail().ticket.internal).toBe(true);
  });
});
