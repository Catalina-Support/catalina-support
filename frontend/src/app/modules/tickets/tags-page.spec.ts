import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { type ComponentFixture, TestBed } from '@angular/core/testing';

import { TranslationService } from '../../core/i18n/translation.service';
import { TagsPage } from './tags-page';

const GLOBAL = {
  tags: [
    { id: 1, tag: 'mejora', tickets: 2, developmentOnly: false },
    { id: 2, tag: 'interna', tickets: 0, developmentOnly: true },
  ],
};

const CATEGORIES = {
  categories: [
    {
      id: 1,
      name: 'Portal',
      active: true,
      tickets: 0,
      developmentOnly: true,
      subcategories: [],
    },
  ],
};

describe('TagsPage', () => {
  let http: HttpTestingController;

  beforeEach(async () => {
    localStorage.clear();

    await TestBed.configureTestingModule({
      imports: [TagsPage],
      providers: [provideHttpClient(), provideHttpClientTesting()],
    }).compileComponents();

    TestBed.inject(TranslationService).change('es');
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    http.verify();
    localStorage.clear();
  });

  function esperar(): Promise<void> {
    return new Promise((resolve) => setTimeout(resolve));
  }

  async function montar(): Promise<ComponentFixture<TagsPage>> {
    const fixture = TestBed.createComponent(TagsPage);
    fixture.detectChanges();

    http.expectOne('/api/tickets/tags?all=1').flush(GLOBAL);
    http.expectOne('/api/tickets/categories').flush(CATEGORIES);
    await esperar();
    fixture.detectChanges();

    return fixture;
  }

  it('shows the global tags and the development categories', async () => {
    const fixture = await montar();
    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';

    expect(text).toContain('Etiquetas globales');
    expect(text).toContain('Etiquetas por categoría');
    expect(text).toContain('mejora');
    expect(text).toContain('interna');
    expect(text).toContain('Es de desarrollo');
  });

  it('creates a global tag and sends its development mark', async () => {
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;

    const field = host.querySelector<HTMLInputElement>('#nueva-etiqueta-global')!;
    field.value = 'prioridad';
    field.dispatchEvent(new Event('input'));

    const check = host.querySelector<HTMLInputElement>('input[type="checkbox"]')!;
    check.checked = true;
    check.dispatchEvent(new Event('change'));
    fixture.detectChanges();

    const create = [...host.querySelectorAll('button')].find(
      (button) => button.textContent?.trim() === 'Crear',
    )!;
    create.click();

    const request = http.expectOne('/api/tickets/tags');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ tag: 'prioridad', developmentOnly: true });
    request.flush({ tag: { id: 3, tag: 'prioridad', tickets: 0, developmentOnly: true } });

    await esperar();
    http.expectOne('/api/tickets/tags?all=1').flush(GLOBAL);
    http.expectOne('/api/tickets/categories').flush(CATEGORIES);
    await esperar();
    fixture.detectChanges();
  });
});
