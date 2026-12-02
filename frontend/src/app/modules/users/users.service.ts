import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';

/** An account, as the backend describes it (`docs/modules/users.md`, section 2). */
export interface Account {
  readonly id: number;
  readonly name: string;
  readonly lastName: string;
  readonly email: string;
  readonly role: string;
  readonly isAdmin?: boolean;
  readonly origin: string;
  readonly isActive: boolean;
  /** Whether it has its own password. On directory accounts it is false: theirs is not ours. */
  readonly hasPassword: boolean;
  readonly externalId?: string;
  /** When it last signed in, in ISO. Empty means it has never signed in. */
  readonly lastLoginAt?: string;
}

/** A page of accounts, with what pagination needs. */
export interface PageOfAccounts {
  readonly users: readonly Account[];
  readonly total: number;
  readonly page: number;
  readonly perPage: number;
  readonly directoryEnabled: boolean;
}

export interface PersonOfDirectory {
  readonly username: string;
  readonly name: string;
  readonly lastName: string;
  readonly email: string;
}

/** What creation and actions answer: the account, and what is worth knowing about what happened. */
export interface ResponseOfAccount {
  readonly user: Account;
  /** Whether the link email has been sent. */
  readonly invited?: boolean;
  /** Notices about something that **has indeed been done**, as keys the screen translates. */
  readonly warnings?: readonly string[];
  readonly adminEvents?: readonly AdminEvent[];
  readonly lastNormalAdmin?: boolean;
}

export interface AdminEvent {
  readonly id: number;
  readonly action: 'granted' | 'revoked';
  readonly actor: string;
  readonly createdAt: string;
  readonly acknowledged: boolean;
}

/** The list filters. Empty means "no filter". */
export interface FiltersOfAccounts {
  readonly role: string;
  readonly origin: string;
  /** `''` all, `'true'` active, `'false'` deactivated. */
  readonly active: string;
  readonly q: string;
  readonly page: number;
}

/** The starting filters: the whole list, on the first page. */
export const FILTERS_EMPTY: FiltersOfAccounts = {
  role: '',
  origin: '',
  active: '',
  q: '',
  page: 1,
};

/** What is needed to create an account. */
export interface CreationOfAccount {
  readonly name: string;
  readonly lastName: string;
  readonly email: string;
  readonly role: string;
  readonly isAdmin?: boolean;
  readonly origin: string;
}

/** What an Administrator can change on an account. */
export interface ChangesOfAccount {
  readonly name?: string;
  readonly lastName?: string;
  readonly email?: string;
  readonly role?: string;
  readonly isAdmin?: boolean;
}

/** What anyone changes in their own profile: their first and last names. */
export interface ChangesOfProfile {
  readonly name?: string;
  readonly lastName?: string;
}

/**
 * The only service of the frontend `users` module.
 *
 * **All module calls go through here**, and they all go to `/api/users/**`: it is the hard modularity
 * rule (`docs/architecture.md`, section 4). Components do not use `HttpClient`
 * directly, so the API shape is changed in a single place.
 *
 * Errors are **not translated here**: they travel as keys and the screen translates them
 * (`docs/interface-and-experience.md`, section 8).
 */
@Injectable({ providedIn: 'root' })
export class UsersService {
  private readonly http = inject(HttpClient);

  /** The list, with its filters and its pagination. */
  list(filters: FiltersOfAccounts): Promise<PageOfAccounts> {
    let params = new HttpParams().set('page', String(filters.page));

    if (filters.role) {
      params = params.set('role', filters.role);
    }
    if (filters.origin) {
      params = params.set('origin', filters.origin);
    }
    if (filters.active) {
      params = params.set('active', filters.active);
    }
    if (filters.q.trim()) {
      params = params.set('q', filters.q.trim());
    }

    return firstValueFrom(this.http.get<PageOfAccounts>('/api/users', { params: params }));
  }

  /** An account's record. Only an Administrator can request it. */
  record(id: number): Promise<ResponseOfAccount> {
    return firstValueFrom(this.http.get<ResponseOfAccount>(`/api/users/${id}`));
  }

  /** Creates an account. If it is local, the invitation link goes out at that moment. */
  create(creation: CreationOfAccount): Promise<ResponseOfAccount> {
    return firstValueFrom(this.http.post<ResponseOfAccount>('/api/users', creation));
  }

  searchDirectory(query: string): Promise<{ readonly users: readonly PersonOfDirectory[] }> {
    return firstValueFrom(
      this.http.get<{ readonly users: readonly PersonOfDirectory[] }>('/api/users/directory', {
        params: { q: query },
      }),
    );
  }

  createFromDirectory(
    username: string,
    role: string,
    isAdmin: boolean,
    confirmLink = false,
  ): Promise<ResponseOfAccount> {
    return firstValueFrom(
      this.http.post<ResponseOfAccount>('/api/users/directory', {
        username,
        role,
        isAdmin,
        confirmLink,
      }),
    );
  }

  /** Changes an account: it is for Administrators, except the first and last names, which Support can also change. */
  change(id: number, changes: ChangesOfAccount): Promise<ResponseOfAccount> {
    return firstValueFrom(this.http.patch<ResponseOfAccount>(`/api/users/${id}`, changes));
  }

  /** Changes the own profile: the first name, last name and language, and nothing else. */
  changeProfile(changes: ChangesOfProfile): Promise<ResponseOfAccount> {
    return firstValueFrom(this.http.patch<ResponseOfAccount>('/api/users/me', changes));
  }

  /** Deactivates an account. Returns, if any, the notice of what is worth knowing. */
  deactivate(id: number): Promise<ResponseOfAccount> {
    return firstValueFrom(this.http.post<ResponseOfAccount>(`/api/users/${id}/deactivate`, {}));
  }

  /** Reactivates an account. */
  activate(id: number): Promise<ResponseOfAccount> {
    return firstValueFrom(this.http.post<ResponseOfAccount>(`/api/users/${id}/activate`, {}));
  }

  /** Changes an account's origin: it is one of the two dangerous actions of the module. */
  changeOrigin(id: number, origin: string, externalId = ''): Promise<ResponseOfAccount> {
    return firstValueFrom(
      this.http.post<ResponseOfAccount>(`/api/users/${id}/origin`, { origin, externalId }),
    );
  }

  /** Sends the password link again: it is the way out for whoever did not receive the first one. */
  sendLink(id: number): Promise<ResponseOfAccount> {
    return firstValueFrom(this.http.post<ResponseOfAccount>(`/api/users/${id}/reset-password`, {}));
  }
}
