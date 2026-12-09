import { Component, computed, input, model, output } from '@angular/core';

import { Field } from './field';
import { Select, type SelectOption } from './select';
import type { PersonCandidate } from '../people';

/**
 * Origin and identity fields shared by the account creation and the ticket requester picker.
 *
 * The origin goes first because it decides the rest of the form. Local shows the fields of a local
 * account and, when the parent enables it, a search over existing local accounts. AD and Keycloak
 * show only a read-only lookup and its results: those sources are never written from here.
 *
 * The component is deliberately dumb: the parent owns the search and the selected person. That is
 * what allows the same markup to serve two modules with different APIs without importing either.
 */
@Component({
  selector: 'app-person-origin-fields',
  imports: [Select, Field],
  template: `
    <div class="flex flex-col gap-4">
      <app-select
        identificador="persona-origen"
        [label]="originLabel()"
        [help]="originHelp()"
        [options]="originOptions()"
        [value]="origin()"
        (valueChange)="chooseOrigin($event)"
      />

      @if (showsSearch()) {
        <app-field
          identificador="persona-buscar"
          type="search"
          [label]="searchLabel()"
          [help]="searchHelp()"
          [value]="query()"
          (valueChange)="search($event)"
        />

        @if (searching()) {
          <p class="text-sm text-apagado">{{ loadingText() }}</p>
        } @else if (errorText()) {
          <p class="text-sm text-peligro">{{ errorText() }}</p>
        } @else if (results().length) {
          <ul class="max-h-64 overflow-auto rounded-md border border-borde">
            @for (person of results(); track person.email + person.origin) {
              <li class="border-b border-borde last:border-0">
                <button
                  type="button"
                  class="w-full px-3 py-3 text-left hover:bg-superficie-suave"
                  (click)="personChosen.emit(person)"
                >
                  <span class="block font-medium text-texto"
                    >{{ person.name }} {{ person.lastName }}</span
                  >
                  <span class="block text-sm text-apagado">{{ person.email }}</span>
                </button>
              </li>
            }
          </ul>
        } @else if (query().trim()) {
          <p class="text-sm text-apagado">{{ emptyText() }}</p>
        }
      }

      @if (isLocal()) {
        <app-field
          identificador="persona-nombre"
          [label]="nameLabel()"
          [value]="name()"
          (valueChange)="name.set($event)"
        />

        <app-field
          identificador="persona-apellidos"
          [label]="lastNameLabel()"
          [value]="lastName()"
          (valueChange)="lastName.set($event)"
        />

        <app-field
          identificador="persona-correo"
          type="email"
          [label]="emailLabel()"
          [value]="email()"
          (valueChange)="email.set($event)"
        />
      }

      <ng-content />
    </div>
  `,
})
export class PersonOriginFields {
  readonly origin = model('local');
  readonly name = model('');
  readonly lastName = model('');
  readonly email = model('');
  readonly query = model('');

  readonly originOptions = input.required<readonly SelectOption[]>();
  readonly originLabel = input('Origin');
  readonly originHelp = input('');
  readonly nameLabel = input('First name');
  readonly lastNameLabel = input('Last name');
  readonly emailLabel = input('Email');
  readonly searchLabel = input('Search');
  readonly searchHelp = input('');
  readonly loadingText = input('Searching…');
  readonly emptyText = input('No results.');
  readonly results = input<readonly PersonCandidate[]>([]);
  readonly searching = input(false);
  readonly errorText = input('');
  /** Local also offers a search over existing accounts; Users creation does not need it. */
  readonly showLocalSearch = input(false);

  readonly personChosen = output<PersonCandidate>();
  readonly searchRequested = output<string>();

  protected chooseOrigin(value: string): void {
    this.origin.set(value);
    this.query.set('');
  }

  protected readonly isLocal = computed(() => this.origin() === 'local');
  protected readonly showsSearch = computed(() => !this.isLocal() || this.showLocalSearch());

  protected search(value: string): void {
    this.query.set(value);
    this.searchRequested.emit(value);
  }
}
