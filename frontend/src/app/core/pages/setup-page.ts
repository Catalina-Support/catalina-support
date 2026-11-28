import { Component, OnDestroy, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { TranslationService } from '../i18n/translation.service';
import {
  SetupService,
  type EmailWritten,
  type DirectoryOfInstallation,
  type InstallationState,
  type KeycloakOfInstallation,
} from '../services/setup.service';
import { Notice, type NoticeVariant } from '../../shared/components/notice';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import { Logo } from '../components/logo';
import { Controls } from '../components/controls';
import { Select, type SelectOption } from '../../shared/components/select';
import { Card } from '../../shared/components/card';
import { Toast } from '../../shared/components/toast';
import { Dialog } from '../../shared/components/dialog';
import { errorKey, memoryOfError } from '../../shared/errors';
import { interpolate } from '../../shared/texts';
import type { LocalAICatalog } from '../services/settings.service';
import { BrandService, type Brand } from '../services/brand.service';

/** The five steps of the wizard, in order. */
type Step = 1 | 2 | 3 | 4 | 5;

/** The same time-zone utilities used by Settings: the list and the search field. */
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

/** The zones the browser offers, or the short list if it cannot provide them. */
function zonesOfBrowser(): readonly string[] {
  try {
    const supported = (Intl as unknown as { supportedValuesOf?: (key: string) => string[] })
      .supportedValuesOf;
    const zones = supported?.('timeZone');
    if (zones && zones.length > 0) {
      return [...zones, ...FIXED_OFFSETS];
    }
  } catch {
    // A browser that advertises it but fails falls back to the short list: this must not break the screen.
  }

  return FALLBACK_ZONES;
}

/** A zone text ready for search: without separators, so "new york" finds its zone. */
function forSearch(text: string): string {
  return text.toLowerCase().replace(/_/g, ' ').replace(/\//g, ' ').replace(/-/g, ' ');
}

/** What an action answers: the notice with its shape, as in the rest of the application. */
interface Message {
  readonly variant: NoticeVariant;
  readonly text: string;
}

/**
 * The first-start view: **what is asked before the installation has a door**.
 *
 * Five steps —installation, entry, location, email and AI— plus a final summary. Each step **is saved
 * when advancing**, so closing the browser halfway loses nothing: on return, the `GET` brings what was
 * saved and the fields appear filled in (`docs/primer-arranque.md`, sections 3 and 6).
 *
 * It lives in `core` because **it belongs to the whole installation and happens before any module
 * exists**. It does not carry the menu shell —there is nothing to navigate yet— and is shown with the
 * factory brand.
 */
@Component({
  selector: 'app-setup-page',
  imports: [Notice, Button, Field, Controls, Dialog, Logo, Select, Card, Toast],
  templateUrl: './setup-page.html',
})
export class SetupPage implements OnDestroy {
  protected readonly interpolate = interpolate;
  private readonly setup = inject(SetupService);
  private readonly texts = inject(TranslationService);
  private readonly router = inject(Router);
  private readonly brand = inject(BrandService);
  private refreshIA: ReturnType<typeof setInterval> | null = null;

  /** The step being filled in, and whether the final summary is already open. */
  protected readonly step = signal<Step>(1);
  protected readonly inSummary = signal(false);

  protected readonly loading = signal(true);
  protected readonly saving = signal(false);
  protected readonly message = signal<Message | null>(null);

  /** The state with what is saved: it fills the fields when entering again. */
  protected readonly state = signal<InstallationState | null>(null);

  // --- Step 1 · the installation ---
  protected readonly name = signal('');
  protected readonly language = signal('en');
  protected readonly colorChosen = signal('#1d4ed8');
  protected readonly colorResolved = signal<Brand['colors'] | null>(null);
  protected readonly confirmationModel = signal<{ id: string; partial: boolean } | null>(null);

  // --- Step 2 · how the installation is entered ---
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

  // --- Step 3 · where it is ---
  protected readonly zoneChosen = signal('UTC');
  protected readonly searchZone = signal('');
  protected readonly addressPublic = signal('');
  protected readonly zones = signal<readonly string[]>(zonesOfBrowser());

  // --- Step 4 · email ---
  protected readonly emailHost = signal('');
  protected readonly emailPort = signal('');
  protected readonly emailMode = signal<'starttls' | 'tls_direct' | 'plain'>('starttls');
  protected readonly emailInsecureAccepted = signal(false);
  protected readonly emailUser = signal('');
  protected readonly emailPassword = signal('');
  protected readonly emailName = signal('');
  protected readonly emailEmail = signal('');
  protected readonly emailTargetTest = signal('');

  // --- Step 5 · mandatory AI ---
  protected readonly iaMode = signal<'local' | 'remote' | 'provider'>('local');
  protected readonly iaProvider = signal('local');
  protected readonly iaAddress = signal('http://ai:8080');
  protected readonly iaModel = signal('qwen2.5-1.5b-instruct');
  protected readonly iaAuthentication = signal<'none' | 'bearer' | 'header' | 'basic'>('none');
  protected readonly iaHeader = signal('');
  protected readonly iaCredential = signal('');
  protected readonly iaPrivacy = signal(false);
  protected readonly iaAcceleration = signal<'auto' | 'cpu' | 'nvidia'>('auto');
  protected readonly catalogIA = signal<LocalAICatalog | null>(null);
  protected readonly errorCatalogIA = signal('');
  protected readonly refreshingCatalog = signal(false);
  protected readonly licensesAccepted = signal<ReadonlySet<string>>(new Set());
  protected readonly logoLight = signal<File | null>(null);
  protected readonly darkLogo = signal<File | null>(null);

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
   * The current time in the chosen zone, with its offset. **If the zone is invalid, nothing is
   * shown**: an odd zone cannot leave the screen half-rendered.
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

  /** Whether the address is set and **is not encrypted**: it warns, without blocking anything. */
  protected readonly addressInsecure = computed(() => {
    const address = this.addressPublic().trim();
    return address !== '' && !address.toLowerCase().startsWith('https://');
  });

  constructor() {
    // A new installation always starts in English, even if this browser remembers another language.
    // When loading a started wizard, ponerEstado immediately applies the already saved value.
    this.texts.change('en');
    void this.load();
  }

  protected t() {
    return this.texts.texts();
  }

  /** The five steps, for the progress list. */
  protected steps(): readonly { number: Step; title: string }[] {
    const t = this.t().instalacion;
    return [
      { number: 1, title: t.paso1 },
      { number: 2, title: t.paso2 },
      { number: 3, title: t.paso3 },
      { number: 4, title: t.paso4 },
      { number: 5, title: t.paso5 },
    ];
  }

  /** "Step 2 of 4". */
  protected stepOfFour(): string {
    return interpolate(this.t().instalacion.pasoDeCuatro, {
      step: String(this.step()),
      total: '5',
    });
  }

  /** The two installation languages. */
  protected optionsOfLanguage(): readonly SelectOption[] {
    return [
      { value: 'es', label: this.t().idioma.es, group: this.t().configuracion.idioma },
      { value: 'en', label: this.t().idioma.en, group: this.t().configuracion.idioma },
    ];
  }

  /** Applies the chosen language across the application while the wizard is completed. */
  protected changeLanguage(language: string): void {
    const chosen = language === 'es' ? 'es' : 'en';
    this.language.set(chosen);
    this.texts.change(chosen);
  }

  /**
   * The three methods, **all selectable**.
   *
   * In Settings a method that is not configured is shown disabled, because one is currently in place
   * and changing it blindly would leave the installation without a door. Here it is the opposite: setup
   * is starting from scratch, and AD or Keycloak must be selectable so their fields can be filled in
   * afterwards.
   */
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
    const t = this.t().instalacion;
    return [
      { value: 'starttls', label: t.correoStarttls, group: t.correoSeguridad },
      { value: 'tls_direct', label: t.correoTlsDirecto, group: t.correoSeguridad },
      { value: 'plain', label: t.correoSinCifrar, group: t.correoSeguridad },
    ];
  }

  protected changeModeEmail(value: string): void {
    const mode = value as 'starttls' | 'tls_direct' | 'plain';
    this.emailMode.set(mode);
    if (mode !== 'plain') this.emailInsecureAccepted.set(false);
  }

  protected optionsOfModeIA(): readonly SelectOption[] {
    const t = this.t().configuracion;
    return [
      { value: 'local', label: t.iaLocal, group: t.motorDeIA },
      { value: 'remote', label: t.iaRemota, group: t.motorDeIA },
      { value: 'provider', label: t.iaProveedor, group: t.motorDeIA },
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
    await this.actionModel(async () => {
      this.iaModel.set(id);
      await this.setup.downloadModel(id, this.licensesAccepted().has(id));
      await this.refreshCatalog();
    });
  }
  protected async activateModel(id: string): Promise<void> {
    await this.actionModel(async () => {
      await this.setup.activateModel(id);
      this.iaModel.set(id);
      this.iaAddress.set('http://ai:8080');
      this.catalogIA.set(await this.setup.modelsLocales());
    });
  }
  protected async deactivateModel(id: string): Promise<void> {
    await this.actionModel(async () => {
      await this.setup.deactivateModel(id);
      this.iaModel.set('');
      this.catalogIA.set(await this.setup.modelsLocales());
    });
  }
  protected requestRemoveModel(id: string): void {
    this.confirmationModel.set({ id, partial: false });
  }
  protected async cancelDownload(id: string): Promise<void> {
    await this.actionModel(async () => {
      await this.setup.cancelDownload(id);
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
    await this.actionModel(async () => {
      if (pending.partial) {
        await this.setup.removePartial(pending.id);
        await this.refreshCatalog();
      } else {
        await this.setup.removeModel(pending.id);
        this.catalogIA.set(await this.setup.modelsLocales());
      }
    });
  }
  protected progress(model: { downloadedBytes: number; downloadBytes: number }): number {
    return model.downloadBytes > 0
      ? Math.min(100, Math.round((model.downloadedBytes * 100) / model.downloadBytes))
      : 0;
  }
  protected modelLocalReady(): boolean {
    return !!this.catalogIA()?.models.some((m) => m.active && m.healthy);
  }
  protected chooseLogo(oscuro: boolean, event: Event): void {
    const file = (event.target as HTMLInputElement).files?.[0] ?? null;
    oscuro ? this.darkLogo.set(file) : this.logoLight.set(file);
    if (file) void this.uploadLogo(oscuro, file);
  }
  private async uploadLogo(oscuro: boolean, file: File): Promise<void> {
    await this.actionModel(async () => {
      await this.setup.uploadLogo(oscuro, file);
      await this.brand.load();
    });
  }
  protected async restoreLogo(oscuro: boolean): Promise<void> {
    await this.actionModel(async () => {
      await this.setup.resetLogo(oscuro);
      await this.brand.load();
    });
  }
  protected chooseIcon(event: Event): void {
    const entry = event.target as HTMLInputElement;
    const file = entry.files?.[0] ?? null;
    if (file) void this.uploadIcon(file, entry);
  }
  private async uploadIcon(file: File, entry: HTMLInputElement): Promise<void> {
    await this.actionModel(async () => {
      await this.setup.uploadIcon(file);
      entry.value = '';
      await this.brand.sync();
    });
  }
  protected async restoreIcon(): Promise<void> {
    await this.actionModel(async () => {
      await this.setup.resetIcon();
      await this.brand.sync();
    });
  }
  protected thereAreIconOwn(): boolean {
    return this.brand.brand()?.logo.siteIcon.filled ?? false;
  }
  protected urlIcon(): string {
    return this.brand.urlOfIcon();
  }
  protected urlLogo(oscuro: boolean): string {
    return this.brand.urlOfLogo(oscuro);
  }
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
      this.colorResolved.set(null);
    }
  }
  protected async testModelActive(): Promise<void> {
    await this.actionModel(async () => {
      const greeting = await this.setup.testModelActive();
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
  private async refreshCatalog(): Promise<void> {
    const catalog = await this.setup.modelsLocales();
    this.catalogIA.set(catalog);
    const active = catalog.models.find((m) => m.active);
    if (active) this.iaModel.set(active.id);
    const busy = catalog.models.some((m) =>
      ['downloading', 'validating', 'activating', 'testing'].includes(m.phase),
    );
    if (busy && !this.refreshIA)
      this.refreshIA = setInterval(() => void this.refreshCatalog(), 1000);
    if (!busy && this.refreshIA) {
      clearInterval(this.refreshIA);
      this.refreshIA = null;
    }
  }
  ngOnDestroy(): void {
    if (this.refreshIA) clearInterval(this.refreshIA);
  }
  private async actionModel(action: () => Promise<void>): Promise<void> {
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

  /** The explanation of the chosen method. */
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

  /** The method name, for the summary. */
  protected nameOfMethod(): string {
    switch (this.method()) {
      case 'ad':
        return this.t().configuracion.metodoAD;
      case 'keycloak':
        return this.t().configuracion.metodoKeycloak;
      default:
        return this.t().configuracion.metodoLocal;
    }
  }

  /** The language name, for the summary. */
  protected nameOfLanguage(): string {
    return this.language() === 'en' ? this.t().idioma.en : this.t().idioma.es;
  }

  /** Chooses a zone from the list and clears the search field. */
  protected chooseZone(zone: string): void {
    this.zoneChosen.set(zone);
    this.searchZone.set('');
  }

  /** Saves the current step and advances. After the fifth, the summary opens. */
  protected async next(): Promise<void> {
    const saved = await this.saveStep(this.step());
    if (!saved) {
      return;
    }

    // If saving reveals that the installation was already sealed —someone completed it from another
    // place— setup does not continue: it goes to entry.
    if (this.state()?.installed) {
      await this.router.navigate(['/login']);
      return;
    }

    if (this.step() === 5) {
      this.inSummary.set(true);
      return;
    }

    const next = (this.step() + 1) as Step;
    this.step.set(next);
    if (next === 5 && this.iaMode() === 'local') {
      void this.loadCatalogIA();
    }
  }

  /** Goes back without saving: what was written stays where it is. */
  protected previous(): void {
    if (this.inSummary()) {
      this.inSummary.set(false);
      return;
    }

    if (this.step() > 1) {
      this.step.set((this.step() - 1) as Step);
    }
  }

  /** Seals the installation and leads to entry, where sign-in finally happens. */
  protected async finish(): Promise<void> {
    this.saving.set(true);
    this.message.set(null);

    try {
      await this.setup.finish();
      await this.router.navigate(['/login']);
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.saving.set(false);
    }
  }

  /**
   * Tests the step 2 connection **with what is on screen**, before saving it.
   *
   * It tests whatever matches the chosen method —the directory with AD and the realm with Keycloak—
   * and **saves nothing**: it prevents finishing setup with a door that does not work. It is answered
   * by the same module as the Settings test (`docs/primer-arranque.md`, section 3).
   */
  protected async testEntry(): Promise<void> {
    const t = this.t().configuracion;
    await this.test(
      () =>
        this.setup.testEntry({
          entryMethod: this.method(),
          directory: this.directoryWritten(),
          keycloak: this.keycloakWritten(),
        }),
      this.method() === 'keycloak' ? t.keycloakOk : t.directorioOk,
    );
  }

  /**
   * Tests the step 4 email connection **with what is on screen**, before saving it.
   *
   * It completes the real send to the ephemeral recipient and saves no data.
   */
  protected async testEmail(): Promise<void> {
    this.saving.set(true);
    this.message.set(null);
    try {
      const result = await this.setup.testEmail({
        mail: { ...this.emailWritten(), testRecipient: this.emailTargetTest().trim() },
      });
      this.message.set({
        variant: 'exito',
        text: interpolate(this.t().instalacion.correoOk, { recipient: result.recipient }),
      });
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.saving.set(false);
    }
  }

  /** A connection test: it saves nothing and reports what happened in the notice above. */
  private async test(request: () => Promise<unknown>, success: string): Promise<void> {
    this.saving.set(true);
    this.message.set(null);

    try {
      await request();
      this.message.set({ variant: 'exito', text: success });
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.saving.set(false);
    }
  }

  /** Loads the state —already requested by the guard— and fills the fields with what is saved. */
  private async load(): Promise<void> {
    this.loading.set(true);

    try {
      this.putState(await this.setup.stateOfInstallation());
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.loading.set(false);
    }
  }

  /** Saves a step and leaves the new state in place. Returns whether it succeeded. */
  private async saveStep(step: Step): Promise<boolean> {
    this.saving.set(true);
    this.message.set(null);

    try {
      const state = await (step === 1
        ? this.setup.saveInstallation({
            name: this.name().trim(),
            language: this.language(),
            primaryColor: this.colorChosen(),
          })
        : step === 2
          ? this.setup.saveEntry({
              entryMethod: this.method(),
              directory: this.directoryWritten(),
              keycloak: this.keycloakWritten(),
            })
          : step === 3
            ? this.setup.saveLocation({
                timeZone: this.zoneChosen().trim(),
                publicAppUrl: this.addressPublic().trim(),
              })
            : step === 4
              ? this.setup.saveEmail({ mail: this.emailWritten() })
              : this.setup.saveIA({
                  ai: {
                    mode: this.iaMode(),
                    provider: this.iaProvider(),
                    baseUrl: this.iaAddress().trim(),
                    model: this.iaModel().trim(),
                    authType: this.iaAuthentication(),
                    authHeader: this.iaHeader().trim(),
                    credential: this.iaCredential(),
                    privacyConfirmed: this.iaMode() === 'local' || this.iaPrivacy(),
                    language: this.language(),
                    accelerationMode: this.iaAcceleration(),
                  },
                }));

      this.putState(state, false);
      return true;
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
      return false;
    } finally {
      this.saving.set(false);
    }
  }

  /** What was written for the directory, without the fields the API does not accept back. */
  private directoryWritten(): Partial<DirectoryOfInstallation> & { bindPassword?: string } {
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
      // Empty means "do not change it": the stored password never leaves through the API.
      bindPassword: this.dirPassword(),
    };
  }

  private keycloakWritten(): Partial<KeycloakOfInstallation> & { clientSecret?: string } {
    return {
      issuer: this.kcSender().trim(),
      internalIssuer: this.kcInternal().trim(),
      clientId: this.kcClient().trim(),
      redirectUri: this.kcReturn().trim(),
      clientSecret: this.kcSecret(),
    };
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
    };
  }

  /**
   * Fills the fields with what is saved.
   *
   * **Passwords are left empty on purpose**: what arrives is "one is set", never the value. Typing in
   * those fields changes it; leaving them empty leaves it untouched.
   *
   * With `conservarEscrito` false —the normal case on save— the fields are filled with what the backend
   * answered, which is the truth of what is stored.
   */
  private putState(state: InstallationState, keepWritten = true): void {
    this.state.set(state);

    if (keepWritten) {
      this.name.set(state.name);
      this.changeLanguage(state.language || 'en');
      this.colorChosen.set(state.primaryColor || '#1d4ed8');
      void this.previewColor(this.colorChosen());
    }

    this.method.set(state.entryMethod || 'local');
    this.dirServer.set(state.directory.host);
    this.dirPort.set(state.directory.port);
    this.dirTls.set(state.directory.useTls);
    this.dirAccount.set(state.directory.bindDn);
    this.dirPassword.set('');
    this.dirBase.set(state.directory.searchBase);
    this.dirFilter.set(state.directory.userFilter);
    this.dirUser.set(state.directory.attrUsername ?? '');
    this.dirEmail.set(state.directory.attrEmail);
    this.dirName.set(state.directory.attrName);
    this.dirLastNames.set(state.directory.attrLastName);
    this.dirId.set(state.directory.attrId);
    this.kcSender.set(state.keycloak.issuer);
    this.kcInternal.set(state.keycloak.internalIssuer ?? '');
    this.kcClient.set(state.keycloak.clientId);
    this.kcSecret.set('');
    this.kcReturn.set(state.keycloak.redirectUri);
    this.zoneChosen.set(state.timeZone || 'UTC');
    this.addressPublic.set(state.publicAppUrl);
    this.emailHost.set(state.mail.host);
    this.emailPort.set(state.mail.port);
    this.emailMode.set(state.mail.securityMode || 'starttls');
    this.emailInsecureAccepted.set(state.mail.insecureAccepted ?? false);
    this.emailUser.set(state.mail.user);
    this.emailPassword.set('');
    this.emailName.set(state.mail.fromName);
    this.emailEmail.set(state.mail.fromEmail);
    const ia = state.ai;
    if (ia?.mode) this.iaMode.set(ia.mode);
    this.iaProvider.set(ia?.provider || 'local');
    this.iaAddress.set(ia?.baseUrl || 'http://ai:8080');
    this.iaModel.set(ia?.model || 'qwen2.5-1.5b-instruct');
    this.iaAuthentication.set(ia?.authType || 'none');
    this.iaHeader.set(ia?.authHeader || '');
    this.iaCredential.set('');
    this.iaPrivacy.set(ia?.privacyConfirmed ?? false);
    this.iaAcceleration.set(ia?.accelerationMode || 'auto');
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

  private applyViewPreview(colors: Brand['colors']): void {
    const root = document.documentElement.style;
    root.setProperty('--institucional-claro', colors.light);
    root.setProperty('--institucional-oscuro', colors.dark);
    root.setProperty('--institucional-texto-claro', colors.onLight);
    root.setProperty('--institucional-texto-oscuro', colors.onDark);
  }
}
