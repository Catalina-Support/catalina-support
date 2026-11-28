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
    fixture.componentRef.setInput('options', [
      { value: 'light', label: 'Claro', group: 'Temas' },
    ]);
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
});
