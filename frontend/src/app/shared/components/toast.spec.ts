import { TestBed } from '@angular/core/testing';

import { Toast, ToastService } from './toast';

describe('ToastService', () => {
  it('shows the most recent result and closes it', () => {
    const service = TestBed.inject(ToastService);

    service.show({ variant: 'exito', text: 'Primero' });
    expect(service.message()?.text).toBe('Primero');

    service.show({ variant: 'error', text: 'Segundo' });
    expect(service.message()).toEqual({ variant: 'error', text: 'Segundo' });

    service.close();
    expect(service.message()).toBeNull();
  });
});

describe('Toast', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({ imports: [Toast] }).compileComponents();
  });

  afterEach(() => vi.useRealTimers());

  function montar(variant: 'informacion' | 'exito' | 'error' | 'atencion') {
    const fixture = TestBed.createComponent(Toast);
    fixture.componentRef.setInput('message', { variant, text: 'Resultado de la acción' });
    fixture.componentRef.setInput('labelClose', 'Cerrar');
    fixture.detectChanges();
    return fixture;
  }

  it('announces the result, allows closing it, and stays fixed in the window', () => {
    const fixture = montar('error');
    const closed = vi.fn();
    fixture.componentInstance.closed.subscribe(closed);

    const host = fixture.nativeElement as HTMLElement;
    expect(host.classList.contains('fixed')).toBe(true);
    expect(host.querySelector('[role="alert"]')?.textContent).toContain('Resultado de la acción');

    const button = host.querySelector('button[aria-label="Cerrar"]') as HTMLButtonElement;
    button.click();
    expect(closed).toHaveBeenCalledOnce();
  });

  it('removes all shapes after ten seconds', async () => {
    vi.useFakeTimers();
    for (const variant of ['exito', 'informacion', 'error', 'atencion'] as const) {
      const fixture = montar(variant);
      const closed = vi.fn();
      fixture.componentInstance.closed.subscribe(closed);

      await vi.advanceTimersByTimeAsync(9_999);
      expect(closed).not.toHaveBeenCalled();
      await vi.advanceTimersByTimeAsync(1);
      expect(closed).toHaveBeenCalledOnce();
      fixture.destroy();
    }
  });

  it('restarts the timer when a result replaces the previous one', async () => {
    vi.useFakeTimers();
    const fixture = montar('exito');
    const closed = vi.fn();
    fixture.componentInstance.closed.subscribe(closed);

    await vi.advanceTimersByTimeAsync(8_000);
    fixture.componentRef.setInput('message', { variant: 'exito', text: 'Resultado nuevo' });
    fixture.detectChanges();
    await vi.advanceTimersByTimeAsync(8_000);
    expect(closed).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(2_000);
    expect(closed).toHaveBeenCalledOnce();
  });
});
