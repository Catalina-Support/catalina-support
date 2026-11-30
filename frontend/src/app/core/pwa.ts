import type { Language } from './i18n/translation.service';

/** The installed application name for the configured language and environment. */
export function pwaName(language: string | undefined, development: boolean): string {
  const base = language === 'es' ? 'Mesa de ayuda' : 'Help desk';
  return development ? `${base} (dev)` : base;
}

/** The language tag used by the manifest and the Apple metadata. */
export function pwaLanguage(language: string | undefined): Language {
  return language === 'es' ? 'es' : 'en';
}
