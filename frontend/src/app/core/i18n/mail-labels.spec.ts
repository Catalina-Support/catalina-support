import { EN } from './en';
import { ES } from './es';

/**
 * The email editor has eighteen templates since `v1.0`.
 *
 * **QA-03 regression:** the label for `auth.accountCreated` was missing and the raw key was visible;
 * the texts still said ten/thirteen and twelve.
 */
describe('mail texts', () => {
  it('labels the comment template and the account template in both languages', () => {
    expect(ES.plantillas['auth.accountCreated']).toBeTruthy();
    expect(EN.plantillas['auth.accountCreated']).toBeTruthy();
    expect(ES.plantillas['ticket.commented']).toBeTruthy();
    expect(EN.plantillas['ticket.commented']).toBeTruthy();
  });

  it('says dieciocho and eighteen in the screen texts', () => {
    expect(ES.correos.descripcion).toContain('dieciocho');
    expect(EN.correos.descripcion).toContain('eighteen');
    expect(ES.configuracion.correosAyuda).toContain('dieciocho');
    expect(EN.configuracion.correosAyuda).toContain('eighteen');
  });

  it('updates the language-review notices and the unknown key', () => {
    expect(ES.errores['mail.translation.incomplete']).toContain('dieciocho');
    expect(EN.errores['mail.translation.incomplete']).toContain('eighteen');
    expect(ES.errores['settings.language.reviewRequired']).toContain('dieciocho');
    expect(EN.errores['settings.language.reviewRequired']).toContain('eighteen');
    expect(ES.errores['mail.template.unknownKey']).toContain('dieciocho');
    expect(EN.errores['mail.template.unknownKey']).toContain('eighteen');
  });
});
