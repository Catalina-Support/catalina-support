import { pwaLanguage, pwaName } from './pwa';

describe('PWA names', () => {
  it('uses the configured language and the environment suffix', () => {
    expect(pwaName('es', false)).toBe('Mesa de ayuda');
    expect(pwaName('en', false)).toBe('Help desk');
    expect(pwaName('es', true)).toBe('Mesa de ayuda (dev)');
    expect(pwaName('en', true)).toBe('Help desk (dev)');
    expect(pwaName(undefined, false)).toBe('Help desk');
  });

  it('maps the manifest language tag', () => {
    expect(pwaLanguage('es')).toBe('es');
    expect(pwaLanguage('en')).toBe('en');
    expect(pwaLanguage(undefined)).toBe('en');
  });
});
