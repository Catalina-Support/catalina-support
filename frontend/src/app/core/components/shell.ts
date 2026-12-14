import { Component, HostListener, computed, inject, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, RouterLink, RouterOutlet } from '@angular/router';
import { filter, map } from 'rxjs';

import { Controls } from './controls';
import { Notice } from '../../shared/components/notice';
import { Button } from '../../shared/components/button';
import { CommandPalette, type PaletteLink } from './command-palette';
import { Dialog } from '../../shared/components/dialog';
import { Icon } from '../../shared/components/icon';
import { Logo } from './logo';
import { TranslationService } from '../i18n/translation.service';
import { keyOfEntry, entriesFor, routeOfMenuActive, type EntryOfMenu } from '../navigation';
import { BrandService } from '../services/brand.service';
import { SessionService } from '../services/session.service';
import { PendingChanges } from '../services/pending-changes.service';
import { queryOfWidth } from '../../shared/screen';
import type { Texts } from '../i18n/es';

/** Where the collapsed state of the menu is remembered, like the theme. */
const COLLAPSED_KEY = 'catalina-support.menu-plegado';

/** From this width up the screen counts as desktop, where the menu can be collapsed (section 3.1). */
const DESKTOP_WIDTH = 1200;

/**
 * The application shell: the side menu and the content.
 *
 * **There is no top bar** (`docs/interface-and-experience.md`, section 3.1): the menu carries everything
 * and the content keeps the full width. The menu has three areas —the product at the top, the role's
 * options in the middle and the controls at the bottom—, and **the controls do not count** as
 * options: the theme, the language and signing out are the same for everyone.
 *
 * On mobile there is a minimal top strip with the menu button, because without it there would be
 * nowhere to put the trigger; the menu opens as a drawer over the content.
 */
@Component({
  selector: 'app-shell',
  imports: [RouterOutlet, RouterLink, Logo, Icon, Controls, Button, Dialog, Notice, CommandPalette],
  templateUrl: './shell.html',
})
export class Shell {
  private readonly session = inject(SessionService);
  private readonly brand = inject(BrandService);
  private readonly texts = inject(TranslationService);
  private readonly router = inject(Router);
  protected readonly pendingChanges = inject(PendingChanges);

  /** The active route decides whether the shell gives almost the whole height to an operational table. */
  private readonly routeActive = toSignal(
    this.router.events.pipe(
      filter((event): event is NavigationEnd => event instanceof NavigationEnd),
      map((event) => event.urlAfterRedirects.split(/[?#]/, 1)[0]),
    ),
    { initialValue: this.router.url.split(/[?#]/, 1)[0] },
  );

  protected readonly isListOperational = computed(() =>
    ['/dashboard', '/kanban', '/my-tickets', '/tickets', '/users'].includes(this.routeActive()),
  );

  /** The Dashboard uses more width: 16 px of shell margin instead of the usual 40. */
  protected readonly isDashboard = computed(() => this.routeActive() === '/dashboard');

  protected readonly user = this.session.user;
  protected readonly noticeAdministrative = this.session.noticeAdministrative;

  protected textOfNoticeAdministrative(): string {
    const notice = this.noticeAdministrative();
    if (!notice) return '';
    const template =
      notice.action === 'granted'
        ? this.t().usuarios.adminGrantedNotice
        : this.t().usuarios.adminRevokedNotice;
    return template.replace('{actor}', notice.actor);
  }

  protected async closeNoticeAdministrative(): Promise<void> {
    const notice = this.noticeAdministrative();
    if (notice) await this.session.closeNoticeAdministrative(notice.id);
  }

  /**
   * The installation name, the one shown at the top next to the logo.
   *
   * **It is not the same as `nombre`**, which is the name of the person signed in and appears in the
   * controls.
   */
  protected readonly installationName = this.brand.name;

  /** The system version, with its `v`: it is shown in the sign-out row, aligned to the right. */
  protected readonly versionOfSystem = this.brand.versionOfSystem;
  protected readonly noticeShared = this.brand.noticeShared;

  /** The shared notice can be dismissed; it comes back on reload. */
  private readonly noticeSharedClosed = signal(false);
  protected readonly showNoticeShared = computed(
    () => !!this.noticeShared() && !this.noticeSharedClosed(),
  );

  /** Whether the menu is collapsed into the icon strip. It is a choice, and it is remembered. */
  private readonly collapsed = signal(readCollapsed());

  /** Whether the screen is wide, where the menu is fixed and can be collapsed. */
  private readonly screenWide = signal(queryWide()?.matches ?? true);

  /**
   * Whether the menu is shown collapsed **for real**.
   *
   * Collapsing belongs to desktop and tablet, where the menu sits fixed beside the content. On mobile
   * the menu is a drawer that opens on top: there it does not collapse, because **there is nothing
   * to gain** —it covers the content while open— and a drawer of icons makes no sense.
   */
  protected readonly collapsedEffective = computed(() => this.screenWide() && this.collapsed());

  /** Whether the drawer is open: it only applies on mobile and tablet. */
  protected readonly drawerOpen = signal(false);

  /** Whether the screen is wide: the template uses it to show the collapse button. */
  protected readonly isWide = this.screenWide.asReadonly();

  constructor() {
    // If someone resizes the window or rotates the phone, the menu is placed as it should be.
    queryWide()?.addEventListener('change', (event) => this.screenWide.set(event.matches));
  }

  /** The entries that belong to the role of the person signed in. */
  protected readonly entries = computed(() =>
    entriesFor(this.user()?.role ?? '', this.user()?.isAdmin === true),
  );

  protected readonly paletteOpen = signal(false);
  protected readonly shortcutsOpen = signal(false);
  private waitingForG = false;
  protected readonly paletteLinks = computed<readonly PaletteLink[]>(() =>
    this.entries().map((entry) => ({ route: entry.route, label: this.labelOf(entry) })),
  );

  @HostListener('window:keydown', ['$event'])
  protected onShortcut(event: KeyboardEvent): void {
    const target = event.target as HTMLElement | null;
    if (target?.matches('input, textarea, select, [contenteditable="true"]')) return;
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
      event.preventDefault();
      this.paletteOpen.update((open) => !open);
      return;
    }
    if (event.key === '/') {
      event.preventDefault();
      this.paletteOpen.set(true);
      return;
    }
    if (event.key === '?') {
      event.preventDefault();
      this.shortcutsOpen.set(true);
      return;
    }
    if (this.waitingForG) {
      this.waitingForG = false;
      const key = event.key.toLowerCase();
      const routes = this.entries().map((entry) => entry.route);
      if (key === 'd' && routes.includes('/dashboard')) {
        event.preventDefault();
        void this.router.navigate(['/dashboard']);
        return;
      }
      if (key === 't') {
        const tickets = routes.find((route) => route === '/tickets' || route === '/my-tickets');
        if (tickets) {
          event.preventDefault();
          void this.router.navigate([tickets]);
          return;
        }
      }
    }
    if (event.key.toLowerCase() === 'g') {
      this.waitingForG = true;
      setTimeout(() => (this.waitingForG = false), 1200);
      return;
    }
    if (event.key.toLowerCase() === 'n' && !event.ctrlKey && !event.metaKey && !event.altKey) {
      event.preventDefault();
      void this.router.navigate(['/tickets/new']);
    }
  }

  protected readonly name = computed(() => {
    const who = this.user();
    if (!who) {
      return '';
    }
    return `${who.name} ${who.lastName}`.trim();
  });

  /**
   * Whether this is the factory account.
   *
   * **It has no profile** —it is not in the accounts table—, so its name leads nowhere: offering a
   * link that returns 404 would promise something that does not exist
   * (`docs/modules/users.md`, section 8).
   */
  protected readonly isOfFactory = computed(() => this.user()?.factory === true);

  protected t() {
    return this.texts.texts();
  }

  /** The role of the person signed in, as named in the interface. */
  protected role(): string {
    const role = this.user()?.role as keyof Texts['papeles'] | undefined;

    return role ? this.t().papeles[role] : '';
  }

  /**
   * The label of a menu entry, in the reader's language.
   *
   * Some entries have different names depending on the role —the inbox is "My tickets", "Inbox" or
   * "My inbox"—, so the key is resolved with the role of the person signed in.
   */
  protected labelOf(entry: EntryOfMenu): string {
    return this.t().menu[keyOfEntry(entry, this.user()?.role ?? '')];
  }

  /** Only one entry represents the current route, including auxiliary screens without a link. */
  protected entryActive(entry: EntryOfMenu): boolean {
    const active = routeOfMenuActive(this.routeActive(), this.user()?.role);

    // A ticket detail resolves to the inbox, but the pure Administrator no longer has that
    // entry: its list is Tickets.
    if (this.user()?.role === 'administrator' && active === '/my-tickets') {
      return entry.route === '/tickets';
    }

    return active === entry.route;
  }

  /** Collapses or expands the menu, and remembers the choice. */
  protected toggleCollapsed(): void {
    const newValue = !this.collapsed();
    this.collapsed.set(newValue);

    try {
      localStorage.setItem(COLLAPSED_KEY, newValue ? 'si' : 'no');
    } catch {
      // Without storage the menu still collapses: it is simply not remembered.
    }
  }

  protected openDrawer(): void {
    this.drawerOpen.set(true);
  }

  protected closeDrawer(): void {
    this.drawerOpen.set(false);
  }

  protected closeNoticeShared(): void {
    this.noticeSharedClosed.set(true);
  }

  /**
   * **Signing out is confirmed** (owner's decision, 2026-09-29): the menu button opens a window before
   * closing the session. Signing out by accident costs another sign-in —and with the directory,
   * another pass through it— so it asks first, with the same dialog as the other actions that ask.
   */
  protected readonly confirmingTheExit = signal(false);

  protected askByTheExit(): void {
    this.confirmingTheExit.set(true);
    // The drawer, if open on mobile, closes: the window decides.
    this.drawerOpen.set(false);
  }

  protected closeTheConfirmation(): void {
    this.confirmingTheExit.set(false);
  }

  /** Actually closes the session, once confirmed. */
  protected async exit(): Promise<void> {
    this.confirmingTheExit.set(false);
    // Signing out discards pending edits: the session is ending, so a guard must not trap the user.
    this.pendingChanges.answer(true);
    await this.session.exit();
    await this.router.navigate(['/login']);
  }
}

/**
 * Whether the screen is wide: it is the same breakpoint the template uses for the fixed menu (`lg`,
 * 1024 px).
 *
 * It lives in `shared` because the user list needs it for the same thing: deciding whether to paint
 * the table or the cards.
 */
function queryWide(): MediaQueryList | null {
  return queryOfWidth(DESKTOP_WIDTH);
}

/**
 * Whether the menu was collapsed.
 *
 * By default, **collapsed on tablet and expanded on desktop**: tablets have less width and the content
 * benefits from the space. Whoever changes it keeps it changed.
 */
function readCollapsed(): boolean {
  let saved: string | null = null;
  try {
    saved = localStorage.getItem(COLLAPSED_KEY);
  } catch {
    saved = null;
  }

  if (saved !== null) {
    return saved === 'si';
  }

  return typeof window !== 'undefined' && window.innerWidth < DESKTOP_WIDTH;
}
