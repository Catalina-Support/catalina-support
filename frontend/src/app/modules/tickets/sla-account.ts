import { Component, OnDestroy, OnInit, computed, effect, inject, input, signal } from '@angular/core';

import { TranslationService } from '../../core/i18n/translation.service';
import { Icon } from '../../shared/components/icon';
import { colorOfSla, formatSlaTime, iconOfSla, stateOfSla } from './sla-clock';
import { type SLAStatus } from './tickets.service';

@Component({
  selector: 'app-sla-account',
  imports: [Icon],
  template: `
    <div
      class="inline-flex w-fit flex-wrap items-center gap-x-2 gap-y-1 rounded-md border px-2.5 py-1.5 text-sm"
      [class]="classValue()"
      role="status"
      aria-live="polite"
    >
      <span class="inline-flex items-center gap-1 font-medium">
        @if (icon(); as iconName) {
          <app-icon
            role="img"
            size="small"
            [name]="iconName"
            class="h-4 w-4 shrink-0"
            [attr.title]="iconName === 'completed' ? t().tickets.slaFinalizado : t().tickets.slaEnPausa"
            [attr.aria-label]="iconName === 'completed' ? t().tickets.slaFinalizado : t().tickets.slaEnPausa"
          />
        }
        {{ text() }}
      </span>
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
    const state = stateOfSla(this.sla(), this.remaining());
    const border =
      state === 'expired'
        ? 'border-peligro bg-peligro/10'
        : state === 'notice2'
          ? 'border-orange-600 bg-orange-600/10'
          : state === 'notice1'
            ? 'border-aviso bg-aviso/10'
            : 'border-exito bg-exito/10';
    return `${border} ${colorOfSla(state)}`;
  });

  protected readonly text = computed(() => formatSlaTime(this.remaining()));

  protected readonly icon = computed(() => iconOfSla(this.sla()));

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
