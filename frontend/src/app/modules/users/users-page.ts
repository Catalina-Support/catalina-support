import { Component, computed, inject, signal } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { RouterLink } from '@angular/router';

import { TranslationService } from '../../core/i18n/translation.service';
import { BrandService } from '../../core/services/brand.service';
import { SessionService } from '../../core/services/session.service';
import { Notice, type ScreenMessage } from '../../shared/components/notice';
import { ToastService } from '../../shared/components/toast';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import { Switch, type SwitchOption } from '../../shared/components/switch';
import { Dialog } from '../../shared/components/dialog';
import { PersonOriginFields } from '../../shared/components/person-origin-fields';
import type { PersonCandidate } from '../../shared/people';
import { ActionMenu, type ActionMenuItem } from '../../shared/components/action-menu';
import { Select } from '../../shared/components/select';
import { errorKey } from '../../shared/errors';
import { interpolate } from '../../shared/texts';
import { countLabel } from '../../shared/plural';
import { queryOfWidth, isScreenWide } from '../../shared/screen';
import {
  ORIGINS,
  ROLES,
  dateShort,
  optionsOfOrigin,
  optionsOfRole,
  labelOfOrigin,
  labelOfRole,
  reactivatesItself,
} from './tags';
import {
  FILTERS_EMPTY,
  UsersService,
  type CreationOfAccount,
  type Account,
  type FiltersOfAccounts,
  type PersonOfDirectory,
} from './users.service';

/** From here on the list is painted as a table: below it, as cards (section 7). */
const WIDTH_OF_TABLE = 768;

/** How long is waited before searching: typing a whole email is one search, not six. */
const WAIT_OF_SEARCH = 300;

/**
 * The list of accounts: an Administrator's day-to-day work and Support's search.
 *
 * It shows **a table on desktop and cards on mobile** —a six-column table cannot be read on a phone—,
 * with **filter chips** above (role, origin and status) and search by name or email
 * (`docs/interface-and-experience.md`, section 3.6).
 *
 * **Support edits the first and last names here, inline**: Support does not see anyone's record
 * (`docs/modules/users.md`, decision 2), so the list is the only place where that permission can be
 * exercised (decision 15).
 */
@Component({
  selector: 'app-users-page',
  imports: [
    RouterLink,
    NgTemplateOutlet,
    Notice,
    Button,
    Field,
    Switch,
    Dialog,
    PersonOriginFields,
    Select,
    ActionMenu,
  ],
  templateUrl: './users-page.html',
})
export class UsersPage {
  private readonly users = inject(UsersService);
  private readonly texts = inject(TranslationService);
  private readonly brand = inject(BrandService);
  private readonly session = inject(SessionService);

  protected readonly accounts = signal<readonly Account[]>([]);
  protected readonly total = signal(0);
  protected readonly byPage = signal(0);
  protected readonly loading = signal(true);
  protected readonly directoryAvailable = signal(false);

  /**
   * The confirmation for sending the link: `null` means "not asking", and the value is the account
   * being asked about. For one that already has a password it is **resetting it** (owner's
   * decision, 2026-09-28).
   */
  protected readonly sendingTheLink = signal<Account | null>(null);
  protected readonly working = signal(false);
  protected readonly message = signal<ScreenMessage | null>(null);

  /** The filters being applied: it is what is sent to the backend. */
  protected readonly filters = signal<FiltersOfAccounts>(FILTERS_EMPTY);

  /** What is written in the search box, which reaches the filters with a delay. */
  protected readonly searchBox = signal('');

  /** The account being edited inline, if there is one. */
  protected readonly editing = signal<number | null>(null);
  protected readonly nameEdited = signal('');
  protected readonly lastNamesEdited = signal('');

  /** The creation form, which is a dialog over the list. */
  protected readonly showingCreation = signal(false);
  protected readonly queryDirectory = signal('');
  protected readonly resultsDirectory = signal<readonly PersonOfDirectory[]>([]);
  protected readonly personDirectory = signal<PersonOfDirectory | null>(null);
  protected readonly searchingDirectory = signal(false);
  protected readonly confirmingLink = signal(false);
  protected readonly creation = signal<CreationOfAccount>({
    name: '',
    lastName: '',
    email: '',
    role: 'user',
    isAdmin: false,
    origin: 'local',
  });

  private timer: ReturnType<typeof setTimeout> | null = null;
  private timerDirectory: ReturnType<typeof setTimeout> | null = null;
  private versionSearchDirectory = 0;

  /**
   * Whether the screen is wide: decides whether the table or the cards are painted.
   *
   * It is decided with a query and not with CSS classes so that **the one that does not apply does not exist**, and
   * two fields with the same identifier are not left behind, which is what leaves a field without an accessible name.
   */
  protected readonly isWide = signal(isScreenWide(WIDTH_OF_TABLE));

  /** Whether the viewer is an Administrator: that is who opens records and hands out roles. */
  protected readonly isAdministrator = this.session.isAdministrator;

  /** Whether the viewer is Support and only Support: edits inline, because they have no record. */
  protected readonly isSupport = computed(() => this.session.user()?.role === 'support');

  /** How many pages there are, to know whether there is a next one. */
  protected readonly pages = computed(() =>
    Math.max(1, Math.ceil(this.total() / (this.byPage() || 1))),
  );

  /** The roles the person creating the account can hand out: Support, only `usuario`. */
  protected readonly rolesOfCreation = computed<readonly string[]>(() =>
    this.isAdministrator() ? ROLES : ['user'],
  );

  constructor() {
    queryOfWidth(WIDTH_OF_TABLE)?.addEventListener('change', (event) =>
      this.isWide.set(event.matches),
    );
    void this.load();
  }

  protected accountsCount(count: number): string {
    return countLabel(count, this.t().usuarios.accountSingular, this.t().usuarios.total);
  }

  protected t() {
    return this.texts.texts();
  }

  // ------------------------------------------------------------------ the list

  /** The role chips: all, and the four. */
  protected optionsOfRole(): readonly SwitchOption[] {
    return [
      { value: '', label: this.t().usuarios.todos },
      ...ROLES.map((role) => ({
        value: role,
        label: labelOfRole(this.t(), role),
      })),
    ];
  }

  /** The origin chips. */
  protected optionsOfOrigin(): readonly SwitchOption[] {
    return [
      { value: '', label: this.t().usuarios.todos },
      ...ORIGINS.map((origin) => ({
        value: origin,
        label: labelOfOrigin(this.t(), origin),
      })),
    ];
  }

  /** The status chips: all, active or deactivated. */
  protected optionsOfState(): readonly SwitchOption[] {
    return [
      { value: '', label: this.t().usuarios.todos },
      { value: 'true', label: this.t().usuarios.activas },
      { value: 'false', label: this.t().usuarios.desactivadas },
    ];
  }

  /** Reads an account's role as it is called in the interface. */
  protected role(account: Account): string {
    return labelOfRole(this.t(), account.role);
  }

  /** Reads an account's origin as it is called in the interface. */
  /**
   * Whether that account's password is ours (owner's decision, 2026-09-29): **only on the
   * local ones**. With Active Directory or Keycloak the directory checks it, so changing the password
   * from here would be useless.
   */
  protected isLocal(account: Account): boolean {
    return account.origin === 'local';
  }

  protected origin(account: Account): string {
    return labelOfOrigin(this.t(), account.origin);
  }

  /** When they last signed in, or the text that says never. */
  protected lastEntry(account: Account): string {
    return (
      dateShort(account.lastLoginAt, this.texts.language(), this.brand.zoneTime()) ||
      this.t().usuarios.nunca
    );
  }

  /** The full name, which is how a person is known. */
  protected nameComplete(account: Account): string {
    return `${account.name} ${account.lastName}`.trim();
  }

  /**
   * Whether that account is the viewer's own.
   *
   * It is used to **not offer the button to deactivate themselves**: deactivating is being left out
   * instantly and unable to return, because someone else has to reactivate you
   * (`docs/modules/users.md`, section 7). The backend also rejects it, with 403.
   */
  /** Whether that account reactivates itself when entering through its path (Keycloak). */
  protected readonly reactivatesItself = reactivatesItself;

  protected isMyAccount(account: Account): boolean {
    return account.id === this.session.user()?.id;
  }

  /** A filter changes, and it goes back to the first page: what is searched is from the beginning. */
  protected filter(key: 'role' | 'origin' | 'active', value: string): void {
    this.filters.update((filters) => ({ ...filters, [key]: value, page: 1 }));
    void this.load();
  }

  /** The search arrives with a delay: it waits until typing is finished. */
  protected search(value: string): void {
    this.searchBox.set(value);

    if (this.timer) {
      clearTimeout(this.timer);
    }

    this.timer = setTimeout(() => {
      this.filters.update((filters) => ({ ...filters, q: value, page: 1 }));
      void this.load();
    }, WAIT_OF_SEARCH);
  }

  /** Removes all filters: it is the way out when a search finds nothing. */
  protected cleanFilters(): void {
    this.searchBox.set('');
    this.filters.set(FILTERS_EMPTY);
    void this.load();
  }

  /** Whether any filter is set: it is what decides whether removing them is offered. */
  protected thereAreFilters(): boolean {
    const filters = this.filters();
    return Boolean(filters.role || filters.origin || filters.active || filters.q);
  }

  protected goToPage(page: number): void {
    if (page < 1 || page > this.pages()) {
      return;
    }

    this.filters.update((filters) => ({ ...filters, page: page }));
    void this.load();
  }

  // ------------------------------------------------------ inline editing (Support)

  /** Starts editing a row's first and last names, where it is. */
  protected startEdit(account: Account): void {
    this.message.set(null);
    this.editing.set(account.id);
    this.nameEdited.set(account.name);
    this.lastNamesEdited.set(account.lastName);
  }

  protected cancelEdit(): void {
    this.editing.set(null);
  }

  /** Saves the first and last names. The account is changed in the list, without requesting it again. */
  protected async saveName(account: Account): Promise<void> {
    const name = this.nameEdited().trim();
    const lastNames = this.lastNamesEdited().trim();

    if (!name || !lastNames) {
      this.message.set({ variant: 'error', text: this.t().errores['users.name.required'] });
      return;
    }

    await this.act(async () => {
      const response = await this.users.change(account.id, { name: name, lastName: lastNames });
      this.replace(response.user);
      this.editing.set(null);
      return { variant: 'exito', text: this.t().usuarios.guardada };
    });
  }

  // ------------------------------------------------------------------ the actions

  /** Secondary account actions, grouped so they do not compete with opening the record. */
  protected actionsOf(account: Account): readonly ActionMenuItem[] {
    const actions: ActionMenuItem[] = [];
    if (!this.isMyAccount(account)) {
      if (account.isActive) {
        actions.push({
          id: 'deactivate',
          label: this.t().usuarios.desactivar,
          danger: true,
          disabled: this.working(),
        });
      } else if (!reactivatesItself(account)) {
        actions.push({
          id: 'reactivate',
          label: this.t().usuarios.reactivar,
          disabled: this.working(),
        });
      }
      if (this.isLocal(account)) {
        actions.push({
          id: 'link',
          label: this.t().usuarios.mandarEnlace,
          disabled: this.working() || !account.isActive,
        });
      }
    }
    return actions;
  }

  protected runAction(account: Account, action: string): void {
    if (action === 'deactivate') void this.deactivate(account);
    if (action === 'reactivate') void this.reactivate(account);
    if (action === 'link') this.askByTheLink(account);
  }

  protected async deactivate(account: Account): Promise<void> {
    await this.act(async () => {
      const response = await this.users.deactivate(account.id);
      this.replace(response.user);
      return {
        variant: response.warnings?.length ? 'atencion' : 'exito',
        text: this.withNotices(this.t().usuarios.desactivadaHecha, response.warnings),
      };
    });
  }

  protected async reactivate(account: Account): Promise<void> {
    await this.act(async () => {
      const response = await this.users.activate(account.id);
      this.replace(response.user);
      return { variant: 'exito', text: this.t().usuarios.reactivadaHecha };
    });
  }

  /** Asks before sending it, saying which of the two links it is. */
  protected askByTheLink(account: Account): void {
    this.message.set(null);
    this.sendingTheLink.set(account);
  }

  protected noticeOfLink(account: Account): string {
    const key = account.hasPassword
      ? this.t().usuarios.mandarEnlaceRecuperacion
      : this.t().usuarios.mandarEnlaceAlta;

    return `${interpolate(this.t().usuarios.mandarEnlacePregunta, {
      name: `${account.name} ${account.lastName}`.trim() || account.email,
    })} ${key}`;
  }

  protected closeTheConfirmation(): void {
    this.sendingTheLink.set(null);
  }

  protected async sendLink(account: Account): Promise<void> {
    await this.act(async () => {
      const response = await this.users.sendLink(account.id);
      this.replace(response.user);
      return { variant: 'exito', text: this.t().usuarios.enlaceMandado };
    });
  }

  // ------------------------------------------------------------------ the creation form

  protected openCreation(): void {
    this.message.set(null);
    this.creation.set({
      name: '',
      lastName: '',
      email: '',
      // Support can only create users, and an Administrator starts with the most common role.
      role: 'user',
      isAdmin: false,
      origin: 'local',
    });
    this.queryDirectory.set('');
    this.resultsDirectory.set([]);
    this.personDirectory.set(null);
    this.showingCreation.set(true);
  }

  protected closeCreation(): void {
    this.showingCreation.set(false);
  }

  protected fieldOfCreation(field: 'name' | 'lastName' | 'email', value: string): void {
    this.creation.update((creation) => ({ ...creation, [field]: value }));
  }

  protected fieldOfCreationChosen(field: 'role' | 'origin', value: string): void {
    this.creation.update((creation) => ({
      ...creation,
      [field]: value,
      ...(field === 'role' && value !== 'support' && value !== 'development'
        ? { isAdmin: false }
        : {}),
    }));
    if (field === 'origin') {
      this.personDirectory.set(null);
      this.resultsDirectory.set([]);
      this.queryDirectory.set('');
    }
  }

  protected administratorOfCreation(value: boolean): void {
    this.creation.update((creation) => ({ ...creation, isAdmin: value }));
  }

  protected optionsOfRoleOfCreation() {
    return optionsOfRole(this.t(), this.rolesOfCreation());
  }

  protected optionsOfOriginOfCreation() {
    return optionsOfOrigin(this.t(), this.directoryAvailable());
  }

  protected readonly directoryCandidates = computed<readonly PersonCandidate[]>(() =>
    this.resultsDirectory().map((person) => ({
      name: person.name,
      lastName: person.lastName,
      email: person.email,
      origin: 'ad',
      username: person.username,
    })),
  );

  protected searchInDirectory(value: string): void {
    const version = ++this.versionSearchDirectory;
    this.queryDirectory.set(value);
    this.personDirectory.set(null);
    if (this.timerDirectory) clearTimeout(this.timerDirectory);
    if ([...value.trim()].length < 3) {
      this.resultsDirectory.set([]);
      return;
    }
    this.timerDirectory = setTimeout(async () => {
      this.searchingDirectory.set(true);
      try {
        const people = (await this.users.searchDirectory(value.trim())).users;
        if (version === this.versionSearchDirectory) this.resultsDirectory.set(people);
      } catch (error) {
        if (version === this.versionSearchDirectory) {
          this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
        }
      } finally {
        if (version === this.versionSearchDirectory) this.searchingDirectory.set(false);
      }
    }, WAIT_OF_SEARCH);
  }

  protected selectPerson(person: PersonCandidate): void {
    this.personDirectory.set({
      username: person.username ?? person.email,
      name: person.name,
      lastName: person.lastName,
      email: person.email,
    });
  }

  /** Creates the account and, if it goes well, closes the dialog and refreshes the list. */
  protected async create(): Promise<void> {
    const creation = this.creation();
    if (creation.origin === 'ad') {
      if (!this.personDirectory()) {
        this.message.set({ variant: 'error', text: this.t().usuarios.directorioSelecciona });
        return;
      }
      await this.createDirectory(false);
      return;
    }
    if (!creation.name.trim() || !creation.lastName.trim() || !creation.email.trim()) {
      this.message.set({ variant: 'error', text: this.t().usuarios.obligatorios });
      return;
    }

    this.working.set(true);
    this.message.set(null);

    try {
      const response = await this.users.create(creation);
      this.showingCreation.set(false);
      this.filters.set(FILTERS_EMPTY);
      this.searchBox.set('');
      await this.load();

      // `invited` false means the account exists but the link did not go out: it is said, instead
      // of leaving the person creating it believing that everything went well (docs/modules/users.md, section 5).
      const withoutLink = response.invited === false && response.user.origin === 'local';
      this.message.set({
        variant: withoutLink ? 'atencion' : 'exito',
        text: withoutLink ? this.t().usuarios.creadaSinEnlace : this.t().usuarios.creada,
      });
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }

  private async createDirectory(confirmLink: boolean): Promise<void> {
    const person = this.personDirectory();
    if (!person) return;
    this.working.set(true);
    try {
      await this.users.createFromDirectory(
        person.username,
        this.creation().role,
        Boolean(this.creation().isAdmin),
        confirmLink,
      );
      this.confirmingLink.set(false);
      this.showingCreation.set(false);
      await this.load();
      this.message.set({ variant: 'exito', text: this.t().usuarios.creada });
    } catch (error) {
      const key = errorKey(error);
      if (key === 'users.directory.linkConfirmation') this.confirmingLink.set(true);
      else this.message.set({ variant: 'error', text: this.texts.error(key) });
    } finally {
      this.working.set(false);
    }
  }

  protected confirmLink(): void {
    void this.createDirectory(true);
  }

  // ------------------------------------------------------------------ the dirty work

  private async load(): Promise<void> {
    this.loading.set(true);

    try {
      const page = await this.users.list(this.filters());
      this.accounts.set(page.users);
      this.total.set(page.total);
      this.byPage.set(page.perPage);
      this.directoryAvailable.set(page.directoryEnabled);
    } catch (error) {
      this.accounts.set([]);
      this.total.set(0);
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.loading.set(false);
    }
  }

  /** Does an action and leaves the screen informed of what happened, good or bad. */
  private readonly toast = inject(ToastService);

  private async act(action: () => Promise<ScreenMessage>): Promise<void> {
    this.working.set(true);
    this.toast.close();

    try {
      this.toast.show(await action());
    } catch (error) {
      this.toast.show({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }

  /** The account that changed, in its place in the list: without requesting the whole page again. */
  private replace(account: Account): void {
    this.accounts.update((accounts) =>
      accounts.map((current) => (current.id === account.id ? account : current)),
    );
  }

  /** A backend notice, translated, after the text of what has indeed been done. */
  private withNotices(text: string, notices: readonly string[] | undefined): string {
    if (!notices?.length) {
      return text;
    }

    return `${text} ${notices.map((key) => this.texts.error(key)).join(' ')}`;
  }
}
