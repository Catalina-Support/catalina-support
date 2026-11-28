/**
 * The installation dates.
 *
 * The installation has **a configurable time zone** —an IANA name, such as `America/Guayaquil`— and it
 * decides how every date is read, in the interface and in emails. **Stored dates remain in UTC**:
 * changing the zone moves no ticket, only the time at which it is read. Without this, the same action
 * would be seen at different times depending on where the viewer is, which is exactly what is fixed.
 *
 * It lives in `shared` because both modules that format dates use it —`tickets` and `users`— and the
 * rule for what to do when the zone is invalid must be the same in both.
 */

/**
 * The zone that can be passed to `Intl`, or `undefined` so it uses **the browser's**.
 *
 * **The brand is public and cannot break the screen**: if the field did not arrive —`undefined`, or an
 * empty string— or if `Intl` did not know the name, `undefined` is returned and dates are read with the
 * browser zone, which is what was done before this field existed. Throwing here would leave the ticket
 * list unpainted, and because of a value that only decides at what time something is read.
 */
export function zoneSecure(zone: string | undefined): string | undefined {
  const clean = zone?.trim();
  if (!clean) {
    return undefined;
  }

  try {
    // It is the only reliable way to know whether `Intl` recognizes the name: with an unknown zone,
    // `Intl.DateTimeFormat` throws `RangeError`.
    new Intl.DateTimeFormat('es', { timeZone: clean });
    return clean;
  } catch {
    return undefined;
  }
}

/**
 * The `Intl.DateTimeFormat` options with the installation zone set, or **without `timeZone`** if the
 * zone is invalid —and then dates are read with the browser's—.
 *
 * The format does not change: only the zone is added.
 */
export function optionsWithZone(
  options: Intl.DateTimeFormatOptions,
  zone: string | undefined,
): Intl.DateTimeFormatOptions {
  const validate = zoneSecure(zone);
  return validate ? { ...options, timeZone: validate } : options;
}

/**
 * A date in readable ISO format: `YYYY-MM-DD hh:mm`, always 24-hour.
 *
 * **The format is the same in Spanish and English** (owner's decision, 2026-11-05): a date does not
 * change order when the language changes, and `2026-09-29 21:00` is not confused with September 9.
 * The time remains the installation's; stored dates remain in UTC.
 *
 * It is assembled from `Intl` parts instead of trusting a locale's order: this way the result does not
 * depend on the browser version or on whether the locale uses 12- or 24-hour time.
 */
export function dateIso(iso: string | undefined, zone?: string): string {
  if (!iso) {
    return '';
  }

  const moment = new Date(iso);
  if (Number.isNaN(moment.getTime())) {
    return '';
  }

  const parts = new Intl.DateTimeFormat(
    'en-GB',
    optionsWithZone(
      {
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit',
        hourCycle: 'h23',
      },
      zone,
    ),
  ).formatToParts(moment);

  const value = (type: Intl.DateTimeFormatPartTypes): string =>
    parts.find((part) => part.type === type)?.value ?? '';

  return `${value('year')}-${value('month')}-${value('day')} ${value('hour')}:${value('minute')}`;
}
