import type { SLAStatus } from './tickets.service';

export type StateOfSla = 'on_track' | 'notice1' | 'notice2' | 'expired';
export type IconOfSla = 'pausa' | 'completed' | null;

/** The status icon: paused while waiting, completed when resolved or closed. */
export function iconOfSla(sla: SLAStatus): IconOfSla {
  if (sla.finalized === true || sla.pausedReason === 'resolved' || sla.pausedReason === 'closed') {
    return 'completed';
  }
  return sla.paused ? 'pausa' : null;
}

/** Which colour band the active SLA clock belongs to, based only on time. */
export function stateOfSla(sla: SLAStatus, remainingSeconds: number): StateOfSla {
  if (remainingSeconds <= 0) return 'expired';
  if (remainingSeconds <= sla.notice2Seconds) return 'notice2';
  if (remainingSeconds <= sla.notice1Seconds) return 'notice1';
  return 'on_track';
}

/** Tailwind text colour for an SLA state. */
export function colorOfSla(state: StateOfSla): string {
  switch (state) {
    case 'expired':
      return 'text-peligro';
    case 'notice2':
      return 'text-orange-600';
    case 'notice1':
      return 'text-aviso';
    default:
      return 'text-exito';
  }
}

/** Positive SLA remains are floored to minutes; expired ones grow in whole minutes. */
export function formatSlaTime(remainingSeconds: number): string {
  const expired = remainingSeconds < 0;
  const minutes = expired
    ? Math.ceil(Math.abs(remainingSeconds) / 60)
    : Math.floor(Math.abs(remainingSeconds) / 60);
  const days = Math.floor(minutes / (24 * 60));
  const hours = Math.floor((minutes % (24 * 60)) / 60);
  const rest = minutes % 60;
  const parts: string[] = [];
  if (days > 0) parts.push(`${days}d`);
  if (hours > 0) parts.push(`${hours}h`);
  parts.push(`${rest}m`);
  return `${expired ? '-' : ''}${parts.join(' ')}`;
}

/** Remaining seconds at a moment, frozen while the SLA is paused. */
export function remainingOfSla(sla: SLAStatus, observedAt: number, now: number): number {
  if (sla.paused) return sla.remainingSeconds;
  return sla.remainingSeconds - Math.floor((now - observedAt) / 1000);
}
