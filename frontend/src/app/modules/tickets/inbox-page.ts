import {
  AfterViewInit,
  Component,
  ElementRef,
  type OnDestroy,
  OnInit,
  computed,
  effect,
  inject,
  input,
  signal,
  viewChild,
} from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';

import { TranslationService } from '../../core/i18n/translation.service';
import { BrandService } from '../../core/services/brand.service';
import { SessionService } from '../../core/services/session.service';
import { Notice, type ScreenMessage } from '../../shared/components/notice';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import { Switch, type SwitchOption } from '../../shared/components/switch';
import { Dialog } from '../../shared/components/dialog';
import { Status } from '../../shared/components/status';
import { Icon } from '../../shared/components/icon';
import { errorKey } from '../../shared/errors';
import { queryOfWidth, isScreenWide } from '../../shared/screen';
import {
  labelOfState,
  dateHour,
  interpolate,
  nameOf,
  normalizeLabel,
  optionsOfState,
  textOfSummary,
} from './tags';
import { colorOfSla, formatSlaTime, iconOfSla, remainingOfSla, stateOfSla } from './sla-clock';
import {
  FILTERS_EMPTY,
  TYPE_INTERNAL,
  TYPE_MAIN,
  TicketsService,
  type Category,
  type FiltersOfInbox,
  type PageOfTickets,
  type Priority,
  type Person,
  type Ticket,
} from './tickets.service';

/** Content widths, not window widths: the sidebar also takes up space. */
const WIDTH_OF_TABLE = 768;

/**
 * How much is waited between re-reads and how many are done at most while the engine is still pending.
 *
 * The engine takes, measured, **between 12 and 24 seconds per field**, and more if it has a queue (`docs/modules/ai.md`):
 * with eight attempts of eight seconds it is given a little more than a minute, the same margin the record uses.
 * **It is not an endless poll**: when the limit is reached it stops (`docs/interface-and-experience.md`, amendment of
 * 2026-09-29).
 */
const WAIT_OF_ENGINE = 8000;
const ATTEMPTS_OF_ENGINE = 8;

interface StateOfNavigation {
  readonly filters: FiltersOfInbox;
  readonly page: PageOfTickets;
  readonly scrollY: number;
}

/** Ephemeral memory: it disappears when the tab reloads because it never leaves the module. */
const STATES_OF_NAVIGATION = new Map<string, StateOfNavigation>();

/** How long is waited before searching: typing a whole number is one search, not six. */

/**
 * The ticket lists: **a single screen with four uses**.
 *
 * It is the same table with different content, as `docs/modules/tickets.md`, section 8, requires:
 *
 * - **`mios`** (`/tickets`): **mine** —what is assigned or currently watched—. Support gathers
 *   main ones and Development internal ones; the Admin capability does not change the operational level.
 * - **`general`** (`/tickets?type=main|internal`): **everything there is**, for Support and Development,
 *   with both types on a single screen.
 * - **The Administrator** uses `/tickets` as always: both types, with their chip and **read-only**
 *   (`docs/interface-and-experience.md`, section 4.4).
 *
 * What has been waiting longest goes first, and closed ones do not get in the way: the order is decided by the
 * backend, which is what has the data (section 3.3).
 */
@Component({
  selector: 'app-inbox-page',
  imports: [Notice, Button, Field, Switch, Dialog, Status, Icon, RouterLink],
  templateUrl: './inbox-page.html',
})
export class InboxPage implements OnInit, AfterViewInit, OnDestroy {
  private readonly tickets = inject(TicketsService);
  private readonly texts = inject(TranslationService);
  private readonly brand = inject(BrandService);
  private readonly session = inject(SessionService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);

  protected readonly page = signal<PageOfTickets>({
    tickets: [],
    total: 0,
    page: 1,
    perPage: 0,
  });

  protected readonly filters = signal<FiltersOfInbox>(FILTERS_EMPTY);

  /** Bulk selection: only tickets from the current page and never both types at once. */
  protected readonly selected = signal<ReadonlySet<string>>(new Set());
  protected readonly bulkOwners = signal<readonly Person[]>([]);
  protected readonly bulkAction = signal<'assign' | 'progress' | 'resolve' | 'close' | null>(null);
  protected readonly bulkComment = signal('');
  protected readonly bulkAssignee = signal('');
  protected readonly bulkWorking = signal(false);
  protected readonly canBulk = computed(() => this.isSupport() || this.isDevelopment());
  protected readonly selectedTickets = computed(() =>
    this.page().tickets.filter((ticket) => this.selected().has(ticket.number)),
  );
  protected readonly selectionKind = computed(() =>
    this.selectedTickets()[0]?.internal ? 'internal' : 'main',
  );

  /**
   * Whether the search modal is open.
   *
   * **The criteria live in a modal** (owner's decision, 2026-09-27): it was three rows of
   * filters for four criteria —and the category one overflowed the screen when the catalog
   * grew—, and this way the list looks clean and all criteria fit, today's and tomorrow's.
   */
  protected readonly searching = signal(false);

  /** Locally saved combinations of filters, one per browser. */
  protected readonly savedViews = signal<readonly { name: string; filters: FiltersOfInbox }[]>(
    this.readSavedViews(),
  );
  protected readonly viewName = signal('');
  protected readonly matches = signal<number | null>(null);
  private countTimer: ReturnType<typeof setTimeout> | null = null;

  /**
   * What is being written in the modal, **before applying it**.
   *
   * It is edited here and not in the real filters: inside a modal, filtering live is confusing —the
   * list behind would keep changing while five fields are filled in—, so the "Search" button applies it.
   * When the modal opens, the draft starts with what is already filtered.
   */
  protected readonly draft = signal<FiltersOfInbox>(FILTERS_EMPTY);

  /** The catalog, for the category chip. Everyone who has signed in sees it. */
  protected readonly categories = signal<readonly Category[]>([]);
  protected readonly loading = signal(true);
  protected readonly loadingMore = signal(false);
  protected readonly errorLoadMore = signal<string | null>(null);
  protected readonly announcementLoad = signal('');
  protected readonly message = signal<ScreenMessage | null>(null);

  /** The row whose quick view is open, or nothing. */
  protected readonly tooltipOpen = signal<string | null>(null);

  /** The re-reads the engine watch has done and the one it has scheduled, if any. */
  private attemptsOfEngine = 0;
  private timerOfEngine: ReturnType<typeof setTimeout> | null = null;
  private timerOfSla: ReturnType<typeof setInterval> | null = null;

  /**
   * Which of the four lists it is. The route brings it (`data.listado`), so the screen is the same
   * for all and what changes is this.
   */
  readonly list = input<'mios' | 'general'>('mios');
  private readonly containerList = viewChild<ElementRef<HTMLElement>>('containerList');
  private readonly markerOfLoad = viewChild<ElementRef<HTMLElement>>('markerOfLoad');
  private observerOfLoad: IntersectionObserver | null = null;
  /** Invalidates late responses when the person changes filters while a page is arriving. */
  private versionOfQuery = 0;
  private readonly queryOfTable = queryOfWidth(WIDTH_OF_TABLE);
  private readonly toChangeWidthOfTable = (event: MediaQueryListEvent) => {
    this.isWide.set(event.matches);
    if (event.matches) setTimeout(() => this.carryPageToStart(), 50);
  };

  /** From 768 px the table exists; below that only the cards exist. */
  protected readonly isWide = signal(isScreenWide(WIDTH_OF_TABLE));

  protected readonly role = computed(() => this.session.user()?.role ?? '');
  protected readonly isUser = computed(() => this.role() === 'user');
  protected readonly isSupport = computed(() => this.role() === 'support');
  protected readonly isDevelopment = computed(() => this.role() === 'development');
  protected readonly isAdministratorPure = computed(() => this.role() === 'administrator');

  /**
   * Who can create a ticket from here: the user, Support and Development, **and only in the
   * inbox** —"My tickets"—, which is where the button lives since it left the menu
   * (decision 53). The two "all" lists are for looking at and working on what is there, not for creating.
   */
  protected readonly canCreate = computed(
    () =>
      !this.isListOfAll() &&
      !this.isAdministratorPure() &&
      (this.isUser() || this.isSupport() || this.isDevelopment()),
  );

  /** Whether the inbox shows internal tickets, which is what decides the status chips and the name of things. */
  protected readonly lookingInternal = computed(() => this.filters().type === TYPE_INTERNAL);

  protected readonly thereAreMore = computed(() => this.page().tickets.length < this.page().total);

  /** Whether this list carries the type chip: "My tickets" for Support and Development, and the Administrator's. */
  /**
   * The view chip is carried by **"My tickets" for Support and Development**: it is where assigned ones,
   * ones you opened, ones you commented on and ones you watch are mixed (decision 62). The user does not
   * need it —everything of theirs is theirs— and the Administrator looks at the whole inbox.
   */
  protected readonly withChipOfView = computed(
    () => this.list() === 'mios' && (this.isSupport() || this.isDevelopment()),
  );

  /**
   * "My tickets" opens by combining assigned and watched; the other listings do not have this view.
   */
  private viewInitial(): { view?: string } {
    if (this.isDevelopment() && this.list() === 'mios') {
      return { view: 'assigned' };
    }
    return this.withChipOfView() ? { view: '' } : {};
  }

  /** The three views visible in the header, with the combination as the entry point. */
  protected optionsOfView(): readonly SwitchOption[] {
    return [
      { value: '', label: this.t().tickets.vistaTodos },
      { value: 'assigned', label: this.t().tickets.vistaAsignados },
      { value: 'watching', label: this.t().tickets.vistaObservo },
    ];
  }

  protected readonly withChipOfType = computed(() => this.isAdministratorPure());

  /** Whether the list shows **everything** (the two "all" ones), which is what decides the create button. */
  protected readonly isListOfAll = computed(
    () => this.list() !== 'mios' && !this.isAdministratorPure(),
  );

  protected readonly isListGeneral = computed(() => this.list() === 'general');

  constructor() {
    effect(() => {
      const marker = this.markerOfLoad()?.nativeElement;
      const thereAreMore = this.thereAreMore();
      const root = this.isWide() ? (this.containerList()?.nativeElement ?? null) : null;
      this.observerOfLoad?.disconnect();
      this.observerOfLoad = null;

      if (!marker || !thereAreMore || typeof IntersectionObserver === 'undefined') return;
      this.observerOfLoad = new IntersectionObserver(
        ([entry]) => {
          if (entry.isIntersecting) void this.loadMoreTickets();
        },
        { root: root, rootMargin: '400px 0px' },
      );
      this.observerOfLoad.observe(marker);
    });
  }

  ngAfterViewInit(): void {
    this.queryOfTable?.addEventListener('change', this.toChangeWidthOfTable);
    if (this.isWide()) setTimeout(() => this.carryPageToStart(), 50);
  }

  /**
   * The list starts here and not in the constructor: **which of the four it is comes from the route**, and the
   * router sets that data just before `ngOnInit`. In the constructor the list would always be "mine",
   * and one of the two "all" ones would request the wrong type.
   */
  ngOnInit(): void {
    this.timerOfSla = setInterval(() => this.nowTick.set(Date.now()), 1000);

    // The ticket type: the one the list sets when it is one of the "all" ones, and otherwise the usual one —the
    // user and Support, main ones; Development, internal ones; the Administrator, main ones,
    // which can be changed with their chip—.
    const query = this.route.snapshot.queryParamMap;
    const priorities = query.getAll('priority').filter(isPriority);
    const view = query.get('view') === 'all' ? '' : (query.get('view') ?? this.viewInitial().view);
    this.filters.set({
      ...FILTERS_EMPTY,
      ...this.viewInitial(),
      view,
      type: this.isListGeneral()
        ? TYPE_MAIN
        : query.get('type') === 'all'
          ? ''
          : (query.get('type') ?? this.typeInitial(view)),
      state: query.get('state') ?? '',
      q: query.get('q') ?? '',
      category: query.get('category') ?? '',
      subcategory: query.get('subcategory') ?? '',
      tag: query.get('tag') ?? '',
      priorities,
      order: query.get('order') === 'updated' ? 'updated' : 'priority',
      page: 1,
    });
    const saved = STATES_OF_NAVIGATION.get(this.keyOfNavigation());
    if (saved) {
      STATES_OF_NAVIGATION.delete(this.keyOfNavigation());
      this.filters.set({ ...saved.filters });
      this.page.set(saved.page);
      this.rememberSlaMoment(saved.page);
      this.loading.set(false);
      this.watchTheEngine();
      // The router first restores its own position (top); this inbox's memory is applied
      // right after so that it does not overwrite it when navigation ends.
      setTimeout(() => {
        if (this.isWide()) {
          const list = this.containerList()?.nativeElement;
          if (list) list.scrollTop = saved.scrollY;
        } else {
          document.documentElement.scrollTop = saved.scrollY;
          document.body.scrollTop = saved.scrollY;
        }
      }, 50);
    } else {
      void this.load();
    }
    void this.loadCategories();

    // The general list no longer has a type switch: it cleans old links with `type`.
    if (this.isListGeneral() && query.has('type')) {
      void this.router.navigate([], {
        relativeTo: this.route,
        replaceUrl: true,
        queryParams: { type: null },
        queryParamsHandling: 'merge',
      });
    }
  }

  protected t() {
    return this.texts.texts();
  }

  /** A one-second clock so the SLA countdown in the list keeps moving. */
  private readonly nowTick = signal(Date.now());
  private readonly initialMoment = Date.now();
  private readonly slaObservedAt = new Map<string, number>();

  /** SLA state for the countdown shown in the last column. */
  protected slaState(ticket: Ticket): 'on_track' | 'notice1' | 'notice2' | 'expired' {
    const remaining = this.slaRemainingSeconds(ticket);
    return remaining !== null && ticket.sla ? stateOfSla(ticket.sla, remaining) : 'on_track';
  }

  protected slaTextColor(ticket: Ticket): string {
    return colorOfSla(this.slaState(ticket));
  }

  protected slaCountdown(ticket: Ticket): string {
    const remaining = this.slaRemainingSeconds(ticket);
    return remaining === null ? '' : formatSlaTime(remaining);
  }

  protected isSlaPaused(ticket: Ticket): boolean {
    return ticket.sla?.paused === true;
  }

  protected isSlaFinished(ticket: Ticket): boolean {
    return ticket.sla !== undefined && iconOfSla(ticket.sla) === 'completed';
  }

  protected slaIconLabel(ticket: Ticket): string {
    return this.isSlaFinished(ticket)
      ? this.t().tickets.slaFinalizado
      : this.t().tickets.slaEnPausa;
  }

  private slaRemainingSeconds(ticket: Ticket): number | null {
    const sla = ticket.sla;
    if (!sla) return null;
    return remainingOfSla(
      sla,
      this.slaObservedAt.get(ticket.number) ?? this.initialMoment,
      this.nowTick(),
    );
  }

  /** Records when each SLA arrived so pagination does not shift older rows. */
  private rememberSlaMoment(page: PageOfTickets): void {
    const moment = Date.now();
    for (const ticket of page.tickets) {
      if (ticket.sla) this.slaObservedAt.set(ticket.number, moment);
    }
  }

  /**
   * Saves the list state before a real link navigates. Ctrl/Cmd/middle click keep the browser's
   * native new-tab behavior; only normal navigation uses the row handler.
   */
  protected prepareLink(ticket: Ticket): void {
    this.saveStateOfNavigation();
  }

  /** Opens the ticket detail, keeping filters, page and position for the return. */
  protected openTicket(ticket: Ticket): void {
    this.saveStateOfNavigation();
    void this.router.navigate(['/tickets', ticket.number]);
  }

  protected evaluateTooltip(key: string, content: HTMLElement): void {
    const truncated =
      content.scrollHeight > content.clientHeight + 1 ||
      content.scrollWidth > content.clientWidth + 1;
    this.tooltipOpen.set(truncated ? key : null);
  }

  protected closeTooltip(key: string): void {
    if (this.tooltipOpen() === key) this.tooltipOpen.set(null);
  }

  protected tooltipVisible(key: string): boolean {
    return this.tooltipOpen() === key;
  }

  private carryPageToStart(): void {
    document.documentElement.scrollTop = 0;
    document.body.scrollTop = 0;
  }

  /** The screen title, which is what this list is called. */
  protected title(): string {
    // The pure Administrator only has the general list: it is called Tickets, not Inbox.
    if (this.isAdministratorPure()) return this.t().menu.tickets;
    if (this.isListGeneral()) return this.t().menu.tickets;

    return this.t().menu.misTickets;
  }

  /** The status chips: those of the ticket type being viewed. */
  protected optionsOfState(): readonly SwitchOption[] {
    return optionsOfState(this.t(), this.lookingInternal(), this.isUser());
  }

  /** The type chip: it is carried by whoever can have both —Support, Development and the Administrator—. */
  protected optionsOfType(): readonly SwitchOption[] {
    return [
      { value: TYPE_MAIN, label: this.t().tickets.tipoPrincipal },
      { value: TYPE_INTERNAL, label: this.t().tickets.tipoInterno },
      { value: '', label: this.t().tickets.tipoTodos },
    ];
  }

  /**
   * The category chip: all and those from the catalog.
   *
   * It is shown **exactly as the backend returns it** —active ones for everyone, and retired ones for whoever
   * maintains the catalog—: a retired category still classifies tickets, so being able to filter by
   * it is what is needed to find them.
   */
  protected optionsOfCategory(): readonly SwitchOption[] {
    return [
      { value: '', label: this.t().tickets.todasLasCategorias },
      ...this.categories().map((category) => ({
        value: String(category.id),
        label: category.name,
      })),
    ];
  }

  /**
   * The subcategory chip: those of the category chosen in the draft. Without a category there are no
   * subcategories to offer, and changing it clears whatever there was.
   */
  protected optionsOfSubcategory(): readonly SwitchOption[] {
    const category = this.categories().find(
      (candidate) => String(candidate.id) === this.draft().category,
    );

    return [
      { value: '', label: this.t().tickets.todasLasSubcategorias },
      ...(category?.subcategories ?? [])
        .filter((subcategory) => subcategory.active)
        .map((subcategory) => ({
          value: String(subcategory.id),
          label: subcategory.name,
        })),
    ];
  }

  /** A ticket's status, as the viewer reads it. */
  protected state(ticket: Ticket): string {
    return labelOfState(this.t(), ticket.state, this.isUser());
  }

  protected requester(ticket: Ticket): string {
    return nameOf(ticket.requester) || '—';
  }

  protected owner(ticket: Ticket): string {
    return nameOf(ticket.assignee) || '—';
  }

  /** Stable Summary of the original approach. */
  protected summary(ticket: Ticket): string {
    return textOfSummary(ticket.insights?.summary, this.texts.language(), this.t());
  }

  /** And the last action. */
  protected lastAction(ticket: Ticket): string {
    return textOfSummary(ticket.insights?.lastAction, this.texts.language(), this.t());
  }

  protected updated(ticket: Ticket): string {
    return dateHour(ticket.updatedAt, this.texts.language(), this.brand.zoneTime());
  }

  protected dateUpdated(ticket: Ticket): string {
    return this.updated(ticket).split(',')[0]?.trim() || '—';
  }

  protected hourUpdated(ticket: Ticket): string {
    return this.updated(ticket).split(',').slice(1).join(',').trim();
  }

  protected labelsVisible(ticket: Ticket): readonly string[] {
    return (ticket.tags ?? []).slice(0, 2);
  }

  protected labelsHidden(ticket: Ticket): readonly string[] {
    return (ticket.tags ?? []).slice(2);
  }

  protected priority(ticket: Ticket): string {
    const p = ticket.priority ?? 'medium';
    return this.labelOfPriority(p);
  }

  protected iconOfPriority(priority: Priority): string {
    return { low: '↓', medium: '•', high: '↑', critical: '!' }[priority];
  }

  protected labelOfPriority(priority: Priority): string {
    const t = this.t().tickets;
    return {
      low: t.prioridadBaja,
      medium: t.prioridadMedia,
      high: t.prioridadAlta,
      critical: t.prioridadCritica,
    }[priority];
  }

  protected togglePriority(priority: Priority, active: boolean): void {
    this.scheduleCount();
    const current = this.draft().priorities ?? [];
    this.draft.update((filters) => ({
      ...filters,
      priorities: active ? [...current, priority] : current.filter((value) => value !== priority),
    }));
  }

  protected setSLA(value: string): void {
    this.scheduleCount();
    this.draft.update((draft) => ({
      ...draft,
      sla: value === 'risk' || value === 'expired' ? value : undefined,
    }));
  }

  protected toggleDraft(key: 'unassigned' | 'hasAttachments', value: boolean): void {
    this.scheduleCount();
    this.draft.update((draft) => ({ ...draft, [key]: value }));
  }

  protected thereAreFilters(): boolean {
    const filters = this.filters();
    return Boolean(
      filters.state ||
      filters.q ||
      filters.category ||
      filters.subcategory ||
      filters.tag ||
      filters.priorities?.length ||
      filters.unassigned ||
      filters.hasAttachments ||
      filters.sla ||
      (this.withChipOfType() && filters.type !== this.typeInitial()),
    );
  }

  protected filter(
    key: 'type' | 'state' | 'view' | 'category' | 'subcategory',
    value: string,
  ): void {
    this.filters.update((filters) => ({
      ...filters,
      [key]: value,
      // When the view changes, the type is readjusted: "Watching" looks at both.
      ...(key === 'view' ? { type: this.typeInitial(value) } : {}),
      page: 1,
    }));
    void this.restartYLoad();
  }

  protected saveCurrentView(): void {
    const name = this.viewName().trim();
    if (!name) return;
    const views = [...this.savedViews(), { name, filters: { ...this.filters() } }];
    this.savedViews.set(views);
    this.viewName.set('');
    try {
      localStorage.setItem('catalina.savedViews', JSON.stringify(views));
    } catch {
      // Storage can be unavailable; the view still applies during this session.
    }
  }

  protected applyView(view: { name: string; filters: FiltersOfInbox }): void {
    this.filters.set({ ...view.filters, page: 1 });
    this.searching.set(false);
    void this.restartYLoad();
  }

  protected removeSavedView(name: string): void {
    const views = this.savedViews().filter((view) => view.name !== name);
    this.savedViews.set(views);
    try {
      localStorage.setItem('catalina.savedViews', JSON.stringify(views));
    } catch {
      // Nothing else to do.
    }
  }

  private readSavedViews(): readonly { name: string; filters: FiltersOfInbox }[] {
    try {
      const raw = localStorage.getItem('catalina.savedViews');
      return raw ? (JSON.parse(raw) as { name: string; filters: FiltersOfInbox }[]) : [];
    } catch {
      return [];
    }
  }

  protected toggleTicket(ticket: Ticket, checked: boolean): void {
    if (
      checked &&
      this.selected().size &&
      ticket.internal !== this.selectedTickets()[0]?.internal
    ) {
      this.message.set({ variant: 'error', text: this.t().tickets.seleccionMismoTipo });
      return;
    }
    this.selected.update((current) => {
      const next = new Set(current);
      if (checked) next.add(ticket.number);
      else next.delete(ticket.number);
      return next;
    });
    if (checked) void this.loadBulkOwners();
  }

  protected togglePage(): void {
    const numbers = this.page().tickets.map((ticket) => ticket.number);
    const all = numbers.length > 0 && numbers.every((number) => this.selected().has(number));
    this.selected.set(all ? new Set() : new Set(numbers));
    if (!all) void this.loadBulkOwners();
  }

  protected pageSelected(): boolean {
    const numbers = this.page().tickets.map((ticket) => ticket.number);
    return numbers.length > 0 && numbers.every((number) => this.selected().has(number));
  }

  protected pageIndeterminate(): boolean {
    const numbers = this.page().tickets;
    const selected = numbers.filter((ticket) => this.selected().has(ticket.number)).length;
    return selected > 0 && selected < numbers.length;
  }

  protected clearSelection(): void {
    this.selected.set(new Set());
    this.bulkAction.set(null);
    this.bulkComment.set('');
    this.bulkAssignee.set('');
  }

  protected openBulk(action: 'assign' | 'progress' | 'resolve' | 'close'): void {
    this.bulkComment.set('');
    this.bulkAction.set(action);
  }

  protected bulkLabel(): string {
    const labels = this.t().tickets;
    switch (this.bulkAction()) {
      case 'assign':
        return labels.asignar;
      case 'progress':
        return labels.enProgreso;
      case 'resolve':
        return labels.resolver;
      case 'close':
        return labels.cerrar;
      default:
        return '';
    }
  }

  protected async confirmBulk(): Promise<void> {
    const action = this.bulkAction();
    const tickets = this.selectedTickets();
    if (!action || !tickets.length || this.bulkWorking()) return;
    const comment = this.bulkComment().trim();
    if ((action === 'resolve' || action === 'close') && !comment) {
      this.message.set({ variant: 'error', text: this.t().tickets.comentarioObligatorio });
      return;
    }
    const owner = Number(this.bulkAssignee());
    if (action === 'assign' && !owner) return;

    this.bulkWorking.set(true);
    const failed: string[] = [];
    let done = 0;
    for (const ticket of tickets) {
      try {
        if (action === 'assign') await this.tickets.assign(ticket.number, owner);
        if (action === 'progress')
          await this.tickets.moveState(ticket.number, { to: 'in_progress' });
        if (action === 'resolve') {
          await this.tickets.moveState(ticket.number, {
            to: 'resolved',
            comment,
            ...(ticket.internal ? { resolutionKind: 'work' as const } : {}),
          });
        }
        if (action === 'close')
          await this.tickets.moveState(ticket.number, { to: 'closed', comment });
        done += 1;
      } catch {
        failed.push(ticket.number);
      }
    }
    this.bulkWorking.set(false);
    this.bulkAction.set(null);
    this.clearSelection();
    this.message.set({
      variant: failed.length ? 'atencion' : 'exito',
      text:
        interpolate(this.t().tickets.resultadoMasivo, {
          done: String(done),
          failed: String(failed.length),
        }) + (failed.length ? `: ${failed.join(', ')}` : ''),
    });
    await this.restartYLoad();
  }

  private async loadBulkOwners(): Promise<void> {
    if (this.bulkOwners().length) return;
    try {
      const owners = await this.tickets.owners();
      this.bulkOwners.set(this.selectionKind() === 'internal' ? owners.internal : owners.main);
    } catch {
      this.bulkOwners.set([]);
    }
  }

  /** Opens the modal with what is already filtered, to correct it instead of starting from scratch. */
  protected openSearch(): void {
    this.draft.set({ ...this.filters() });
    this.searching.set(true);
    this.scheduleCount();
  }

  /** Counts the draft with a small debounce, so typing does not send one request per key. */
  private scheduleCount(): void {
    if (this.countTimer) clearTimeout(this.countTimer);
    this.countTimer = setTimeout(() => {
      const draft = { ...this.draft(), page: 1 };
      void this.tickets
        .count(draft)
        .then((total) => this.matches.set(total))
        .catch(() => this.matches.set(null));
    }, 250);
  }

  /** Closes the modal **without applying**: whatever was written in it is discarded. */
  protected closeSearch(): void {
    this.searching.set(false);
  }

  /** Applies what is in the modal: it is the "Search" button. */
  protected applySearch(): void {
    this.filters.set({ ...this.draft(), page: 1 });
    this.searching.set(false);
    void this.restartYLoad();
  }

  /** What is written in the modal: **it does not filter yet**, it only fills the draft. */
  protected writeInTheDraft(
    key: 'q' | 'tag' | 'state' | 'type' | 'view' | 'category' | 'subcategory',
    value: string,
  ): void {
    // The tag is normalized **when applying it**, which is how it is stored: lowercase and hyphens.
    const clean = key === 'tag' ? normalizeLabel(value) : value;

    this.scheduleCount();
    this.draft.update((draft) => ({
      ...draft,
      [key]: clean,
      // **When the category changes, the subcategory is cleared**: the previous one may not exist in the new one.
      ...(key === 'category' ? { subcategory: '' } : {}),
      // **When the view changes, the type is readjusted**: looking at what one watches crosses both types, and
      // Development's "My tickets" starts on internal ones —which is their work—, so "Watching" has to
      // release that filter or it would not see what continues on the other side. It is the same rule the chip had
      // when it was in sight: moving it into the modal lost it, and the mentions test caught it.
      ...(key === 'view' ? { type: this.typeInitial(clean) } : {}),
    }));
  }

  /** How many criteria are set: it is what the header summary says. */
  protected howManyFilters(): number {
    return this.filterKeys().length;
  }

  /** The header summary: "3 filters · Search, Status, Category". */
  protected summaryOfFilters(): string {
    const howMany = this.howManyFilters();
    const label =
      howMany === 1
        ? this.t().tickets.resumenUnFiltro
        : interpolate(this.t().tickets.resumenFiltros, { n: String(howMany) });

    return `${label} · ${this.filterKeys().join(', ')}`;
  }

  /**
   * The criteria that are set, **by name**: it is what the list summary shows, and what
   * makes it understandable why few tickets appear without having to open the modal.
   */
  protected filterKeys(): readonly string[] {
    const filters = this.filters();
    const placed: string[] = [];

    if (filters.q) {
      placed.push(this.t().tickets.buscarEtiqueta);
    }
    if (this.withChipOfType() && filters.type !== this.typeInitial()) {
      placed.push(this.t().tickets.filtroTipo);
    }
    if (filters.state) {
      placed.push(this.t().tickets.filtroEstado);
    }
    if (filters.category) {
      placed.push(this.t().tickets.filtroCategoria);
    }
    if (filters.subcategory) {
      placed.push(this.t().tickets.filtroSubcategoria);
    }
    if (filters.tag) {
      placed.push(this.t().tickets.filtroEtiqueta);
    }
    if (filters.priorities?.length) {
      placed.push(this.t().tickets.filtroPrioridad);
    }
    if (filters.unassigned) {
      placed.push(this.t().tickets.filtroSinAsignar);
    }
    if (filters.hasAttachments) {
      placed.push(this.t().tickets.filtroConAdjuntos);
    }
    if (filters.sla) {
      placed.push(
        filters.sla === 'expired' ? this.t().tickets.slaVencido : this.t().tickets.slaEnRiesgo,
      );
    }

    return placed;
  }

  protected filterChips(): readonly {
    key:
      | 'q'
      | 'type'
      | 'state'
      | 'category'
      | 'subcategory'
      | 'tag'
      | 'priorities'
      | 'unassigned'
      | 'hasAttachments'
      | 'sla';
    label: string;
  }[] {
    const filters = this.filters();
    const chips: {
      key:
        | 'q'
        | 'type'
        | 'state'
        | 'category'
        | 'subcategory'
        | 'tag'
        | 'priorities'
        | 'unassigned'
        | 'hasAttachments'
        | 'sla';
      label: string;
    }[] = [];
    if (filters.q) chips.push({ key: 'q', label: this.t().tickets.buscarEtiqueta });
    if (this.withChipOfType() && filters.type !== this.typeInitial())
      chips.push({ key: 'type', label: this.t().tickets.filtroTipo });
    if (filters.state) chips.push({ key: 'state', label: this.t().tickets.filtroEstado });
    if (filters.category) chips.push({ key: 'category', label: this.t().tickets.filtroCategoria });
    if (filters.subcategory)
      chips.push({ key: 'subcategory', label: this.t().tickets.filtroSubcategoria });
    if (filters.tag) chips.push({ key: 'tag', label: this.t().tickets.filtroEtiqueta });
    if (filters.priorities?.length)
      chips.push({ key: 'priorities', label: this.t().tickets.filtroPrioridad });
    if (filters.unassigned)
      chips.push({ key: 'unassigned', label: this.t().tickets.filtroSinAsignar });
    if (filters.hasAttachments)
      chips.push({ key: 'hasAttachments', label: this.t().tickets.filtroConAdjuntos });
    if (filters.sla)
      chips.push({
        key: 'sla',
        label:
          filters.sla === 'expired' ? this.t().tickets.slaVencido : this.t().tickets.slaEnRiesgo,
      });
    return chips;
  }

  protected removeFilter(
    key:
      | 'q'
      | 'type'
      | 'state'
      | 'category'
      | 'subcategory'
      | 'tag'
      | 'priorities'
      | 'unassigned'
      | 'hasAttachments'
      | 'sla',
  ): void {
    this.filters.update((filters) => ({
      ...filters,
      [key]:
        key === 'priorities'
          ? []
          : key === 'unassigned' || key === 'hasAttachments'
            ? false
            : key === 'sla'
              ? undefined
              : '',
      ...(key === 'category' ? { subcategory: '' } : {}),
      ...(key === 'type' ? { type: this.typeInitial() } : {}),
      page: 1,
    }));
    void this.restartYLoad();
  }

  /** Removes all filters and reloads: it is the summary button, and the modal's. */
  protected cleanFilters(): void {
    this.draft.set({ ...FILTERS_EMPTY, type: this.typeInitial() });
    this.filters.set({ ...FILTERS_EMPTY, type: this.typeInitial() });
    this.searching.set(false);
    void this.restartYLoad();
  }

  protected retryLoad(): void {
    void this.loadMoreTickets();
  }

  protected goToNew(): void {
    void this.router.navigate(['/tickets/new']);
  }

  /**
   * The type is set by the list and by the operational role. In "My tickets", Support queries
   * main ones and Development internal ones; an accumulative Admin capability does not widen that level.
   */
  private typeInitial(_view = this.filters().view): string {
    if (this.isListGeneral()) return TYPE_MAIN;
    if (this.isDevelopment()) {
      return '';
    }

    return TYPE_MAIN;
  }

  /** The list filters, with "mine" when the list is the inbox. */
  private filtersOfTheList(): FiltersOfInbox {
    const filters = this.filters();

    // Only the factory identity lacks an operational role. Accumulative Admin keeps the personal
    // inbox of Support or Development (docs/users-and-permissions.md, section 16).
    return this.list() === 'mios' && !this.isAdministratorPure()
      ? { ...filters, mine: true }
      : filters;
  }

  /**
   * Fetches the catalog for the category chip.
   *
   * If it does not arrive, the list is still visible and only a filter is missing: it is not a screen failure, so
   * no notice is raised for this.
   */
  private async loadCategories(): Promise<void> {
    try {
      this.categories.set((await this.tickets.categories()).categories);
    } catch {
      this.categories.set([]);
    }
  }

  private async load(): Promise<void> {
    void this.syncAddress();
    await this.readTheList();
    this.watchTheEngine();
  }

  private async restartYLoad(): Promise<void> {
    this.versionOfQuery += 1;
    this.clearSelection();
    this.filters.update((filters) => ({ ...filters, page: 1 }));
    this.page.set({ tickets: [], total: 0, page: 1, perPage: 20 });
    this.loadingMore.set(false);
    this.errorLoadMore.set(null);
    this.announcementLoad.set('');
    if (this.isWide()) {
      const list = this.containerList()?.nativeElement;
      if (list) list.scrollTop = 0;
    } else {
      this.carryPageToStart();
    }
    await this.load();
  }

  private syncAddress(): Promise<boolean> {
    const f = this.filters();
    return this.router.navigate([], {
      relativeTo: this.route,
      replaceUrl: true,
      queryParams: {
        type:
          this.isListGeneral() && !this.isAdministratorPure()
            ? null
            : this.withChipOfType() && f.type !== this.typeInitial(f.view)
              ? f.type || 'all'
              : null,
        state: f.state || null,
        q: f.q || null,
        category: f.category || null,
        subcategory: f.subcategory || null,
        tag: f.tag || null,
        view: this.withChipOfView() && f.view !== this.viewInitial().view ? f.view || 'all' : null,
        priority: f.priorities?.length ? f.priorities : null,
        order: f.order === 'updated' ? 'updated' : null,
        page: null,
      },
    });
  }

  /** The list request, without touching the engine watch: loading and re-reading share it. */
  private async readTheList(): Promise<void> {
    const version = this.versionOfQuery;
    this.loading.set(true);

    try {
      const page = await this.tickets.list(this.filtersOfTheList());
      if (version !== this.versionOfQuery) return;
      this.page.set(page);
      this.rememberSlaMoment(page);
    } catch (error) {
      if (version !== this.versionOfQuery) return;
      this.page.set({ tickets: [], total: 0, page: 1, perPage: 0 });
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      if (version === this.versionOfQuery) this.loading.set(false);
    }
  }

  protected async loadMoreTickets(): Promise<void> {
    if (this.loading() || this.loadingMore() || !this.thereAreMore()) return;

    this.loadingMore.set(true);
    this.errorLoadMore.set(null);
    const version = this.versionOfQuery;
    const pageNext = this.page().page + 1;

    try {
      const received = await this.tickets.list({
        ...this.filtersOfTheList(),
        page: pageNext,
      });
      if (version !== this.versionOfQuery) return;
      const known = new Set(this.page().tickets.map((ticket) => ticket.number));
      const newValue = received.tickets.filter((ticket) => !known.has(ticket.number));
      this.page.update((current) => ({
        ...received,
        tickets: [...current.tickets, ...newValue],
      }));
      this.rememberSlaMoment(received);
      this.announcementLoad.set(
        interpolate(this.t().tickets.cargaMasAnuncio, { n: String(newValue.length) }),
      );
      this.scheduleReread();
    } catch {
      if (version === this.versionOfQuery) {
        this.errorLoadMore.set(this.t().tickets.cargaMasError);
      }
    } finally {
      if (version === this.versionOfQuery) this.loadingMore.set(false);
    }
  }

  /**
   * **The engine refreshes itself** (amendment of 2026-09-29): after any action that reloads
   * the list, if any ticket still has its reason or last action as `pending`, the screen
   * **reads again on its own** until they stop being so.
   *
   * It is the same mechanism as the record (`ticket-vista.ts`, `esperarAlMotor`) adapted to a list with
   * several tickets: **it repeats every `ESPERA_DEL_MOTOR`** and **it stops when reaching `INTENTOS_DEL_MOTOR`**.
   * It is not shared with the record because that file belongs to another colleague and cannot be touched.
   */
  private watchTheEngine(): void {
    // Each real load —filter, page or search— starts the whole budget afresh.
    this.attemptsOfEngine = 0;
    this.scheduleReread();
  }

  /** Schedules the next re-read, if there is still budget and something is still pending. */
  private scheduleReread(): void {
    if (this.timerOfEngine !== null) {
      clearTimeout(this.timerOfEngine);
      this.timerOfEngine = null;
    }

    if (!this.thereAreSummariesPendingList() || this.attemptsOfEngine >= ATTEMPTS_OF_ENGINE) {
      return;
    }

    this.timerOfEngine = setTimeout(() => {
      this.timerOfEngine = null;
      this.attemptsOfEngine += 1;
      void this.refreshListLoaded().then(() => this.scheduleReread());
    }, WAIT_OF_ENGINE);
  }

  /** Whether any ticket on the page still has the engine pending in either of the two fields. */
  private thereAreSummariesPendingList(): boolean {
    return this.page().tickets.some(
      (ticket) =>
        ticket.insights?.summary.state === 'pending' ||
        ticket.insights?.lastAction.state === 'pending',
    );
  }

  private async refreshListLoaded(): Promise<void> {
    const lastPage = this.page().page;
    const pages: PageOfTickets[] = [];
    try {
      for (let page = 1; page <= lastPage; page += 1) {
        pages.push(await this.tickets.list({ ...this.filtersOfTheList(), page }));
      }
      const tickets = pages.flatMap((page) => page.tickets);
      const last = pages.at(-1);
      if (last) {
        this.page.set({ ...last, tickets });
        this.rememberSlaMoment({ ...last, tickets });
      }
    } catch {
      // The AI refresh neither replaces nor empties what the person is already reading.
    }
  }

  private keyOfNavigation(): string {
    const { page: _page, ...filters } = this.filters();
    return `${this.list()}:${JSON.stringify(filters)}`;
  }

  private saveStateOfNavigation(): void {
    const scrollY = this.isWide()
      ? (this.containerList()?.nativeElement.scrollTop ?? 0)
      : window.scrollY || document.documentElement.scrollTop;
    STATES_OF_NAVIGATION.set(this.keyOfNavigation(), {
      filters: { ...this.filters() },
      page: this.page(),
      scrollY,
    });
  }

  ngOnDestroy(): void {
    this.observerOfLoad?.disconnect();
    this.queryOfTable?.removeEventListener('change', this.toChangeWidthOfTable);
    if (this.timerOfEngine !== null) {
      clearTimeout(this.timerOfEngine);
      this.timerOfEngine = null;
    }
    if (this.timerOfSla !== null) {
      clearInterval(this.timerOfSla);
      this.timerOfSla = null;
    }
  }
}

function isPriority(value: string): value is Priority {
  return ['low', 'medium', 'high', 'critical'].includes(value);
}
