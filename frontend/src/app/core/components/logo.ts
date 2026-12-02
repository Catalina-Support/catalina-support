import { Component, computed, inject, input } from '@angular/core';

import { TranslationService } from '../i18n/translation.service';
import { BrandService } from '../services/brand.service';
import { ThemeService } from '../services/theme.service';

/** Where the logo is shown, which determines its size (interfaz-y-experiencia, 6.4). */
export type SizeLogo = 'entrada' | 'menu' | 'menu-grande' | 'cabecera';

/**
 * The installation logo.
 *
 * **It works with any logo**, and that is handled by how it is shown, not by requesting a specific
 * file (`docs/interface-and-experience.md`, section 6.4):
 *
 * - **It is not cropped or stretched**: it is shown whole, at its own proportion, within the maximum
 *   height.
 * - **It sits in a rounded box with a theme border**, so a logo with an opaque background looks like
 *   a deliberate piece and one with transparency blends into the background.
 * - **It picks the slot for the theme currently in view**, and if that slot is empty it uses the
 *   other one; if neither custom slot exists, it uses the factory one.
 */
@Component({
  selector: 'app-logo',
  template: `
    <span [class]="frame()">
      <img [src]="address()" [alt]="alternative()" [class]="image()" />
    </span>
  `,
})
export class Logo {
  private readonly brand = inject(BrandService);
  private readonly theme = inject(ThemeService);
  private readonly texts = inject(TranslationService);

  /** Where it is shown: on entry, or in the side menu. */
  readonly size = input<SizeLogo>('entrada');

  /** On entry the logo can appear without its framing box. */
  readonly withoutFrame = input(false);

  protected readonly address = computed(() => this.brand.urlOfLogo(this.theme.isDark()));

  /** The alt text is the product name: anyone who cannot see the image must know what it is. */
  protected readonly alternative = computed(() => this.texts.texts().entrada.descripcion);

  protected frame(): string {
    const base = this.withoutFrame()
      ? 'inline-flex items-center justify-center overflow-hidden'
      : 'inline-flex items-center justify-center overflow-hidden rounded-md border border-borde bg-superficie';

    if (this.size() === 'menu') {
      return `${base} h-10 w-10 p-1`;
    }

    if (this.size() === 'menu-grande') {
      return `${base} h-28 w-28 p-1`;
    }

    // On first start it accompanies the title and its explanation: 80 px fill the same block
    // as those three lines without making it the hero logo of the entry screen.
    if (this.size() === 'cabecera') {
      return `${base} h-24 w-24 p-2`;
    }

    // On entry it is the first thing seen: 128/160 px on mobile and tablet, and up to 256 px on
    // desktop. The width is set by the container, the same one as the form card.
    //
    // **And by the form width** (owner's decision, 2026-09-28): it used to have its own cap —288 px and
    // 320 px— so the logo box ended up **narrower than the form card** and the
    // entry screen looked misaligned. Measured: a 136 px logo against a 329 px form. It is `w-full` and
    // the container decides: both have the same width, with the whole logo inside.
    if (this.withoutFrame()) {
      return `${base} h-32 w-full px-4 py-3 sm:h-40 lg:h-64`;
    }
    return `${base} h-32 w-full px-4 py-3 sm:h-40 lg:h-64`;
  }

  protected image(): string {
    return this.size() === 'menu' || this.size() === 'menu-grande' || this.size() === 'cabecera'
      ? 'h-full w-full object-contain'
      : 'max-h-full max-w-full object-contain';
  }
}
