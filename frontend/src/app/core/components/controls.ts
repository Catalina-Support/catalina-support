import { Component, computed, inject, input } from '@angular/core';

import { TranslationService } from '../i18n/translation.service';
import { ThemeService, FACTORY_THEMES, type Theme } from '../services/theme.service';
import { Select, type SelectOption } from '../../shared/components/select';

/**
 * The controls each person can change: **language and theme**.
 *
 * They belong to the shell, not to any screen: **entry** uses them in a row, before signing in, and
 * the **side menu** uses them in a column, in its controls area (`docs/interface-and-experience.md`,
 * sections 3.1 and 6.2). They sit together because they are the same thing: settings of the viewer,
 * not of the view.
 */
@Component({
  selector: 'app-controls',
  imports: [Select],
  template: `
    <!--
      **Both controls take the width of what sits next to them** (owner's decision, 2026-09-28):
      on the sign-in screen they used to take the width of their text —language 104 px and theme
      140 px, measured— and matched neither the form nor each other. Now the row fills the width
      and **both split it evenly**, which is the requested "symmetric" layout.
    -->
    <div class="flex w-full items-stretch gap-3" [class.flex-col]="vertical()">
      <!--
        **Language and theme are the same control** (owner's decision, 2026-09-26): both are
        selects, take the same width and hide their label —the value already says what it is—,
        while keeping it for screen-reader navigation.
      -->
      <app-select
        class="flex-1"
        identificador="tema"
        [label]="t().tema.etiqueta"
        [labelVisible]="false"
        [widthComplete]="true"
        [options]="optionsOfTheme()"
        [value]="theme.theme()"
        (valueChange)="changeTheme($event)"
      />
    </div>
  `,
})
export class Controls {
  /** In the side menu they are stacked; on the entry screen they are in a centered row. */
  readonly vertical = input(false);

  protected readonly texts = inject(TranslationService);
  protected readonly theme = inject(ThemeService);

  protected t() {
    return this.texts.texts();
  }

  /**
   * The eight themes, grouped into light and dark.
   *
   * **"Automatic" is not in the list** (owner's decision, 2026-09-23): following the system means not
   * having chosen, and until someone chooses, the selector shows the theme currently in view.
   *
   * The first two in each group are **the factory themes**, the ones that carry the institutional
   * color set by the administrator.
   */
  protected readonly optionsOfTheme = computed<readonly SelectOption[]>(() => {
    const names: Record<Theme, string> = {
      light: this.t().tema.light,
      dark: this.t().tema.dark,
      paper: this.t().tema.paper,
      fog: this.t().tema.fog,
      contrast: this.t().tema.contrast,
      graphite: this.t().tema.graphite,
      night: this.t().tema.night,
      sepia: this.t().tema.sepia,
    };

    // Each theme belongs to a group by its lightness, and the factory themes come first in theirs.
    const clarity: Record<Theme, string> = {
      light: 'claros',
      paper: 'claros',
      fog: 'claros',
      contrast: 'claros',
      dark: 'oscuros',
      graphite: 'oscuros',
      night: 'oscuros',
      sepia: 'oscuros',
    };

    const order: Theme[] = [
      ...FACTORY_THEMES,
      'paper',
      'fog',
      'contrast',
      'graphite',
      'night',
      'sepia',
    ];

    return order.map((theme) => ({
      value: theme,
      label: names[theme],
      group: clarity[theme] === 'claros' ? this.t().tema.claros : this.t().tema.oscuros,
    }));
  });

  protected changeTheme(value: string): void {
    this.theme.change(value as Theme);
  }
}
