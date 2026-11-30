import { HttpClient } from '@angular/common/http';
import { Injectable, OnDestroy, computed, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';

// **Type only**: what uploading and resetting a logo return is the whole configuration
// document, because that is what the backend answers. There is no runtime dependency on the other service.
import { type Configuration } from './settings.service';
import { TranslationService } from '../i18n/translation.service';
import { pwaLanguage, pwaName } from '../pwa';

/** The installation brand, as the backend reports it (docs/modules/settings.md). */
export interface Brand {
  /**
   * The installation name: the institution, company or team.
   *
   * **It is the text that replaces "Catalina Support"** on the entry screen, in the side menu and in
   * the browser tab. An Administrator configures it in Settings, and it travels with the brand because
   * it is needed **before anyone signs in**.
   */
  readonly name: string;
  /**
   * The system version, **without the `v`**: the interface adds the `v` when showing it.
   *
   * It is software data, not institution data, so it is not configurable: the backend writes it in its
   * code and it travels here because **the brand is what the application requests on start**, so the
   * menu and entry screen do not need a second call
   * (`docs/modules/settings.md`, section 5.9).
   */
  readonly version: string;
  readonly license?: string;
  readonly sourceUrl?: string;
  readonly development?: boolean;
  readonly environmentDevelopment?: boolean;
  readonly siteIconRaster?: boolean;
  readonly language?: string;
  readonly settingsVersion?: number;
  readonly sharedEnvironment?: boolean;
  readonly sharedNotice?: string;
  readonly sharedReset?: string;
  /**
   * The installation time zone, **as an IANA name** (`America/Guayaquil`).
   *
   * **It decides how every date is read**, in the interface and in emails: stored dates remain in UTC,
   * and changing the zone moves no ticket, only the time at which they are read. It travels with the
   * brand because **the brand is what the application requests on start**, and the first ticket list
   * already needs the zone.
   */
  readonly timeZone: string;
  readonly primaryColor: string;
  readonly colors: {
    readonly light: string;
    readonly dark: string;
    readonly onLight: string;
    readonly onDark: string;
    readonly isDefault: boolean;
  };
  readonly logo: {
    readonly light: { readonly filled: boolean };
    readonly dark: { readonly filled: boolean };
    readonly siteIcon: { readonly filled: boolean };
  };
  readonly logoVersion: string;
}

/**
 * The two factory logos: the files the application ships with, and the ones to return to whenever
 * possible (`docs/modules/settings.md`, sections 5.1 and 5.6).
 *
 * **There are two, one per theme**, just like the custom logo slots: a logo made for a light background
 * does not read on a dark one, and vice versa. Both live in `public/`, so they are changed by replacing
 * the file —they belong to the application, not the installation, and are not configured from the
 * screen—.
 */
export const FACTORY_LOGO_LIGHT = 'logo-catalina-support-light.png';
export const FACTORY_LOGO_DARK = 'logo-catalina-support-dark.png';

/** The factory logo for that theme. */
export function logoOfFactory(oscuro: boolean): string {
  return oscuro ? FACTORY_LOGO_DARK : FACTORY_LOGO_LIGHT;
}

/**
 * The factory name: the one the application ships with, and the one to return to if the field is left
 * empty.
 *
 * It is here, and not only in the text dictionary, because **the browser tab must have a name** even
 * if the backend has not answered yet or never does: without this, an installation that does not respond
 * would leave the tab blank.
 */
export const FACTORY_NAME = 'Catalina Support';

/**
 * The brand: the name, the institution's logo, its color and the preview of that color.
 *
 * **It belongs to the installation, not to any person**, and is needed **before anyone signs in** —the
 * entry screen shows it— so its endpoint is public (`docs/modules/settings.md`, section 5.4).
 *
 * **The whole brand lives here**: reading it, uploading and resetting its two logos and previewing the
 * color. It belongs to whoever owns the resource (`/api/settings/brand`), and Settings uses it for
 * that; the rest of the configuration is served by `SettingsService`.
 *
 * It lives in `core` because it is shell: entry, the side menu and Settings use it.
 */
@Injectable({ providedIn: 'root' })
export class BrandService implements OnDestroy {
  private readonly http = inject(HttpClient);
  private readonly texts = inject(TranslationService);

  private readonly brandCurrent = signal<Brand | null>(null);
  private readonly channel =
    typeof BroadcastChannel === 'undefined' ? null : new BroadcastChannel('catalina-brand');

  constructor() {
    this.channel?.addEventListener('message', () => void this.load());
  }

  ngOnDestroy(): void {
    this.channel?.close();
  }

  /** The brand read, or nothing if it has not arrived yet (or if the installation does not respond). */
  readonly brand = this.brandCurrent.asReadonly();

  /**
   * The installation name, ready to display.
   *
   * If the brand has not arrived yet —or the installation does not respond— it returns **the factory
   * one**, which is what the backend does when the name is empty.
   */
  readonly name = computed(() => this.brandCurrent()?.name?.trim() || FACTORY_NAME);

  /** Whether the installation has a custom logo in either slot. */
  readonly thereAreLogoOwn = computed(() => {
    const brand = this.brandCurrent();
    return brand !== null && (brand.logo.light.filled || brand.logo.dark.filled);
  });

  /** The brand stamp: it changes when a logo is replaced, and prevents showing the old one. */
  readonly version = computed(() => this.brandCurrent()?.logoVersion ?? '');

  /**
   * The system version, ready to display, **with its `v`**.
   *
   * Empty while the brand has not arrived —or if the installation does not respond— and then nothing
   * is shown: **inventing a number would be worse than saying none**, and this is exactly what is
   * checked when something goes wrong.
   */
  readonly versionOfSystem = computed(() => {
    const version = this.brandCurrent()?.version?.trim();
    if (!version) {
      return '';
    }
    return this.brandCurrent()?.development ? `v${version} · dev` : `v${version}`;
  });

  /** Matching source and license, only when the backend delivers a valid HTTPS URL. */
  readonly source = computed(() => {
    const brand = this.brandCurrent();
    const url = brand?.sourceUrl?.trim() ?? '';
    const license = brand?.license?.trim() ?? '';
    if (!license || !isURLHTTPS(url)) {
      return null;
    }
    return { url, license };
  });

  /**
   * The installation time zone, as is, ready for `Intl`.
   *
   * Empty while the brand has not arrived —or if the installation does not respond— and **then dates
   * are read in the browser's zone**, which is what was done before: the formatter falls back there,
   * so the screen never stops rendering. If the zone arrived with extra spaces, they are trimmed; if
   * it arrived as a name `Intl` does not know, the formatter also falls back to the browser's zone
   * (`shared/fechas.ts`).
   */
  readonly zoneTime = computed(() => this.brandCurrent()?.timeZone?.trim() ?? '');

  readonly environmentShared = computed(() => this.brandCurrent()?.sharedEnvironment === true);
  readonly noticeShared = computed(() => this.brandCurrent()?.sharedNotice?.trim() ?? '');
  readonly restartShared = computed(() => this.brandCurrent()?.sharedReset?.trim() ?? '');

  /**
   * Reads the brand and applies it.
   *
   * **If it fails, nothing happens**: the factory color and factory logo remain, and the application
   * works the same. The brand matters, but it is not a critical feature.
   */
  async load(): Promise<void> {
    try {
      const brand = await firstValueFrom(this.http.get<Brand>('/api/settings/brand'));
      this.brandCurrent.set(brand);
      this.applyColor(brand);
      this.applyFavicon(brand);
      this.applyManifest(brand);
      if (brand.language) {
        this.texts.adoptGlobal(brand.language, brand.settingsVersion ?? 0);
      }
    } catch {
      // Without a brand the factory values remain: no notice to the user and no error on screen.
    }
  }

  /**
   * The address of the logo for that theme.
   *
   * If there is no custom logo, it returns **that theme's factory logo**, which ships with the
   * application: this way the screen always has something to show, and it also reads against the
   * background beneath it.
   */
  urlOfLogo(oscuro: boolean): string {
    const brand = this.brandCurrent();
    if (brand === null || !this.thereAreLogoOwn()) {
      return logoOfFactory(oscuro);
    }

    const theme = oscuro ? 'dark' : 'light';

    // The stamp goes in the address: without it, a browser holding the old logo would keep
    // showing it after replacement, and the change would look like it failed.
    const version = brand.logoVersion ? `&v=${encodeURIComponent(brand.logoVersion)}` : '';

    return `/api/settings/brand/logo?theme=${theme}${version}`;
  }

  /**
   * Uploads the chosen logo to its slot —light or dark— and returns the new configuration.
   *
   * **The logo belongs to the brand**, so it lives here, with the rest of the resource
   * (`/api/settings/brand/logo`). The slot travels as `variant`, which is what the backend calls it
   * (`oscuro` or `claro`).
   *
   * It returns the whole configuration document —that is what the backend answers— which is why the
   * type is imported from `settings.service`: it is the only piece that crosses, and only as a type.
   */
  async uploadLogo(oscuro: boolean, file: File): Promise<Configuration> {
    const data = new FormData();
    data.append('logo', file, file.name);

    const configuration = await firstValueFrom(
      this.http.post<Configuration>(
        `/api/settings/brand/logo?variant=${oscuro ? 'dark' : 'light'}`,
        data,
      ),
    );
    this.notifyChange();
    return configuration;
  }

  /** Removes a slot's custom logo and returns it to the factory one. */
  async resetLogo(oscuro: boolean): Promise<Configuration> {
    const configuration = await firstValueFrom(
      this.http.delete<Configuration>(
        `/api/settings/brand/logo?variant=${oscuro ? 'dark' : 'light'}`,
      ),
    );
    this.notifyChange();
    return configuration;
  }

  async uploadIcon(file: File): Promise<Configuration> {
    const data = new FormData();
    data.append('icon', file, file.name);
    const configuration = await firstValueFrom(
      this.http.post<Configuration>('/api/settings/brand/site-icon', data),
    );
    this.notifyChange();
    return configuration;
  }

  async resetIcon(): Promise<Configuration> {
    const configuration = await firstValueFrom(
      this.http.delete<Configuration>('/api/settings/brand/site-icon'),
    );
    this.notifyChange();
    return configuration;
  }

  /** Applies the brand here and tells the other tabs to read it again. */
  async sync(): Promise<void> {
    await this.load();
    this.notifyChange();
  }

  urlOfIcon(): string {
    const brand = this.brandCurrent();
    if (!brand || (!brand.logo.siteIcon.filled && !brand.logo.light.filled)) {
      return FACTORY_LOGO_LIGHT;
    }
    const version = brand.logoVersion ? `?v=${encodeURIComponent(brand.logoVersion)}` : '';
    return `/api/settings/brand/site-icon${version}`;
  }

  /**
   * Asks the backend how that color would look, **without saving it**.
   *
   * The preview is resolved by the backend on purpose: the rule for what is readable and what is not
   * is a single one, and keeping a copy in the frontend is the sure way for them to disagree some day.
   * It returns **the whole brand**, which is what the screen reads to paint the preview.
   */
  async previewColor(value: string): Promise<Brand> {
    return firstValueFrom(
      this.http.get<Brand>(`/api/settings/brand?color=${encodeURIComponent(value)}`),
    );
  }

  /**
   * Reads the brand again: this makes the new name and logo visible **without a reload**, as soon as
   * the administrator saves.
   */
  async reload(): Promise<void> {
    await this.load();
  }

  /**
   * Sets the institutional color in the theme variables.
   *
   * The backend sends four values —light, dark and the text on top of each— because the administrator
   * chooses **one** color and it must be resolved for both themes without breaking contrast.
   */
  private applyColor(brand: Brand): void {
    const root = document.documentElement.style;

    root.setProperty('--institucional-claro', brand.colors.light);
    root.setProperty('--institucional-oscuro', brand.colors.dark);
    root.setProperty('--institucional-texto-claro', brand.colors.onLight);
    root.setProperty('--institucional-texto-oscuro', brand.colors.onDark);
  }

  /**
   * Keeps the manifest and the Apple metadata in sync with the installation language,
   * logo and environment. The manifest itself is built by the backend.
   */
  private applyManifest(brand: Brand): void {
    let link = document.head.querySelector<HTMLLinkElement>('link[rel="manifest"]');
    if (!link) {
      link = document.createElement('link');
      link.rel = 'manifest';
      document.head.append(link);
    }
    const version = encodeURIComponent(String(brand.settingsVersion ?? ''));
    link.href = `/api/settings/manifest.webmanifest?v=${version}`;

    const name = pwaName(brand.language, brand.environmentDevelopment === true);
    this.setMeta('apple-mobile-web-app-title', name);
    this.setMeta('theme-color', brand.colors.light);
    document.documentElement.lang = pwaLanguage(brand.language);

    let apple = document.head.querySelector<HTMLLinkElement>('link[rel="apple-touch-icon"]');
    if (!apple) {
      apple = document.createElement('link');
      apple.rel = 'apple-touch-icon';
      document.head.append(apple);
    }
    const hasCustom = brand.logo.siteIcon.filled || brand.logo.light.filled || brand.logo.dark.filled;
    if (hasCustom && brand.siteIconRaster === true) {
      const stamp = brand.logoVersion ? `&v=${encodeURIComponent(brand.logoVersion)}` : '';
      apple.href = `/api/settings/brand/site-icon?size=180${stamp}`;
    } else {
      apple.href = '/pwa/apple-touch-icon.png';
    }
  }

  private setMeta(name: string, content: string): void {
    let meta = document.head.querySelector<HTMLMetaElement>(`meta[name="${name}"]`);
    if (!meta) {
      meta = document.createElement('meta');
      meta.name = name;
      document.head.append(meta);
    }
    meta.content = content;
  }

  private applyFavicon(_brand: Brand): void {
    let link = document.head.querySelector<HTMLLinkElement>('link[rel~="icon"]');
    if (!link) {
      link = document.createElement('link');
      link.rel = 'icon';
      document.head.append(link);
    }
    link.removeAttribute('type');
    link.href = this.urlOfIcon();
  }

  private notifyChange(): void {
    this.channel?.postMessage('changed');
  }
}

function isURLHTTPS(value: string): boolean {
  try {
    return new URL(value).protocol === 'https:';
  } catch {
    return false;
  }
}
