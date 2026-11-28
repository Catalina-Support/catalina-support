import { HttpClient } from '@angular/common/http';
import { Injectable, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import type {
  LocalAICatalog,
  ConfigurationOfIA,
  ConfigurationOfIAWritten,
  GreetingOfIA,
} from './settings.service';

/**
 * The directory configuration as the wizard sees it: **without the password**, with `passwordSet`
 * saying whether one is stored.
 */
export interface DirectoryOfInstallation {
  readonly host: string;
  readonly port: string;
  readonly useTls: boolean;
  readonly bindDn: string;
  readonly searchBase: string;
  readonly userFilter: string;
  readonly attrUsername?: string;
  readonly attrEmail: string;
  readonly attrName: string;
  readonly attrLastName: string;
  readonly attrId: string;
  readonly passwordSet: boolean;
}

/** The same for Keycloak: the secret does not leave here, only whether one is set. */
export interface KeycloakOfInstallation {
  readonly issuer: string;
  readonly internalIssuer?: string;
  readonly clientId: string;
  readonly redirectUri: string;
  readonly secretSet: boolean;
}

/** Outgoing email, **without its password**: instead it says whether one is stored. */
export interface EmailOfInstallation {
  readonly host: string;
  readonly port: string;
  readonly securityMode: 'starttls' | 'tls_direct' | 'plain';
  readonly insecureAccepted: boolean;
  readonly user: string;
  readonly fromName: string;
  readonly fromEmail: string;
  readonly passwordSet: boolean;
}

/**
 * The installation state as reported by `GET /api/setup`
 * (`docs/primer-arranque.md`, section 2).
 *
 * **No secrets**: for the directory password, the Keycloak secret and the email password, only whether
 * one is set arrives, never the value. And **not the factory account password**: it lives in
 * `ADMIN_PASSWORD`, in the environment, and the wizard only says where it comes from.
 */
export interface InstallationState {
  readonly installed: boolean;
  readonly aiRequired: boolean;
  readonly name: string;
  readonly language: string;
  readonly primaryColor: string;
  readonly entryMethod: string;
  readonly timeZone: string;
  readonly publicAppUrl: string;
  readonly directory: DirectoryOfInstallation;
  readonly keycloak: KeycloakOfInstallation;
  readonly mail: EmailOfInstallation;
  readonly aiAvailable: boolean;
  readonly ai?: ConfigurationOfIA;
}

/**
 * What is assumed if `GET /api/setup` **does not answer**.
 *
 * **A network failure must not leave the application without a door**: if the installation does not
 * answer, the usual path —entry— is followed, which was the one before the wizard existed. That is why
 * `installed` is `true` here: with no response, nobody goes to `/setup`.
 */
const WITHOUT_RESPONSE: InstallationState = {
  installed: true,
  aiRequired: false,
  name: '',
  language: 'es',
  primaryColor: '#1d4ed8',
  entryMethod: 'local',
  timeZone: 'UTC',
  publicAppUrl: '',
  directory: {
    host: '',
    port: '',
    useTls: false,
    bindDn: '',
    searchBase: '',
    userFilter: '',
    attrUsername: '',
    attrEmail: '',
    attrName: '',
    attrLastName: '',
    attrId: '',
    passwordSet: false,
  },
  keycloak: { issuer: '', clientId: '', redirectUri: '', secretSet: false },
  mail: {
    host: '',
    port: '',
    securityMode: 'starttls',
    insecureAccepted: false,
    user: '',
    fromName: '',
    fromEmail: '',
    passwordSet: false,
  },
  aiAvailable: false,
  ai: {
    mode: '',
    provider: '',
    baseUrl: '',
    model: '',
    authType: 'none',
    authHeader: '',
    credentialSet: false,
    privacyConfirmed: false,
    tested: false,
    accelerationMode: 'auto',
  },
};

/** Step 1 of the wizard: the installation. All five steps share their shape and go one by one. */
export interface Step1 {
  readonly name: string;
  readonly language: string;
  readonly primaryColor: string;
}

export interface Step2 {
  readonly entryMethod: string;
  readonly directory: Partial<DirectoryOfInstallation> & { bindPassword?: string };
  readonly keycloak: Partial<KeycloakOfInstallation> & { clientSecret?: string };
}

export interface Step3 {
  readonly timeZone: string;
  readonly publicAppUrl: string;
}

export interface EmailWritten {
  readonly host: string;
  readonly port: string;
  readonly securityMode: 'starttls' | 'tls_direct' | 'plain';
  readonly insecureAccepted: boolean;
  readonly user: string;
  /** Empty means **"do not change it"**: the stored password never leaves through the API. */
  readonly password: string;
  readonly fromName: string;
  readonly fromEmail: string;
  readonly testRecipient?: string;
}

export interface ResultOfEmail {
  readonly status: 'ok';
  readonly recipient: string;
}

export interface Step4 {
  readonly mail: EmailWritten;
}

export interface Step5 {
  readonly ai: ConfigurationOfIAWritten;
}

/**
 * The installation state, **requested once and remembered**.
 *
 * It supports the guard in both directions: anyone reaching any screen with an unsealed installation
 * goes to `/setup`, and anyone reaching `/setup` with a sealed installation goes to entry
 * (`docs/primer-arranque.md`, sections 2 and 6).
 *
 * It lives in `core` and not in a module because **it belongs to the whole installation**: the guard
 * and the first-start screen need it before any module with a session exists.
 */
@Injectable({ providedIn: 'root' })
export class SetupService {
  private readonly http = inject(HttpClient);

  private readonly stateCurrent = signal<InstallationState | null>(null);

  /** The request in progress, so two consecutive calls do not request the state twice. */
  private inProgress: Promise<InstallationState> | null = null;

  /** The known state, or `null` while it has not been requested. */
  readonly state = this.stateCurrent.asReadonly();

  /** A valid activation from Settings immediately unlocks the existing navigation. */
  markIAConfigured(): void {
    const current = this.stateCurrent();
    if (current) {
      this.stateCurrent.set({ ...current, aiRequired: false });
    }
  }

  /**
   * The installation state, **requested at most once per start**.
   *
   * The result is stored in the signal; while the first request is in flight, other calls wait for
   * that same one. If the request fails, the "no response" state is remembered, which leads to entry
   * and blocks nothing.
   */
  async stateOfInstallation(): Promise<InstallationState> {
    const known = this.stateCurrent();
    if (known) {
      return known;
    }

    if (!this.inProgress) {
      this.inProgress = this.requestState().finally(() => {
        this.inProgress = null;
      });
    }

    return this.inProgress;
  }

  /** Whether the installation is already sealed. This is what the two guards decide on. */
  async isInstalled(): Promise<boolean> {
    return (await this.stateOfInstallation()).installed;
  }

  /** Saves step 1: the name, the language and the institutional color. */
  async saveInstallation(step: Step1): Promise<InstallationState> {
    return this.save('/api/setup/installation', step);
  }

  /** Saves step 2: how the installation is entered and its two configurations. */
  async saveEntry(step: Step2): Promise<InstallationState> {
    return this.save('/api/setup/entry', step);
  }

  /** Saves step 3: the time zone and the public address. */
  async saveLocation(step: Step3): Promise<InstallationState> {
    return this.save('/api/setup/location', step);
  }

  /**
   * Saves step 4: outgoing email.
   *
   * **It can be left unset**: if the host is empty, the backend saves nothing and lets the user
   * continue. The installation works the same, only no email is sent.
   */
  async saveEmail(step: Step4): Promise<InstallationState> {
    return this.save('/api/setup/mail', step);
  }

  /** Tests a real generation and enables mandatory AI only if it responds correctly. */
  async saveIA(step: Step5): Promise<InstallationState> {
    return this.save('/api/setup/ai', step);
  }

  async modelsLocales(): Promise<LocalAICatalog> {
    return firstValueFrom(this.http.get<LocalAICatalog>('/api/setup/ai/models'));
  }
  async downloadModel(id: string, acceptLicense: boolean): Promise<void> {
    await firstValueFrom(
      this.http.post(`/api/setup/ai/models/${encodeURIComponent(id)}/download`, { acceptLicense }),
    );
  }
  async activateModel(id: string): Promise<void> {
    await firstValueFrom(
      this.http.post(`/api/setup/ai/models/${encodeURIComponent(id)}/activate`, {}),
    );
  }
  async deactivateModel(id: string): Promise<void> {
    await firstValueFrom(
      this.http.post(`/api/setup/ai/models/${encodeURIComponent(id)}/deactivate`, {}),
    );
  }
  async removeModel(id: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/setup/ai/models/${encodeURIComponent(id)}`));
  }
  async cancelDownload(id: string): Promise<void> {
    await firstValueFrom(
      this.http.delete(`/api/setup/ai/models/${encodeURIComponent(id)}/download`),
    );
  }
  async removePartial(id: string): Promise<void> {
    await firstValueFrom(
      this.http.delete(`/api/setup/ai/models/${encodeURIComponent(id)}/partial`),
    );
  }
  async uploadLogo(oscuro: boolean, file: File): Promise<void> {
    const data = new FormData();
    data.append('logo', file, file.name);
    await firstValueFrom(
      this.http.post(`/api/setup/brand/logo?variant=${oscuro ? 'dark' : 'light'}`, data),
    );
  }
  async resetLogo(oscuro: boolean): Promise<void> {
    await firstValueFrom(
      this.http.delete(`/api/setup/brand/logo?variant=${oscuro ? 'dark' : 'light'}`),
    );
  }
  async uploadIcon(file: File): Promise<void> {
    const data = new FormData();
    data.append('icon', file, file.name);
    await firstValueFrom(this.http.post('/api/setup/brand/site-icon', data));
  }
  async resetIcon(): Promise<void> {
    await firstValueFrom(this.http.delete('/api/setup/brand/site-icon'));
  }
  async testModelActive(): Promise<GreetingOfIA> {
    return firstValueFrom(this.http.post<GreetingOfIA>('/api/setup/ai/models/active/test', {}));
  }

  /** Seals the installation: this is what stops the wizard from appearing again. */
  async finish(): Promise<InstallationState> {
    const state = await firstValueFrom(
      this.http.post<InstallationState>('/api/setup/finish', {}),
    );

    return this.adopt(state);
  }

  /**
   * Tests the step 2 connection —the directory or Keycloak, depending on the method— **with what is
   * written on screen**, before saving it.
   *
   * It saves nothing and returns no state: it answers whether the test succeeded or fails with its
   * key, like the Settings tests (`docs/primer-arranque.md`, section 3).
   */
  async testEntry(step: Step2): Promise<void> {
    await firstValueFrom(this.http.post('/api/setup/entry/test', step));
  }

  /**
   * Tests the outgoing email connection from step 4 **with what is written on screen**, before saving
   * it.
   *
   * It completes a real send to the ephemeral recipient and saves no data.
   */
  async testEmail(step: Step4): Promise<ResultOfEmail> {
    return firstValueFrom(this.http.post<ResultOfEmail>('/api/setup/mail/test', step));
  }

  /** A request that returns the new state: the wizard advances with what it is told. */
  private async save(url: string, body: object): Promise<InstallationState> {
    const state = await firstValueFrom(this.http.post<InstallationState>(url, body));

    return this.adopt(state);
  }

  /** Stores the state and returns it, so the screen can use it without reading it again. */
  private adopt(state: InstallationState): InstallationState {
    this.stateCurrent.set(state);

    return state;
  }

  /** Requests the state and, if it does not answer, leaves the "no response" one. */
  private async requestState(): Promise<InstallationState> {
    try {
      return this.adopt(await firstValueFrom(this.http.get<InstallationState>('/api/setup')));
    } catch {
      return this.adopt(WITHOUT_RESPONSE);
    }
  }
}
