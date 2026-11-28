import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { type ComponentFixture, TestBed } from '@angular/core/testing';

import { TranslationService } from '../../core/i18n/translation.service';
import { ImproveWriting } from './improve-writing';

describe('ImproveWriting', () => {
  let fixture: ComponentFixture<ImproveWriting>;
  let http: HttpTestingController;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ImproveWriting],
      providers: [provideHttpClient(), provideHttpClientTesting()],
    }).compileComponents();

    TestBed.inject(TranslationService).change('es');
    http = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(ImproveWriting);
    fixture.componentRef.setInput('number', 'CS-2026-0001');
    fixture.componentRef.setInput('editor', 'comment');
    fixture.componentRef.setInput('draft', 'hola necesito datos');
    fixture.detectChanges();
  });

  afterEach(() => http.verify());

  function button(text: string): HTMLButtonElement {
    const encontrado = [
      ...(fixture.nativeElement as HTMLElement).querySelectorAll<HTMLButtonElement>('button'),
    ].find((candidato) => candidato.textContent?.trim() === text);
    expect(encontrado).toBeTruthy();
    return encontrado!;
  }

  it('generates without a modal or tone and applies the proposal only when confirmed', async () => {
    let applied = '';
    fixture.componentInstance.applied.subscribe((text) => (applied = text));

    button('Mejorar con IA').click();
    const request = http.expectOne('/api/tickets/CS-2026-0001/writing/improve');
    expect(request.request.body).toEqual({ editor: 'comment', draft: 'hola necesito datos' });
    request.flush({ text: 'Hola, ¿podría compartir los datos necesarios?' });

    await fixture.whenStable();
    fixture.detectChanges();
    const host = fixture.nativeElement as HTMLElement;
    expect(host.querySelector('dialog')).toBeNull();
    expect(host.querySelector('[role="region"]')?.textContent).toContain(
      'Hola, ¿podría compartir los datos necesarios?',
    );
    expect(applied).toBe('');

    button('Usar propuesta').click();
    fixture.detectChanges();
    expect(applied).toBe('Hola, ¿podría compartir los datos necesarios?');
    expect(host.querySelector('[role="region"]')).toBeNull();
  });

  it('marks the proposal as stale and regenerates from the current draft, avoiding the last one', async () => {
    button('Mejorar con IA').click();
    http.expectOne('/api/tickets/CS-2026-0001/writing/improve').flush({
      text: 'Primera propuesta',
    });
    await fixture.whenStable();
    fixture.detectChanges();

    fixture.componentRef.setInput('draft', 'borrador actualizado');
    fixture.detectChanges();
    expect(button('Usar propuesta').disabled).toBe(true);
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('El borrador cambió');

    button('Generar otra propuesta').click();
    const regeneracion = http.expectOne('/api/tickets/CS-2026-0001/writing/improve');
    expect(regeneracion.request.body).toEqual({
      editor: 'comment',
      draft: 'borrador actualizado',
      previousSuggestion: 'Primera propuesta',
    });
    regeneracion.flush({ text: 'Propuesta diferente' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('Propuesta diferente');
    expect(button('Usar propuesta').disabled).toBe(false);
  });

  it('discards the proposal or reports the error outside the panel', async () => {
    let error = '';
    fixture.componentInstance.failed.subscribe((text) => (error = text));

    button('Mejorar con IA').click();
    http.expectOne('/api/tickets/CS-2026-0001/writing/improve').flush({
      text: 'Una propuesta',
    });
    await fixture.whenStable();
    fixture.detectChanges();
    button('Conservar original').click();
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).querySelector('[role="region"]')).toBeNull();

    button('Mejorar con IA').click();
    http.expectOne('/api/tickets/CS-2026-0001/writing/improve').flush(
      { error: 'tickets.writing.unavailable' },
      { status: 503, statusText: 'Unavailable' },
    );
    await fixture.whenStable();
    fixture.detectChanges();
    expect(error).toContain('motor de IA no está disponible');
    expect((fixture.nativeElement as HTMLElement).querySelector('[role="region"]')).toBeNull();
  });

});
