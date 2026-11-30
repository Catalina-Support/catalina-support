import {
  Component,
  HostListener,
  OnDestroy,
  computed,
  effect,
  inject,
  signal,
} from '@angular/core';
import { RouterLink } from '@angular/router';

import { TranslationService } from '../i18n/translation.service';
import { BrandService, logoOfFactory, type Brand } from '../services/brand.service';
import { SessionService } from '../services/session.service';
import { PwaInstall } from '../services/pwa-install.service';
import { PendingChanges } from '../services/pending-changes.service';
import { SetupService } from '../services/setup.service';
import type { EmailWritten } from '../services/setup.service';
import {
  SettingsService,
  type Configuration,
  type LocalAICatalog,
  type DraftOfLanguage,
  type DirectoryWritten,
  type KeycloakWritten,
  type TypeOfRequest,
} from '../services/settings.service';
import { Notice } from '../../shared/components/notice';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import { Select, type SelectOption } from '../../shared/components/select';
import { Card } from '../../shared/components/card';
import { Toast } from '../../shared/components/toast';
import { Dialog } from '../../shared/components/dialog';
import { errorKey, memoryOfError } from '../../shared/errors';
import { interpolate } from '../../shared/texts';

/**
 * The short list of time zones, **only if the browser cannot provide them**.
 *
 * `Intl.supportedValuesOf('timeZone')` exists in modern browsers and brings the whole IANA catalogue,
 * which is what we want. A browser without it —or one that advertises it and fails— keeps this dozen
 * common zones, chosen to cover local times: `America/Guayaquil` and `Etc/GMT+5`, which is its offset.
 * **The screen does not lose the ability to be configured** because of that.
 */
/** The fixed offsets, which the browser catalogue does not offer: `Etc/GMT+5` is UTC-5. */
const FIXED_OFFSETS: readonly string[] = Array.from({ length: 12 }, (_, i) => i + 1).flatMap(
  (hours) => [`Etc/GMT+${hours}`, `Etc/GMT-${hours}`],
);

const FALLBACK_ZONES: readonly string[] = [
  'UTC',
  'Etc/GMT+5',
  'America/Guayaquil',
  'America/Bogota',
  'America/Lima',
  'America/Mexico_City',
  'America/New_York',
  'America/Chicago',
  'America/Los_Angeles',
  'America/Sao_Paulo',
  'Europe/London',
  'Europe/Madrid',
  'Asia/Tokyo',
  'Australia/Sydney',
];

/**
 * The zones the browser offers, or the short list if it cannot provide them.
 *
 * It checks that it exists **and returns something**: some environments expose the function and answer
 * empty, and an empty list would leave the field with nothing to choose. When in doubt, the short list.
 */
function zonesOfBrowser(): readonly string[] {
  try {
    const supported = (Intl as unknown as { supportedValuesOf?: (key: string) => string[] })
      .supportedValuesOf;
    const zones = supported?.('timeZone');
    if (zones && zones.length > 0) {
      // **The fixed offsets are added by hand**: `Intl.supportedValuesOf` only brings canonical zones and
      // leaves out `Etc/GMT±N`, which is how "UTC-5" is expressed without daylight saving. Twelve on each
      // side are offered, and the screen shows each one's offset so it does not have to be guessed.
      return [...zones, ...FIXED_OFFSETS];
    }
  } catch {
    // A browser that advertises it but fails falls back to the short list: this must not break the screen.
  }

  return FALLBACK_ZONES;
}

/**
 * A zone text ready for search: lowercase and with the name separators (`/`, `_`, `-`) turned into
 * spaces, so "new york" finds `America/New_York`.
 */
function forSearch(text: string): string {
  return text.toLowerCase().replace(/_/g, ' ').replace(/\//g, ' ').replace(/-/g, ' ');
}

/**
 * The Settings screen: the installation brand.
 *
 * It lives in `core` because **it belongs to the installation, not to a module**: it is the exception
 * recorded in `docs/arquitectura.md`, section 4. Only an Administrator sees it, and the backend checks
 * that on every request: the route guard is convenience, not security.
 *
 * It holds **the installation name** —what is read where it used to say "Catalina Support"—, **the
 * logo** with its two slots, **the institutional color** with a preview before saving, **the language**
 * and the ticket **prefix and assignment** (`docs/modules/settings.md`).
 */
@Component({
  selector: 'app-settings-page',
  imports: [RouterLink, Notice, Button, Field, Dialog, Select, Card, Toast],
  templateUrl: './settings-page.html',
})
export class SettingsPage implements OnDestroy {
  protected readonly interpolate = interpolate;
  private readonly settings = inject(SettingsService);
  private readonly texts = inject(TranslationService);
  protected readonly pwaInstall = inject(PwaInstall);
  private readonly pendingChanges = inject(PendingChanges);
  private readonly brand = inject(BrandService);
  private readonly session = inject(SessionService);
  private readonly setup = inject(SetupService);

  protected readonly configuration = signal<Configuration | null>(null);
  protected readonly loading = signal(true);
  protected readonly saving = signal(false);
  protected readonly message = signal<{ variant: 'exito' | 'error'; text: string } | null>(null);
  protected readonly draftsLanguage = signal<readonly DraftOfLanguage[]>([]);
  protected readonly confirmationCost = signal(false);

  /** The name being typed, before it is saved. */
  protected readonly nameChosen = signal('');

  /**
   * **Whether there is something to save in the installation**: the name or the language. The card
   * holds both (owner's decision, 2026-09-29) and has a single button, so the button turns on with
   * either of them.
   */
  protected readonly changeOfInstallationPending = computed(() => {
    const configuration = this.configuration();
    if (!configuration) {
      return false;
    }

    return (
      this.nameChosen().trim() !== configuration.name || this.language() !== configuration.language
    );
  });

  /** The color being chosen, and **how it would really look**, resolved by the backend. */
  protected readonly colorChosen = signal('#1d4ed8');
  protected readonly colorResolved = signal<Brand['colors'] | null>(null);

  /** The file chosen for each slot, before uploading it. */

  protected readonly changeOfColorPending = computed(
    () =>
      this.colorChosen().toLowerCase() !== (this.configuration()?.primaryColor ?? '').toLowerCase(),
  );

  // --- How the installation is entered: the method and the two configurations ---
  protected readonly method = signal('local');
  protected readonly dirServer = signal('');
  protected readonly dirPort = signal('');
  protected readonly dirTls = signal(false);
  protected readonly dirAccount = signal('');
  protected readonly dirPassword = signal('');
  protected readonly dirBase = signal('');
  protected readonly dirFilter = signal('');
  protected readonly dirUser = signal('');
  protected readonly dirEmail = signal('');
  protected readonly dirName = signal('');
  protected readonly dirLastNames = signal('');
  protected readonly dirId = signal('');
  protected readonly kcSender = signal('');
  protected readonly kcInternal = signal('');
  protected readonly kcClient = signal('');
  protected readonly kcSecret = signal('');
  protected readonly kcReturn = signal('');
  protected readonly emailHost = signal('');
  protected readonly emailPort = signal('');
  protected readonly emailMode = signal<'starttls' | 'tls_direct' | 'plain'>('starttls');
  protected readonly emailInsecureAccepted = signal(false);
  protected readonly emailUser = signal('');
  protected readonly emailPassword = signal('');
  protected readonly emailName = signal('');
  protected readonly emailEmail = signal('');
  protected readonly emailTargetTest = signal('');

  /** Indicates whether the written fields are complete and allows showing a warning before saving. */
  protected readonly directoryConfigured = computed(
    () => this.dirServer().trim() !== '' && this.dirBase().trim() !== '',
  );

  /** The same for Keycloak: without issuer, client and return there is no path. */
  protected readonly keycloakConfigured = computed(
    () =>
      this.kcSender().trim() !== '' &&
      this.kcClient().trim() !== '' &&
      this.kcReturn().trim() !== '',
  );

  /** Whether there is something to save in how the installation is entered. */
  protected readonly changeOfEntryPending = computed(() => {
    const configuration = this.configuration();
    if (!configuration) {
      return false;
    }

    // The password and secret count **only if they have been typed**: empty means "do not change
    // it", so leaving them empty does not mark a pending change.
    return (
      this.method() !== configuration.entryMethod ||
      this.dirServer().trim() !== configuration.directory.host ||
      this.dirPort().trim() !== configuration.directory.port ||
      this.dirTls() !== configuration.directory.useTls ||
      this.dirAccount().trim() !== configuration.directory.bindDn ||
      this.dirBase().trim() !== configuration.directory.searchBase ||
      this.dirFilter().trim() !== configuration.directory.userFilter ||
      this.dirUser().trim() !== (configuration.directory.attrUsername ?? '') ||
      this.dirEmail().trim() !== configuration.directory.attrEmail ||
      this.dirName().trim() !== configuration.directory.attrName ||
      this.dirLastNames().trim() !== configuration.directory.attrLastName ||
      this.dirId().trim() !== configuration.directory.attrId ||
      this.dirPassword() !== '' ||
      this.kcSender().trim() !== configuration.keycloak.issuer ||
      this.kcInternal().trim() !== (configuration.keycloak.internalIssuer ?? '') ||
      this.kcClient().trim() !== configuration.keycloak.clientId ||
      this.kcReturn().trim() !== configuration.keycloak.redirectUri ||
      this.kcSecret() !== ''
    );
  });

  /** The installation language and numbering */
  protected readonly language = signal('es');
  protected readonly prefix = signal('');
  protected readonly typesRequest = signal<readonly TypeOfRequest[]>([]);
  protected readonly savingTypes = signal(false);
  protected readonly typesOriginales = signal('');
  private typesLoaded = false;
  protected readonly assignmentMain = signal('round_robin');
  protected readonly noticeMain = signal('assignee');
  protected readonly assignmentInternal = signal('none');
  protected readonly noticeInternal = signal('nobody');

  /**
   * The installation time zone.
   *
   * **It is chosen from the list, never typed**: the search field only filters, and what is saved is
   * the IANA name of the clicked option.
   */
  protected readonly zoneChosen = signal('');
  /** What is typed in the zone search. It is not saved: it is a magnifier, not the value. */
  protected readonly searchZone = signal('');
  /** The public address being typed, before it is saved. */
  protected readonly addressPublic = signal('');

  // --- The AI engine: the address and the model ---
  protected readonly iaAddress = signal('http://ai:8080');
  protected readonly iaModel = signal('qwen2.5-1.5b-instruct');
  protected readonly iaMode = signal<'local' | 'remote' | 'provider'>('local');
  protected readonly iaProvider = signal('local');
  protected readonly iaAuthentication = signal<'none' | 'bearer' | 'header' | 'basic'>('none');
  protected readonly iaHeader = signal('');
  protected readonly iaCredential = signal('');
  protected readonly iaPrivacy = signal(false);
  protected readonly iaAcceleration = signal<'auto' | 'cpu' | 'nvidia'>('auto');
  protected readonly iaCredentialSet = signal(false);
  protected readonly catalogIA = signal<LocalAICatalog | null>(null);
  protected readonly errorCatalogIA = signal('');
  protected readonly refreshingCatalog = signal(false);
  protected readonly licensesAccepted = signal<ReadonlySet<string>>(new Set());
  protected readonly confirmationModel = signal<{ id: string; partial: boolean } | null>(null);
  private refreshIA: ReturnType<typeof setInterval> | null = null;

  /** The zones offered: the browser ones, or the short list if it cannot provide them. */
  protected readonly zones = signal<readonly string[]>(zonesOfBrowser());

  /** The zones that pass the search. With no text, the whole list is shown, within its limit. */
  protected readonly zonesFiltered = computed(() => {
    const text = this.searchZone().trim();
    if (text === '') {
      return this.zones();
    }

    const searched = forSearch(text);
    return this.zones().filter((zone) => forSearch(zone).includes(searched));
  });

  /**
   * The current time in the chosen zone, with its offset from UTC.
   *
   * The offset comes from `Intl.DateTimeFormat` with `timeZoneName: 'shortOffset'` —this way daylight
   * saving is respected automatically, since the browser resolves it— and the time from the same
   * formatter. **If the zone is invalid, nothing is shown**: `Intl` throws and it is caught here, so an
   * odd zone in the database cannot leave the screen half-rendered.
   */
  protected readonly hourOfTheZone = computed(() => {
    const zone = this.zoneChosen().trim();
    if (zone === '') {
      return '';
    }

    try {
      const now = new Date();
      const language = this.texts.language();
      const hour = new Intl.DateTimeFormat(language, {
        hour: '2-digit',
        minute: '2-digit',
        timeZone: zone,
      }).format(now);
      const offset =
        new Intl.DateTimeFormat(language, { timeZoneName: 'shortOffset', timeZone: zone })
          .formatToParts(now)
          .find((part) => part.type === 'timeZoneName')?.value ?? '';

      return offset === ''
        ? ''
        : interpolate(this.t().configuracion.horaDeLaZona, { hour, offset });
    } catch {
      return '';
    }
  });

  /**
   * Whether the address is set and **is not encrypted**.
   *
   * The warning **blocks nothing**: it can still be saved —to test locally, for example—, but whoever
   * configures the installation must know that this way the password and session travel unencrypted.
   * Empty does not warn: there is nothing to say yet.
   */
  protected readonly addressInsecure = computed(() => {
    const address = this.addressPublic().trim();
    return address !== '' && !address.toLowerCase().startsWith('https://');
  });

  /** Chooses a zone from the list. The search field is cleared so the chosen one appears in place. */
  protected chooseZone(zone: string): void {
    this.zoneChosen.set(zone);
    this.searchZone.set('');
  }

  /** Whether there is something to save in numbering or language: with no changes, the button is off. */
  protected readonly changeOfLanguagePending = computed(
    () => this.language() !== (this.configuration()?.language ?? ''),
  );

  /** Whether there is something to save in numbering: with no changes, the button is off. */
  protected readonly changeOfNumberingPending = computed(() => {
    const configuration = this.configuration();
    if (!configuration) {
      return false;
    }

    return (
      this.assignmentMain() !== configuration.mainAssignment ||
      this.noticeMain() !== configuration.mainNotification ||
      this.assignmentInternal() !== configuration.internalAssignment ||
      this.noticeInternal() !== configuration.internalNotification
    );
  });

  protected readonly reportCritical = signal(4);
  protected readonly reportCreation = signal(24);
  protected readonly reportMedia = signal(72);
  protected readonly reportLow = signal(168);
  protected readonly reportNotice1Critical = signal(2);
  protected readonly reportNotice1Creation = signal(8);
  protected readonly reportNotice1Media = signal(36);
  protected readonly reportNotice1Low = signal(72);
  protected readonly reportNotice2Critical = signal(1);
  protected readonly reportNotice2Creation = signal(2);
  protected readonly reportNotice2Media = signal(18);
  protected readonly reportNotice2Low = signal(24);
  protected readonly changeOfReportingPending = computed(() => {
    const c = this.configuration();
    return (
      !!c &&
      (this.reportCritical() !== c.reportOverdueCriticalHours ||
        this.reportCreation() !== c.reportOverdueHighHours ||
        this.reportMedia() !== c.reportOverdueMediumHours ||
        this.reportLow() !== c.reportOverdueLowHours ||
        this.reportNotice1Critical() !== (c.slaNotice1CriticalHours ?? 2) ||
        this.reportNotice1Creation() !== (c.slaNotice1HighHours ?? 8) ||
        this.reportNotice1Media() !== (c.slaNotice1MediumHours ?? 36) ||
        this.reportNotice1Low() !== (c.slaNotice1LowHours ?? 72) ||
        this.reportNotice2Critical() !== (c.slaNotice2CriticalHours ?? 1) ||
        this.reportNotice2Creation() !== (c.slaNotice2HighHours ?? 2) ||
        this.reportNotice2Media() !== (c.slaNotice2MediumHours ?? 18) ||
        this.reportNotice2Low() !== (c.slaNotice2LowHours ?? 24))
    );
  });

  /** **Whether there is something to save in region and address**: it is the other card, with its button. */
  protected readonly changeOfRegionPending = computed(() => {
    const configuration = this.configuration();
    if (!configuration) {
      return false;
    }

    return (
      this.zoneChosen().trim() !== configuration.timeZone ||
      this.addressPublic().trim() !== configuration.publicAppUrl
    );
  });

  /** **Whether there is something to save in the AI engine**: its card, with its button. */
  protected readonly changeOfIAPending = computed(() => {
    const configuration = this.configuration();
    if (!configuration) {
      return false;
    }

    return (
      this.iaAddress().trim() !== configuration.aiUrl ||
      this.iaModel().trim() !== configuration.aiModel ||
      this.iaAcceleration() !== (configuration.ai?.accelerationMode || 'auto')
    );
  });

  /** The address of the custom logo being shown, with its stamp so the old one is not seen. */
  protected readonly versionOfTheBrand = this.brand.version;

  constructor() {
    effect(() => this.pendingChanges.mark('settings', this.pendingSections().length > 0));
    void this.load();
  }

  protected t() {
    return this.texts.texts();
  }

  /**
   * The preview address for a slot: the brand one, or that theme's factory logo.
   *
   * **The factory one that matches the slot**, not always the same: if the installation has no custom
   * logo, what appears in the dark slot is the dark factory one.
   */
  protected viewPreview(oscuro: boolean): string {
    if (!this.brand.thereAreLogoOwn()) {
      return logoOfFactory(oscuro);
    }

    return this.brand.urlOfLogo(oscuro);
  }

  protected thereAreLogoOwn(oscuro: boolean): boolean {
    const configuration = this.configuration();
    if (!configuration) {
      return false;
    }

    return oscuro ? configuration.brand.dark.filled : configuration.brand.light.filled;
  }

  protected thereAreIconOwn(): boolean {
    return this.configuration()?.brand.siteIcon.filled ?? false;
  }

  protected viewPreviewIcon(): string {
    return this.brand.urlOfIcon();
  }

  /** A size in a readable form: "203 KB", "1.2 MB". */
  protected size(bytes: number | undefined): string {
    if (!bytes) {
      return '';
    }
    return bytes < 1024 * 1024
      ? `${Math.round(bytes / 1024)} KB`
      : `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  }

  /** Chooses a file from the preview and saves it immediately. */
  protected chooseFile(oscuro: boolean, event: Event): void {
    const entry = event.target as HTMLInputElement;
    const file = entry.files?.[0] ?? null;
    if (!file) {
      return;
    }
    void this.request(
      () => this.brand.uploadLogo(oscuro, file),
      this.t().configuracion.logoSubido,
      () => {
        entry.value = '';
      },
    );
  }

  /** Removes a slot's custom logo and returns it to the factory one. */
  protected async returnToOfFactory(oscuro: boolean): Promise<void> {
    await this.request(() => this.brand.resetLogo(oscuro), this.t().configuracion.logoQuitado);
  }

  protected chooseIcon(event: Event): void {
    const entry = event.target as HTMLInputElement;
    const file = entry.files?.[0] ?? null;
    if (!file) return;
    void this.request(
      () => this.brand.uploadIcon(file),
      this.t().configuracion.iconoSubido,
      () => (entry.value = ''),
    );
  }

  protected async restoreIcon(): Promise<void> {
    await this.request(() => this.brand.resetIcon(), this.t().configuracion.iconoQuitado);
  }

  /**
   * Asks the backend how that color would look, **without saving it**.
   *
   * The preview is resolved by the backend on purpose: the rule for what is readable and what is not is
   * a single one, and keeping a copy in the frontend is the sure way for them to disagree some day.
   */
  protected async previewColor(value: string): Promise<void> {
    this.colorChosen.set(value);

    if (!/^#[0-9a-fA-F]{6}$/.test(value)) {
      this.colorResolved.set(null);
      return;
    }

    try {
      const brand = await this.brand.previewColor(value);
      this.colorResolved.set(brand.colors);
      this.applyViewPreview(brand.colors);
    } catch {
      // If the preview does not arrive, the chosen color is shown as is: the screen does not break.
      this.colorResolved.set(null);
    }
  }

  /** Saves the whole configuration, as a `PUT` requires. */
  protected async saveColor(): Promise<void> {
    const configuration = this.configuration();
    if (!configuration) {
      return;
    }

    await this.request(
      () =>
        this.settings.save({
          ...configuration,
          primaryColor: this.colorChosen(),
        }),
      this.t().configuracion.marcaGuardada,
      () => {
        this.colorResolved.set(null);
        // And the brand is read again, so the change applies across the application right away.
        void this.brand.load();
      },
    );
  }

  /**
   * Saves the installation name.
   *
   * It is a `PUT`: the whole configuration travels with the new name. **The brand is read again** on
   * save, which makes the new name visible in the menu, on the entry screen and in the browser tab
   * **without a reload** (owner's decision, 2026-09-25).
   *
   * If the field is left empty, the backend stores the factory name: that is what the field help says,
   * so no odd warning is shown.
   */
  protected async saveName(): Promise<void> {
    const configuration = this.configuration();
    if (!configuration) {
      return;
    }

    if (this.language() !== configuration.language) {
      if (this.nameChosen().trim() !== configuration.name) {
        try {
          const saved = await this.settings.save({
            ...configuration,
            name: this.nameChosen().trim(),
            language: configuration.language,
          });
          this.configuration.set(saved);
        } catch (error) {
          this.message.set({ variant: 'error', text: this.errorText(error) });
          return;
        }
      }
      await this.prepareLanguage(false, false);
      return;
    }
    await this.request(
      () =>
        this.settings.save({
          ...configuration,
          name: this.nameChosen().trim(),
          // The language only changes through the atomic application of the fourteen templates.
          language: configuration.language,
        }),
      this.t().configuracion.instalacionGuardada,
    );
  }

  protected async prepareLanguage(manual: boolean, confirmCost: boolean): Promise<void> {
    this.saving.set(true);
    this.message.set(null);
    this.confirmationCost.set(false);
    try {
      this.draftsLanguage.set(
        await this.settings.draftsOfLanguage(this.language(), {
          manual,
          confirmCommercialCost: confirmCost,
        }),
      );
    } catch (error) {
      if (errorKey(error) === 'mail.translation.costConfirmationRequired')
        this.confirmationCost.set(true);
      else this.message.set({ variant: 'error', text: this.errorText(error) });
    } finally {
      this.saving.set(false);
    }
  }

  protected editDraft(index: number, field: 'subject' | 'body', value: string): void {
    this.draftsLanguage.update((items) =>
      items.map((item, i) =>
        i === index
          ? { ...item, [field === 'subject' ? 'draftSubject' : 'draftBody']: value }
          : item,
      ),
    );
  }

  protected async applyChangeOfLanguage(): Promise<void> {
    this.saving.set(true);
    this.message.set(null);
    try {
      await this.settings.applyLanguage(
        this.language(),
        this.draftsLanguage().map((d) => ({
          key: d.key,
          subject: d.draftSubject,
          body: d.draftBody,
        })),
      );
      const current = this.configuration();
      if (current) this.configuration.set({ ...current, language: this.language() });
      this.draftsLanguage.set([]);
      await this.brand.load();
      this.message.set({ variant: 'exito', text: this.t().configuracion.instalacionGuardada });
    } catch (error) {
      this.message.set({ variant: 'error', text: this.errorText(error) });
    } finally {
      this.saving.set(false);
    }
  }

  /**
   * Saves the prefix and assignment.
   *
   * It is a `PUT`: the whole configuration travels. The prefix **does not touch already issued
   * numbers** —each ticket keeps its own— and that is warned before saving, which is everyone's doubt.
   */
  /**
   * Saves the region and address. The `PUT` sends **the whole configuration** —it is a document, not a
   * patch— so it is the same save as numbering: what changes is which button requests it and what was
   * touched.
   */
  protected async saveRegion(): Promise<void> {
    await this.saveTheConfiguration(this.t().configuracion.regionGuardada);
  }

  protected readonly changeTypesPending = computed(
    () => JSON.stringify(this.typesRequest()) !== this.typesOriginales(),
  );

  /** Pending sections, with the action that saves each one. */
  protected readonly pendingSections = computed<
    readonly { id: string; label: string; save: () => Promise<void> }[]
  >(() => {
    const texts = this.t().configuracion;
    return [
      {
        id: 'settings-installation',
        label: texts.instalacion,
        pending: this.changeOfInstallationPending(),
        save: () => this.saveName(),
      },
      {
        id: 'settings-brand',
        label: texts.marca,
        pending: this.changeOfColorPending(),
        save: () => this.saveColor(),
      },
      {
        id: 'settings-entry',
        label: texts.entrada,
        pending: this.changeOfEntryPending(),
        save: () => this.saveEntry(),
      },
      {
        id: 'settings-numbering',
        label: texts.numeracion,
        pending: this.changeOfNumberingPending(),
        save: () => this.saveNumbering(),
      },
      {
        id: 'settings-request-types',
        label: texts.tiposDeSolicitud,
        pending: this.changeTypesPending(),
        save: () => this.saveTypes(),
      },
      {
        id: 'settings-reporting',
        label: texts.reporteria,
        pending: this.changeOfReportingPending(),
        save: () => this.saveReporting(),
      },
      {
        id: 'settings-region',
        label: texts.regionYDireccion,
        pending: this.changeOfRegionPending(),
        save: () => this.saveRegion(),
      },
    ].filter((section) => section.pending) as {
      id: string;
      label: string;
      save: () => Promise<void>;
    }[];
  });

  ngOnDestroy(): void {
    this.pendingChanges.mark('settings', false);
    if (this.refreshIA) clearInterval(this.refreshIA);
  }

  /** Used by the route guard: the sticky bar knows whether there is anything to lose. */
  hasPendingChanges(): boolean {
    return this.pendingSections().length > 0;
  }

  @HostListener('window:beforeunload', ['$event'])
  protected warnBeforeLeaving(event: BeforeUnloadEvent): void {
    if (this.pendingSections().length) {
      event.preventDefault();
      event.returnValue = '';
    }
  }

  protected changePrefixType(code: string, value: string): void {
    this.typesRequest.update((types) =>
      types.map((t) => (t.code === code ? { ...t, prefix: value.toUpperCase() } : t)),
    );
  }

  protected changeActiveType(code: string, active: boolean): void {
    this.typesRequest.update((types) =>
      types.map((t) => (t.code === code ? { ...t, active: active } : t)),
    );
  }

  protected markDefault(code: string): void {
    this.typesRequest.update((types) => types.map((t) => ({ ...t, isDefault: t.code === code })));
  }

  protected async saveTypes(): Promise<void> {
    this.savingTypes.set(true);
    this.message.set(null);
    try {
      const response = await this.settings.saveTypesOfRequest(this.typesRequest());
      this.typesRequest.set(response.types);
      this.typesOriginales.set(JSON.stringify(response.types));
      this.message.set({ variant: 'exito', text: this.t().configuracion.tiposGuardados });
    } catch (error) {
      this.message.set({ variant: 'error', text: this.errorText(error) });
    } finally {
      this.savingTypes.set(false);
    }
  }

  protected async saveNumbering(): Promise<void> {
    await this.saveTheConfiguration(this.t().configuracion.numeracionGuardada);
  }

  protected async saveReporting(): Promise<void> {
    await this.saveTheConfiguration(this.t().configuracion.reporteriaGuardada);
  }

  /** Saves the AI engine: the address and the model. */
  protected async saveIA(): Promise<void> {
    this.saving.set(true);
    this.message.set(null);
    try {
      const ia = await this.settings.testYActivateIA({
        mode: this.iaMode(),
        provider: this.iaProvider(),
        baseUrl: this.iaAddress().trim(),
        model: this.iaModel().trim(),
        authType: this.iaAuthentication(),
        authHeader: this.iaHeader().trim(),
        credential: this.iaCredential(),
        privacyConfirmed: this.iaMode() === 'local' || this.iaPrivacy(),
        language: this.configuration()?.language ?? this.language(),
        accelerationMode: this.iaAcceleration(),
      });
      this.putConfigurationOfIA(ia);
      this.setup.markIAConfigured();
      this.message.set({ variant: 'exito', text: this.t().configuracion.motorGuardado });
    } catch (error) {
      this.message.set({ variant: 'error', text: this.errorText(error) });
    } finally {
      this.saving.set(false);
    }
  }

  /**
   * Saves whatever the requesting card asks for. The `PUT` sends **the whole configuration** —it is a
   * document, not a patch— so only **the confirmation message** changes, which is what the person who
   * just clicked reads.
   */
  private async saveTheConfiguration(message: string): Promise<void> {
    const configuration = this.configuration();
    if (!configuration) {
      return;
    }

    await this.request(
      () =>
        this.settings.save({
          ...configuration,
          primaryColor: this.colorChosen(),
          language: configuration.language,
          timeZone: this.zoneChosen().trim(),
          publicAppUrl: this.addressPublic().trim(),
          numberPrefix: this.prefix().trim(),
          mainAssignment: this.assignmentMain(),
          mainNotification: this.noticeMain(),
          internalAssignment: this.assignmentInternal(),
          internalNotification: this.noticeInternal(),
          reportOverdueCriticalHours: this.reportCritical(),
          reportOverdueHighHours: this.reportCreation(),
          reportOverdueMediumHours: this.reportMedia(),
          reportOverdueLowHours: this.reportLow(),
          slaNotice1CriticalHours: this.reportNotice1Critical(),
          slaNotice1HighHours: this.reportNotice1Creation(),
          slaNotice1MediumHours: this.reportNotice1Media(),
          slaNotice1LowHours: this.reportNotice1Low(),
          slaNotice2CriticalHours: this.reportNotice2Critical(),
          slaNotice2HighHours: this.reportNotice2Creation(),
          slaNotice2MediumHours: this.reportNotice2Media(),
          slaNotice2LowHours: this.reportNotice2Low(),
          // **The AI engine is also here**: it is a whole `PUT`, so the configuration is
          // sent complete with what is on screen, and saving the region does not erase what was written in
          // the engine card.
          aiUrl: this.iaAddress().trim(),
          aiModel: this.iaModel().trim(),
        }),
      message,
    );
  }

  /** The two languages of the installation. */
  protected optionsOfLanguage(): readonly SelectOption[] {
    return [
      { value: 'es', label: this.t().idioma.es, group: this.t().configuracion.idioma },
      { value: 'en', label: this.t().idioma.en, group: this.t().configuracion.idioma },
    ];
  }

  /** The assignment options: assign or do not assign, and nothing else. */
  protected optionsOfAssignment(): readonly SelectOption[] {
    return [
      {
        value: 'round_robin',
        label: this.t().configuracion.asignacionPorTurnos,
        group: this.t().configuracion.asignacion,
      },
      {
        value: 'none',
        label: this.t().configuracion.asignacionNinguna,
        group: this.t().configuracion.asignacion,
      },
    ];
  }

  /**
   * The notice options.
   *
   * **Notifying "the assignee" without assignment makes no sense** —there is nobody to notify— so that
   * option is disabled: the database does not accept it either, and the screen does not offer something
   * that would fail (`docs/modules/settings.md`, section 5).
   */
  protected optionsOfNotice(assignment: string): readonly SelectOption[] {
    const distributes = assignment === 'round_robin';

    return [
      {
        value: 'nobody',
        label: this.t().configuracion.avisoANadie,
        group: this.t().configuracion.aviso,
      },
      {
        value: 'whole_team',
        label: this.t().configuracion.avisoATodoElEquipo,
        group: this.t().configuracion.aviso,
      },
      {
        value: 'assignee',
        label: this.t().configuracion.avisoAlAsignado,
        group: this.t().configuracion.aviso,
        disabled: !distributes,
      },
    ];
  }

  /** Changing assignment drags the notice with it: without assignment, the assignee cannot be notified. */
  protected changeAssignment(type: 'principal' | 'interno', value: string): void {
    if (type === 'principal') {
      this.assignmentMain.set(value);
      if (value === 'none' && this.noticeMain() === 'assignee') {
        this.noticeMain.set('nobody');
      }
      return;
    }

    this.assignmentInternal.set(value);
    if (value === 'none' && this.noticeInternal() === 'assignee') {
      this.noticeInternal.set('nobody');
    }
  }

  /** Choosing shows the fields; the current method only changes when valid data is saved. */
  protected optionsOfMethod(): readonly SelectOption[] {
    return [
      {
        value: 'local',
        label: this.t().configuracion.metodoLocal,
        group: this.t().configuracion.metodo,
      },
      {
        value: 'ad',
        label: this.t().configuracion.metodoAD,
        group: this.t().configuracion.metodo,
      },
      {
        value: 'keycloak',
        label: this.t().configuracion.metodoKeycloak,
        group: this.t().configuracion.metodo,
      },
    ];
  }

  protected optionsOfEmail(): readonly SelectOption[] {
    return [
      {
        value: 'starttls',
        label: this.t().instalacion.correoStarttls,
        group: this.t().instalacion.correoSeguridad,
      },
      {
        value: 'tls_direct',
        label: this.t().instalacion.correoTlsDirecto,
        group: this.t().instalacion.correoSeguridad,
      },
      {
        value: 'plain',
        label: this.t().instalacion.correoSinCifrar,
        group: this.t().instalacion.correoSeguridad,
      },
    ];
  }

  protected changeModeEmail(value: string): void {
    this.emailMode.set(value as 'starttls' | 'tls_direct' | 'plain');
    if (value !== 'plain') this.emailInsecureAccepted.set(false);
  }

  protected async testEmail(): Promise<void> {
    this.saving.set(true);
    this.message.set(null);
    try {
      const result = await this.settings.testEmail(this.emailWritten());
      this.message.set({
        variant: 'exito',
        text: interpolate(this.t().instalacion.correoOk, { recipient: result.recipient }),
      });
    } catch (error) {
      this.message.set({ variant: 'error', text: this.errorText(error) });
    } finally {
      this.saving.set(false);
    }
  }

  private emailWritten(): EmailWritten {
    return {
      host: this.emailHost().trim(),
      port: this.emailPort().trim(),
      securityMode: this.emailMode(),
      insecureAccepted: this.emailMode() === 'plain' && this.emailInsecureAccepted(),
      user: this.emailUser().trim(),
      password: this.emailPassword(),
      fromName: this.emailName().trim(),
      fromEmail: this.emailEmail().trim(),
      testRecipient: this.emailTargetTest().trim(),
    };
  }

  /** The explanation of the chosen method, so it is clear what it means. */
  protected helpOfMethod(): string {
    switch (this.method()) {
      case 'ad':
        return this.t().configuracion.metodoADAyuda;
      case 'keycloak':
        return this.t().configuracion.metodoKeycloakAyuda;
      default:
        return this.t().configuracion.metodoLocalAyuda;
    }
  }

  /**
   * Saves how the installation is entered: the method and the two configurations.
   *
   * It goes in the same `PUT` as everything else —configuration is one— and **this is what makes the
   * change take effect without restarting anything**: the entry path reads the database on every
   * attempt (`docs/modules/settings.md`, section 5.8).
   */
  protected async saveEntry(): Promise<void> {
    const configuration = this.configuration();
    if (!configuration) {
      return;
    }

    await this.request(
      () =>
        this.settings.save({
          ...configuration,
          entryMethod: this.method(),
          directory: { ...configuration.directory, ...this.directoryWritten() },
          keycloak: { ...configuration.keycloak, ...this.keycloakWritten() },
        }),
      this.t().configuracion.entradaGuardada,
    );
  }

  /**
   * Tests the connection to the directory **with what is on screen**, before saving it.
   *
   * This prevents saving a configuration that does not work and being locked out: the test is answered
   * by the `auth` module, which knows how to talk to a directory
   * (`docs/modules/settings.md`, section 5.8).
   */
  protected async testDirectory(): Promise<void> {
    await this.test(
      () => this.settings.testDirectory(this.directoryWritten()),
      this.t().configuracion.directorioOk,
    );
  }

  /** The same for Keycloak: the realm is read and checked to see where its screen is. */
  protected async testKeycloak(): Promise<void> {
    await this.test(
      () => this.settings.testKeycloak(this.keycloakWritten()),
      this.t().configuracion.keycloakOk,
    );
  }

  /**
   * Tests the AI engine **with what is on screen**: its health check is queried.
   *
   * If the field is empty, the backend tests **the stored address**, which allows checking an already
   * configured engine without writing it again.
   */
  protected async testIA(): Promise<void> {
    await this.saveIA();
  }

  protected optionsOfModeIA(): readonly SelectOption[] {
    return [
      {
        value: 'local',
        label: this.t().configuracion.iaLocal,
        group: this.t().configuracion.motorDeIA,
      },
      {
        value: 'remote',
        label: this.t().configuracion.iaRemota,
        group: this.t().configuracion.motorDeIA,
      },
      {
        value: 'provider',
        label: this.t().configuracion.iaProveedor,
        group: this.t().configuracion.motorDeIA,
      },
    ];
  }
  protected changeModeIA(value: string): void {
    const mode = value as 'local' | 'remote' | 'provider';
    this.iaMode.set(mode);
    this.iaProvider.set(
      mode === 'local' ? 'local' : mode === 'remote' ? 'openai-compatible' : 'openai',
    );
    if (mode === 'local') {
      this.iaAddress.set('http://ai:8080');
      this.iaModel.set('qwen2.5-1.5b-instruct');
      this.iaAuthentication.set('none');
      this.iaPrivacy.set(false);
      void this.loadCatalogIA();
    } else {
      this.iaAddress.set('');
      this.iaAuthentication.set('bearer');
    }
  }
  protected optionsOfProviderIA(): readonly SelectOption[] {
    return ['openai', 'claude', 'deepseek', 'openai-compatible'].map((value) => ({
      value,
      label: value === 'openai-compatible' ? this.t().configuracion.iaCompatible : value,
      group: this.t().configuracion.iaProveedor,
    }));
  }
  protected optionsOfAccelerationIA(): readonly SelectOption[] {
    const t = this.t().configuracion;
    return [
      { value: 'auto', label: t.iaAceleracionAuto, group: t.iaAceleracion },
      { value: 'cpu', label: t.iaAceleracionCPU, group: t.iaAceleracion },
      { value: 'nvidia', label: t.iaAceleracionNVIDIA, group: t.iaAceleracion },
    ];
  }
  protected optionsOfModelLocal(): readonly SelectOption[] {
    return [
      {
        value: 'qwen2.5-1.5b-instruct',
        label: 'Qwen2.5 1.5B · RAM 2 GiB · disk ~1.1 GB',
        group: this.t().configuracion.iaLocal,
      },
      {
        value: 'qwen2.5-3b-instruct',
        label: 'Qwen2.5 3B · RAM 4 GiB · disk ~2.0 GB',
        group: this.t().configuracion.iaLocal,
      },
      {
        value: 'qwen2.5-7b-instruct',
        label: 'Qwen2.5 7B · RAM 6 GiB · disk ~4.7 GB',
        group: this.t().configuracion.iaLocal,
      },
    ];
  }
  protected optionsOfAuthIA(): readonly SelectOption[] {
    const t = this.t().configuracion;
    return [
      { value: 'none', label: t.iaAuth_none, group: t.iaAutenticacion },
      { value: 'bearer', label: t.iaAuth_bearer, group: t.iaAutenticacion },
      { value: 'header', label: t.iaAuth_header, group: t.iaAutenticacion },
      { value: 'basic', label: t.iaAuth_basic, group: t.iaAutenticacion },
    ];
  }
  protected formatBytes(bytes: number): string {
    return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GiB`;
  }
  protected descriptionAcceleration(catalog: LocalAICatalog): string {
    const configured =
      catalog.accelerationMode === 'auto'
        ? this.t().configuracion.iaAceleracionAuto
        : catalog.accelerationMode === 'nvidia'
          ? 'NVIDIA'
          : 'CPU';
    const effective = catalog.effectiveAcceleration === 'nvidia' ? 'NVIDIA' : 'CPU';
    return `${configured} · ${effective}${catalog.deviceName && catalog.deviceName !== effective ? ` · ${catalog.deviceName}` : ''}`;
  }
  protected acceptLicense(id: string, accepted: boolean): void {
    const next = new Set(this.licensesAccepted());
    accepted ? next.add(id) : next.delete(id);
    this.licensesAccepted.set(next);
  }
  protected async loadCatalogIA(): Promise<void> {
    if (this.refreshingCatalog()) return;
    this.refreshingCatalog.set(true);
    this.errorCatalogIA.set('');
    try {
      await this.refreshCatalog();
    } catch (error) {
      this.errorCatalogIA.set(this.errorText(error));
    } finally {
      this.refreshingCatalog.set(false);
    }
  }
  protected async downloadModel(id: string): Promise<void> {
    await this.actionIA(async () => {
      this.iaModel.set(id);
      await this.settings.downloadModel(id, this.licensesAccepted().has(id));
      await this.refreshCatalog();
    });
  }
  protected async activateModel(id: string): Promise<void> {
    await this.actionIA(async () => {
      await this.settings.activateModel(id);
      this.iaModel.set(id);
      this.iaAddress.set('http://ai:8080');
      this.catalogIA.set(await this.settings.modelsLocales());
    });
  }
  protected async deactivateModel(id: string): Promise<void> {
    await this.actionIA(async () => {
      await this.settings.deactivateModel(id);
      this.iaModel.set('');
      this.catalogIA.set(await this.settings.modelsLocales());
    });
  }
  protected requestRemoveModel(id: string): void {
    this.confirmationModel.set({ id, partial: false });
  }
  protected async cancelDownload(id: string): Promise<void> {
    await this.actionIA(async () => {
      await this.settings.cancelDownload(id);
      await this.refreshCatalog();
    });
  }
  protected requestRemovePartial(id: string): void {
    this.confirmationModel.set({ id, partial: true });
  }
  protected async confirmRemoval(): Promise<void> {
    const pending = this.confirmationModel();
    if (!pending) return;
    this.confirmationModel.set(null);
    await this.actionIA(async () => {
      if (pending.partial) {
        await this.settings.removePartial(pending.id);
        await this.refreshCatalog();
      } else {
        await this.settings.removeModel(pending.id);
        this.catalogIA.set(await this.settings.modelsLocales());
      }
    });
  }
  protected async testModelActive(): Promise<void> {
    await this.actionIA(async () => {
      const greeting = await this.settings.testModelActive();
      this.message.set({
        variant: 'exito',
        text: this.interpolate(this.t().configuracion.iaSaludo, {
          model: greeting.modelName,
          greeting: greeting.greeting,
          acceleration: `${greeting.effectiveAcceleration === 'nvidia' ? 'NVIDIA' : 'CPU'} · ${greeting.deviceName}`,
        }),
      });
    });
  }
  protected progress(model: { downloadedBytes: number; downloadBytes: number }): number {
    return model.downloadBytes > 0
      ? Math.min(100, Math.round((model.downloadedBytes * 100) / model.downloadBytes))
      : 0;
  }
  private async refreshCatalog(): Promise<void> {
    const c = await this.settings.modelsLocales();
    this.catalogIA.set(c);
    const active = c.models.find((m) => m.active);
    if (active) this.iaModel.set(active.id);
    const busy = c.models.some((m) =>
      ['downloading', 'validating', 'activating', 'testing'].includes(m.phase),
    );
    if (busy && !this.refreshIA)
      this.refreshIA = setInterval(() => void this.refreshCatalog(), 1000);
    if (!busy && this.refreshIA) {
      clearInterval(this.refreshIA);
      this.refreshIA = null;
    }
  }
  private async actionIA(action: () => Promise<void>): Promise<void> {
    this.saving.set(true);
    this.message.set(null);
    try {
      await action();
    } catch (error) {
      this.message.set({ variant: 'error', text: this.errorText(error) });
    } finally {
      this.saving.set(false);
    }
  }

  /** What was written for the directory, without the fields the API does not accept back. */
  private directoryWritten(): DirectoryWritten {
    return {
      host: this.dirServer().trim(),
      port: this.dirPort().trim(),
      useTls: this.dirTls(),
      bindDn: this.dirAccount().trim(),
      searchBase: this.dirBase().trim(),
      userFilter: this.dirFilter().trim(),
      attrUsername: this.dirUser().trim(),
      attrEmail: this.dirEmail().trim(),
      attrName: this.dirName().trim(),
      attrLastName: this.dirLastNames().trim(),
      attrId: this.dirId().trim(),
      // Empty means "do not change it", not "delete it": this is what the backend does on save.
      bindPassword: this.dirPassword(),
    };
  }

  private keycloakWritten(): KeycloakWritten {
    return {
      issuer: this.kcSender().trim(),
      internalIssuer: this.kcInternal().trim(),
      clientId: this.kcClient().trim(),
      redirectUri: this.kcReturn().trim(),
      clientSecret: this.kcSecret(),
    };
  }

  /** A connection test: it saves nothing and reports what happened in the notice above. */
  private async test(request: () => Promise<unknown>, success: string): Promise<void> {
    this.saving.set(true);
    this.message.set(null);

    try {
      await request();
      this.message.set({ variant: 'exito', text: success });
    } catch (error) {
      this.message.set({ variant: 'error', text: this.errorText(error) });
    } finally {
      this.saving.set(false);
    }
  }

  /** Undoes the preview: returns to the stored color. */
  protected discardColor(): void {
    const configuration = this.configuration();
    if (!configuration) {
      return;
    }

    this.colorChosen.set(configuration.primaryColor);
    this.colorResolved.set(null);
    this.applyViewPreview({
      light: configuration.primaryColor,
      dark: configuration.primaryColor,
      onLight: '#ffffff',
      onDark: '#0d0f12',
      isDefault: false,
    });
  }

  private async load(): Promise<void> {
    this.loading.set(true);
    try {
      const configuration = await this.settings.load();
      this.configuration.set(configuration);
      if (!this.typesLoaded) {
        try {
          const types = await this.settings.typesOfRequest();
          this.typesRequest.set(types.types);
          this.typesOriginales.set(JSON.stringify(types.types));
          this.typesLoaded = true;
        } catch {
          // The request types card stays empty; the rest of the configuration remains available.
        }
      }
      this.putEntry(configuration);
      this.putEmail(configuration);
      this.nameChosen.set(configuration.name);
      this.colorChosen.set(configuration.primaryColor);
      this.putNumbering(configuration);
      this.putReporting(configuration);
      this.putIA(configuration);
      if (configuration.ai?.mode) {
        this.putConfigurationOfIA(configuration.ai);
      }
      if (this.iaMode() === 'local') {
        await this.loadCatalogIA();
      }
    } catch (error) {
      this.message.set({ variant: 'error', text: this.errorText(error) });
    } finally {
      this.loading.set(false);
    }
  }

  /** Makes a request that returns the configuration and leaves the screen up to date. */
  private async request(
    request: () => Promise<Configuration>,
    success: string,
    after?: () => void,
  ): Promise<void> {
    this.saving.set(true);
    this.message.set(null);

    try {
      const configuration = await request();
      this.configuration.set(configuration);
      if (!this.typesLoaded) {
        try {
          const types = await this.settings.typesOfRequest();
          this.typesRequest.set(types.types);
          this.typesOriginales.set(JSON.stringify(types.types));
          this.typesLoaded = true;
        } catch {
          // The request types card stays empty; the rest of the configuration remains available.
        }
      }
      this.putEntry(configuration);
      this.putEmail(configuration);
      this.nameChosen.set(configuration.name);
      this.colorChosen.set(configuration.primaryColor);
      this.putNumbering(configuration);
      this.putReporting(configuration);
      this.putIA(configuration);
      after?.();
      this.message.set({ variant: 'exito', text: success });
      void this.brand.load();
    } catch (error) {
      this.message.set({ variant: 'error', text: this.errorText(error) });
    } finally {
      this.saving.set(false);
    }
  }

  private putReporting(c: Configuration): void {
    this.reportCritical.set(c.reportOverdueCriticalHours);
    this.reportCreation.set(c.reportOverdueHighHours);
    this.reportMedia.set(c.reportOverdueMediumHours);
    this.reportLow.set(c.reportOverdueLowHours);
    this.reportNotice1Critical.set(c.slaNotice1CriticalHours ?? 2);
    this.reportNotice1Creation.set(c.slaNotice1HighHours ?? 8);
    this.reportNotice1Media.set(c.slaNotice1MediumHours ?? 36);
    this.reportNotice1Low.set(c.slaNotice1LowHours ?? 72);
    this.reportNotice2Critical.set(c.slaNotice2CriticalHours ?? 1);
    this.reportNotice2Creation.set(c.slaNotice2HighHours ?? 2);
    this.reportNotice2Media.set(c.slaNotice2MediumHours ?? 18);
    this.reportNotice2Low.set(c.slaNotice2LowHours ?? 24);
  }

  /** Fills the numbering fields with what is stored. */
  private putNumbering(configuration: Configuration): void {
    this.language.set(configuration.language);
    this.zoneChosen.set(configuration.timeZone);
    this.addressPublic.set(configuration.publicAppUrl);
    this.prefix.set(configuration.numberPrefix);
    this.assignmentMain.set(configuration.mainAssignment);
    this.noticeMain.set(configuration.mainNotification);
    this.assignmentInternal.set(configuration.internalAssignment);
    this.noticeInternal.set(configuration.internalNotification);
  }

  /** Fills the AI engine fields with what is stored. */
  private putIA(configuration: Configuration): void {
    this.iaAddress.set(configuration.aiUrl ?? '');
    this.iaModel.set(configuration.aiModel ?? '');
  }

  private putEmail(configuration: Configuration): void {
    this.emailHost.set(configuration.mail.host);
    this.emailPort.set(configuration.mail.port);
    this.emailMode.set(configuration.mail.securityMode || 'starttls');
    this.emailInsecureAccepted.set(configuration.mail.insecureAccepted);
    this.emailUser.set(configuration.mail.user);
    this.emailPassword.set('');
    this.emailName.set(configuration.mail.fromName);
    this.emailEmail.set(configuration.mail.fromEmail);
  }

  private putConfigurationOfIA(ia: import('../services/settings.service').ConfigurationOfIA): void {
    if (ia.mode) this.iaMode.set(ia.mode);
    this.iaProvider.set(ia.provider || (ia.mode === 'provider' ? 'openai' : 'local'));
    this.iaAddress.set(ia.baseUrl || this.iaAddress());
    this.iaModel.set(ia.model || this.iaModel());
    this.iaAuthentication.set(ia.authType);
    this.iaHeader.set(ia.authHeader);
    this.iaCredential.set('');
    this.iaCredentialSet.set(ia.credentialSet);
    this.iaPrivacy.set(ia.privacyConfirmed);
    this.iaAcceleration.set(ia.accelerationMode || 'auto');
  }

  /**
   * Fills the entry fields with what is stored.
   *
   * **The password and secret are left empty on purpose**: what arrives is "one is set", never the
   * value. Typing in those fields changes it; leaving them empty leaves it untouched.
   */
  private putEntry(configuration: Configuration): void {
    this.method.set(configuration.entryMethod);
    this.dirServer.set(configuration.directory.host);
    this.dirPort.set(configuration.directory.port);
    this.dirTls.set(configuration.directory.useTls);
    this.dirAccount.set(configuration.directory.bindDn);
    this.dirPassword.set('');
    this.dirBase.set(configuration.directory.searchBase);
    this.dirFilter.set(configuration.directory.userFilter);
    this.dirUser.set(configuration.directory.attrUsername ?? '');
    this.dirEmail.set(configuration.directory.attrEmail);
    this.dirName.set(configuration.directory.attrName);
    this.dirLastNames.set(configuration.directory.attrLastName);
    this.dirId.set(configuration.directory.attrId);
    this.kcSender.set(configuration.keycloak.issuer);
    this.kcInternal.set(configuration.keycloak.internalIssuer ?? '');
    this.kcClient.set(configuration.keycloak.clientId);
    this.kcSecret.set('');
    this.kcReturn.set(configuration.keycloak.redirectUri);
  }

  /** The preview uses the theme variables: it is exactly what will be seen. */
  private applyViewPreview(colors: Brand['colors']): void {
    const root = document.documentElement.style;
    root.setProperty('--institucional-claro', colors.light);
    root.setProperty('--institucional-oscuro', colors.dark);
    root.setProperty('--institucional-texto-claro', colors.onLight);
    root.setProperty('--institucional-texto-oscuro', colors.onDark);
  }

  private errorText(error: unknown): string {
    const key = errorKey(error);
    const memory = memoryOfError(error);
    if (key === 'settings.ai.insufficientMemory' && memory) {
      return interpolate(this.texts.error(key), {
        required: this.formatBytes(memory.requiredBytes),
        available: this.formatBytes(memory.availableBytes),
      });
    }
    return this.texts.error(key);
  }
}
