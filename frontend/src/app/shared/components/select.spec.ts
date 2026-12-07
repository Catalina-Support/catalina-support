import { TestBed } from '@angular/core/testing';

import { Select } from './select';

describe('Select', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({ imports: [Select] }).compileComponents();
  });

  it('uses 42 px across the app without enlarging the typography', () => {
    const fixture = TestBed.createComponent(Select);
    fixture.componentRef.setInput('identificador', 'tema');
    fixture.componentRef.setInput('label', 'Tema');
    fixture.componentRef.setInput('options', [{ value: 'light', label: 'Claro', group: 'Temas' }]);
    fixture.componentRef.setInput('value', 'light');
    fixture.detectChanges();

    const selector = (fixture.nativeElement as HTMLElement).querySelector('select');
    expect(selector?.classList.contains('h-[42px]')).toBe(true);
    expect(selector?.classList.contains('px-3')).toBe(true);
    expect(selector?.classList.contains('py-2')).toBe(true);
    expect(selector?.classList.contains('text-sm')).toBe(true);
    expect(selector?.classList.contains('min-h-12')).toBe(false);
    expect(selector?.classList.contains('min-h-[52px]')).toBe(false);
    expect(selector?.classList.contains('min-h-11')).toBe(false);
    expect(selector?.classList.contains('min-h-9')).toBe(false);
  });

  it('keeps the chosen option as a draft until Seleccionar, and Cancel discards it', async () => {
    const originalShowModal = HTMLDialogElement.prototype.showModal;
    HTMLDialogElement.prototype.showModal = function () {
      this.setAttribute('open', '');
    };
    try {
      const fixture = TestBed.createComponent(Select);
      fixture.componentRef.setInput('identificador', 'categoria');
      fixture.componentRef.setInput('label', 'Categoría');
      fixture.componentRef.setInput('options', [
        { value: 'a', label: 'Uno', group: 'Categorías' },
        { value: 'b', label: 'Dos', group: 'Categorías' },
        { value: 'c', label: 'Tres', group: 'Categorías' },
        { value: 'd', label: 'Cuatro', group: 'Categorías' },
        { value: 'e', label: 'Cinco', group: 'Categorías' },
      ]);
      fixture.componentRef.setInput('value', 'a');
      fixture.detectChanges();

      expect((fixture.nativeElement as HTMLElement).querySelector('select')).toBeNull();
      (fixture.nativeElement as HTMLElement).querySelector('button')?.click();
      fixture.detectChanges();

      const dialog = (fixture.nativeElement as HTMLElement).querySelector('dialog');
      expect(dialog?.open).toBe(true);

      const options = Array.from(
        dialog?.querySelectorAll<HTMLButtonElement>('[role="option"]') ?? [],
      );
      options.find((option) => option.textContent?.includes('Dos'))?.click();
      fixture.detectChanges();

      expect(fixture.componentInstance.value()).toBe('a');

      const cancel = Array.from(dialog?.querySelectorAll<HTMLButtonElement>('button') ?? []).find(
        (button) => ['Cancelar', 'Cancel'].includes(button.textContent?.trim() ?? ''),
      );
      cancel?.click();
      fixture.detectChanges();

      expect(fixture.componentInstance.value()).toBe('a');
      expect((fixture.nativeElement as HTMLElement).querySelector('dialog')).toBeNull();
    } finally {
      HTMLDialogElement.prototype.showModal = originalShowModal;
    }
  });
});
