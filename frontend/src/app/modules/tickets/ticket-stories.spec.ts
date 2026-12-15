import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { type ComponentFixture, TestBed } from '@angular/core/testing';

import { TranslationService } from '../../core/i18n/translation.service';
import { TicketStories } from './ticket-stories';
import type { Ticket, UserStory } from './tickets.service';

const TICKET: Ticket = {
  number: 'DEV-2026-0001',
  internal: false,
  requestType: 'development',
  subject: 'Export button',
  description: 'The export button is needed.',
  state: 'assigned',
  createdAt: '2026-12-14T10:00:00Z',
  updatedAt: '2026-12-14T10:00:00Z',
};

const STORY: UserStory = {
  id: 7,
  ticketId: 10,
  code: 'DEV-2026-0001-01',
  title: 'Export the monthly report',
  role: 'Report analyst',
  want: 'Download the monthly report.',
  reason: 'I need to review the data without asking for a manual query.',
  acceptanceCriteria: 'The button is available and the file downloads.',
  done: false,
  locked: false,
  signedByRequester: false,
  signedByDeveloper: false,
  currentDocumentVersion: 0,
  createdAt: '2026-12-14T10:00:00Z',
  updatedAt: '2026-12-14T10:00:00Z',
  signatures: [],
  capabilities: {
    canEdit: true,
    canDelete: true,
    canToggleDone: true,
    canSign: true,
    canRevoke: false,
  },
};

describe('TicketStories', () => {
  let fixture: ComponentFixture<TicketStories>;
  let http: HttpTestingController;
  const originalShowModal = HTMLDialogElement.prototype.showModal;
  const originalClose = HTMLDialogElement.prototype.close;

  beforeEach(async () => {
    HTMLDialogElement.prototype.showModal = function () {
      this.setAttribute('open', '');
    };
    HTMLDialogElement.prototype.close = function () {
      this.removeAttribute('open');
    };

    await TestBed.configureTestingModule({
      imports: [TicketStories],
      providers: [provideHttpClient(), provideHttpClientTesting()],
    }).compileComponents();

    TestBed.inject(TranslationService).change('es');
    http = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(TicketStories);
  });

  afterEach(() => {
    http.verify();
    HTMLDialogElement.prototype.showModal = originalShowModal;
    HTMLDialogElement.prototype.close = originalClose;
  });

  function mount(ticket: Ticket = TICKET): void {
    fixture.componentRef.setInput('ticket', ticket);
    fixture.detectChanges();
  }

  it('loads the stories and offers signature when the server allows it', async () => {
    mount();
    await fixture.whenStable();
    const request = http.expectOne('/api/tickets/DEV-2026-0001/stories');
    request.flush({ stories: [STORY], canCreate: true });
    await fixture.whenStable();
    fixture.detectChanges();

    const host = fixture.nativeElement as HTMLElement;
    expect(host.textContent).toContain('Export the monthly report');
    expect(host.textContent).toContain('Código: DEV-2026-0001-01');
    expect(host.textContent).toContain('Firmar historia');
    expect(host.textContent).toContain('Pendiente');
    expect(host.textContent).toContain('Como (rol)');
    expect(host.textContent).toContain('Quiero (requerimiento)');
    expect(host.textContent).toContain('Porque (justificación)');
    expect(host.textContent).toContain('Criterio de aceptación');
  });

  it('does not offer creation when the server says the actor cannot create', async () => {
    mount();
    await fixture.whenStable();
    http.expectOne('/api/tickets/DEV-2026-0001/stories').flush({ stories: [STORY], canCreate: false });
    await fixture.whenStable();
    fixture.detectChanges();

    const buttons = [...(fixture.nativeElement as HTMLElement).querySelectorAll('button')];
    expect(buttons.some((button) => button.textContent?.trim() === 'Nueva historia')).toBe(false);
  });

  it('does not load stories on a ticket that is not a Development main ticket', async () => {
    mount({ ...TICKET, requestType: 'incident' });
    await fixture.whenStable();

    expect((fixture.nativeElement as HTMLElement).querySelector('[data-historias]')).toBeNull();
    http.expectNone('/api/tickets/DEV-2026-0001/stories');
  });

  it('asks for the signature file and its password before sending anything', async () => {
    mount();
    await fixture.whenStable();
    http.expectOne('/api/tickets/DEV-2026-0001/stories').flush({ stories: [STORY], canCreate: true });
    await fixture.whenStable();
    fixture.detectChanges();

    const component = fixture.componentInstance as any;
    component.openSign(STORY);
    fixture.detectChanges();

    await component.confirmSign();
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('Elige el archivo de firma.');

    component.signFile.set(new File(['pkcs12'], 'firma.p12', { type: 'application/pkcs12' }));
    await component.confirmSign();
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).textContent).toContain(
      'Escribe la contraseña del archivo de firma.',
    );
    http.expectNone((request) => request.url.endsWith('/sign'));
  });
});

