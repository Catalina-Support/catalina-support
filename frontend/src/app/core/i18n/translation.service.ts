import { Injectable, computed, signal } from '@angular/core';

import { EN } from './en';
import { ES, type Texts } from './es';

/** The two languages of the installation. They are a closed value, like the roles. */
export type Language = 'es' | 'en';

const LANGUAGES: readonly Language[] = ['es', 'en'];

/** Where a choice made in the switcher is remembered. */
/**
 * Decides which language is entered (docs/modules/auth.md, decision 25):
 *
 * 1. If the person already chose one in the switcher, their choice wins.
 * 2. Otherwise, the first of **the ones their browser requests** that is one of ours: `es-419` is
 *    Spanish and `en-GB` is English.
 * 3. **If it requests neither, English is used**, since more people can read it of the two
 *    available. This is an owner correction: I had proposed Spanish.
 *
 * It is a standalone function rather than a method so it can be tested without setting anything up.
 */
export function languageChosen(preferidos: readonly string[], saved: string | null): Language {
  const remembered = saved?.toLowerCase().split('-')[0];
  if (remembered && isLanguage(remembered)) {
    return remembered;
  }

  for (const preferred of preferidos) {
    const base = preferred.toLowerCase().split('-')[0];
    if (base && isLanguage(base)) {
      return base;
    }
  }

  return 'en';
}

function isLanguage(value: string): value is Language {
  return (LANGUAGES as readonly string[]).includes(value);
}

/**
 * The interface texts, in the appropriate language.
 *
 * It is shell, not a module: every screen uses it, and the installation language and each account's
 * language belong to no one in particular (docs/architecture.md, section 4, rule 5).
 */
@Injectable({ providedIn: 'root' })
export class TranslationService {
  private readonly languageCurrent = signal<Language>(readLanguageInitial());
  private readonly versionGlobal = signal(0);

  /** The current language. */
  readonly language = this.languageCurrent.asReadonly();

  /** The current texts. Templates use `t().pantalla.texto`. */
  readonly texts = computed<Texts>(() => (this.languageCurrent() === 'es' ? ES : EN));

  constructor() {
    // Let the browser know: this is what makes texts break correctly and screen readers
    // read in the right language.
    document.documentElement.lang = this.languageCurrent();
  }

  /** Changes the visible language. The choice belongs to the installation and is not stored per person. */
  change(language: Language): void {
    this.languageCurrent.set(language);
    document.documentElement.lang = language;
  }

  /** Adopts a newer global version announced by the backend. */
  adoptGlobal(language: string, version: number): void {
    const base = language?.toLowerCase().split('-')[0];
    if (!base || !isLanguage(base) || !Number.isFinite(version) || version < this.versionGlobal()) {
      return;
    }
    this.versionGlobal.set(version);
    this.change(base);
  }

  /**
   * The text for a backend error key.
   *
   * If an unknown key arrives —because the backend is newer than this frontend— the generic text is
   * returned: a screen never shows a key.
   */
  error(key: string): string {
    const errores: Partial<Record<string, string>> = this.texts().errores;
    return errores[key] ?? this.texts().errores['error interno'];
  }
}

function readLanguageInitial(): Language {
  return 'en';
}
