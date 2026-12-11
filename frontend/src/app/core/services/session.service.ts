import { HttpClient } from '@angular/common/http';
import { Injectable, computed, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';

import { TranslationService } from '../i18n/translation.service';

/** Who is signed in, as the backend reports it. */
export interface User {
  readonly id: number;
  readonly name: string;
  readonly lastName: string;
  readonly email: string;
  readonly role: string;
  readonly isAdmin?: boolean;
  readonly canCreateTickets?: boolean;
  readonly origin: string;
  readonly factory: boolean;
  readonly adminEvents?: readonly AdminEvent[];
}

export interface AdminEvent {
  readonly id: number;
  readonly action: 'granted' | 'revoked';
  readonly actor: string;
  readonly createdAt: string;
}

interface EntryResponse {
  token: string;
  expiresAt: string;
  user: User;
}

interface MeResponse {
  user: User;
}

/**
 * How this installation is entered. The backend says so, since it owns that information.
 *
 * It carries the **method** —`local`, `ad` or `keycloak`— and which of the three paths is open. The
 * three booleans remain because the entry screen must not know the names: with the method set to AD
 * the form is the usual one, and with Keycloak there is no form
 * (docs/modules/settings.md, section 5.8).
 */
export interface EntryPaths {
  readonly method: string;
  readonly local: boolean;
  readonly ad: boolean;
  readonly keycloak: boolean;
}

/**
 * What people can change about their own account.
 *
 * It is what `PATCH /api/users/me` returns, and the only thing the session adopts: the identifier and
 * the factory flag remain the ones it already knew.
 */
export type DataOfTheAccount = Pick<
  User,
  'name' | 'lastName' | 'email' | 'role' | 'origin'
>;

/** Where the token lives: in `localStorage`, because the session travels in an explicit header. */
const TOKEN_KEY = 'catalina-support.token';

/**
 * The session: the token, who is signed in and with which role.
 *
 * It lives in `core` and not in the `auth` module because everyone needs it: the route guard, the
 * interceptor and the shell. It is the already-planned exception for the session
 * (docs/architecture.md, section 4, rule 5; docs/modules/auth.md, section 9).
 *
 * **The token is always read from storage, never kept in memory**: this way, signing out in one tab
 * leaves the others without a session as soon as they make a request.
 */
@Injectable({ providedIn: 'root' })
export class SessionService {
  private readonly http = inject(HttpClient);
  private readonly texts = inject(TranslationService);

  /**
   * The token, as a signal.
   *
   * **It must be a signal and not a loose read**: if `hayToken` were computed by reading storage
   * without depending on anything, it would keep the first value forever —`computed` only recalculates
   * when something it depends on changes— and the guard would still say "there is no session" after
   * signing in.
   */
  private readonly tokenCurrent = signal<string | null>(readTokenOfStorage());

  private readonly userCurrent = signal<User | null>(null);
  private readonly checked = signal(false);
  private readonly expired = signal(false);

  /**
   * The entry paths of this installation, which are requested once.
   *
   * The entry screen needs them **not to offer a button that leads to an error**: if this installation
   * does not have Keycloak, there is no button (docs/modules/auth.md, decision 27). It is requested
   * without a session and without blocking anyone: until the answer arrives there is no button, which
   * is the same as saying "this installation does not have it".
   */
  private readonly pathsCurrent = signal<EntryPaths>({
    method: 'local',
    local: true,
    ad: false,
    keycloak: false,
  });

  /** Who is signed in, or nothing if nobody is. */
  readonly user = this.userCurrent.asReadonly();
  readonly noticeAdministrative = computed(() => this.userCurrent()?.adminEvents?.[0] ?? null);

  /** Whether the backend has already been asked who it is: this avoids showing the entry screen
   *  for half a second to someone who does have a session. */
  readonly checkedTheSession = this.checked.asReadonly();

  /** Whether there is a token. It does not say it is valid: the backend says that. */
  readonly thereAreToken = computed(() => this.tokenCurrent() !== null);

  /** Whether the session ended without anyone signing out: this makes the entry screen
   *  warn instead of appearing as if nothing happened. */
  readonly sessionExpired = this.expired.asReadonly();

  readonly isAdministrator = computed(() => {
    const user = this.userCurrent();
    return (
      user?.role === 'administrator' ||
      (user?.isAdmin === true && (user.role === 'support' || user.role === 'development'))
    );
  });
  readonly isSupport = computed(() => {
    const role = this.userCurrent()?.role;
    return role === 'support' || this.userCurrent()?.isAdmin === true;
  });

  async closeNoticeAdministrative(id: number): Promise<void> {
    await firstValueFrom(
      this.http.post(`/api/users/me/admin-events/${id}/acknowledge`, {}),
    );
    this.userCurrent.update((user) =>
      user
        ? { ...user, adminEvents: user.adminEvents?.filter((event) => event.id !== id) }
        : user,
    );
  }

  /**
   * The current token, read **from storage every time**, not from memory.
   *
   * This is what makes signing out in one tab leave the others without a session as soon as they make
   * a request. If what is stored is not what this tab believed, the signal is updated: this way the
   * interface learns about a change made from outside.
   */
  token(): string | null {
    const saved = readTokenOfStorage();
    if (saved !== this.tokenCurrent()) {
      this.tokenCurrent.set(saved);
    }
    return saved;
  }

  /** Signs in with email and password. If they are invalid, the screen reports the error. */
  async signIn(email: string, password: string): Promise<void> {
    const response = await firstValueFrom(
      this.http.post<EntryResponse>('/api/auth/login', { email, password }),
    );

    this.saveToken(response.token);
    this.receiveUser(response.user);
    this.expired.set(false);
  }

  /**
   * Asks the backend who it is, which is what the frontend does on start.
   *
   * If the token is no longer valid, the interceptor clears it and this call fails: the guard sends
   * the user to the entry screen.
   */
  async check(): Promise<User | null> {
    if (!this.token()) {
      this.checked.set(true);
      return null;
    }

    try {
      const response = await firstValueFrom(this.http.get<MeResponse>('/api/auth/me'));
      this.receiveUser(response.user);
      return response.user;
    } catch {
      // The interceptor has already cleared the session and marked it as expired.
      this.forget(true);
      return null;
    } finally {
      this.checked.set(true);
    }
  }

  /** Signs out. The token cannot be revoked, so this clears it here and notifies the backend. */
  async exit(): Promise<void> {
    try {
      await firstValueFrom(this.http.post('/api/auth/logout', {}));
    } catch {
      // Even if the backend does not answer, sign-out happens here: the session belongs to the browser.
    }
    this.forget();
  }

  /** The entry paths this installation has. */
  readonly paths = this.pathsCurrent.asReadonly();

  /**
   * Asks the backend which entry paths exist.
   *
   * It is public and carries no data about anyone; if it fails, the service keeps what it already knew
   * —the local path— and the screen does not offer what it cannot verify.
   */
  async loadPaths(): Promise<void> {
    try {
      const paths = await firstValueFrom(this.http.get<EntryPaths>('/api/auth/methods'));
      this.pathsCurrent.set(paths);
    } catch {
      // With no response the local path remains, since it always exists.
    }
  }

  /**
   * Adopts the token carried by the Keycloak return.
   *
   * Keycloak sends the browser back to the entry screen **with the token in the fragment**, which does
   * not travel to the server; the screen reads it, stores it here and removes the fragment from the
   * address (docs/modules/auth.md, decisions 13 and 30).
   */
  adoptToken(token: string): void {
    this.saveToken(token);
    this.expired.set(false);
  }

  /** Requests the recovery link. The response is the same whether the account exists or not. */
  requestLink(email: string): Promise<unknown> {
    return firstValueFrom(this.http.post('/api/auth/password/forgot', { email }));
  }

  /**
   * Adopts the account data that just changed.
   *
   * This is what makes the name and language in the side menu current as soon as someone changes their
   * profile, without signing in again (`docs/modules/users.md`, section 8).
   *
   * It keeps the fields people can change: **the identifier and the factory flag are not reported by
   * the `users` module**, which returns only accounts from the table —and the factory account is not
   * in it— so the session sets them, since it knows them.
   */
  update(account: DataOfTheAccount): void {
    const current = this.userCurrent();
    if (!current) {
      return;
    }

    this.receiveUser({ ...current, ...account });
  }

  /** Sets the password with the token from the link. */
  setPassword(token: string, password: string): Promise<unknown> {
    return firstValueFrom(this.http.post('/api/auth/password/reset', { token, password }));
  }

  /** Changes the current password, with the current one. */
  changePassword(currentPassword: string, password: string): Promise<unknown> {
    return firstValueFrom(
      this.http.post('/api/auth/password/change', { currentPassword, password }),
    );
  }

  /**
   * Clears the session in this browser.
   *
   * `caducada` distinguishes the two ways of ending up without a session: signing out on purpose —and
   * then there is nothing to explain— or the backend saying that token is no longer valid.
   */
  forget(expired = false): void {
    writeToken(null);
    this.tokenCurrent.set(null);
    this.userCurrent.set(null);
    this.checked.set(true);
    this.expired.set(expired);
  }

  private saveToken(token: string): void {
    writeToken(token);
    this.tokenCurrent.set(token);
  }

  private receiveUser(user: User): void {
    this.userCurrent.set(user);
  }
}

function readTokenOfStorage(): string | null {
  try {
    return localStorage.getItem(TOKEN_KEY);
  } catch {
    return null;
  }
}

function writeToken(token: string | null): void {
  try {
    if (token === null) {
      localStorage.removeItem(TOKEN_KEY);
    } else {
      localStorage.setItem(TOKEN_KEY, token);
    }
  } catch {
    // Without storage (private mode, for example) the session does not last, but the application keeps working.
  }
}
