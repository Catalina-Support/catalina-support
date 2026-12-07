import { TestBed } from '@angular/core/testing';

import {
  applyThemeInitial,
  THEMES,
  FACTORY_THEMES,
  FIXED_THEMES,
  LIGHT_THEMES,
  DARK_THEMES,
  ThemeService,
} from './theme.service';

/** A system that reports light or dark, so it can change its mind mid-test. */
function system(empiezaOscuro: boolean): {
  changeTO: (oscuro: boolean) => void;
  restore: () => void;
} {
  const oyentes = new Set<(event: MediaQueryListEvent) => void>();
  const original = window.matchMedia;

  let oscuro = empiezaOscuro;
  window.matchMedia = ((query: string) =>
    ({
      matches: oscuro,
      media: query,
      addEventListener: (_type: string, oyente: (event: MediaQueryListEvent) => void) =>
        oyentes.add(oyente),
      removeEventListener: (_type: string, oyente: (event: MediaQueryListEvent) => void) =>
        oyentes.delete(oyente),
    }) as unknown as MediaQueryList) as typeof window.matchMedia;

  return {
    changeTO: (newValue: boolean) => {
      oscuro = newValue;
      for (const oyente of oyentes) {
        oyente({ matches: newValue } as MediaQueryListEvent);
      }
    },
    restore: () => {
      window.matchMedia = original;
    },
  };
}

describe('ThemeService', () => {
  let systemFalso: ReturnType<typeof system>;

  beforeEach(() => {
    localStorage.clear();
    document.documentElement.removeAttribute('data-theme');
    TestBed.configureTestingModule({});
  });

  afterEach(() => {
    systemFalso?.restore();
    localStorage.clear();
    document.documentElement.removeAttribute('data-theme');
  });

  it('by default nothing is chosen: the system decides the theme', () => {
    systemFalso = system(false);
    const theme = TestBed.inject(ThemeService);

    expect(theme.itDecidesTheSystem()).toBe(true);
    expect(theme.theme()).toBe('light');
    // With no attribute nothing is forced: the operating system decides.
    expect(document.documentElement.hasAttribute('data-theme')).toBe(false);
  });

  it('with the system in dark mode, it looks dark without anyone choosing', () => {
    systemFalso = system(true);
    const theme = TestBed.inject(ThemeService);

    expect(theme.itDecidesTheSystem()).toBe(true);
    // What the switcher shows is **what is visible**, not a third option that does not exist.
    expect(theme.theme()).toBe('dark');
    expect(document.documentElement.hasAttribute('data-theme')).toBe(false);
  });

  it('if the system changes and nobody has chosen, the app changes with it', () => {
    systemFalso = system(false);
    const theme = TestBed.inject(ThemeService);
    expect(theme.theme()).toBe('light');

    systemFalso.changeTO(true);
    expect(theme.theme()).toBe('dark');

    systemFalso.changeTO(false);
    expect(theme.theme()).toBe('light');
  });

  it('choosing a theme applies it on `html`, remembers it, and stops following the system', () => {
    systemFalso = system(false);
    const theme = TestBed.inject(ThemeService);

    theme.change('dark');
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark');
    expect(localStorage.getItem('catalina-support.theme')).toBe('dark');
    expect(theme.itDecidesTheSystem()).toBe(false);

    theme.change('light');
    expect(document.documentElement.getAttribute('data-theme')).toBe('light');
    expect(localStorage.getItem('catalina-support.theme')).toBe('light');
  });

  it('the chosen theme overrides the system, and the system no longer changes anything', () => {
    systemFalso = system(true);
    const theme = TestBed.inject(ThemeService);

    theme.change('light');
    expect(theme.theme()).toBe('light');

    systemFalso.changeTO(false);
    systemFalso.changeTO(true);
    expect(theme.theme()).toBe('light');
  });

  it('remembers the choice on return', () => {
    systemFalso = system(false);
    TestBed.inject(ThemeService).change('dark');
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({});

    expect(TestBed.inject(ThemeService).theme()).toBe('dark');
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark');
  });

  it('all twenty themes are applied, and each one sets its attribute', () => {
    systemFalso = system(false);
    const theme = TestBed.inject(ThemeService);

    expect(THEMES).toHaveLength(20);
    expect(LIGHT_THEMES).toHaveLength(10);
    expect(DARK_THEMES).toHaveLength(10);
    expect(FACTORY_THEMES).toEqual(['light', 'dark']);
    expect(FIXED_THEMES).toHaveLength(18);
    // None is called "automatic": following the system means not having chosen.
    expect(THEMES).not.toContain('sistema');

    for (const cualquiera of THEMES) {
      theme.change(cualquiera);
      expect(document.documentElement.getAttribute('data-theme')).toBe(cualquiera);
      expect(theme.theme()).toBe(cualquiera);
      expect(theme.itDecidesTheSystem()).toBe(false);
    }
  });

  it('previews without saving and restores the real theme when cancelled', () => {
    systemFalso = system(false);
    const theme = TestBed.inject(ThemeService);
    theme.change('light');

    theme.preview('contrast-dark');
    expect(document.documentElement.getAttribute('data-theme')).toBe('contrast-dark');
    expect(theme.theme()).toBe('contrast-dark');
    expect(theme.isDark()).toBe(true);

    theme.clearPreview();
    expect(document.documentElement.getAttribute('data-theme')).toBe('light');
    expect(theme.theme()).toBe('light');
  });

  it('does not trust a saved theme that does not exist', () => {
    systemFalso = system(false);
    localStorage.setItem('catalina-support.theme', 'sistema');

    const theme = TestBed.inject(ThemeService);
    expect(theme.itDecidesTheSystem()).toBe(true);
    expect(document.documentElement.hasAttribute('data-theme')).toBe(false);
  });

  it('the theme is applied before startup, to avoid the flash of the wrong theme', () => {
    localStorage.setItem('catalina-support.theme', 'dark');
    document.documentElement.removeAttribute('data-theme');

    applyThemeInitial();

    expect(document.documentElement.getAttribute('data-theme')).toBe('dark');
  });

  it('with nothing chosen, it forces no theme before startup', () => {
    applyThemeInitial();

    expect(document.documentElement.hasAttribute('data-theme')).toBe(false);
  });

  it('a browser without `matchMedia` stays light instead of failing to start', () => {
    const original = window.matchMedia;
    // @ts-expect-error: a browser without it is simulated.
    delete window.matchMedia;

    const theme = TestBed.inject(ThemeService);
    expect(theme.theme()).toBe('light');
    expect(theme.itDecidesTheSystem()).toBe(true);

    window.matchMedia = original;
  });
});
