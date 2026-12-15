import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { TicketsService } from './tickets.service';

const TICKET = {
  number: 'CS-2026-0001',
  internal: false,
  subject: 'No puedo entrar',
  description: 'Desde esta mañana falla.',
  state: 'new',
  createdAt: '2026-09-24T16:30:00Z',
  updatedAt: '2026-09-24T16:30:00Z',
};

/**
 * The module service, which is **the only thing that calls `/api/tickets/**`**
 * (`docs/architecture.md`, section 4): here it is checked that each thing goes to its route, and that what the
 * screen needs —the list of assignees— is **not** requested from `/api/users`.
 */
describe('TicketsService', () => {
  let tickets: TicketsService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });

    tickets = TestBed.inject(TicketsService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    http.verify();
  });

  it('the inbox carries its filters, and does not send the empty ones', async () => {
    const request = tickets.list({
      type: 'interno',
      state: '',
      q: '  sesión ',
      category: '',
      tag: '',
      page: 3,
    });

    const asking = http.expectOne((request) => request.url === '/api/tickets');
    expect(asking.request.method).toBe('GET');
    expect(asking.request.params.get('page')).toBe('3');
    expect(asking.request.params.get('type')).toBe('interno');
    expect(asking.request.params.get('q')).toBe('sesión');
    // An empty filter does not travel: the backend understands "no filter" by its absence.
    expect(asking.request.params.has('state')).toBe(false);
    expect(asking.request.params.has('category')).toBe(false);
    expect(asking.request.params.has('tag')).toBe(false);

    asking.flush({ tickets: [TICKET], total: 1, page: 3, perPage: 25 });
    await expect(request).resolves.toEqual({ tickets: [TICKET], total: 1, page: 3, perPage: 25 });
  });

  it('the category and the tag travel in the request, and do not stay on the screen', async () => {
    // It is the same bug `view` had: if the filter stays on the screen and not in the URL, the list
    // shows the same as always and the filter does nothing (docs/interface-and-experience.md, section 3.3).
    const request = tickets.list({
      type: '',
      state: '',
      q: '',
      category: '4',
      subcategory: '9',
      tag: '  red-wifi ',
      page: 1,
    });

    const asking = http.expectOne((request) => request.url === '/api/tickets');
    expect(asking.request.params.get('category')).toBe('4');
    expect(asking.request.params.get('subcategory')).toBe('9');
    // The tag goes without the outer spaces: that is what is written when filtering.
    expect(asking.request.params.get('tag')).toBe('red-wifi');

    asking.flush({ tickets: [], total: 0, page: 1, perPage: 20 });
    await expect(request).resolves.toEqual({ tickets: [], total: 0, page: 1, perPage: 20 });
  });

  it('sends several priorities, the order, and changes priority through its route', async () => {
    const list = tickets.list({
      type: '',
      state: '',
      q: '',
      page: 1,
      priorities: ['critical', 'high'],
      order: 'updated',
    });
    const asking = http.expectOne((request) => request.url === '/api/tickets');
    expect(asking.request.params.getAll('priority')).toEqual(['critical', 'high']);
    expect(asking.request.params.get('order')).toBe('updated');
    asking.flush({ tickets: [], total: 0, page: 1, perPage: 25 });
    await list;

    const change = tickets.changePriority('INT-CS-2026-0001', 'critical');
    const save = http.expectOne({
      url: '/api/tickets/INT-CS-2026-0001/actions/priority',
      method: 'PATCH',
    });
    expect(save.request.body).toEqual({ priority: 'critical' });
    save.flush({ ticket: { ...TICKET, priority: 'critical' } });
    await expect(change).resolves.toEqual({ ticket: { ...TICKET, priority: 'critical' } });
  });

  it('"mine" travels as `mine=1`, and only when requested', async () => {
    // It is what makes the inbox each person's own (`docs/modules/tickets.md`, decision 51): what is
    // assigned, what the viewer opened and what they have commented on.
    const mia = tickets.list({ type: '', state: '', q: '', page: 1, mine: true });
    const askingMia = http.expectOne((request) => request.url === '/api/tickets');
    expect(askingMia.request.params.get('mine')).toBe('1');
    askingMia.flush({ tickets: [TICKET], total: 1, page: 1, perPage: 25 });
    await mia;

    const ofAll = tickets.list({ type: 'principal', state: '', q: '', page: 1 });
    const askingAll = http.expectOne((request) => request.url === '/api/tickets');
    // The "all" lists do not send `mine`: they request everything there is, and the screen sets the type.
    expect(askingAll.request.params.has('mine')).toBe(false);
    expect(askingAll.request.params.get('type')).toBe('principal');
    askingAll.flush({ tickets: [TICKET], total: 1, page: 1, perPage: 25 });
    await ofAll;
  });

  it('the view travels in the request, and "mine" too', async () => {
    // The view chip changes the filter **and has to change the request**: when it stayed on the
    // screen and not in the URL, the "Watching" list showed the same as always (caught by the interface
    // test).
    const request = tickets.list({
      type: '',
      state: '',
      q: '',
      page: 1,
      mine: true,
      view: 'watching',
    });

    const asking = http.expectOne((request) => request.url === '/api/tickets');
    expect(asking.request.params.get('mine')).toBe('1');
    expect(asking.request.params.get('view')).toBe('watching');

    asking.flush({ tickets: [], total: 0, page: 1, perPage: 20 });
    await expect(request).resolves.toEqual({ tickets: [], total: 0, page: 1, perPage: 20 });
  });

  it('improving a draft sends only the editor, text, and the last proposal when it exists', async () => {
    const request = tickets.improveWriting(
      'CS-2026-0001',
      'comment',
      'Hola Ana, ya funciona.',
      'Propuesta anterior',
    );
    const asking = http.expectOne({
      url: '/api/tickets/CS-2026-0001/writing/improve',
      method: 'POST',
    });
    expect(asking.request.body).toEqual({
      editor: 'comment',
      draft: 'Hola Ana, ya funciona.',
      previousSuggestion: 'Propuesta anterior',
    });
    asking.flush({ text: 'Hola, Ana. El servicio ya funciona.' });
    await expect(request).resolves.toEqual({ text: 'Hola, Ana. El servicio ya funciona.' });
  });

  it('each action goes to its route, and the status does not go through the `PATCH`', async () => {
    void tickets.assign('CS-2026-0001', 7);
    const assign = http.expectOne({ url: '/api/tickets/CS-2026-0001/assign', method: 'POST' });
    expect(assign.request.body).toEqual({ assigneeId: 7 });
    assign.flush({ ticket: TICKET });

    void tickets.moveState('CS-2026-0001', { state: 'in_progress' });
    const state = http.expectOne({ url: '/api/tickets/CS-2026-0001/state', method: 'POST' });
    expect(state.request.body).toEqual({ state: 'in_progress' });
    state.flush({ ticket: TICKET });

    // **Closing carries its comment** (decision 81): it is required, goes in the body and is what the
    // backend stores as a conversation comment.
    void tickets.moveState('CS-2026-0001', {
      state: 'closed',
      comment: 'Se resolvió por teléfono.',
    });
    const close = http.expectOne({ url: '/api/tickets/CS-2026-0001/state', method: 'POST' });
    expect(close.request.body).toEqual({
      state: 'closed',
      comment: 'Se resolvió por teléfono.',
    });
    close.flush({ ticket: TICKET });

    void tickets.escalate('CS-2026-0001', 'Probado y descartado.');
    const escalate = http.expectOne({ url: '/api/tickets/CS-2026-0001/escalate', method: 'POST' });
    expect(escalate.request.body).toEqual({ escalationReason: 'Probado y descartado.' });
    escalate.flush({ ticket: TICKET });

    void tickets.reopen('CS-2026-0001');
    http
      .expectOne({ url: '/api/tickets/CS-2026-0001/reopen', method: 'POST' })
      .flush({ ticket: TICKET });

    // Editing is a `PATCH`, and it only carries the subject or the description.
    void tickets.edit('CS-2026-0001', { subject: 'Otro asunto' });
    const edit = http.expectOne({ url: '/api/tickets/CS-2026-0001', method: 'PATCH' });
    expect(edit.request.body).toEqual({ subject: 'Otro asunto' });
    edit.flush({ ticket: TICKET });
  });

  it('comments go to their route, with their identifier', async () => {
    void tickets.comment('CS-2026-0001', 'Ya está arreglado.');
    const comment = http.expectOne({ url: '/api/tickets/CS-2026-0001/comments', method: 'POST' });
    expect(comment.request.body).toEqual({ body: 'Ya está arreglado.', visibility: 'public' });
    comment.flush({
      comment: { id: 3, body: 'Ya está arreglado.', edited: false, deleted: false, createdAt: '' },
    });

    void tickets.editComment('CS-2026-0001', 3, 'Corregido.');
    const edit = http.expectOne({ url: '/api/tickets/CS-2026-0001/comments/3', method: 'PATCH' });
    expect(edit.request.body).toEqual({ body: 'Corregido.' });
    edit.flush({
      comment: { id: 3, body: 'Corregido.', edited: true, deleted: false, createdAt: '' },
    });

    void tickets.comment('CS-2026-0001', 'Sólo para el equipo.', 'private');
    const privateValue = http.expectOne({
      url: '/api/tickets/CS-2026-0001/comments',
      method: 'POST',
    });
    expect(privateValue.request.body).toEqual({
      body: 'Sólo para el equipo.',
      visibility: 'private',
    });
    privateValue.flush({
      comment: {
        id: 4,
        body: 'Sólo para el equipo.',
        visibility: 'private',
        edited: false,
        deleted: false,
        createdAt: '',
      },
    });

    void tickets.removeComment('CS-2026-0001', 3);
    http
      .expectOne({ url: '/api/tickets/CS-2026-0001/comments/3', method: 'DELETE' })
      .flush({ status: 'ok' });
  });

  it('the create form sends the requester email when Support creates on behalf of someone else', async () => {
    const creation = tickets.create({
      subject: 'Llamada',
      description: 'Lo pide Ana por teléfono.',
      categoryId: 4,
      subcategoryId: 7,
      tags: ['red-wifi', 'licencia-office'],
      requesterEmail: 'ana@ejemplo.com',
    });

    const request = http.expectOne({ url: '/api/tickets', method: 'POST' });
    expect(request.request.body).toEqual({
      subject: 'Llamada',
      description: 'Lo pide Ana por teléfono.',
      categoryId: 4,
      subcategoryId: 7,
      tags: ['red-wifi', 'licencia-office'],
      requesterEmail: 'ana@ejemplo.com',
    });

    request.flush({ ticket: TICKET });
    await expect(creation).resolves.toEqual({ ticket: TICKET });
  });

  it('editing sends the category and tags through the same edit `PATCH`', async () => {
    // It is what the record uses to change classification: the same `PATCH` as the subject and
    // description, with `categoryId` and `tags` (docs/modules/tickets.md, section 5).
    void tickets.edit('CS-2026-0001', { categoryId: 2, subcategoryId: 5, tags: ['vpn'] });

    const request = http.expectOne({ url: '/api/tickets/CS-2026-0001', method: 'PATCH' });
    expect(request.request.body).toEqual({ categoryId: 2, subcategoryId: 5, tags: ['vpn'] });

    request.flush({ ticket: TICKET });
  });

  it('the catalog goes to its routes: list, create, rename, and status separately', async () => {
    // **Retiring goes through its own route** and not the `PATCH`: it is only the Administrator's business, and
    // mixing it with the name would let Support do it by accident (decision 64).
    const catalog = tickets.categories();
    http.expectOne({ url: '/api/tickets/categories', method: 'GET' }).flush({
      categories: [{ id: 1, name: 'General', active: true, tickets: 3, subcategories: [] }],
    });
    await expect(catalog).resolves.toEqual({
      categories: [{ id: 1, name: 'General', active: true, tickets: 3, subcategories: [] }],
    });

    void tickets.createCategory('Red');
    const create = http.expectOne({ url: '/api/tickets/categories', method: 'POST' });
    expect(create.request.body).toEqual({ name: 'Red', developmentOnly: false });
    create.flush({ category: { id: 2, name: 'Red', active: true, tickets: 0, subcategories: [] } });

    void tickets.renameCategory(2, 'Redes');
    const rename = http.expectOne({ url: '/api/tickets/categories/2', method: 'PATCH' });
    expect(rename.request.body).toEqual({ name: 'Redes' });
    rename.flush({
      category: { id: 2, name: 'Redes', active: true, tickets: 0, subcategories: [] },
    });

    void tickets.changeStateOfCategory(2, false);
    const state = http.expectOne({ url: '/api/tickets/categories/2/state', method: 'POST' });
    expect(state.request.body).toEqual({ active: false });
    state.flush({
      category: { id: 2, name: 'Redes', active: false, tickets: 0, subcategories: [] },
    });
  });

  it('subcategories go to their routes and hang from their category when created', async () => {
    void tickets.createSubcategory(2, 'Web');
    const create = http.expectOne({
      url: '/api/tickets/categories/2/subcategories',
      method: 'POST',
    });
    expect(create.request.body).toEqual({ name: 'Web' });
    create.flush({
      subcategory: { id: 7, categoryId: 2, name: 'Web', active: true, tickets: 0 },
    });

    void tickets.renameSubcategory(7, 'Aplicación web');
    const rename = http.expectOne({
      url: '/api/tickets/subcategories/7',
      method: 'PATCH',
    });
    expect(rename.request.body).toEqual({ name: 'Aplicación web' });
    rename.flush({
      subcategory: { id: 7, categoryId: 2, name: 'Aplicación web', active: true, tickets: 0 },
    });

    void tickets.changeStateOfSubcategory(7, false);
    const state = http.expectOne({
      url: '/api/tickets/subcategories/7/state',
      method: 'POST',
    });
    expect(state.request.body).toEqual({ active: false });
    state.flush({
      subcategory: { id: 7, categoryId: 2, name: 'Aplicación web', active: false, tickets: 0 },
    });
  });

  it('tags are requested for their category', async () => {
    const asking = tickets.categoryTags(7);

    const request = http.expectOne(
      (candidate) =>
        candidate.url === '/api/tickets/tags' &&
        candidate.method === 'GET' &&
        candidate.params.get('categoryId') === '7',
    );
    request.flush({ tags: [{ id: 3, tag: 'red-wifi', tickets: 4, categoryId: 7 }] });

    await expect(asking).resolves.toEqual({
      tags: [{ id: 3, tag: 'red-wifi', tickets: 4, categoryId: 7 }],
    });
  });

  it('assignees are provided by the tickets module, not the users module', async () => {
    // A frontend module only talks to its own API: if this call went to `/api/users`,
    // the list of assignees would belong to another module and the hard rule would be broken.
    const request = tickets.owners();

    const asking = http.expectOne({ url: '/api/tickets/assignees', method: 'GET' });
    asking.flush({ main: [], internal: [] });

    await expect(request).resolves.toEqual({ main: [], internal: [] });
  });


  it('signs a story of a Development ticket and downloads its signed PDF', async () => {
    const file = new File(['pkcs12'], 'firma.p12', { type: 'application/pkcs12' });

    const signing = tickets.signStory('DEV-2026-0001', 7, file, 'secreto');
    const upload = http.expectOne({
      url: '/api/tickets/DEV-2026-0001/stories/7/sign',
      method: 'POST',
    });
    expect(upload.request.body instanceof FormData).toBe(true);
    expect((upload.request.body as FormData).get('file')).toBeInstanceOf(File);
    expect((upload.request.body as FormData).get('password')).toBe('secreto');
    upload.flush({ story: { id: 7 } });
    await expect(signing).resolves.toEqual({ story: { id: 7 } });

    const download = tickets.storySignatureFile('DEV-2026-0001', 7, 12);
    const fileRequest = http.expectOne({
      url: '/api/tickets/DEV-2026-0001/stories/7/signatures/12/file',
      method: 'GET',
    });
    expect(fileRequest.request.responseType).toBe('blob');
    fileRequest.flush(new Blob(['signed']));
    await expect(download).resolves.toBeInstanceOf(Blob);

    const preview = tickets.storyPDF('DEV-2026-0001', 7);
    const previewRequest = http.expectOne({
      url: '/api/tickets/DEV-2026-0001/stories/7/pdf',
      method: 'GET',
    });
    expect(previewRequest.request.responseType).toBe('blob');
    previewRequest.flush(new Blob(['preview']));
    await expect(preview).resolves.toBeInstanceOf(Blob);
  });

  it('an attachment is uploaded with its comment, and downloaded as data', async () => {
    const file = new File(['un pdf'], 'prueba.pdf', { type: 'application/pdf' });

    void tickets.attach('CS-2026-0001', file, 3);
    const upload = http.expectOne({ url: '/api/tickets/CS-2026-0001/attachments', method: 'POST' });
    expect(upload.request.body instanceof FormData).toBe(true);
    expect((upload.request.body as FormData).get('commentId')).toBe('3');
    upload.flush({
      attachment: {
        id: 9,
        filename: 'prueba.pdf',
        contentType: 'application/pdf',
        size: 6,
        createdAt: '',
      },
    });

    // The download requests the file as data: the session header is required, and a link does not
    // carry it.
    const download = tickets.download('CS-2026-0001', 9);
    const bajando = http.expectOne({
      url: '/api/tickets/CS-2026-0001/attachments/9',
      method: 'GET',
    });
    expect(bajando.request.responseType).toBe('blob');
    bajando.flush(new Blob(['un pdf']));

    await expect(download).resolves.toBeInstanceOf(Blob);
  });
});
