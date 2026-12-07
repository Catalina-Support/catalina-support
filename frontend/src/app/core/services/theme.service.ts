import { Injectable, computed, signal } from '@angular/core';

/**
 * The themes that can be chosen.
 *
 * The first two are **the factory ones**, the customizable themes: they carry the institutional color
 * set by the administrator, and are used until someone chooses (following the system). The next six
 * are **fixed**, each with its own palette and accent (`docs/interface-and-experience.md`, section 6.2).
 */
export type Theme =
  | 'light'
  | 'paper'
  | 'fog'
  | 'contrast'
  | 'sand'
  | 'mint'
  | 'rose'
  | 'sky'
  | 'lilac'
  | 'lemon'
  | 'dark'
  | 'graphite'
  | 'night'
  | 'sepia'
  | 'contrast-dark'
  | 'forest'
  | 'ocean'
  | 'plum'
  | 'ember'
  | 'slate';

/** The factory ones, used when nobody has chosen. */
export const FACTORY_THEMES: readonly Theme[] = ['light', 'dark'];

/** The ten light themes. */
export const LIGHT_THEMES: readonly Theme[] = [
  'light',
  'paper',
  'fog',
  'contrast',
  'sand',
  'mint',
  'rose',
  'sky',
  'lilac',
  'lemon',
];

/** The ten dark themes. The logo is chosen by the theme's lightness, not by its name. */
export const DARK_THEMES: readonly Theme[] = [
  'dark',
  'graphite',
  'night',
  'sepia',
  'contrast-dark',
  'forest',
  'ocean',
  'plum',
  'ember',
  'slate',
];

/** The eighteen fixed ones, each with its palette. */
export const FIXED_THEMES: readonly Theme[] = [...LIGHT_THEMES, ...DARK_THEMES].filter(
  (theme) => !FACTORY_THEMES.includes(theme),
) as readonly Theme[];

/** All of them, in the order offered: light first, then dark. */
export const THEMES: readonly Theme[] = [...LIGHT_THEMES, ...DARK_THEMES];

/** A small sample of each theme for the picker, independent of the theme currently applied. */
export interface ThemeDefinition {
  readonly id: Theme;
  readonly group: 'light' | 'dark';
  readonly highContrast: boolean;
  readonly colors: {
    readonly background: string;
    readonly surface: string;
    readonly primary: string;
    readonly text: string;
    readonly border: string;
  };
}

export const THEME_DEFINITIONS: readonly ThemeDefinition[] = [
  {
    id: 'light',
    group: 'light',
    highContrast: false,
    colors: {
      background: '#f5f6f8',
      surface: '#ffffff',
      primary: '#1d4ed8',
      text: '#1b2430',
      border: '#d8dde4',
    },
  },
  {
    id: 'paper',
    group: 'light',
    highContrast: false,
    colors: {
      background: '#f8f5ef',
      surface: '#fffdf9',
      primary: '#6a3fb0',
      text: '#241f19',
      border: '#ded5c4',
    },
  },
  {
    id: 'fog',
    group: 'light',
    highContrast: false,
    colors: {
      background: '#eef2f7',
      surface: '#ffffff',
      primary: '#0e6d8c',
      text: '#16202b',
      border: '#ccd8e6',
    },
  },
  {
    id: 'contrast',
    group: 'light',
    highContrast: true,
    colors: {
      background: '#ffffff',
      surface: '#ffffff',
      primary: '#0b3ea8',
      text: '#000000',
      border: '#5c5c5c',
    },
  },
  {
    id: 'sand',
    group: 'light',
    highContrast: false,
    colors: {
      background: '#f6f1e8',
      surface: '#fffaf3',
      primary: '#8a5a2b',
      text: '#2c241c',
      border: '#d8c9b8',
    },
  },
  {
    id: 'mint',
    group: 'light',
    highContrast: false,
    colors: {
      background: '#eef7f1',
      surface: '#ffffff',
      primary: '#167a55',
      text: '#173024',
      border: '#b9d9c5',
    },
  },
  {
    id: 'rose',
    group: 'light',
    highContrast: false,
    colors: {
      background: '#fbf0f2',
      surface: '#fffafb',
      primary: '#a33a5b',
      text: '#3a2028',
      border: '#d9b9c2',
    },
  },
  {
    id: 'sky',
    group: 'light',
    highContrast: false,
    colors: {
      background: '#eef6fc',
      surface: '#ffffff',
      primary: '#176b9c',
      text: '#163044',
      border: '#b6d4e8',
    },
  },
  {
    id: 'lilac',
    group: 'light',
    highContrast: false,
    colors: {
      background: '#f4f0fb',
      surface: '#fffaff',
      primary: '#6b3fa0',
      text: '#2c2140',
      border: '#cbb8e5',
    },
  },
  {
    id: 'lemon',
    group: 'light',
    highContrast: false,
    colors: {
      background: '#fbf8e8',
      surface: '#fffdf3',
      primary: '#7a6400',
      text: '#332e16',
      border: '#d9cf9f',
    },
  },
  {
    id: 'dark',
    group: 'dark',
    highContrast: false,
    colors: {
      background: '#14181d',
      surface: '#1c2229',
      primary: '#7ea2ff',
      text: '#eef1f5',
      border: '#333c47',
    },
  },
  {
    id: 'graphite',
    group: 'dark',
    highContrast: false,
    colors: {
      background: '#15171a',
      surface: '#1e2126',
      primary: '#c0aaff',
      text: '#f0f2f5',
      border: '#373d45',
    },
  },
  {
    id: 'night',
    group: 'dark',
    highContrast: false,
    colors: {
      background: '#0e1622',
      surface: '#16202e',
      primary: '#5ed0e6',
      text: '#e9eef7',
      border: '#2c3a4c',
    },
  },
  {
    id: 'sepia',
    group: 'dark',
    highContrast: false,
    colors: {
      background: '#191512',
      surface: '#231d18',
      primary: '#f0a0c0',
      text: '#f4efe7',
      border: '#3e352c',
    },
  },
  {
    id: 'contrast-dark',
    group: 'dark',
    highContrast: true,
    colors: {
      background: '#000000',
      surface: '#080808',
      primary: '#ffd400',
      text: '#ffffff',
      border: '#666666',
    },
  },
  {
    id: 'forest',
    group: 'dark',
    highContrast: false,
    colors: {
      background: '#0e1a14',
      surface: '#15261c',
      primary: '#8ed6a4',
      text: '#e8f3eb',
      border: '#2f4a37',
    },
  },
  {
    id: 'ocean',
    group: 'dark',
    highContrast: false,
    colors: {
      background: '#0b1b2a',
      surface: '#122536',
      primary: '#6fd3e6',
      text: '#e6f0f7',
      border: '#2b4b63',
    },
  },
  {
    id: 'plum',
    group: 'dark',
    highContrast: false,
    colors: {
      background: '#1b1220',
      surface: '#261a2d',
      primary: '#d5a6e8',
      text: '#f4eaf7',
      border: '#4d3658',
    },
  },
  {
    id: 'ember',
    group: 'dark',
    highContrast: false,
    colors: {
      background: '#21130e',
      surface: '#2c1a13',
      primary: '#ffb07a',
      text: '#f8ece5',
      border: '#55382a',
    },
  },
  {
    id: 'slate',
    group: 'dark',
    highContrast: false,
    colors: {
      background: '#131820',
      surface: '#1b222d',
      primary: '#9bb8ff',
      text: '#eef2f7',
      border: '#394657',
    },
  },
];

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

  /** A theme shown in the modal but not applied yet. */
  private readonly previewed = signal<Theme | null>(null);

  /**
   * The theme currently displayed.
   *
   * It is what the switcher shows: if nobody has chosen, it shows **what is visible** —light or dark
   * according to the system— not a third option that does not exist.
   */
  readonly theme = computed<Theme>(
    () => this.previewed() ?? this.choice() ?? (this.systemDark() ? 'dark' : 'light'),
  );

  /** Whether nobody has chosen yet and there is no live preview. */
  readonly itDecidesTheSystem = computed(() => this.choice() === null && this.previewed() === null);

  /** Whether the theme in view is dark. This decides which logo is shown. */
  readonly isDark = computed(() => DARK_THEMES.includes(this.theme()));

  constructor() {
    applyAttribute(this.choice());

    // If the system switches from light to dark —or back— and nobody has chosen, the page follows it.
    queryDark()?.addEventListener('change', (event) => this.systemDark.set(event.matches));
  }

  /** Shows a theme without saving it. */
  preview(theme: Theme): void {
    this.previewed.set(theme);
    applyAttribute(theme);
  }

  /** Discards the preview and returns to the chosen theme, or to the system. */
  clearPreview(): void {
    this.previewed.set(null);
    applyAttribute(this.choice());
  }

  /** Chooses a theme, and remembers it in this browser. */
  change(theme: Theme): void {
    this.previewed.set(null);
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
