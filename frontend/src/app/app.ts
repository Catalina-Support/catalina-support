import { Component, inject } from '@angular/core';
import { RouterOutlet } from '@angular/router';

import { ServerDown } from './core/components/server-down';
import { TranslationService } from './core/i18n/translation.service';
import { AvailabilityService } from './core/services/availability.service';
import { Toast, ToastService } from './shared/components/toast';

/**
 * The application shell.
 *
 * There is **no business rule here**: this is where the banner saying the server is not
 * responding goes, which can happen on any screen and therefore belongs to none
 * (`docs/interface-and-experience.md`, section 9), and **the only toast host** of the product.
 * Screens ask `ToastService` for their result and do not create their own window.
 */
@Component({
  selector: 'app-root',
  imports: [RouterOutlet, ServerDown, Toast],
  templateUrl: './app.html',
  styleUrl: './app.css',
})
export class App {
  private readonly availability = inject(AvailabilityService);
  private readonly texts = inject(TranslationService);

  protected readonly withoutServer = this.availability.withoutServer;
  protected readonly toast = inject(ToastService);

  protected t() {
    return this.texts.texts();
  }
}
