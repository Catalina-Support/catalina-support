import {
  Component,
  ElementRef,
  HostListener,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';

export interface ActionMenuItem {
  readonly id: string;
  readonly label: string;
  readonly danger?: boolean;
  readonly disabled?: boolean;
}

/**
 * A small accessible overflow menu. It closes with Escape, outside click and after choosing.
 * The trigger is announced and the options are moved with the keyboard.
 */
@Component({
  selector: 'app-action-menu',
  template: `
    <div class="relative">
      <button
        #trigger
        type="button"
        class="inline-flex h-10 w-10 items-center justify-center rounded-md border border-borde-fuerte bg-superficie text-texto hover:bg-superficie-suave focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primario"
        [attr.aria-label]="label()"
        [attr.aria-expanded]="open()"
        aria-haspopup="menu"
        (click)="toggle()"
        (keydown)="onTriggerKey($event)"
      >
        <span aria-hidden="true">⋯</span>
      </button>
      @if (open()) {
        <div
          class="absolute right-0 z-30 mt-1 min-w-48 rounded-md border border-borde bg-superficie py-1 shadow-lg"
          role="menu"
          (keydown)="onMenuKey($event)"
        >
          @for (item of items(); track item.id) {
            <button
              type="button"
              role="menuitem"
              class="block w-full px-3 py-2 text-left text-sm hover:bg-superficie-suave disabled:opacity-50"
              [class.text-peligro]="item.danger"
              [disabled]="item.disabled === true"
              (click)="choose(item)"
            >
              {{ item.label }}
            </button>
          }
        </div>
      }
    </div>
  `,
})
export class ActionMenu {
  readonly label = input('More actions');
  readonly items = input.required<readonly ActionMenuItem[]>();
  readonly chosen = output<string>();

  private readonly trigger = viewChild<ElementRef<HTMLButtonElement>>('trigger');
  protected readonly open = signal(false);

  @HostListener('document:click', ['$event'])
  protected closeOnOutsideClick(event: MouseEvent): void {
    const target = event.target as Node | null;
    if (target && !this.trigger()?.nativeElement.parentElement?.contains(target)) {
      this.open.set(false);
    }
  }

  protected toggle(): void {
    this.open.update((value) => !value);
  }

  protected choose(item: ActionMenuItem): void {
    if (item.disabled) return;
    this.open.set(false);
    this.chosen.emit(item.id);
    this.trigger()?.nativeElement.focus();
  }

  protected onTriggerKey(event: KeyboardEvent): void {
    if (event.key === 'ArrowDown' || event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      this.open.set(true);
      queueMicrotask(() => this.firstItem()?.focus());
    }
    if (event.key === 'Escape') this.open.set(false);
  }

  protected onMenuKey(event: KeyboardEvent): void {
    if (event.key === 'Escape') {
      this.open.set(false);
      this.trigger()?.nativeElement.focus();
    }
  }

  private firstItem(): HTMLButtonElement | null {
    return (
      this.trigger()?.nativeElement.parentElement?.querySelector<HTMLButtonElement>(
        '[role="menuitem"]:not(:disabled)',
      ) ?? null
    );
  }
}
