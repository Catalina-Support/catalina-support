import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import type { EmailOfInstallation, EmailWritten, ResultOfEmail } from './setup.service';

/** A logo slot, as reported by the configuration. */
export interface SlotOfLogo {
  readonly filled: boolean;
  readonly fileName?: string;
  readonly size?: number;
  readonly width?: number;
  readonly height?: number;
  readonly updatedAt?: string;
}

/** The directory configuration, as it travels through the API. */
export interface Directory {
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
  /** Whether a password is stored. **The value never arrives.** */
  readonly passwordSet: boolean;
}

/** The Keycloak configuration, with the same rule for the secret. */
export interface Keycloak {
  readonly issuer: string;
  readonly internalIssuer?: string;
  readonly clientId: string;
  readonly redirectUri: string;
  readonly secretSet: boolean;
}

/**
 * The installation configuration, as reported by `GET /api/settings`
 * (`docs/modules/settings.md`).
 *
 * It is **a whole document**, not a patch: it is read at once and saved whole with a `PUT`, so each
 * card on the screen sends its own part over what was already there.
 */
export interface Configuration {
  /**
   * The installation name: what is read where it used to say "Catalina Support".
   *
   * It goes with **the brand** rather than numbering: it is what this installation is called, and it is
   * shown next to the logo on the entry screen and in the menu.
   */
  readonly name: string;
  /**
   * How the installation is entered: the method and the two configurations, **without their secrets**.
   *
   * What arrives for the service account password and the client secret are two booleans —
   * `passwordSet` and `secretSet`— never the value: they are stored to talk to the directory and do not
   * leave through the API.
   */
  readonly entryMethod: string;
  readonly directory: Directory;
  readonly keycloak: Keycloak;
  readonly mail: EmailOfInstallation;
  readonly language: string;
  readonly primaryColor: string;
  /**
   * The installation time zone, as an IANA name (`America/Guayaquil`).
   *
   * It decides how every date is read, here and in emails: stored dates remain in UTC, so changing it
   * moves no ticket, only the time at which it is read.
   */
  readonly timeZone: string;
  /**
   * The installation's public address: the base for links in emails and for the Keycloak return. The
   * application is navigated relatively, so any address that reaches it works.
   */
  readonly publicAppUrl: string;
  readonly numberPrefix: string;
  readonly mainAssignment: string;
  readonly mainNotification: string;
  readonly internalAssignment: string;
  readonly internalNotification: string;
  readonly reportOverdueCriticalHours: number;
  readonly reportOverdueHighHours: number;
  readonly reportOverdueMediumHours: number;
  readonly reportOverdueLowHours: number;
  readonly slaNotice1CriticalHours?: number;
  readonly slaNotice1HighHours?: number;
  readonly slaNotice1MediumHours?: number;
  readonly slaNotice1LowHours?: number;
  readonly slaNotice2CriticalHours?: number;
  readonly slaNotice2HighHours?: number;
  readonly slaNotice2MediumHours?: number;
  readonly slaNotice2LowHours?: number;
  readonly updatedAt: string;
  /**
   * The AI engine: its address and its model.
   *
   * Empty means "this installation has no engine": the help desk works fully without it and the two
   * ticket summaries have no text. They are the source; the environment (`AI_URL`, `AI_MODEL`) is a
   * fallback (`docs/modules/ai.md`).
   */
  readonly aiUrl: string;
  readonly aiModel: string;
  readonly ai?: ConfigurationOfIA;
  readonly brand: {
    readonly light: SlotOfLogo;
    readonly dark: SlotOfLogo;
    readonly siteIcon: SlotOfLogo;
  };
}

export interface TypeOfRequest {
  readonly code: 'incident' | 'development';
  readonly prefix: string;
  readonly active: boolean;
  readonly isDefault: boolean;
}

export interface ConfigurationOfIA {
  readonly mode: 'local' | 'remote' | 'provider' | '';
  readonly provider: string;
  readonly baseUrl: string;
  readonly model: string;
  readonly authType: 'none' | 'bearer' | 'header' | 'basic';
  readonly authHeader: string;
  readonly credentialSet: boolean;
  readonly privacyConfirmed: boolean;
  readonly tested: boolean;
  readonly accelerationMode: 'auto' | 'cpu' | 'nvidia';
}

export type ConfigurationOfIAWritten = Omit<ConfigurationOfIA, 'credentialSet' | 'tested'> & {
  readonly credential: string;
  readonly language: string;
};

export interface LocalAIModel {
  readonly id: string;
  readonly name: string;
  readonly version: string;
  readonly license: string;
  readonly source: string;
  readonly checksum: string;
  readonly downloadBytes: number;
  readonly ramBytes: number;
  readonly installed: boolean;
  readonly active: boolean;
  readonly healthy?: boolean;
  readonly downloading: boolean;
  readonly downloadedBytes: number;
  readonly error?: string;
  readonly phase: string;
  readonly partial: boolean;
}
export interface LocalAICatalog {
  readonly models: readonly LocalAIModel[];
  readonly diskAvailableBytes: number;
  readonly accelerationMode: 'auto' | 'cpu' | 'nvidia';
  readonly effectiveAcceleration: 'cpu' | 'nvidia';
  readonly deviceName: string;
  readonly fallbackReason?: string;
  readonly restarting: boolean;
}
export interface GreetingOfIA {
  readonly greeting: string;
  readonly current: string;
  readonly timeZone: string;
  readonly modelId: string;
  readonly modelName: string;
  readonly accelerationMode: string;
  readonly effectiveAcceleration: string;
  readonly deviceName: string;
  readonly fallbackReason?: string;
}

export interface DraftOfLanguage {
  readonly key: string;
  readonly sourceLanguage: string;
  readonly targetLanguage: string;
  readonly sourceSubject: string;
  readonly sourceBody: string;
  readonly draftSubject: string;
  readonly draftBody: string;
  readonly existingSubject: string;
  readonly existingBody: string;
  readonly destinationCustomized: boolean;
}

/** What was written for the directory, without the fields the API does not accept back. */
export type DirectoryWritten = Partial<Directory> & { bindPassword?: string };

/** The same for Keycloak: the written configuration with its secret, which only travels to the backend. */
export type KeycloakWritten = Partial<Keycloak> & { clientSecret?: string };

/**
 * The installation configuration: **a single service that centralizes its HTTP calls**.
 *
 * It lives in `core/services` because configuration **belongs to the installation, not to a module**:
 * it is the exception recorded in `docs/arquitectura.md`, section 4. It follows the house pattern
 * (`SetupService`): standalone, with **relative** routes and **only** to `/api/settings/**`, and one
 * method per endpoint.
 *
 * The screen keeps the state and interaction —what is being written, which card asks to save and what
 * message is shown— and requests each call here. Secrets (the directory password and the Keycloak
 * secret) **only travel to the backend**: they never come back.
 *
 * **The brand is not here**: reading the name, uploading or resetting the logo and previewing the
 * color are served by `BrandService`, which owns the resource (`/api/settings/brand`). The rest of the
 * installation configuration is here.
 */
@Injectable({ providedIn: 'root' })
export class SettingsService {
  private readonly http = inject(HttpClient);

  /** Reads the whole installation configuration. */
  async load(): Promise<Configuration> {
    return firstValueFrom(this.http.get<Configuration>('/api/settings'));
  }

  /**
   * Saves the configuration: **it is the same `PUT` for every card**.
   *
   * The document travels whole —it is not a patch— so what changes from one card to another is which
   * fields were touched before calling here, and the screen decides that, since it owns what is being
   * written.
   */
  async save(configuration: Configuration): Promise<Configuration> {
    return firstValueFrom(this.http.put<Configuration>('/api/settings', configuration));
  }

  async typesOfRequest(): Promise<{ types: readonly TypeOfRequest[] }> {
    return firstValueFrom(
      this.http.get<{ types: readonly TypeOfRequest[] }>('/api/tickets/types'),
    );
  }

  async saveTypesOfRequest(
    types: readonly TypeOfRequest[],
  ): Promise<{ types: readonly TypeOfRequest[] }> {
    return firstValueFrom(
      this.http.put<{ types: readonly TypeOfRequest[] }>('/api/tickets/types', { types }),
    );
  }

  async draftsOfLanguage(
    language: string,
    options: { manual?: boolean; confirmCommercialCost?: boolean } = {},
  ): Promise<readonly DraftOfLanguage[]> {
    const response = await firstValueFrom(
      this.http.post<{ drafts: readonly DraftOfLanguage[] }>('/api/mail/language/drafts', {
        language,
        ...options,
      }),
    );
    return response.drafts;
  }

  async applyLanguage(
    language: string,
    templates: readonly { key: string; subject: string; body: string }[],
  ): Promise<void> {
    await firstValueFrom(this.http.post('/api/mail/language/apply', { language, templates }));
  }

  /**
   * Tests the connection to the directory **with what is on screen**, before saving it.
   *
   * This prevents saving a configuration that does not work and being locked out: the test is answered
   * by the `auth` module, which knows how to talk to a directory.
   */
  async testDirectory(directory: DirectoryWritten): Promise<void> {
    await firstValueFrom(this.http.post('/api/settings/directory/test', directory));
  }

  /** The same for Keycloak: the realm is read and checked to see where its screen is. */
  async testKeycloak(keycloak: KeycloakWritten): Promise<void> {
    await firstValueFrom(this.http.post('/api/settings/keycloak/test', keycloak));
  }

  async testEmail(email: EmailWritten): Promise<ResultOfEmail> {
    return firstValueFrom(this.http.post<ResultOfEmail>('/api/settings/mail/test', email));
  }

  /**
   * Tests the AI engine **with what is on screen**: its health check is queried.
   *
   * If the address is empty, the backend tests **the stored one**, which allows checking an already
   * configured engine without writing it again.
   */
  async testEngine(url: string): Promise<void> {
    await firstValueFrom(this.http.post('/api/settings/ai/test', { url }));
  }

  async testYActivateIA(input: ConfigurationOfIAWritten): Promise<ConfigurationOfIA> {
    return firstValueFrom(this.http.post<ConfigurationOfIA>('/api/settings/ai/activate', input));
  }

  async modelsLocales(): Promise<LocalAICatalog> {
    return firstValueFrom(this.http.get<LocalAICatalog>('/api/settings/ai/models'));
  }
  async downloadModel(id: string, acceptLicense: boolean): Promise<void> {
    await firstValueFrom(
      this.http.post(`/api/settings/ai/models/${encodeURIComponent(id)}/download`, {
        acceptLicense,
      }),
    );
  }
  async activateModel(id: string): Promise<void> {
    await firstValueFrom(
      this.http.post(`/api/settings/ai/models/${encodeURIComponent(id)}/activate`, {}),
    );
  }
  async deactivateModel(id: string): Promise<void> {
    await firstValueFrom(
      this.http.post(`/api/settings/ai/models/${encodeURIComponent(id)}/deactivate`, {}),
    );
  }
  async removeModel(id: string): Promise<void> {
    await firstValueFrom(this.http.delete(`/api/settings/ai/models/${encodeURIComponent(id)}`));
  }
  async cancelDownload(id: string): Promise<void> {
    await firstValueFrom(
      this.http.delete(`/api/settings/ai/models/${encodeURIComponent(id)}/download`),
    );
  }
  async removePartial(id: string): Promise<void> {
    await firstValueFrom(
      this.http.delete(`/api/settings/ai/models/${encodeURIComponent(id)}/partial`),
    );
  }
  async testModelActive(): Promise<GreetingOfIA> {
    return firstValueFrom(this.http.post<GreetingOfIA>('/api/settings/ai/models/active/test', {}));
  }
}
