import { TestBed } from '@angular/core/testing';

import { PersonOriginFields } from './person-origin-fields';

describe('PersonOriginFields', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({ imports: [PersonOriginFields] }).compileComponents();
  });

  function component(origin: string, showLocalSearch = false) {
    const fixture = TestBed.createComponent(PersonOriginFields);
    fixture.componentRef.setInput('originOptions', [
      { value: 'local', label: 'Local', group: 'Origin' },
      { value: 'ad', label: 'Active Directory', group: 'Origin' },
      { value: 'keycloak', label: 'Keycloak', group: 'Origin' },
    ]);
    fixture.componentRef.setInput('origin', origin);
    fixture.componentRef.setInput('showLocalSearch', showLocalSearch);
    fixture.detectChanges();
    return fixture;
  }

  it('puts the origin first and shows the local fields for Local', () => {
    const fixture = component('local');
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('#persona-origen')).not.toBeNull();
    expect(element.querySelector('#persona-nombre')).not.toBeNull();
    expect(element.querySelector('#persona-apellidos')).not.toBeNull();
    expect(element.querySelector('#persona-correo')).not.toBeNull();
    expect(element.querySelector('#persona-buscar')).toBeNull();
  });

  it('shows only the search for an external origin', () => {
    const fixture = component('ad');
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('#persona-buscar')).not.toBeNull();
    expect(element.querySelector('#persona-nombre')).toBeNull();
    expect(element.querySelector('#persona-correo')).toBeNull();
  });

  it('offers a local search when the caller asks for it', () => {
    const fixture = component('local', true);
    expect((fixture.nativeElement as HTMLElement).querySelector('#persona-buscar')).not.toBeNull();
  });
});
