import { Injectable, effect, inject } from '@angular/core';
import { Title } from '@angular/platform-browser';
import { TitleStrategy } from '@angular/router';

import { BrandService } from './brand.service';

/**
 * The browser tab title: **the installation name**.
 *
 * Routes used to carry a hard-coded title —"Catalina Support" on all of them—, which is the factory
 * name: an installation with another name cannot show another company's name in the tab. Here it is
 * replaced with the real name, which comes with the brand (`docs/modules/settings.md`).
 *
 * **Nothing is lost by not using the route title**: every route had the same one, so the title never
 * said which screen you were on. If a screen ever wants its own title, this is where to decide it.
 *
 * The `effect` is what makes the tab change **as soon as the new name is saved** in Settings, without
 * a reload; and while the brand has not arrived —or if the installation does not answer— the name is
 * the factory one, so the tab never goes blank.
 */
@Injectable({ providedIn: 'root' })
export class InstallationTitle extends TitleStrategy {
  private readonly title = inject(Title);
  private readonly brand = inject(BrandService);

  constructor() {
    super();

    effect(() => this.title.setTitle(this.brand.name()));
  }

  override updateTitle(): void {
    this.title.setTitle(this.brand.name());
  }
}
