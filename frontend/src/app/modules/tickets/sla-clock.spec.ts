import { colorOfSla, formatSlaTime, remainingOfSla, stateOfSla } from './sla-clock';
import type { SLAStatus } from './tickets.service';

const SLA: SLAStatus = {
  totalSeconds: 4 * 3600,
  remainingSeconds: 3 * 3600,
  notice1Seconds: 2 * 3600,
  notice2Seconds: 3600,
  notice1Sent: false,
  notice2Sent: false,
  paused: false,
};

describe('SLA clock', () => {
  it('formats days, hours and minutes without seconds', () => {
    expect(formatSlaTime(4 * 3600 + 3 * 60 + 59)).toBe('4h 3m');
    expect(formatSlaTime(24 * 3600 + 4 * 3600 + 3 * 60)).toBe('1d 4h 3m');
    expect(formatSlaTime(20)).toBe('0m');
  });

  it('grows with a minus sign after expiry and never shows -0m', () => {
    expect(formatSlaTime(-1)).toBe('-1m');
    expect(formatSlaTime(-90)).toBe('-2m');
    expect(formatSlaTime(-(24 * 3600 + 60))).toBe('-1d 1m');
  });

  it('uses the four time bands', () => {
    expect(stateOfSla(SLA, 3 * 3600)).toBe('on_track');
    expect(stateOfSla(SLA, 2 * 3600)).toBe('notice1');
    expect(stateOfSla(SLA, 3600)).toBe('notice2');
    expect(stateOfSla(SLA, 0)).toBe('expired');
    expect(colorOfSla('notice1')).toBe('text-aviso');
  });

  it('freezes a paused clock and advances an active one', () => {
    expect(remainingOfSla({ ...SLA, paused: true }, 0, 60_000)).toBe(3 * 3600);
    expect(remainingOfSla(SLA, 0, 60_000)).toBe(3 * 3600 - 60);
  });
});
