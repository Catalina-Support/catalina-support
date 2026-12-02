/**
 * Whether the screen is wide, measured with the browser query.
 *
 * The shell uses it —to decide whether the menu can be collapsed— and the user list, which on mobile is
 * painted as cards rather than a table (`docs/interface-and-experience.md`, sections 3.1 and 7).
 *
 * **It is decided with a query and not with CSS classes** so the screen that does not apply **does not
 * exist in the document**: a table and hidden cards at the same time duplicate identifiers, and a field
 * label ends up pointing at the hidden field. It is the same bug that already appeared with the `id`
 * of the `campo` component.
 *
 * By default it answers yes: without a browser (in a unit test) a wide screen is assumed, which is what
 * shows everything.
 */
export function queryOfWidth(minimum: number): MediaQueryList | null {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return null;
  }

  return window.matchMedia(`(min-width: ${minimum}px)`);
}

/** Whether the screen reaches that width right now. */
export function isScreenWide(minimum: number): boolean {
  return queryOfWidth(minimum)?.matches ?? true;
}
