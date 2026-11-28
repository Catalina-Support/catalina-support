import { Component, OnDestroy, OnInit, computed, effect, inject, input, signal } from '@angular/core';

import { TranslationService } from '../../core/i18n/translation.service';
import { type SLAStatus } from './tickets.service';

@Component({
  selector: 'app-sla-account',
  template: `
    <div
      class="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-md border px-3 py-2 text-sm"
      [class]="classValue()"
      role="status"
      aria-live="polite"
    >
      <span class="font-medium">{{ text() }}</span>
      @if (sla().paused) {
        <span class="text-xs">{{ t().tickets.slaEnPausa }}</span>
      }
    </div>
  `,
})
export class SlaAccount implements OnInit, OnDestroy {
  readonly sla = input.required<SLAStatus>();

  private readonly texts = inject(TranslationService);
  private readonly remaining = signal(0);
  private base = 0;
  private momentBase = 0;
  private timer: ReturnType<typeof setInterval> | null = null;

  constructor() {
    effect(() => {
      const sla = this.sla();
      this.base = sla.remainingSeconds;
      this.momentBase = Date.now();
      this.remaining.set(sla.remainingSeconds);
      this.ensureTimer();
    });
  }

  ngOnInit(): void {
    this.ensureTimer();
  }

  ngOnDestroy(): void {
    if (this.timer !== null) clearInterval(this.timer);
  }

  protected t() {
    return this.texts.texts();
  }

  protected readonly classValue = computed(() => {
    if (this.remaining() < 0) return 'border-peligro bg-peligro/10 text-peligro';
    if (this.sla().notice2Sent || this.remaining() <= this.sla().notice2Seconds) {
      return 'border-orange-600 bg-orange-600/10 text-orange-600';
    }
    if (this.sla().notice1Sent || this.remaining() <= this.sla().notice1Seconds) {
      return 'border-aviso bg-aviso/10 text-aviso';
    }
    return 'border-exito bg-exito/10 text-exito';
  });

  protected readonly text = computed(() => {
    const seconds = this.remaining();
    if (this.sla().paused) {
      return `${this.t().tickets.slaRestante}: ${this.format(Math.max(0, seconds))}`;
    }
    if (seconds < 0) {
      return `${this.t().tickets.slaCaducadoHace}: ${this.format(Math.abs(seconds))}`;
    }
    return `${this.t().tickets.slaRestante}: ${this.format(seconds)}`;
  });

  private format(seconds: number): string {
    const days = Math.floor(seconds / 86400);
    const hours = Math.floor((seconds % 86400) / 3600);
    const minutes = Math.floor((seconds % 3600) / 60);
    const rest = seconds % 60;
    const clock = `${String(hours).padStart(2, '0')}:${String(minutes).padStart(2, '0')}:${String(rest).padStart(2, '0')}`;
    return days > 0 ? `${days}d ${clock}` : clock;
  }

  private ensureTimer(): void {
    if (this.timer !== null || this.sla().paused) return;
    this.timer = setInterval(() => {
      if (this.sla().paused) {
        this.remaining.set(this.base);
        return;
      }
      this.remaining.set(this.base - Math.floor((Date.now() - this.momentBase) / 1000));
    }, 1000);
  }
}
