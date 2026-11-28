import { EN } from './en';
import { ES } from './es';

/**
 * The email editor has seventeen templates since `v1.0`.
 *
 * **QA-03 regression:** the label for `auth.accountCreated` was missing and the raw key was visible;
 * the texts still said ten/thirteen and twelve.
 */
describe('mail texts', () => {
  it('labels the new template in both languages', () => {
    expect(ES.plantillas['auth.accountCreated']).toBeTruthy();
    expect(EN.plantillas['auth.accountCreated']).toBeTruthy();
  });

  it('says diecisiete/diecisiete and seventeen in the screen texts', () => {
    expect(ES.correos.descripcion).toContain('diecisiete');
    expect(EN.correos.descripcion).toContain('seventeen');
    expect(ES.configuracion.correosAyuda).toContain('diecisiete');
    expect(EN.configuracion.correosAyuda).toContain('seventeen');
  });

  it('updates the language-review notices and the unknown key', () => {
    expect(ES.errores['mail.translation.incomplete']).toContain('diecisiete');
    expect(EN.errores['mail.translation.incomplete']).toContain('seventeen');
    expect(ES.errores['settings.language.reviewRequired']).toContain('diecisiete');
    expect(EN.errores['settings.language.reviewRequired']).toContain('seventeen');
    expect(ES.errores['mail.template.unknownKey']).toContain('diecisiete');
    expect(EN.errores['mail.template.unknownKey']).toContain('seventeen');
  });
});
