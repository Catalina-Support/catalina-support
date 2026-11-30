import { Injectable, computed, signal } from '@angular/core';

interface InstallPrompt extends Event {
  prompt(): Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

/** Captures the browser's install prompt so the application can offer it from its own UI. */
@Injectable({ providedIn: 'root' })
export class PwaInstall {
  private readonly prompt = signal<InstallPrompt | null>(null);
  protected readonly standalone = signal(
    typeof window !== 'undefined' &&
      window.matchMedia?.('(display-mode: standalone)').matches === true,
  );

  readonly canInstall = computed(() => this.prompt() !== null && !this.standalone());
  readonly isStandalone = computed(() => this.standalone());

  constructor() {
    if (typeof window === 'undefined') return;
    window.addEventListener('beforeinstallprompt', (event) => {
      event.preventDefault();
      this.prompt.set(event as InstallPrompt);
    });
    window.addEventListener('appinstalled', () => {
      this.prompt.set(null);
      this.standalone.set(true);
    });
  }

  async install(): Promise<void> {
    const prompt = this.prompt();
    if (!prompt) return;
    await prompt.prompt();
    await prompt.userChoice;
    this.prompt.set(null);
  }
}
