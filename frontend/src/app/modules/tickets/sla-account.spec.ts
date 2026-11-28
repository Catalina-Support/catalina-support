import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { type ComponentFixture, TestBed } from '@angular/core/testing';

import { TranslationService } from '../../core/i18n/translation.service';
import { SlaAccount } from './sla-account';
import type { SLAStatus } from './tickets.service';

const BASE: SLAStatus = {
  totalSeconds: 4 * 3600,
  remainingSeconds: 3 * 3600,
  notice1Seconds: 2 * 3600,
  notice2Seconds: 3600,
  notice1Sent: false,
  notice2Sent: false,
  paused: false,
};

describe('SlaAccount', () => {
  let fixture: ComponentFixture<SlaAccount>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [SlaAccount],
      providers: [provideHttpClient(), provideHttpClientTesting()],
    }).compileComponents();
    TestBed.inject(TranslationService).change('es');
    fixture = TestBed.createComponent(SlaAccount);
  });

  afterEach(() => fixture.destroy());

  function montar(sla: SLAStatus): HTMLElement {
    fixture.componentRef.setInput('sla', sla);
    fixture.detectChanges();
    return fixture.nativeElement as HTMLElement;
  }

  it('shows the remaining time in green before the first notice', () => {
    const host = montar(BASE);
    expect(host.textContent).toContain('SLA restante');
    expect(host.querySelector('[role="status"]')?.className).toContain('border-exito');
  });

  it('turns yellow after the first notice', () => {
    const host = montar({ ...BASE, notice1Sent: true, remainingSeconds: 90 * 60 });
    expect(host.querySelector('[role="status"]')?.className).toContain('border-aviso');
  });

  it('turns orange after the second notice and red on expiry', () => {
    const segundo = montar({ ...BASE, notice2Sent: true, remainingSeconds: 30 * 60 });
    expect(segundo.querySelector('[role="status"]')?.className).toContain('border-orange-600');

    const expired = montar({ ...BASE, notice2Sent: true, remainingSeconds: -90 });
    expect(expired.textContent).toContain('SLA caducado hace');
    expect(expired.querySelector('[role="status"]')?.className).toContain('border-peligro');
  });

  it('shows the pause without running the clock', () => {
    const host = montar({ ...BASE, paused: true });
    expect(host.textContent).toContain('SLA en pausa');
    expect(host.textContent).toContain('SLA restante');
  });
});
