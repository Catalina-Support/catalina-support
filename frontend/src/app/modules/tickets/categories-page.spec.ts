import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { type WritableSignal, signal } from '@angular/core';

import { TranslationService } from '../../core/i18n/translation.service';
import { ToastService } from '../../shared/components/toast';
import { SessionService } from '../../core/services/session.service';
import { CategoriesPage } from './categories-page';

/**
 * **Categories and subcategories**: the classification catalog. Here it is tested what the screen
 * sends and what it shows —that Support does not see what only the Administrator can do, and that
 * creating and retiring a subcategory work—. Appearance, in a browser, is covered by Playwright.
 */
const CATEGORIES = {
  categories: [
    {
      id: 1,
      name: 'Red',
      active: true,
      developmentOnly: true,
      tickets: 3,
      subcategories: [
        { id: 5, categoryId: 1, name: 'Wi-Fi', active: true, tickets: 2 },
      ],
    },
    { id: 2, name: 'Software', active: false, tickets: 0, subcategories: [] },
  ],
};

const GLOBAL_TAGS = {
  tags: [{ id: 7, tag: 'mejora', tickets: 2, developmentOnly: false }],
};

const CATEGORY_TAGS = {
  tags: [{ id: 8, tag: 'revision', tickets: 1, developmentOnly: true, categoryId: 1 }],
};

/**
 * jsdom does not bring the native `<dialog>` that `app-dialog` uses. Here it is only needed that opening and closing do not
 * crash: what is tested is what the screen sends, not how the browser paints it.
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

describe('CategoriesPage', () => {
  let http: HttpTestingController;
  let isAdministrator: WritableSignal<boolean>;

  beforeEach(async () => {
    localStorage.clear();
    isAdministrator = signal(false);

    await TestBed.configureTestingModule({
      imports: [CategoriesPage],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        // The session is replaced by the only thing the screen looks at: the role of whoever signs in.
        { provide: SessionService, useValue: { isAdministrator } },
      ],
    }).compileComponents();

    // The screen is tested in Spanish, which is the language it is read in in the document.
    TestBed.inject(TranslationService).change('es');
    TestBed.inject(ToastService).close();
    http = TestBed.inject(HttpTestingController);
  });

  /** Lets the service promises run: the test backend answers immediately. */
  function esperar(): Promise<void> {
    return new Promise((resolve) => setTimeout(resolve));
  }

  afterEach(() => {
    http.verify();
    localStorage.clear();
  });

  /** Mounts the screen and answers the first thing it requests: the catalog and the tags. */
  async function montar(): Promise<ComponentFixture<CategoriesPage>> {
    const fixture = TestBed.createComponent(CategoriesPage);
    fixture.detectChanges();

    http.expectOne('/api/tickets/categories').flush(CATEGORIES);
    // **The whole catalog** (`all=1`): here they are maintained, and a newly created tag that carries
    // no ticket has to be seen (decision 68-quinquies). Without the full listing, the limit of ten left it
    // out.
    http.expectOne('/api/tickets/tags?all=1').flush(GLOBAL_TAGS);
    // The tags of the development category, nested under it.
    await esperar();
    http.expectOne('/api/tickets/tags?all=1&categoryId=1').flush(CATEGORY_TAGS);
    await esperar();
    fixture.detectChanges();

    return fixture;
  }

  /** The buttons inside the rows of the two lists. */
  function buttonsOfTheRows(host: HTMLElement, text: string): HTMLButtonElement[] {
    return [...host.querySelectorAll('li button')].filter(
      (button) => button.textContent?.trim() === text,
    ) as HTMLButtonElement[];
  }

  /** The list row where that text is read (the category or the tag). */
  function rowWith(host: HTMLElement, text: string): HTMLLIElement {
    const row = [...host.querySelectorAll('li')].find((candidate) =>
      candidate.textContent?.includes(text),
    );
    if (!row) {
      throw new Error(`No hay ninguna fila con «${text}»`);
    }
    return row;
  }

  /** Presses a button in that row by its text. */
  function clickInTheRow(host: HTMLElement, row: string, text: string): void {
    const button = [...rowWith(host, row).querySelectorAll('button')].find(
      (candidato) => candidato.textContent?.trim() === text,
    );
    if (!button) {
      throw new Error(`No hay ningún botón «${text}» en la fila «${row}»`);
    }
    button.click();
  }

  /** Opens the overflow menu of a row and presses one of its options. */
  function clickInTheMenuOfTheRow(
    fixture: { detectChanges(): void },
    host: HTMLElement,
    row: string,
    text: string,
  ): void {
    const trigger = rowWith(host, row).querySelector('app-action-menu button') as
      | HTMLButtonElement
      | null;
    if (!trigger) {
      throw new Error(`No hay ningún menú en la fila «${row}»`);
    }
    trigger.click();
    fixture.detectChanges();
    const item = [...rowWith(host, row).querySelectorAll('[role="menuitem"]')].find(
      (candidate) => candidate.textContent?.trim() === text,
    ) as HTMLButtonElement | undefined;
    if (!item) {
      throw new Error(`No hay ningún elemento «${text}» en el menú de la fila «${row}»`);
    }
    item.click();
  }

  /** Presses a button by its text, across the whole screen. */
  function click(host: HTMLElement, text: string): void {
    const button = [...host.querySelectorAll('button')].find(
      (candidato) => candidato.textContent?.trim() === text,
    ) as HTMLButtonElement | undefined;
    if (!button) {
      throw new Error(`No hay ningún botón «${text}»`);
    }
    button.click();
  }

  /** The dialog where a field lives, so as not to confuse it with the other half's. */
  function dialogOfField(host: HTMLElement, identificador: string): HTMLDialogElement {
    return host.querySelector(`#${identificador}`)!.closest('dialog') as HTMLDialogElement;
  }

  it('shows the categories with their description and ticket count', async () => {
    const fixture = await montar();
    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';

    expect(text).toContain('Categorías');
    expect(text).toContain('Etiquetas globales');
    expect(text).toContain('Etiquetas de la categoría');
    expect(text).toContain('Con esto se clasifica cada ticket');
    expect(text).toContain('3 tickets');
    // The subcategory is read inside its category, with its count.
    expect(text).toContain('Wi-Fi');
    expect(text).toContain('2 tickets');
  });

  it('creates a subcategory inside its category and sends the name', async () => {
    isAdministrator.set(true);
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;

    click(host, 'Nueva subcategoría');
    fixture.detectChanges();

    expect(host.textContent).toContain('Red');
    const field = host.querySelector<HTMLInputElement>('#nueva-subcategoria')!;
    field.value = 'VPN';
    field.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    dialogOfField(host, 'nueva-subcategoria')
      .querySelector('form')!
      .dispatchEvent(new Event('submit', { cancelable: true }));

    const request = http.expectOne('/api/tickets/categories/1/subcategories');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ name: 'VPN' });
    request.flush({
      subcategory: { id: 6, categoryId: 1, name: 'VPN', active: true, tickets: 0 },
    });

    await esperar();
    http.expectOne('/api/tickets/categories').flush(CATEGORIES);
    http.expectOne('/api/tickets/tags?all=1').flush(GLOBAL_TAGS);
    await esperar();
    http.expectOne('/api/tickets/tags?all=1&categoryId=1').flush(CATEGORY_TAGS);
    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe('Subcategoría creada.');
  });

  it('removes and restores a subcategory from its row', async () => {
    isAdministrator.set(true);
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;

    // The inner row of the subcategory, not the row of the category that contains it.
    const row = [...host.querySelectorAll('li')]
      .filter((candidate) => candidate.textContent?.includes('Wi-Fi'))
      .at(-1)!;
    (row.querySelector('app-action-menu button') as HTMLButtonElement).click();
    fixture.detectChanges();
    const remove = [...row.querySelectorAll('[role="menuitem"]')].find(
      (button) => button.textContent?.trim() === 'Retirar',
    ) as HTMLButtonElement;
    remove.click();
    fixture.detectChanges();

    // **Retiring asks first**: nothing has been sent yet.
    const dialog = [...host.querySelectorAll('dialog')].find((candidate) =>
      candidate.textContent?.includes('¿Retirar «Wi-Fi»?'),
    )!;
    expect(dialog).toBeTruthy();
    http.expectNone('/api/tickets/subcategories/5/state');

    const confirm = [...dialog.querySelectorAll('button')].find(
      (button) => button.textContent?.trim() === 'Retirar',
    )!;
    confirm.click();

    const request = http.expectOne('/api/tickets/subcategories/5/state');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ active: false });
    request.flush({
      subcategory: { id: 5, categoryId: 1, name: 'Wi-Fi', active: false, tickets: 2 },
    });

    await esperar();
    http.expectOne('/api/tickets/categories').flush(CATEGORIES);
    http.expectOne('/api/tickets/tags?all=1').flush(GLOBAL_TAGS);
    await esperar();
    http.expectOne('/api/tickets/tags?all=1&categoryId=1').flush(CATEGORY_TAGS);
    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toContain('Subcategoría retirada.');
  });

  it('Support is not shown the remove action; the Administrator is', async () => {
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;

    // The interface does not offer what cannot be done: Support creates and renames, but does not retire.
    expect(buttonsOfTheRows(host, 'Retirar').length).toBe(0);

    isAdministrator.set(true);
    fixture.detectChanges();

    // The two categories, the subcategory and the two tags, each with its overflow menu.
    expect(buttonsOfTheRows(host, '⋯').length).toBe(5);
  });

  it('creates a global tag and sends it to the backend', async () => {
    isAdministrator.set(true);
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;

    const section = [...host.querySelectorAll('section')].find((candidate) =>
      candidate.textContent?.includes('Etiquetas globales'),
    )!;
    const open = [...section.querySelectorAll('button')].find(
      (button) => button.textContent?.trim() === 'Nueva etiqueta',
    )!;
    open.click();
    fixture.detectChanges();

    const field = host.querySelector<HTMLInputElement>('#nueva-etiqueta')!;
    field.value = 'prioridad';
    field.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    const dialog = field.closest('dialog')!;
    const create = [...dialog.querySelectorAll('button')].find(
      (button) => button.textContent?.trim() === 'Crear',
    )!;
    create.click();

    const request = http.expectOne('/api/tickets/tags');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ tag: 'prioridad', developmentOnly: false });
    request.flush({ tag: { id: 9, tag: 'prioridad', tickets: 0, developmentOnly: false } });

    await esperar();
    http.expectOne('/api/tickets/categories').flush(CATEGORIES);
    http.expectOne('/api/tickets/tags?all=1').flush(GLOBAL_TAGS);
    await esperar();
    http.expectOne('/api/tickets/tags?all=1&categoryId=1').flush(CATEGORY_TAGS);
    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe('Etiqueta creada.');
  });

  it('creates a tag inside its development category', async () => {
    isAdministrator.set(true);
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;

    const row = [...host.querySelectorAll('li')].find(
      (candidate) =>
        candidate.textContent?.includes('Red') && candidate.textContent.includes('Wi-Fi'),
    )!;
    const section = [...row.querySelectorAll('section')].find((candidate) =>
      candidate.textContent?.includes('Etiquetas de la categoría'),
    )!;
    const open = [...section.querySelectorAll('button')].find(
      (button) => button.textContent?.trim() === 'Nueva etiqueta',
    )!;
    open.click();
    fixture.detectChanges();

    const field = host.querySelector<HTMLInputElement>('#nueva-etiqueta')!;
    field.value = 'seguimiento';
    field.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    const dialog = field.closest('dialog')!;
    const create = [...dialog.querySelectorAll('button')].find(
      (button) => button.textContent?.trim() === 'Crear',
    )!;
    create.click();

    const request = http.expectOne('/api/tickets/tags');
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({
      tag: 'seguimiento',
      developmentOnly: false,
      categoryId: 1,
    });
    request.flush({
      tag: { id: 10, tag: 'seguimiento', tickets: 0, developmentOnly: false, categoryId: 1 },
    });

    await esperar();
    http.expectOne('/api/tickets/categories').flush(CATEGORIES);
    http.expectOne('/api/tickets/tags?all=1').flush(GLOBAL_TAGS);
    await esperar();
    http.expectOne('/api/tickets/tags?all=1&categoryId=1').flush(CATEGORY_TAGS);
    await esperar();
    fixture.detectChanges();
  });

  it('closing the tag dialog creates nothing', async () => {
    isAdministrator.set(true);
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;

    const section = [...host.querySelectorAll('section')].find((candidate) =>
      candidate.textContent?.includes('Etiquetas globales'),
    )!;
    const open = [...section.querySelectorAll('button')].find(
      (button) => button.textContent?.trim() === 'Nueva etiqueta',
    )!;
    open.click();
    fixture.detectChanges();

    const dialog = host.querySelector<HTMLDialogElement>('#nueva-etiqueta')!.closest('dialog')!;
    const cancel = [...dialog.querySelectorAll('button')].find(
      (button) => button.textContent?.trim() === 'Cancelar',
    )!;
    cancel.click();
    fixture.detectChanges();

    expect(dialog.open).toBe(false);
    http.expectNone('/api/tickets/tags');
  });

  it('retiring a tag asks first, says how many tickets it affects and can be cancelled', async () => {
    isAdministrator.set(true);
    const fixture = await montar();
    const host = fixture.nativeElement as HTMLElement;

    clickInTheMenuOfTheRow(fixture, host, 'mejora', 'Retirar');
    fixture.detectChanges();

    const dialog = [...host.querySelectorAll('dialog')].find((candidate) =>
      candidate.textContent?.includes('¿Retirar «mejora»?'),
    )!;
    expect(dialog.textContent).toContain('Se quitará de todos los tickets que la llevan (2).');

    const cancel = [...dialog.querySelectorAll('button')].find(
      (button) => button.textContent?.trim() === 'Cancelar',
    )!;
    cancel.click();
    fixture.detectChanges();
    http.expectNone('/api/tickets/tags/7');

    clickInTheMenuOfTheRow(fixture, host, 'mejora', 'Retirar');
    fixture.detectChanges();
    const dialogAgain = [...host.querySelectorAll('dialog')].find((candidate) =>
      candidate.textContent?.includes('¿Retirar «mejora»?'),
    )!;
    const confirm = [...dialogAgain.querySelectorAll('button')].find(
      (button) => button.textContent?.trim() === 'Retirar',
    )!;
    confirm.click();

    const request = http.expectOne('/api/tickets/tags/7');
    expect(request.request.method).toBe('DELETE');
    request.flush({ status: 'ok' });

    await esperar();
    http.expectOne('/api/tickets/categories').flush(CATEGORIES);
    http.expectOne('/api/tickets/tags?all=1').flush(GLOBAL_TAGS);
    await esperar();
    http.expectOne('/api/tickets/tags?all=1&categoryId=1').flush(CATEGORY_TAGS);
    await esperar();
    fixture.detectChanges();

    expect(TestBed.inject(ToastService).message()?.text).toBe('Etiqueta retirada.');
  });

});
