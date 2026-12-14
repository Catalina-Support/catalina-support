import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { KanbanService } from './kanban.service';

describe('KanbanService', () => {
  let service: KanbanService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    service = TestBed.inject(KanbanService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('sends the board filters as query parameters', async () => {
    const request = service.board({ type: 'internal', mine: true, priority: 'high', q: 'red' });
    const call = http.expectOne((candidate) => candidate.url === '/api/kanban/board');
    expect(call.request.params.get('type')).toBe('internal');
    expect(call.request.params.get('mine')).toBe('1');
    expect(call.request.params.get('priority')).toBe('high');
    expect(call.request.params.get('q')).toBe('red');
    call.flush({ columns: [], limit: 25, generatedAt: '2026-12-12T15:00:00Z' });
    await expect(request).resolves.toMatchObject({ limit: 25 });
  });

  it('loads a closed page with the same filters and offset', async () => {
    const request = service.closed({ type: 'development', mine: false, priority: 'low', q: 'old' }, 25, 25);
    const call = http.expectOne((candidate) => candidate.url === '/api/kanban/closed');
    expect(call.request.params.get('offset')).toBe('25');
    expect(call.request.params.get('limit')).toBe('25');
    expect(call.request.params.get('type')).toBe('development');
    expect(call.request.params.get('priority')).toBe('low');
    expect(call.request.params.get('q')).toBe('old');
    call.flush({ cards: [], total: 60, offset: 25, limit: 25, hasMore: true });
    await expect(request).resolves.toMatchObject({ total: 60, hasMore: true });
  });

  it('uses the kanban endpoints for move, reopen and assign', async () => {
    const move = service.move('DEV-1', { to: 'waiting', comment: '', resolution: '', reopen: false });
    const moveCall = http.expectOne('/api/kanban/DEV-1/move');
    expect(moveCall.request.method).toBe('POST');
    expect(moveCall.request.body).toEqual({ to: 'waiting', comment: '', resolution: '', reopen: false });
    moveCall.flush({ card: { number: 'DEV-1' } });
    await expect(move).resolves.toMatchObject({ number: 'DEV-1' });

    const reopen = service.reopen('DEV-1');
    const reopenCall = http.expectOne('/api/kanban/DEV-1/reopen');
    expect(reopenCall.request.method).toBe('POST');
    reopenCall.flush({ card: { number: 'DEV-1' } });
    await expect(reopen).resolves.toMatchObject({ number: 'DEV-1' });

    const assign = service.assign('DEV-1', 4);
    const assignCall = http.expectOne('/api/kanban/DEV-1/assign');
    expect(assignCall.request.body).toEqual({ assigneeId: 4 });
    assignCall.flush({ card: { number: 'DEV-1' } });
    await expect(assign).resolves.toMatchObject({ number: 'DEV-1' });
  });

  it('reads the assignees from the kanban endpoint', async () => {
    const request = service.assignees();
    const call = http.expectOne('/api/kanban/assignees');
    call.flush({ assignees: [{ id: 4, name: 'Ada', lastName: 'Lovelace' }] });
    await expect(request).resolves.toEqual([{ id: 4, name: 'Ada', lastName: 'Lovelace' }]);
  });
});
