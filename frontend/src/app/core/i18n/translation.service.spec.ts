import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideHttpClient } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';

import { languageChosen, TranslationService } from './translation.service';

describe('languageChosen', () => {
  it('sends what that person chose before', () => {
    expect(languageChosen(['en-US'], 'es')).toBe('es');
    expect(languageChosen(['es-ES'], 'en')).toBe('en');
  });

  it('if nothing was chosen, uses what the browser requests', () => {
    expect(languageChosen(['es-ES'], null)).toBe('es');
    expect(languageChosen(['en-GB'], null)).toBe('en');
    // Variants are the same language: es-MX is not a different language from es.
    expect(languageChosen(['es-419'], null)).toBe('es');
    expect(languageChosen(['EN-us'], null)).toBe('en');
  });

  it('among several requested by the browser, takes the first of ours', () => {
    expect(languageChosen(['fr-FR', 'es-ES'], null)).toBe('es');
    expect(languageChosen(['de', 'en-US', 'es'], null)).toBe('en');
  });

  it('if the browser requests neither, it falls back to English', () => {
    // Owner correction on 2026-09-23: I had proposed Spanish.
    expect(languageChosen(['fr-FR'], null)).toBe('en');
    expect(languageChosen(['de', 'it', 'pt-BR'], null)).toBe('en');
    expect(languageChosen([], null)).toBe('en');
  });

  it('does not trust a saved language that does not exist', () => {
    expect(languageChosen(['es-ES'], 'klingon')).toBe('es');
  });
});

describe('TranslationService', () => {
  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
  });

  afterEach(() => {
    TestBed.inject(HttpTestingController).verify();
    localStorage.clear();
  });

  it('translates a backend error key', () => {
    const texts = TestBed.inject(TranslationService);
    texts.change('es');

    expect(texts.error('auth.invalidCredentials')).toContain('correo o la contraseña');
  });

  /**
   * The text the backend sanitiser rejects (`422 tickets.body.notAllowed`): it says **what to do**,
   * not only that something is invalid. What the person has in front of them is a comment that was
   * not saved, and what they can fix is the formatting of what they pasted.
   */
  it('translates the text rejection in both languages', () => {
    const texts = TestBed.inject(TranslationService);

    texts.change('es');
    expect(texts.error('tickets.body.notAllowed')).toContain('Quita el formato');

    texts.change('en');
    expect(texts.error('tickets.body.notAllowed')).toContain('Remove the formatting');
  });

  it('never shows a key: if unknown, responds with the generic text', () => {
    const texts = TestBed.inject(TranslationService);
    texts.change('es');

    // A key the backend sends and this frontend does not know yet.
    const response = texts.error('algo.que.no.existe');

    expect(response).not.toContain('algo.que.no.existe');
    expect(response).toBe(texts.texts().errores['error interno']);
  });

  it('switches language without creating a personal preference', () => {
    const texts = TestBed.inject(TranslationService);

    texts.change('en');
    expect(texts.texts().entrada.entrar).toBe('Sign in');
    expect(localStorage.getItem('catalina-support.idioma')).toBeNull();

    texts.change('es');
    expect(texts.texts().entrada.entrar).toBe('Entrar');
    expect(document.documentElement.lang).toBe('es');
  });

  it('adopts only valid and new global versions', () => {
    const texts = TestBed.inject(TranslationService);

    texts.change('es');
    texts.adoptGlobal('en-GB', 2);
    expect(texts.language()).toBe('en');

    texts.adoptGlobal('es', 1);
    expect(texts.language()).toBe('en');

    texts.adoptGlobal('fr', 3);
    expect(texts.language()).toBe('en');
  });
});
