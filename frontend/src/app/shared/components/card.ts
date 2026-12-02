import { Component, input } from '@angular/core';

/**
 * Card: the container of the record and, on mobile, of each row in a list
 * (`docs/interface-and-experience.md`, section 6.3).
 *
 * Its title is a real heading, **and the screen chooses its level**: on session screens the card *is*
 * the screen and its title goes as `h1`; on product screens there is a page title (`Users`, `My
 * profile`) and cards sit below it, so theirs is an `h2`. A page with three `h1`s cannot be navigated
 * with a screen reader: Playwright found it by looking at the real headings (section 8).
 */
@Component({
  selector: 'app-card',
  template: `
    <section class="rounded-lg border border-borde bg-superficie p-6">
      @if (title()) {
        @if (level() === 'h1') {
          <h1 class="mb-1 text-xl font-semibold text-texto">{{ title() }}</h1>
        } @else {
          <h2 class="mb-1 text-lg font-semibold text-texto">{{ title() }}</h2>
        }
      }
      @if (description()) {
        <p class="mb-4 text-sm text-apagado">{{ description() }}</p>
      }
      <ng-content />
    </section>
  `,
})
export class Card {
  readonly title = input<string>('');
  readonly description = input<string>('');
  /**
   * The title level: `h1` when the card is the whole screen, `h2` when it sits below a product screen
   * title.
   */
  readonly level = input<'h1' | 'h2'>('h1');
}
