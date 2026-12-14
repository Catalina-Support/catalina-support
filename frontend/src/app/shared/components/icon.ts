import { Component, input } from '@angular/core';

/**
 * The shell and ticket icons, drawn here: **no icon libraries are added**.
 *
 * The ticket ones arrived on 2026-09-28 (decision 76) because the previous characters —`⧉` to copy and
 * `✏` to edit— **were not distinguishable**: the first is a square with another behind it, which at
 * 16 px reads as a square, and the second renders as a color emoji depending on the device font.
 */
export type IconName =
  | 'dashboard'
  | 'kanban'
  | 'tickets'
  | 'principales'
  | 'internos'
  | 'categorias'
  | 'usuarios'
  | 'configuracion'
  | 'menu'
  | 'plegar'
  | 'salir'
  | 'cerrar'
  // The ticket ones (decision 76): copy the number, confirm it was copied and edit.
  | 'copiar'
  | 'visto'
  | 'editar'
  // The sparkle identifies AI writing help without depending on an external library.
  | 'ia'
  // Download arrow for actions that generate a file.
  | 'descargar'
  | 'pausa'
  | 'completed'
  // **The back arrow** (fifth amendment of 2026-09-29): a left-facing, square arrow,
  // for the back button of the ticket and of an account record.
  | 'volver';

/**
 * A shell icon.
 *
 * They are **custom, minimal SVGs**, with `aria-hidden`: the icon says nothing the text beside it does
 * not say, and a screen reader does not need to announce it. No icon library is added, for the same
 * reason no component libraries are added.
 */
@Component({
  selector: 'app-icon',
  template: `
    <svg
      aria-hidden="true"
      [attr.data-icono]="name()"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.7"
      stroke-linecap="round"
      stroke-linejoin="round"
      class="shrink-0"
      [class]="size() === 'small' ? 'h-3.5 w-3.5' : 'h-5 w-5'"
    >
      @switch (name()) {
        @case ('dashboard') {
          <path d="M4 19V9M10 19V4M16 19v-7M22 19H2" />
        }
        @case ('kanban') {
          <path d="M4 5h4v14H4zM10 5h4v9h-4zM16 5h4v6h-4z" />
        }
        @case ('tickets') {
          <path d="M4 6h16v4a2 2 0 0 0 0 4v4H4v-4a2 2 0 0 0 0-4z" />
          <path d="M10 6v12" />
        }
        @case ('principales') {
          <path d="M4 5h16v4a2 2 0 0 0 0 4v4H4v-4a2 2 0 0 0 0-4z" />
          <path d="M8 9.5h8M8 13.5h5" />
        }
        @case ('internos') {
          <path d="M5 5h14v4a2 2 0 0 0 0 4v4H5v-4a2 2 0 0 0 0-4z" />
          <path d="M12 8.5v6M9.5 11l2.5-2.5 2.5 2.5" />
        }
        @case ('categorias') {
          <path d="M4 5h7v7H4zM13 5h7v4h-7zM13 11h7v8h-7zM4 14h7v5H4z" />
        }
        @case ('usuarios') {
          <circle cx="9" cy="8" r="3.2" />
          <path d="M3.5 20c0-3.3 2.5-5.5 5.5-5.5s5.5 2.2 5.5 5.5" />
          <path d="M16 5.5a3 3 0 0 1 0 5.8" />
          <path d="M17.5 14.8c2 .6 3.1 2.4 3.1 4.4" />
        }
        @case ('configuracion') {
          <circle cx="12" cy="12" r="3" />
          <path
            d="M12 2.5v3M12 18.5v3M4.9 4.9l2.1 2.1M17 17l2.1 2.1M2.5 12h3M18.5 12h3M4.9 19.1 7 17M17 7l2.1-2.1"
          />
        }
        @case ('menu') {
          <path d="M4 6h16M4 12h16M4 18h16" />
        }
        @case ('plegar') {
          <path d="M15 5l-7 7 7 7" />
        }
        @case ('salir') {
          <path d="M10 4H6a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h4" />
          <path d="M16 8l4 4-4 4M20 12H9" />
        }
        @case ('cerrar') {
          <path d="M6 6l12 12M18 6L6 18" />
        }
        @case ('copiar') {
          <!-- **Two overlapping sheets**, the classic copy icon: it is distinguished from the
               pencil by shape, not stroke, which was the problem with the old character (⧉). -->
          <rect x="9" y="9" width="11" height="12" rx="2" />
          <path d="M6 15H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2v1" />
        }
        @case ('visto') {
          <path d="M5 12.5 10 17.5 19 7" />
        }
        @case ('editar') {
          <path d="M4 20h4l10-10a2.5 2.5 0 0 0-3.5-3.5L4.5 16.5z" />
          <path d="M13.5 6.5 17.5 10.5" />
        }
        @case ('ia') {
          <path d="M12 3l1.1 3.4L16.5 7.5l-3.4 1.1L12 12l-1.1-3.4-3.4-1.1 3.4-1.1z" />
          <path d="M18 13l.8 2.2L21 16l-2.2.8L18 19l-.8-2.2L15 16l2.2-.8z" />
          <path d="M6 14l.7 1.8 1.8.7-1.8.7L6 19l-.7-1.8-1.8-.7 1.8-.7z" />
        }
        @case ('completed') {
          <circle cx="12" cy="12" r="9" />
          <path d="m8 12 2.5 2.5L16.5 9" />
        }
        @case ('pausa') {
          <circle cx="12" cy="12" r="9" />
          <path d="M10 9v6M14 9v6" />
        }
        @case ('descargar') {
          <path d="M12 3v12" />
          <path d="m7 10 5 5 5-5" />
          <path d="M5 20h14" />
        }
        @case ('volver') {
          <!-- **A left-pointing arrow**: the same stroke as the project's other SVGs, with its
               shaft, so it reads as "back" and not as the collapse-menu chevron. -->
          <path d="M20 12H4" />
          <path d="M10 6l-6 6 6 6" />
        }
      }
    </svg>
  `,
})
export class Icon {
  readonly name = input.required<IconName>();
  readonly size = input<'small' | 'normal'>('normal');
}
