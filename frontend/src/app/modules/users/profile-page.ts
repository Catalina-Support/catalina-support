import { Component, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

import { TranslationService } from '../../core/i18n/translation.service';
import { SessionService } from '../../core/services/session.service';
import { ToastService } from '../../shared/components/toast';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import { Card } from '../../shared/components/card';
import { errorKey } from '../../shared/errors';
import { labelOfRole } from './tags';
import { UsersService, type ChangesOfProfile } from './users.service';

/**
 * The own profile: your first and last names.
 *
 * It belongs to **anyone who has signed in**, and opens from your name in the menu
 * (`docs/interface-and-experience.md`, section 3.6). It is changed with `PATCH /api/users/me`, which accepts
 * those two fields and no more: not the email, not the role, not the origin, which are someone else's
 * decisions (`docs/modules/users.md`, section 8).
 *
 * **The factory account has no profile**: it is not in the accounts table and the endpoint answers 404.
 * The route guard does not let it get here, and its name in the menu leads nowhere.
 */
@Component({
  selector: 'app-profile-page',
  imports: [RouterLink, Button, Field, Card],
  templateUrl: './profile-page.html',
})
export class ProfilePage {
  private readonly users = inject(UsersService);
  private readonly texts = inject(TranslationService);
  private readonly session = inject(SessionService);
  protected readonly isAdministrator = this.session.isAdministrator;

  protected readonly saving = signal(false);
  private readonly toast = inject(ToastService);

  protected readonly name = signal(this.session.user()?.name ?? '');
  protected readonly lastNames = signal(this.session.user()?.lastName ?? '');

  /** What has been changed: it is the only thing sent. */
  protected readonly changes = computed<ChangesOfProfile>(() => {
    const who = this.session.user();
    const changes: { name?: string; lastName?: string } = {};

    if (who && this.name().trim() !== who.name) {
      changes.name = this.name().trim();
    }
    if (who && this.lastNames().trim() !== who.lastName) {
      changes.lastName = this.lastNames().trim();
    }

    return changes;
  });

  protected readonly thereAreChanges = computed(() => Object.keys(this.changes()).length > 0);

  protected t() {
    return this.texts.texts();
  }

  /** The email and role are shown, but not touched: they are read from the session, which is what counts. */
  protected email(): string {
    return this.session.user()?.email ?? '';
  }

  protected role(): string {
    const who = this.session.user();
    return who ? labelOfRole(this.t(), who.role) : '';
  }

  protected async save(): Promise<void> {
    if (!this.thereAreChanges()) {
      return;
    }

    this.saving.set(true);
    this.toast.close();

    try {
      const response = await this.users.changeProfile(this.changes());
      // The session adopts the account: the menu shows the new name immediately.
      this.session.update(response.user);
      this.name.set(response.user.name);
      this.lastNames.set(response.user.lastName);
      this.toast.show({ variant: 'exito', text: this.t().perfil.guardado });
    } catch (error) {
      this.toast.show({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.saving.set(false);
    }
  }
}
