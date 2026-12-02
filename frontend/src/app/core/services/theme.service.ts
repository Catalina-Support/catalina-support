import { Injectable, computed, signal } from '@angular/core';

/**
 * The themes that can be chosen.
 *
 * The first two are **the factory ones**, the customizable themes: they carry the institutional color
 * set by the administrator, and are used until someone chooses (following the system). The next six
 * are **fixed**, each with its own palette and accent (`docs/interface-and-experience.md`, section 6.2).
 */
export type Theme =
  'light' | 'dark' | 'paper' | 'fog' | 'contrast' | 'graphite' | 'night' | 'sepia';

/** The factory ones, used when nobody has chosen. */
export const FACTORY_THEMES: readonly Theme[] = ['light', 'dark'];

/** The six fixed ones, each with its palette. */
export const FIXED_THEMES: readonly Theme[] = [
  'paper',
  'fog',
  'contrast',
  'graphite',
  'night',
  'sepia',
];

/** All of them, in the order offered: factory first. */
export const THEMES: readonly Theme[] = [...FACTORY_THEMES, ...FIXED_THEMES];

/** The dark themes. The logo is chosen by the theme's lightness, not by its name. */
export const DARK_THEMES: readonly Theme[] = ['dark', 'graphite', 'night', 'sepia'];

/** Where a choice is remembered. If there is none, the system is followed. */
const STORED_KEY = 'catalina-support.theme';

/** The `<html>` attribute that decides the theme; without it, the factory themes follow the system. */
const ATTRIBUTE = 'data-theme';

/**
 * The theme: the system is followed until someone chooses.
 *
 * The colors do not live here: they live in `styles.css`, one variable block per theme. This service
 * decides **which** one is used —with an attribute on `<html>`— and remembers it in the browser.
 *
 * It lives in `core` because the theme belongs to the shell, not to any module.
 */
@Injectable({ providedIn: 'root' })
export class ThemeService {
  /** What that person chose, or nothing if they have not chosen yet. */
  private readonly choice = signal<Theme | null>(readThemeSaved());

  /** Whether the system asks for dark. It follows live: the system can change with the page open. */
  private readonly systemDark = signal(queryDark()?.matches ?? false);

  /**
   * The theme currently displayed.
   *
   * It is what the switcher shows: if nobody has chosen, it shows **what is visible** —light or dark
   * according to the system— not a third option that does not exist.
   */
  readonly theme = computed<Theme>(
    () => this.choice() ?? (this.systemDark() ? 'dark' : 'light'),
  );

  /** Whether nobody has chosen yet: the theme is being decided by the two factory themes and the system. */
  readonly itDecidesTheSystem = computed(() => this.choice() === null);

  /** Whether the theme in view is dark. This decides which logo is shown. */
  readonly isDark = computed(() => DARK_THEMES.includes(this.theme()));

  constructor() {
    applyAttribute(this.choice());

    // If the system switches from light to dark —or back— and nobody has chosen, the page follows it.
    queryDark()?.addEventListener('change', (event) =>
      this.systemDark.set(event.matches),
    );
  }

  /** Chooses a theme, and remembers it in this browser. */
  change(theme: Theme): void {
    this.choice.set(theme);
    applyAttribute(theme);

    try {
      localStorage.setItem(STORED_KEY, theme);
    } catch {
      // Without storage (private mode, for example) the theme still changes: it is just not remembered.
    }
  }
}

/**
 * Applies the stored theme **before the application starts**, so nobody sees a flash of the wrong
 * theme while loading.
 *
 * It is called from `main.ts` and not from a `script` embedded in `index.html` **on purpose**: the
 * production CSP is `script-src 'self'`, without `'unsafe-inline'`, so an embedded script would not
 * work there (`docs/interface-and-experience.md`, section 6.2).
 */
export function applyThemeInitial(): void {
  applyAttribute(readThemeSaved());
}

/** Reads what that person chose, and does not trust a value we do not know. */
function readThemeSaved(): Theme | null {
  try {
    const saved = localStorage.getItem(STORED_KEY);
    if (saved && (THEMES as readonly string[]).includes(saved)) {
      return saved as Theme;
    }
  } catch {
    // Without storage the system is followed, which is the factory behavior.
  }

  return null;
}

/** With no choice nothing is forced: the attribute is removed and the factory themes follow the system. */
function applyAttribute(theme: Theme | null): void {
  if (theme === null) {
    document.documentElement.removeAttribute(ATTRIBUTE);
    return;
  }

  document.documentElement.setAttribute(ATTRIBUTE, theme);
}

/**
 * The "system asks for dark" query, or nothing if the browser lacks it.
 *
 * It returns nothing instead of failing because this runs when the service is constructed: a browser
 * without `matchMedia` (or a test environment without it) stays light, which is the factory behavior,
 * rather than leaving the application unable to start.
 */
function queryDark(): MediaQueryList | null {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return null;
  }

  return window.matchMedia('(prefers-color-scheme: dark)');
}
