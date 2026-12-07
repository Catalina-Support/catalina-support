import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { type WritableSignal, signal } from '@angular/core';

import { TranslationService } from '../../core/i18n/translation.service';
import { ToastService } from '../../shared/components/toast';
import { SessionService, type User } from '../../core/services/session.service';
import { ActionsOfTicket } from './ticket-actions';
import { type Ticket } from './tickets.service';

/**
 * **The status dropdown** (owner's correction of 2026-09-29, decisions 80 and 81): what
 * is tested here is what the document sets.
 *
 * · That it **shows statuses and not actions**, with the current one as **first option, checked and impossible
 *   to choose**, and **only the reachable ones** for that role and that status.
 * · That choosing a status that needs a text **opens its window and asks for it**, and that `in_progress`
 *   **only confirms**.
 * · That **closing does not allow confirming without a comment**, with the notice of the key that translates the `422`.
 * · That the change is sent to the backend as `{ to, comment }`.
 * · That it **returns to its place** after choosing: it is a control command, not a field with a value.
 * · That with nothing to do **it is not shown**.
 *
 * Appearance and accessible labels, in a browser, are covered by the Playwright layer.
 */

const ANA = {
  id: 9,
  name: 'Ana',
  lastName: 'Ruiz',
  email: 'ana@demo.com',
  role: 'user',
};

/** A newly opened main ticket: it can be started, escalated or closed. */
const NEW: Ticket = {
  number: 'CS-2026-0001',
  internal: false,
  subject: 'No va la red',
  description: '',
  state: 'new',
  requester: ANA,
  createdAt: '2026-09-28T08:00:00Z',
  updatedAt: '2026-09-28T08:00:00Z',
};

/** Already in progress: it can be asked, escalated, resolved or closed. */
const IN_PROGRESS: Ticket = { ...NEW, state: 'in_progress' };

/** A closed main ticket: the only thing left is reopening it. */
const CLOSED: Ticket = { ...NEW, state: 'closed' };

/** An internal one in progress, which is the ticket Development works on. */
const INTERNAL: Ticket = {
  ...NEW,
  number: 'INT-CS-2026-0001',
  internal: true,
  state: 'in_progress',
  parent: 'CS-2026-0001',
};

/**
 * jsdom does not bring the native `<dialog>` that `app-dialog` uses. It is enough that opening and closing do not crash:
 * what is tested is the dropdown's behavior, not how the browser paints the window.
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

describe('ActionsOfTicket', () => {
  let http: HttpTestingController;
  let user: WritableSignal<User | null>;
  let isAdministrator: WritableSignal<boolean>;

  beforeEach(async () => {
    localStorage.clear();
    user = signal<User | null>(null);
    isAdministrator = signal(false);

    await TestBed.configureTestingModule({
      imports: [ActionsOfTicket],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        // The session is replaced by the only thing the component looks at: who signed in and their role.
        { provide: SessionService, useValue: { user, isAdministrator } },
      ],
    }).compileComponents();

    TestBed.inject(TranslationService).change('es');
    TestBed.inject(ToastService).close();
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

  /** Mounts the dropdown with that ticket and that role. */
  function montar(
    ticket: Ticket,
    role: string,
    closureBlocked = false,
  ): ComponentFixture<ActionsOfTicket> {
    user.set({
      id: 1,
      name: 'María',
      lastName: 'Pérez',
      email: 'maria@demo.com',
      role: role,
      origin: 'local',
      factory: false,
    });

    const fixture = TestBed.createComponent(ActionsOfTicket);
    fixture.componentRef.setInput('ticket', ticket);
    fixture.componentRef.setInput('closureBlocked', closureBlocked);
    fixture.detectChanges();

    return fixture;
  }

  /** The statuses the dropdown offers, without the current status option (which is not a destination). */
  function states(host: HTMLElement): string[] {
    return [...host.querySelectorAll<HTMLOptionElement>('option')]
      .map((option) => option.value)
      .filter((value) => !value.startsWith('actual:'));
  }

  /** The options as they are read, with the current status one in front. */
  function options(host: HTMLElement): HTMLOptionElement[] {
    return [...host.querySelectorAll<HTMLOptionElement>('option')];
  }

  /** The dropdown's `<select>`. */
  function selector(host: HTMLElement): HTMLSelectElement {
    const select = host.querySelector<HTMLSelectElement>('select');
    expect(select).toBeTruthy();
    return select!;
  }

  /** Chooses a status as the browser would. */
  function choose(
    fixture: ComponentFixture<ActionsOfTicket>,
    state: string,
  ): HTMLSelectElement | null {
    const host = fixture.nativeElement as HTMLElement;
    const select = host.querySelector<HTMLSelectElement>('select');

    if (select) {
      select.value = state;
      select.dispatchEvent(new Event('change'));
      fixture.detectChanges();
      return select;
    }

    const button = host.querySelector<HTMLButtonElement>('app-select button');
    expect(button).toBeTruthy();
    button!.click();
    fixture.detectChanges();

    const option = [...host.querySelectorAll<HTMLButtonElement>('dialog [role="option"]')].find(
      (candidate) => candidate.dataset['value'] === state,
    );
    expect(option).toBeTruthy();
    option!.click();
    fixture.detectChanges();

    clickTextOneOf(host, ['Seleccionar', 'Select']);
    fixture.detectChanges();
    return null;
  }

  /** Reads the options of the modal selector, then closes it without applying anything. */
  function statesInModal(fixture: ComponentFixture<ActionsOfTicket>): string[] {
    const host = fixture.nativeElement as HTMLElement;
    const button = host.querySelector<HTMLButtonElement>('app-select button');
    expect(button).toBeTruthy();
    button!.click();
    fixture.detectChanges();

    const states = [...host.querySelectorAll<HTMLButtonElement>('dialog [role="option"]')]
      .map((option) => option.dataset['value'] ?? '')
      .filter((value) => !value.startsWith('actual:'));

    clickTextOneOf(host, ['Cancelar', 'Cancel']);
    fixture.detectChanges();
    return states;
  }

  function clickTextOneOf(host: HTMLElement, texts: readonly string[]): void {
    const button = [...host.querySelectorAll<HTMLButtonElement>('button')].find((candidate) =>
      texts.includes(candidate.textContent?.trim() ?? ''),
    );
    expect(button).toBeTruthy();
    button!.click();
  }

  /** Writes in the window's text area. */
  function write(fixture: ComponentFixture<ActionsOfTicket>, text: string): void {
    const host = fixture.nativeElement as HTMLElement;
    const field = host.querySelector<HTMLTextAreaElement>('textarea');
    expect(field).toBeTruthy();
    field!.value = text;
    field!.dispatchEvent(new Event('input'));
    fixture.detectChanges();
  }

  /** Presses a button by its text, which is the name of buttons that are not only an icon. */
  function clickText(host: HTMLElement, text: string): void {
    const button = [...host.querySelectorAll<HTMLButtonElement>('button')].find(
      (candidato) => candidato.textContent?.trim() === text,
    );
    expect(button).toBeTruthy();
    button!.click();
  }

  it('with a new main ticket, Support sees statuses: in progress, escalated, and closed', () => {
    const host = montar(NEW, 'support').nativeElement as HTMLElement;

    // **Statuses, not actions**: the values are the backend's. And **the current one goes first**, checked and
    // impossible to choose: it is not a destination, it is where the ticket is.
    expect(states(host)).toEqual(['in_progress', 'escalated', 'closed']);

    const list = options(host);
    expect(list[0].value.startsWith('actual:')).toBe(true);
    expect(list[0].textContent?.trim()).toBe('Nuevo');
    expect(list[0].disabled).toBe(true);
    expect(list[0].selected).toBe(true);
    expect(selector(host).selectedIndex).toBe(0);

    // And their names are the statuses', not the actions'.
    expect(list.map((option) => option.textContent?.trim())).toEqual([
      'Nuevo',
      'En progreso',
      'Escalado',
      'Cerrado',
    ]);
  });

  it('once the main ticket is underway, waiting, escalated, resolved, and closed appear', () => {
    const fixture = montar(IN_PROGRESS, 'support');
    const host = fixture.nativeElement as HTMLElement;

    expect(statesInModal(fixture)).toEqual(['waiting', 'escalated', 'resolved', 'closed']);
    // Starting is no longer there: you do not start twice what is already in progress.
    expect(states(host)).not.toContain('in_progress');
  });

  it('Support can return a waiting main ticket to in progress', () => {
    const fixture = montar({ ...IN_PROGRESS, state: 'waiting' }, 'support');

    expect(statesInModal(fixture)).toEqual(['in_progress', 'escalated', 'resolved', 'closed']);
  });

  it('Development, on an internal ticket underway, sees the statuses of its work', () => {
    const host = montar(INTERNAL, 'development').nativeElement as HTMLElement;

    // `waiting` (asking Support for something), `resolved` and `closed` (which, without resolving, returns the case).
    expect(states(host)).toEqual(['waiting', 'resolved']);
  });

  it('Support returns the internal ticket without closing it and sends the returned result', async () => {
    const fixture = montar({ ...INTERNAL, state: 'waiting' }, 'support');
    const host = fixture.nativeElement as HTMLElement;

    expect(states(host)).toEqual(['in_progress', 'resolved']);
    choose(fixture, 'resolved');
    write(fixture, 'No es un cambio de código.');
    clickText(host, 'Confirmar');

    const request = http.expectOne('/api/tickets/INT-CS-2026-0001/state');
    expect(request.request.body).toEqual({
      to: 'resolved',
      comment: 'No es un cambio de código.',
      resolutionKind: 'returned',
    });
    request.flush({ ticket: { ...INTERNAL, state: 'resolved', resolutionKind: 'returned' } });
    await esperar();
  });

  it('Development chooses the result when resolving an internal ticket', () => {
    const fixture = montar(INTERNAL, 'development');
    const host = fixture.nativeElement as HTMLElement;

    choose(fixture, 'resolved');

    expect(host.textContent).toContain('Trabajo terminado');
    expect(host.textContent).toContain('No es un cambio de código');
  });

  it('Development reopens a resolved internal ticket without touching the main one', () => {
    const host = montar({ ...INTERNAL, state: 'resolved' }, 'development')
      .nativeElement as HTMLElement;

    expect(states(host)).toEqual(['in_progress']);
  });

  it('a main ticket with a pending internal one does not offer closing', () => {
    const host = montar(IN_PROGRESS, 'support', true).nativeElement as HTMLElement;

    expect(states(host)).not.toContain('closed');
    expect(states(host)).toContain('resolved');
  });

  it('the user reads the statuses in their screen language, not internal jargon', () => {
    // A main ticket of the user themselves —that is why the requester carries their id—: the only thing they can do
    // is close it.
    const host = montar({ ...NEW, requester: { ...ANA, id: 1 } }, 'user')
      .nativeElement as HTMLElement;

    expect(states(host)).toEqual(['closed']);
    // "Received", which is what their screen calls `new` (`estadosDelUsuario`).
    expect(options(host)[0].textContent?.trim()).toBe('Recibido');
    expect(options(host)[1].textContent?.trim()).toBe('Cerrado');
  });

  it('with a closed ticket, Support can only return it to in progress (reopen it)', () => {
    const host = montar(CLOSED, 'support').nativeElement as HTMLElement;

    expect(states(host)).toEqual(['in_progress']);
    expect(options(host)[0].textContent?.trim()).toBe('Cerrado');
  });

  it('Development also moves statuses on a main Incident ticket', () => {
    const host = montar(NEW, 'development').nativeElement as HTMLElement;

    expect(host.querySelector('select')).not.toBeNull();
  });

  it('the Administrator does not see the dropdown: they do not move statuses', () => {
    isAdministrator.set(true);
    const host = montar(NEW, 'administrator').nativeElement as HTMLElement;

    // Neither control nor window: there is nothing to do, so nothing is shown.
    expect(host.querySelector('select')).toBeNull();
    expect(host.querySelector('dialog')).toBeNull();
  });

  it('Support with Admin capability still moves statuses: for tickets, the operational role rules', () => {
    isAdministrator.set(true);
    const host = montar(NEW, 'support').nativeElement as HTMLElement;

    expect(states(host)).toEqual(['in_progress', 'escalated', 'closed']);
  });

  it('choosing "Waiting" opens its window, asks for no text, and returns to its place', () => {
    const fixture = montar(IN_PROGRESS, 'support');
    const host = fixture.nativeElement as HTMLElement;

    choose(fixture, 'waiting');

    // **It returns to its place**: it does not keep showing the last chosen status.
    expect(host.querySelector('app-select button')?.textContent).toContain('En progreso');

    // And **a single window** comes out, with its title and **no field at all**: "On hold" only confirms
    // (decision 88). The only status that asks for text is "Closed", with the closing comment.
    const window = host.querySelector<HTMLDialogElement>('dialog');
    expect(window?.open).toBe(true);
    expect(host.textContent).toContain('¿Pasar el ticket a «Esperando»?');
    expect(window?.querySelector('input, textarea')).toBeNull();
    expect(window?.textContent).toContain('El ticket queda esperando la respuesta del usuario');
  });

  it('choosing escalated asks for the reason in its window and sends it when escalating', async () => {
    const fixture = montar(NEW, 'support');
    const host = fixture.nativeElement as HTMLElement;

    choose(fixture, 'escalated');

    // The title says which one it moves to, and the window asks for the reason.
    expect(host.querySelector<HTMLDialogElement>('dialog')?.open).toBe(true);
    expect(host.textContent).toContain('¿Pasar el ticket a «Escalado»?');
    expect(host.textContent).toContain('Motivo');

    write(fixture, 'Probado y descartado.');
    clickText(host, 'Confirmar');

    const request = http.expectOne('/api/tickets/CS-2026-0001/escalate');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ escalationReason: 'Probado y descartado.' });
    request.flush({ ticket: { ...NEW, state: 'escalated' } });

    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe(
      'Ticket escalado. Se ha avisado a Desarrollo.',
    );
  });

  it('closed does not allow confirming without a comment and warns about it', async () => {
    const fixture = montar(IN_PROGRESS, 'support');
    const host = fixture.nativeElement as HTMLElement;

    choose(fixture, 'closed');
    expect(host.textContent).toContain('Comentario del cierre');

    clickText(host, 'Confirmar');
    fixture.detectChanges();

    // **No request goes out** and the window remains open, with the notice of why it is missing.
    http.expectNone('/api/tickets/CS-2026-0001/state');
    expect(host.querySelector<HTMLDialogElement>('dialog')?.open).toBe(true);
    expect(host.textContent).toContain('Para cerrar el ticket hay que decir por qué.');

    // With the comment, the close does go out.
    write(fixture, 'Se resolvió por teléfono.');
    clickText(host, 'Confirmar');

    const request = http.expectOne('/api/tickets/CS-2026-0001/state');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ to: 'closed', comment: 'Se resolvió por teléfono.' });
    request.flush({ ticket: CLOSED });

    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe('Ticket cerrado.');
  });

  it('in progress only confirms: the window asks for no text', async () => {
    const fixture = montar(NEW, 'support');
    const host = fixture.nativeElement as HTMLElement;

    choose(fixture, 'in_progress');

    expect(host.querySelector<HTMLDialogElement>('dialog')?.open).toBe(true);
    expect(host.querySelector('textarea')).toBeNull();

    clickText(host, 'Confirmar');

    // Without text to send, the body is only the destination.
    const request = http.expectOne('/api/tickets/CS-2026-0001/state');
    expect(request.request.body).toEqual({ to: 'in_progress' });
    request.flush({ ticket: IN_PROGRESS });

    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe('El ticket ha cambiado de estado.');
  });

  it('reopening a closed ticket explains what will happen and uses the reopen action', async () => {
    const fixture = montar(CLOSED, 'support');
    const host = fixture.nativeElement as HTMLElement;

    choose(fixture, 'in_progress');

    expect(host.textContent).toContain(
      'Este ticket está cerrado: para seguir hablando hay que reabrirlo.',
    );
    clickText(host, 'Confirmar');

    const request = http.expectOne('/api/tickets/CS-2026-0001/reopen');
    request.flush({ ticket: IN_PROGRESS });

    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe('Ticket reabierto.');
  });

  it('choosing the current status option does nothing', () => {
    const fixture = montar(IN_PROGRESS, 'support');
    const host = fixture.nativeElement as HTMLElement;

    const button = host.querySelector<HTMLButtonElement>('app-select button');
    button!.click();
    fixture.detectChanges();

    const current = [...host.querySelectorAll<HTMLButtonElement>('dialog [role="option"]')].find(
      (option) => option.dataset['value']?.startsWith('actual:'),
    );
    current!.click();
    fixture.detectChanges();
    clickTextOneOf(host, ['Seleccionar', 'Select']);
    fixture.detectChanges();

    expect(host.querySelector<HTMLDialogElement>('dialog')?.open).not.toBe(true);
    http.expectNone('/api/tickets/CS-2026-0001/state');
  });
});
