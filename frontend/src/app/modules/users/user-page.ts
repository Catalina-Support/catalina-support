import { Component, OnInit, computed, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

import { TranslationService } from '../../core/i18n/translation.service';
import { BrandService } from '../../core/services/brand.service';
import { SessionService } from '../../core/services/session.service';
import { Notice, type ScreenMessage } from '../../shared/components/notice';
import { ToastService } from '../../shared/components/toast';
import { Button } from '../../shared/components/button';
import { Icon } from '../../shared/components/icon';
import { Dialog } from '../../shared/components/dialog';
import { interpolate } from '../../shared/texts';
import { Field } from '../../shared/components/field';
import { Select } from '../../shared/components/select';
import { Card } from '../../shared/components/card';
import { errorKey } from '../../shared/errors';
import {
  ROLES,
  dateShort,
  optionsOfOrigin,
  optionsOfRole,
  reactivatesItself,
  labelOfOrigin,
  labelOfRole,
} from './tags';
import {
  UsersService,
  type AdminEvent,
  type ChangesOfAccount,
  type Account,
} from './users.service';

/**
 * An account's record: everything there is to know about it and everything that can be done with it.
 *
 * **Only an Administrator opens it** (`docs/modules/users.md`, section 4, decision 2): Support sees the
 * list, which is what they need to find whoever reports, and edits the names from there.
 *
 * The two actions that can leave someone unable to sign in —deactivating and changing the origin— **say
 * what is going to happen before doing it** (`docs/interface-and-experience.md`, section 4.4): deactivating
 * asks, and the origin change carries its explanation next to it.
 */
@Component({
  selector: 'app-user-page',
  imports: [Dialog, RouterLink, Notice, Button, Field, Icon, Select, Card],
  templateUrl: './user-page.html',
})
export class UserPage implements OnInit {
  /** The account identifier, which comes from the address (`/users/{id}`). */
  readonly id = input.required<string>();

  private readonly users = inject(UsersService);
  private readonly texts = inject(TranslationService);
  private readonly brand = inject(BrandService);
  private readonly session = inject(SessionService);

  protected readonly account = signal<Account | null>(null);
  protected readonly eventsAdministrative = signal<readonly AdminEvent[]>([]);
  protected readonly lastAdministratorNormal = signal(false);
  protected readonly loading = signal(true);
  /**
   * The confirmation for sending the link: `null` means "not asking", and a boolean says whether that
   * account **already had a password** —then the link is the recovery one, not the invitation one—.
   */
  protected readonly sendingTheLink = signal<boolean | null>(null);
  protected readonly working = signal(false);
  protected readonly message = signal<ScreenMessage | null>(null);

  // The form fields: they are edited here and saved all at once.
  protected readonly name = signal('');
  protected readonly lastNames = signal('');
  protected readonly email = signal('');
  protected readonly role = signal('user');
  protected readonly administrator = signal(false);

  /** The chosen origin, which is saved with its own action: it is not a form field. */
  protected readonly originChosen = signal('local');

  /** Whether it is asking before deactivating. */
  protected readonly askingDeactivate = signal(false);
  protected readonly askingRemoveAdmin = signal(false);

  /** What has been changed compared to what is saved: it is the only thing sent. */
  /** Whether that account reactivates itself when entering through its path (Keycloak). */
  protected readonly reactivatesItself = reactivatesItself;

  protected readonly changes = computed<ChangesOfAccount>(() => {
    const account = this.account();
    if (!account) {
      return {};
    }

    const changes: {
      name?: string;
      lastName?: string;
      email?: string;
      role?: string;
      isAdmin?: boolean;
    } = {};

    if (this.name().trim() !== account.name) {
      changes.name = this.name().trim();
    }
    if (this.lastNames().trim() !== account.lastName) {
      changes.lastName = this.lastNames().trim();
    }
    if (this.email().trim().toLowerCase() !== account.email.toLowerCase()) {
      changes.email = this.email().trim();
    }
    if (this.role() !== account.role) {
      changes.role = this.role();
    }
    if (this.administrator() !== Boolean(account.isAdmin)) {
      changes.isAdmin = this.administrator();
    }

    return changes;
  });

  /** Whether there is anything to save: without changes, the button is off. */
  protected readonly thereAreChanges = computed(() => Object.keys(this.changes()).length > 0);

  /** Whether the chosen origin differs from the one it has: it is what turns its button on. */
  protected readonly changesOrigin = computed(() => this.originChosen() !== this.account()?.origin);

  /**
   * Whether that account is the viewer's own.
   *
   * The record **does not offer deactivating your own account**: it is being left out instantly and unable to
   * return, because someone else has to reactivate you (`docs/modules/users.md`, section 7).
   */
  protected readonly isMyAccount = computed(() => this.account()?.id === this.session.user()?.id);

  ngOnInit(): void {
    void this.load();
  }

  protected t() {
    return this.texts.texts();
  }

  protected nameComplete(account: Account): string {
    return `${account.name} ${account.lastName}`.trim();
  }

  protected labelOfRole(role: string): string {
    return labelOfRole(this.t(), role);
  }

  protected labelOfOrigin(origin: string): string {
    return labelOfOrigin(this.t(), origin);
  }

  protected lastEntry(account: Account): string {
    return (
      dateShort(account.lastLoginAt, this.texts.language(), this.brand.zoneTime()) ||
      this.t().usuarios.nunca
    );
  }

  protected optionsOfRole() {
    return optionsOfRole(this.t(), ROLES);
  }

  protected optionsOfOrigin() {
    return optionsOfOrigin(this.t());
  }

  /** Saves the account data. Status and origin **do not** go through here. */
  protected async save(): Promise<void> {
    const account = this.account();
    if (!account || !this.thereAreChanges()) {
      return;
    }
    if (this.changes().isAdmin === false && this.lastAdministratorNormal()) {
      this.askingRemoveAdmin.set(true);
      return;
    }
    await this.executeSaved();
  }

  protected async confirmSaved(): Promise<void> {
    this.askingRemoveAdmin.set(false);
    await this.executeSaved();
  }

  private async executeSaved(): Promise<void> {
    const account = this.account();
    if (!account || !this.thereAreChanges()) return;
    await this.act(async () => {
      const response = await this.users.change(account.id, this.changes());
      this.put(response.user);
      return { variant: 'exito', text: this.t().usuarios.guardada };
    });
  }

  /** Deactivates the account, after asking. */
  protected async deactivate(): Promise<void> {
    const account = this.account();
    if (!account) {
      return;
    }

    await this.act(async () => {
      const response = await this.users.deactivate(account.id);
      this.put(response.user);
      this.askingDeactivate.set(false);

      if (!response.warnings?.length) {
        return { variant: 'exito', text: this.t().usuarios.desactivadaHecha };
      }

      // The notice for a directory account: it has been deactivated here, but there it is still active and
      // will sign in again by itself (docs/modules/users.md, section 7).
      const notices = response.warnings.map((key) => this.texts.error(key)).join(' ');
      return { variant: 'atencion', text: `${this.t().usuarios.desactivadaHecha} ${notices}` };
    });
  }

  /** Reactivates the account. */
  protected async reactivate(): Promise<void> {
    const account = this.account();
    if (!account) {
      return;
    }

    await this.act(async () => {
      const response = await this.users.activate(account.id);
      this.put(response.user);
      return { variant: 'exito', text: this.t().usuarios.reactivadaHecha };
    });
  }

  /** Sends the password link again: it is the way out for whoever did not receive the first one. */
  /**
   * **Asks before sending the link** (owner's decision, 2026-09-28): for an account that
   * already has a password, this button is **resetting it** —a recovery link is sent and the
   * one it had stops working—, so it cannot go out by accident. The usual dialog is used, not a
   * browser `confirm()`.
   */
  protected askByTheLink(): void {
    this.message.set(null);
    this.sendingTheLink.set(this.account()?.hasPassword ?? false);
  }

  /** The confirmation notice: it says **which of the two links** it is, since they expire differently. */
  protected noticeOfLink(): string {
    const account = this.account();
    if (!account) {
      return '';
    }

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

  /**
   * Whether that account's password is ours (owner's decision, 2026-09-29): **only on the
   * local ones**. With Active Directory or Keycloak the directory checks it, so changing the password
   * from here would be useless.
   */
  protected isLocal(account: Account): boolean {
    return account.origin === 'local';
  }

  protected async sendLink(): Promise<void> {
    const account = this.account();
    if (!account) {
      return;
    }

    await this.act(async () => {
      const response = await this.users.sendLink(account.id);
      this.put(response.user);
      return { variant: 'exito', text: this.t().usuarios.enlaceMandado };
    });
  }

  /** Changes the account's origin: the other dangerous action of the module. */
  protected async saveOrigin(): Promise<void> {
    const account = this.account();
    if (!account || !this.changesOrigin()) {
      return;
    }

    await this.act(async () => {
      const response = await this.users.changeOrigin(account.id, this.originChosen());
      this.put(response.user);
      return { variant: 'exito', text: this.t().usuarios.origenGuardado };
    });
  }

  private async load(): Promise<void> {
    const id = Number(this.id());
    if (!Number.isInteger(id) || id <= 0) {
      this.loading.set(false);
      this.message.set({ variant: 'error', text: this.texts.error('users.notFound') });
      return;
    }

    this.loading.set(true);

    try {
      const response = await this.users.record(id);
      this.put(response.user);
      this.eventsAdministrative.set(response.adminEvents ?? []);
      this.lastAdministratorNormal.set(Boolean(response.lastNormalAdmin));
    } catch (error) {
      this.account.set(null);
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.loading.set(false);
    }
  }

  /** Leaves the record with what the backend answered: the account and its fields. */
  private put(account: Account): void {
    this.account.set(account);
    this.name.set(account.name);
    this.lastNames.set(account.lastName);
    this.email.set(account.email);
    this.role.set(account.role);
    this.administrator.set(Boolean(account.isAdmin));
    this.originChosen.set(account.origin);
  }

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
}
