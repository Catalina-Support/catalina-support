import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { type WritableSignal, signal } from '@angular/core';
import { provideRouter } from '@angular/router';
import { vi } from 'vitest';

import { TranslationService } from '../../core/i18n/translation.service';
import { ToastService } from '../../shared/components/toast';
import { SessionService, type User } from '../../core/services/session.service';
import { TicketView, type Owners } from './ticket-view';
import { type Category, type DetailOfTicket, type Person } from './tickets.service';

/**
 * **Everything is edited where it is shown** (decision 74). Here it is tested what the view sends when someone
 * uses each control —the subject pencil, the tags button, the watchers' "Add"— and,
 * above all, **that whoever cannot edit is not offered the control**: the interface does not offer what
 * the backend would reject. Appearance and accessible labels, in a browser, are covered by the Playwright
 * layer.
 */

const SUPPORT: Person = {
  id: 1,
  name: 'María',
  lastName: 'Pérez',
  email: 'maria@demo.com',
  role: 'support',
};

const DEVELOPMENT: Person = {
  id: 2,
  name: 'Juan',
  lastName: 'Gómez',
  email: 'juan@demo.com',
  role: 'development',
};

const CATEGORIES: readonly Category[] = [
  {
    id: 1,
    name: 'Red',
    active: true,
    tickets: 3,
    subcategories: [
      { id: 5, categoryId: 1, name: 'Wi-Fi', active: true, tickets: 2 },
      { id: 6, categoryId: 1, name: 'VPN', active: true, tickets: 1 },
    ],
  },
  {
    id: 2,
    name: 'Software',
    active: true,
    tickets: 1,
    subcategories: [{ id: 8, categoryId: 2, name: 'Web', active: true, tickets: 1 }],
  },
  { id: 3, name: 'General', active: true, tickets: 0, subcategories: [] },
];

const OWNERS: Owners = { main: [SUPPORT, DEVELOPMENT], internal: [] };

/** An open main ticket, with a category, two tags and a watcher already set. */
const DETAIL: DetailOfTicket = {
  ticket: {
    number: 'CS-2026-0001',
    internal: false,
    subject: 'No va la red',
    description: '<p>Sin conexión desde esta mañana.</p>',
    state: 'in_progress',
    category: { id: 1, name: 'Red', active: true },
    subcategory: { id: 5, categoryId: 1, name: 'Wi-Fi', active: true },
    tags: ['red-wifi', 'licencia-office'],
    requester: SUPPORT,
    createdAt: '2026-09-28T08:00:00Z',
    updatedAt: '2026-09-28T09:00:00Z',
  },
  comments: [],
  attachments: [],
  history: [],
  observers: [{ id: 10, account: SUPPORT }],
  capabilities: { aiWriting: true },
};

/**
 * An open internal ticket of the same case: **it inherits the subject, category and tags of the main one**
 * (decision 67), which is what the record shows when looking at an internal one. It is the ticket from which
 * Development tags (decision 85).
 */
const INTERNAL_DETAIL: DetailOfTicket = {
  ticket: {
    number: 'INT-CS-2026-0001',
    internal: true,
    subject: 'No va la red',
    description: '<p>Sin conexión desde esta mañana.</p>',
    state: 'in_progress',
    parent: 'CS-2026-0001',
    category: { id: 1, name: 'Red', active: true },
    tags: ['red-wifi', 'licencia-office'],
    requester: SUPPORT,
    createdAt: '2026-09-28T08:00:00Z',
    updatedAt: '2026-09-28T09:00:00Z',
  },
  comments: [],
  attachments: [],
  history: [],
  observers: [],
  capabilities: { aiWriting: true },
};

/**
 * jsdom does not bring the native `<dialog>` that `app-dialog` uses. In these tests no window is opened,
 * so it is enough that the view mounts without crashing.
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

describe('TicketView', () => {
  let http: HttpTestingController;
  let user: WritableSignal<User | null>;
  let isAdministrator: WritableSignal<boolean>;

  beforeEach(async () => {
    localStorage.clear();
    user = signal<User | null>(null);
    isAdministrator = signal(false);

    await TestBed.configureTestingModule({
      imports: [TicketView],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        // The internal one's header links to its main one: `RouterLink` needs a Router.
        provideRouter([]),
        // The session is replaced by the only thing the view looks at: who signed in and their role.
        { provide: SessionService, useValue: { user, isAdministrator } },
      ],
    }).compileComponents();

    TestBed.inject(TranslationService).change('es');
    TestBed.inject(ToastService).close();
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    http.match((request) => request.url.includes('/tags')).forEach((request) => request.flush({ tags: [] }));
    http.verify();
    localStorage.clear();
  });

  /** Lets the promises run: the test backend answers immediately. */
  function esperar(): Promise<void> {
    return new Promise((resolve) => setTimeout(resolve));
  }

  /** Mounts the view with that role, which is the only thing that changes what can be done inside. */
  function montar(
    role: string,
    detail: DetailOfTicket = DETAIL,
    owners: Owners = OWNERS,
  ): ComponentFixture<TicketView> {
    user.set({
      id: 1,
      name: 'María',
      lastName: 'Pérez',
      email: 'maria@demo.com',
      role: role,
      origin: 'local',
      factory: false,
    });

    const fixture = TestBed.createComponent(TicketView);
    fixture.componentRef.setInput('detail', detail);
    fixture.componentRef.setInput('owners', owners);
    fixture.componentRef.setInput('categories', CATEGORIES);
    fixture.detectChanges();

    return fixture;
  }

  /** Presses a button by its accessible name. */
  function clickAria(host: HTMLElement, label: string): void {
    const button = host.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`);
    expect(button).toBeTruthy();
    button!.click();
  }

  /** And one by its text, which is the name of buttons that are not only an icon. */
  function clickText(host: HTMLElement, text: string): void {
    const button = [...host.querySelectorAll<HTMLButtonElement>('button')].find(
      (candidato) => candidato.textContent?.trim() === text,
    );
    expect(button).toBeTruthy();
    button!.click();
  }

  /** A modal checkbox by its tag name. */
  function casilla(container: HTMLElement, tag: string): HTMLInputElement {
    const input = container.querySelector<HTMLInputElement>(`input[aria-label="${tag}"]`);
    expect(input).toBeTruthy();
    return input!;
  }

  /** Checks or unchecks a tag as a person would. */
  function mark(container: HTMLElement, tag: string, marked: boolean): void {
    const input = casilla(container, tag);
    input.checked = marked;
    input.dispatchEvent(new Event('change'));
  }

  it('uses the full width only when it shows the conversation without the side panel', () => {
    const individual = montar('support');
    const rejillaIndividual = (individual.nativeElement as HTMLElement).querySelector(
      'article > div',
    );
    expect(rejillaIndividual?.className).toContain('lg:grid-cols-[2fr_1fr]');
    expect(rejillaIndividual?.className).not.toContain('grid-cols-1');

    individual.destroy();

    const double = montar('support');
    double.componentRef.setInput('onlyTheConversation', true);
    double.detectChanges();

    const rejillaDouble = (double.nativeElement as HTMLElement).querySelector('article > div');
    expect(rejillaDouble?.className).toContain('flex flex-col');
    expect(rejillaDouble?.className).not.toContain('lg:grid-cols-[2fr_1fr]');
  });

  /**
   * Opens the tags modal (decision 82) and checks that it **requests the whole catalog**: `all=1` and without
   * `q`, because it is not the suggestion list but the catalog.
   */
  async function openTheModal(
    fixture: ComponentFixture<TicketView>,
    host: HTMLElement,
  ): Promise<HTMLElement> {
    // The button is called **"Edit tags"** since the modal exists (decision 82); the old
    // name was the line's own, and that is why it is searched by this one.
    clickText(host, 'Editar las etiquetas');
    fixture.detectChanges();

    const request = http.expectOne((req) => req.url === '/api/tickets/tags');
    expect(request.request.method).toBe('GET');
    expect(request.request.params.get('all')).toBe('1');
    expect(request.request.params.has('q')).toBe(false);
    request.flush({
      tags: [
        { tag: 'red-wifi', tickets: 5 },
        { tag: 'licencia-office', tickets: 2 },
        { tag: 'vpn', tickets: 0 },
      ],
    });

    await esperar();
    fixture.detectChanges();

    const modal = host.querySelector('app-tags-modal');
    expect(modal).toBeTruthy();
    return modal as HTMLElement;
  }

  it('the subject pencil turns it into a field and saves it with the ticket `PATCH`', async () => {
    const fixture = montar('support');
    const host = fixture.nativeElement as HTMLElement;

    // Without a pencil there is no field: the subject is read, not edited.
    expect(host.querySelector('#asunto-CS-2026-0001')).toBeNull();

    clickAria(host, 'Editar el asunto');
    fixture.detectChanges();

    const field = host.querySelector<HTMLInputElement>('#asunto-CS-2026-0001');
    expect(field).toBeTruthy();
    expect(field!.value).toBe('No va la red');

    field!.value = 'No va la red del tercero';
    field!.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    clickText(host, 'Guardar');

    const request = http.expectOne('/api/tickets/CS-2026-0001');
    expect(request.request.method).toBe('PATCH');
    // **Only the subject**: the description and classification are not sent, since they have not been touched.
    expect(request.request.body).toEqual({ subject: 'No va la red del tercero' });
    request.flush({ ticket: DETAIL.ticket });

    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe('Ticket actualizado.');
  });

  it('the modal requests the whole catalog and the search filters by name', async () => {
    const fixture = montar('support');
    const host = fixture.nativeElement as HTMLElement;
    const modal = await openTheModal(fixture, host);

    // All the catalog's, with each one's count.
    expect(casilla(modal, 'red-wifi')).toBeTruthy();
    expect(casilla(modal, 'licencia-office')).toBeTruthy();
    expect(casilla(modal, 'vpn')).toBeTruthy();
    expect(modal.textContent).toContain('5');
    expect(modal.textContent).toContain('Todavía no la lleva ningún ticket.');

    const searchBox = modal.querySelector<HTMLInputElement>('#buscar-etiqueta-CS-2026-0001');
    expect(searchBox).toBeTruthy();
    expect(modal.querySelector('label[for="buscar-etiqueta-CS-2026-0001"]')?.textContent).toContain(
      'Buscar por etiqueta',
    );

    searchBox!.value = 'lic';
    searchBox!.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    // Only the one matching by name remains.
    expect(casilla(modal, 'licencia-office')).toBeTruthy();
    expect(modal.querySelector('input[aria-label="red-wifi"]')).toBeNull();
    expect(modal.querySelector('input[aria-label="vpn"]')).toBeNull();
  });

  it('checking and unchecking several and saving sends the whole list in a single `PATCH`', async () => {
    const fixture = montar('support');
    const host = fixture.nativeElement as HTMLElement;
    const modal = await openTheModal(fixture, host);

    // **Those the ticket already carries come checked** and the others do not.
    expect(casilla(modal, 'red-wifi').checked).toBe(true);
    expect(casilla(modal, 'licencia-office').checked).toBe(true);
    expect(casilla(modal, 'vpn').checked).toBe(false);

    // One is unchecked and another checked: several at once, and nothing is sent until saving.
    mark(modal, 'red-wifi', false);
    mark(modal, 'vpn', true);
    fixture.detectChanges();
    expect(http.match((req) => req.url === '/api/tickets/CS-2026-0001').length).toBe(0);

    clickText(modal, 'Guardar');

    // **A single `PATCH`** with the whole list: the backend replaces the ticket's tags.
    const request = http.expectOne('/api/tickets/CS-2026-0001');
    expect(request.request.method).toBe('PATCH');
    expect(request.request.body).toEqual({ tags: ['licencia-office', 'vpn'] });
    request.flush({ ticket: DETAIL.ticket });

    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe('Etiquetas guardadas.');
  });

  it('canceling in the modal sends nothing', async () => {
    const fixture = montar('support');
    const host = fixture.nativeElement as HTMLElement;
    const modal = await openTheModal(fixture, host);

    mark(modal, 'vpn', true);
    clickText(modal, 'Cancelar');
    fixture.detectChanges();

    expect(http.match((req) => req.url === '/api/tickets/CS-2026-0001').length).toBe(0);
    // The window closes without saving: what was checked does not leave here.
    expect((modal.querySelector('dialog') as HTMLDialogElement).open).toBe(false);
  });

  it('switching to a category without subcategories saves the category and clears the subcategory', async () => {
    const fixture = montar('support');
    const host = fixture.nativeElement as HTMLElement;

    const selector = host.querySelector<HTMLSelectElement>('#categoria-CS-2026-0001');
    expect(selector).toBeTruthy();

    selector!.value = '3';
    selector!.dispatchEvent(new Event('change'));

    const request = http.expectOne('/api/tickets/CS-2026-0001');
    expect(request.request.method).toBe('PATCH');
    // Only the category: tags are not touched when classifying.
    expect(request.request.body).toEqual({ categoryId: 3 });
    request.flush({ ticket: DETAIL.ticket });

    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe('Categoría cambiada.');
  });

  it('switching to a category with subcategories waits to choose one and saves them together', async () => {
    const fixture = montar('support');
    const host = fixture.nativeElement as HTMLElement;

    // The effect that syncs the classification from the ticket runs on mount; it is allowed to finish
    // before simulating the category change.
    await esperar();
    fixture.detectChanges();

    const category = host.querySelector<HTMLSelectElement>('#categoria-CS-2026-0001')!;
    category.value = '2';
    category.dispatchEvent(new Event('change'));
    fixture.detectChanges();

    // The new category has subcategories: it is not saved halfway.
    expect(http.match((req) => req.url === '/api/tickets/CS-2026-0001').length).toBe(0);
    const subcategory = host.querySelector<HTMLSelectElement>('#subcategoria-CS-2026-0001');
    expect(subcategory).toBeTruthy();
    console.log('DEBUG categoria', category.value, 'opciones', [...subcategory!.options].map((or) => or.value));

    subcategory!.value = '8';
    subcategory!.dispatchEvent(new Event('change'));

    const request = http.expectOne('/api/tickets/CS-2026-0001');
    expect(request.request.method).toBe('PATCH');
    expect(request.request.body).toEqual({ categoryId: 2, subcategoryId: 8 });
    request.flush({ ticket: DETAIL.ticket });

    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe('Clasificación cambiada.');
  });

  it('changing the subcategory saves it without touching the category', async () => {
    const fixture = montar('support');
    const host = fixture.nativeElement as HTMLElement;

    const subcategory = host.querySelector<HTMLSelectElement>('#subcategoria-CS-2026-0001')!;
    subcategory.value = '6';
    subcategory.dispatchEvent(new Event('change'));

    const request = http.expectOne('/api/tickets/CS-2026-0001');
    expect(request.request.method).toBe('PATCH');
    expect(request.request.body).toEqual({ subcategoryId: 6 });
    request.flush({ ticket: DETAIL.ticket });

    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe('Subcategoría cambiada.');
  });

  it('the assignee button opens the modal and assigning calls the service', async () => {
    const fixture = montar('support');
    const host = fixture.nativeElement as HTMLElement;

    // **The assignee is no longer changed with a loose field**: next to their name there is a button that opens
    // the modal (fifth amendment of 2026-09-29, point 2).
    clickAria(host, 'Asignar a');
    fixture.detectChanges();

    const selector = host.querySelector<HTMLSelectElement>('#asignar-CS-2026-0001');
    expect(selector).toBeTruthy();
    expect(selector!.closest('dialog')?.open).toBe(true);

    selector!.value = '2';
    selector!.dispatchEvent(new Event('change'));
    fixture.detectChanges();

    clickText(host, 'Asignar');

    const request = http.expectOne('/api/tickets/CS-2026-0001/assign');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ assigneeId: 2 });
    request.flush({ ticket: DETAIL.ticket });

    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe('Ticket asignado.');
  });

  it('Support reassigns an internal ticket without an assignee: the button is there and the request goes to the internal one', async () => {
    // **The internal one is born without an assignee** with the default distribution (`ninguna`), and Support also
    // reassigns internal ones (decision 50). The record hid it: it only showed it to Development.
    const fixture = montar('support', INTERNAL_DETAIL, {
      main: [SUPPORT],
      internal: [DEVELOPMENT],
    });
    const host = fixture.nativeElement as HTMLElement;

    expect(host.textContent).toContain('Sin responsable');
    clickAria(host, 'Asignar a');
    fixture.detectChanges();

    const selector = host.querySelector<HTMLSelectElement>('#asignar-INT-CS-2026-0001');
    expect(selector).toBeTruthy();

    selector!.value = '2';
    selector!.dispatchEvent(new Event('change'));
    fixture.detectChanges();

    clickText(host, 'Asignar');

    const request = http.expectOne('/api/tickets/INT-CS-2026-0001/assign');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ assigneeId: 2 });
    request.flush({ ticket: INTERNAL_DETAIL.ticket });

    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe('Ticket asignado.');
  });

  it('Support with Admin capability works as Support: keeps reassigning', () => {
    // **In tickets the operational role rules** (section 14 of `users-and-permissions.md`): the administrative
    // capability does not turn the record into read-only.
    isAdministrator.set(true);
    const fixture = montar('support');
    const host = fixture.nativeElement as HTMLElement;

    expect(host.querySelector('button[aria-label="Asignar a"]')).toBeTruthy();
  });

  it('a plain Administrator still cannot reassign even with the administrative capability', () => {
    isAdministrator.set(true);
    const fixture = montar('administrator');
    const host = fixture.nativeElement as HTMLElement;

    expect(host.querySelector('button[aria-label="Asignar a"]')).toBeNull();
  });

  it('those who cannot reassign are not shown the assignee button', () => {
    const fixture = montar('user');
    const host = fixture.nativeElement as HTMLElement;

    expect(host.querySelector('button[aria-label="Asignar a"]')).toBeNull();
    expect(host.querySelector<HTMLSelectElement>('#asignar-CS-2026-0001')).toBeNull();
  });

  it('with a pending summary it re-reads only the summaries and stops when they are ready', async () => {
    vi.useFakeTimers();
    try {
      const withPending: DetailOfTicket = {
        ...DETAIL,
        ticket: {
          ...DETAIL.ticket,
          insights: {
            summary: { state: 'pending' },
            lastAction: { state: 'pending' },
          },
        },
      };

      const fixture = montar('support', withPending);
      let recargasComplete = 0;
      fixture.componentInstance.change.subscribe(() => (recargasComplete += 1));

      // **The engine takes time, so only its data is queried** while anything is pending.
      vi.advanceTimersByTime(8000);
      const request = http.expectOne('/api/tickets/CS-2026-0001');
      request.flush({
        ...DETAIL,
        ticket: { ...DETAIL.ticket, insights: withPending.ticket.insights },
      });
      await Promise.resolve();
      fixture.detectChanges();
      expect(recargasComplete).toBe(0);

      // If it is still pending, it schedules another read; this time both fields arrive ready.
      vi.advanceTimersByTime(8000);
      http.expectOne('/api/tickets/CS-2026-0001').flush({
        ...DETAIL,
        ticket: {
          ...DETAIL.ticket,
          insights: {
            summary: { state: 'ready', text: 'Falla la red.' },
            lastAction: { state: 'ready', text: 'El usuario abrió el ticket.' },
          },
        },
      });
      await Promise.resolve();
      fixture.detectChanges();

      // **Both ready: it stops** and is not polled again.
      vi.advanceTimersByTime(80000);
      http.expectNone('/api/tickets/CS-2026-0001');
      expect(recargasComplete).toBe(0);
    } finally {
      vi.useRealTimers();
    }
  });

  it('if the engine does not answer after the re-reads, it stops saying "Generating…"', async () => {
    vi.useFakeTimers();
    try {
      const withPending: DetailOfTicket = {
        ...DETAIL,
        ticket: {
          ...DETAIL.ticket,
          insights: {
            summary: { state: 'pending' },
            lastAction: { state: 'pending' },
          },
        },
      };

      const fixture = montar('support', withPending);
      for (let intento = 0; intento < 8; intento += 1) {
        vi.advanceTimersByTime(8000);
        http.expectOne('/api/tickets/CS-2026-0001').flush(withPending);
        await Promise.resolve();
        fixture.detectChanges();
      }

      expect((fixture.nativeElement as HTMLElement).textContent).toContain('Sin motor de IA');
      vi.advanceTimersByTime(80000);
      http.expectNone('/api/tickets/CS-2026-0001');
    } finally {
      vi.useRealTimers();
    }
  });

  it('for the user, the move to escalated is presented as technical team, not as another "In progress"', () => {
    const withHistory: DetailOfTicket = {
      ...DETAIL,
      history: [
        {
          id: 1,
          event: 'state',
          toState: 'in_progress',
          actor: SUPPORT,
          createdAt: '2026-09-28T09:00:00Z',
        },
        {
          id: 2,
          event: 'state',
          toState: 'escalated',
          actor: SUPPORT,
          createdAt: '2026-09-28T09:30:00Z',
        },
      ],
    };

    const fixture = montar('user', withHistory);
    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';

    expect(text).toContain('pasó el ticket al equipo técnico');
    expect(text).toContain('En curso');
  });

  it('adding a watcher calls the service with their account and saves it immediately', async () => {
    const fixture = montar('support');
    const host = fixture.nativeElement as HTMLElement;

    // Opening the search shows those who can watch it and do not yet: the one already watching
    // —María— is not offered.
    clickText(host, 'Añadir un observador');
    fixture.detectChanges();

    const namesOfrecidos = [...host.querySelectorAll<HTMLButtonElement>('button')].map((button) =>
      button.textContent?.trim(),
    );
    expect(namesOfrecidos).not.toContain('María Pérez');
    expect(namesOfrecidos).toContain('Juan Gómez');

    clickText(host, 'Juan Gómez');

    const request = http.expectOne('/api/tickets/CS-2026-0001/observers');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ accountId: 2 });
    request.flush({ ticket: DETAIL.ticket });

    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe('Observador añadido.');
  });

  it('Development is shown neither a pencil nor the main ticket classification control', () => {
    const fixture = montar('development');
    const host = fixture.nativeElement as HTMLElement;

    // The interface does not offer what the backend would reject: Development does not write on the main ticket.
    expect(host.querySelector('button[aria-label="Editar el asunto"]')).toBeNull();
    expect(host.querySelector('button[aria-label="Editar la descripción"]')).toBeNull();
    expect(host.querySelector('#asunto-CS-2026-0001')).toBeNull();
    expect(host.querySelector('#categoria-CS-2026-0001')).toBeNull();

    // **And on the main ticket it does not tag either** (decision 85): tags are set from its internal one, not
    // from the main one. They are read, but without a button or modal.
    const buttons = [...host.querySelectorAll<HTMLButtonElement>('button')].map((button) =>
      button.textContent?.trim(),
    );
    expect(buttons).not.toContain('Editar las etiquetas');
    expect(host.querySelector('app-tags-modal')).toBeNull();

    // And even so it keeps reading the category and tags as read-only chips.
    expect(host.textContent).toContain('Red');
    expect(host.textContent).toContain('red-wifi');
  });

  it('Development sees the modal on the internal ticket and saving sends the `PATCH` with the whole list', async () => {
    const fixture = montar('development', INTERNAL_DETAIL);
    const host = fixture.nativeElement as HTMLElement;

    // On the internal one Development **does** tag (decision 85), but still without pencils or category.
    expect(host.querySelector('button[aria-label="Editar el asunto"]')).toBeNull();
    expect(host.querySelector('#categoria-INT-CS-2026-0001')).toBeNull();

    const modal = await openTheModal(fixture, host);

    // The ticket's —the main one's, which the internal one inherits— come checked.
    expect(casilla(modal, 'red-wifi').checked).toBe(true);
    expect(casilla(modal, 'licencia-office').checked).toBe(true);
    expect(casilla(modal, 'vpn').checked).toBe(false);

    mark(modal, 'red-wifi', false);
    mark(modal, 'vpn', true);
    fixture.detectChanges();

    clickText(modal, 'Guardar');

    // **The `PATCH` goes to the number of the ticket being viewed** —the internal one—: the backend applies it to the
    // main one, which is where the tags live (decisions 67 and 85).
    const request = http.expectOne('/api/tickets/INT-CS-2026-0001');
    expect(request.request.method).toBe('PATCH');
    expect(request.request.body).toEqual({ tags: ['licencia-office', 'vpn'] });
    request.flush({ ticket: INTERNAL_DETAIL.ticket });

    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe('Etiquetas guardadas.');
  });

  it('Support tags the main ticket, not the internal one', () => {
    const fixture = montar('support', INTERNAL_DETAIL);
    const host = fixture.nativeElement as HTMLElement;

    // Decision 85: each team tags from the ticket it works on; the internal one belongs to Development.
    const buttons = [...host.querySelectorAll<HTMLButtonElement>('button')].map((button) =>
      button.textContent?.trim(),
    );
    expect(buttons).not.toContain('Editar las etiquetas');
    expect(host.querySelector('app-tags-modal')).toBeNull();
    // The main ticket's tags are still read.
    expect(host.textContent).toContain('red-wifi');
  });

  it('the user is shown neither the tag line nor the button', () => {
    const fixture = montar('user');
    const host = fixture.nativeElement as HTMLElement;

    // Decision 82: the user neither sets tags **nor sees them**; the whole line belongs to Support and Development.
    expect(host.textContent).not.toContain('Etiquetas');
    expect(host.textContent).not.toContain('red-wifi');
    expect(host.querySelector('app-tags-modal')).toBeNull();
  });

  it('offers the writing help to Support and hides it from the end user', () => {
    const support = montar('support');
    const buttonsOfSupport = [
      ...(support.nativeElement as HTMLElement).querySelectorAll<HTMLButtonElement>('button'),
    ];
    const help = buttonsOfSupport.find((button) => button.textContent?.trim() === 'Mejorar con IA');
    expect(help).toBeTruthy();
    expect(help?.querySelector('[data-icono="ia"]')).toBeTruthy();

    support.destroy();
    const userFinal = montar('user', { ...DETAIL, capabilities: { aiWriting: false } });
    const texts = [
      ...(userFinal.nativeElement as HTMLElement).querySelectorAll<HTMLButtonElement>('button'),
    ].map((button) => button.textContent?.trim());
    expect(texts).not.toContain('Mejorar con IA');
  });

  it('hides the help when the detail declares that no AI is configured or does not include the capability', () => {
    for (const detail of [
      { ...DETAIL, capabilities: { aiWriting: false } },
      { ...DETAIL, capabilities: undefined },
    ]) {
      const fixture = montar('support', detail);
      const texts = [
        ...(fixture.nativeElement as HTMLElement).querySelectorAll<HTMLButtonElement>('button'),
      ].map((button) => button.textContent?.trim());
      expect(texts).not.toContain('Mejorar con IA');
      expect(
        (fixture.nativeElement as HTMLElement).querySelector('app-improve-writing'),
      ).toBeNull();
      fixture.destroy();
    }
  });
});
