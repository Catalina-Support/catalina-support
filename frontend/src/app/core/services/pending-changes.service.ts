import { Injectable, computed, signal } from '@angular/core';

/**
 * Tracks screens with unsaved changes and owns the single confirmation dialog shown by the shell.
 * A route guard asks this service before leaving; the service resolves true to discard or false to stay.
 */
@Injectable({ providedIn: 'root' })
export class PendingChanges {
  private readonly owners = signal<ReadonlySet<string>>(new Set());
  private resolver: ((discard: boolean) => void) | null = null;
  readonly asking = signal(false);
  readonly dirty = computed(() => this.owners().size > 0);

  mark(owner: string, dirty: boolean): void {
    this.owners.update((owners) => {
      const next = new Set(owners);
      if (dirty) next.add(owner);
      else next.delete(owner);
      return next;
    });
  }

  ask(): Promise<boolean> {
    if (!this.dirty()) return Promise.resolve(true);
    this.asking.set(true);
    return new Promise<boolean>((resolve) => {
      this.resolver = resolve;
    });
  }

  answer(discard: boolean): void {
    this.asking.set(false);
    this.resolver?.(discard);
    this.resolver = null;
    if (discard) this.owners.set(new Set());
  }
}
