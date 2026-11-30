import { Component, OnDestroy, OnInit, computed, inject, input, signal } from '@angular/core';
import { Router } from '@angular/router';

import { TranslationService } from '../../core/i18n/translation.service';
import { SessionService } from '../../core/services/session.service';
import { TextArea } from '../../shared/components/text-area';
import { Button } from '../../shared/components/button';
import { Dialog } from '../../shared/components/dialog';
import { Switch, type SwitchOption } from '../../shared/components/switch';
import { Status } from '../../shared/components/status';
import { Select, type SelectOption } from '../../shared/components/select';
import { errorKey } from '../../shared/errors';
import { queryOfWidth } from '../../shared/screen';
import { ToastService } from '../../shared/components/toast';
import { ActionsOfTicket } from './ticket-actions';
import { labelOfState } from './tags';
import { TicketView, type Owners } from './ticket-view';
import { SlaAccount } from './sla-account';
import { ActionMenu, type ActionMenuItem } from '../../shared/components/action-menu';
import {
  TicketsService,
  type Category,
  type DetailOfTicket,
  type TicketType,
} from './tickets.service';
import { SystemsService, type System } from '../../shared/services/systems.service';

/** The three ways to look at a detail with an internal ticket. */
type VariantOfView = 'principal' | 'losdos' | 'interno';

/**
 * The ticket detail: **the central piece**, and a single screen for the four roles.
 *
 * Here lives **the dual view** (`docs/interfaz-y-experiencia.md`, section 5): when the ticket has an
 * internal one and the viewer can see it, the switch appears —Main · Both · Internal— and by
 * default both are seen, because whoever is there wants both things. **On mobile and portrait tablet
 * "Both" is not offered**: two columns do not fit and it switches between Main and Internal. **If there is no
 * internal one, nothing appears**: there is nothing to compare.
 *
 * The user **never sees the internal one** —neither the switch nor the column—: what they see is their main ticket with
 * what Support has written to them (`docs/usuarios-y-permisos.md`, rule 1 of section 3).
 */
@Component({
  selector: 'app-ticket-page',
  imports: [
    ActionsOfTicket,
    TextArea,
    Button,
    Switch,
    Dialog,
    Status,
    Select,
    TicketView,
    SlaAccount,
    ActionMenu,
  ],
  templateUrl: './ticket-page.html',
})
export class TicketPage implements OnInit, OnDestroy {
  /** The number that comes in the address: `ACME-2026-0042` or `INT-ACME-2026-0042`. */
  readonly number = input.required<string>();

  private readonly tickets = inject(TicketsService);
  private readonly systems = inject(SystemsService);
  private readonly texts = inject(TranslationService);
  private readonly session = inject(SessionService);
  private readonly router = inject(Router);

  /** The main ticket, if any: it is the one requested or the parent of an internal one. */
  protected readonly main = signal<DetailOfTicket | null>(null);
  protected readonly internal = signal<DetailOfTicket | null>(null);

  protected readonly loading = signal(true);
  private readonly toast = inject(ToastService);
  protected readonly owners = signal<Owners>({ main: [], internal: [] });
  /** The category catalog, which the record needs to be able to change classification. */
  protected readonly categories = signal<readonly Category[]>([]);
  protected readonly variant = signal<VariantOfView>('principal');
  protected readonly copied = signal(false);
  private lastVariantIndividual: Exclude<VariantOfView, 'losdos'> | null = null;

  /** The two conversations fit as a comparison from 1152 px (decision 8B). */
  private readonly queryOfComparison = queryOfWidth(1152);
  protected readonly fitsTheComparison = signal(this.queryOfComparison?.matches ?? true);
  private readonly toChangeTheWidth = (event: MediaQueryListEvent): void => {
    this.fitsTheComparison.set(event.matches);
    if (!event.matches && this.variant() === 'losdos') {
      this.variant.set(this.lastVariantIndividual ?? this.viewOfEntry());
    }
  };

  protected readonly isUser = computed(() => this.session.user()?.role === 'user');

  /** Development enters through the internal one: it is the ticket they work on. */
  protected readonly isDevelopment = computed(() => this.session.user()?.role === 'development');
  protected readonly isAdministrator = this.session.isAdministrator;

  /** Reclassification is an Administrator action. */
  protected readonly reclassifying = signal(false);
  protected readonly reclassifyOpen = signal(false);
  protected readonly reclassifyType = signal('');
  protected readonly reclassifyReason = signal('');
  protected readonly reclassifyTypes = signal<readonly TicketType[]>([]);
  protected readonly reclassifySystem = signal('');
  protected readonly reclassifyCategory = signal('');
  protected readonly systemList = signal<readonly System[]>([]);

  /** The main ticket cannot be closed while its internal one is not resolved. */
  protected readonly closureBlocked = computed(() => {
    const internal = this.internal();
    return internal !== null && internal.ticket.state !== 'resolved';
  });

  /** Whether there is an internal one and the viewer can see it: only then does the dual view exist. */
  protected readonly thereAreInternal = computed(() => !this.isUser() && this.internal() !== null);

  /**
   * The view with which the ticket opens.
   *
   * **And if the internal one was requested, the internal one is shown** even if you are Support: it is what
   * anyone pressing an `INT-…` link expects (owner's decision, 2026-09-27).
   */
  private viewOfEntry(): VariantOfView {
    if (!this.thereAreInternal()) {
      return 'principal';
    }

    // What was requested rules: if the address was an `INT-…` one, the internal one is shown.
    if (this.internal() !== null && this.main() !== null && this.requestWasTheInternal) {
      return 'interno';
    }

    return this.isDevelopment() ? 'interno' : 'principal';
  }

  /** Whether the number opened was the internal one and not the main one. */
  private requestWasTheInternal = false;

  protected readonly optionsOfView = computed<readonly SwitchOption[]>(() => {
    const options: SwitchOption[] = [
      { value: 'principal', label: this.t().tickets.vistaPrincipal },
    ];
    if (this.fitsTheComparison()) {
      options.push({ value: 'losdos', label: this.t().tickets.vistaDoble });
    }
    options.push({ value: 'interno', label: this.t().tickets.vistaInterna });
    return options;
  });

  constructor() {
    this.queryOfComparison?.addEventListener('change', this.toChangeTheWidth);
  }

  ngOnDestroy(): void {
    this.queryOfComparison?.removeEventListener('change', this.toChangeTheWidth);
  }

  protected classesOfPage(): string {
    const base = 'flex flex-col gap-6';
    return this.variant() === 'losdos'
      ? `${base} h-[calc(100dvh-4.5rem)] min-h-0 w-full max-w-none overflow-hidden`
      : `${base} mx-auto max-w-[88rem]`;
  }

  protected changeVariant(value: string): void {
    const variant = value as VariantOfView;
    if (variant !== 'losdos') {
      this.lastVariantIndividual = variant;
    }
    this.variant.set(variant);
  }

  /**
   * The ticket being viewed when **only one is seen**, which is the one carrying the actions
   * dropdown in the top row (decision 78).
   *
   * With the switch on "Both" it returns null on purpose: there is not a single ticket there, and each
   * column carries its own dropdown in its header, because each one has its status and from a
   * control above it would not be known which one is being changed.
   */
  protected readonly detailUnique = computed<DetailOfTicket | null>(() => {
    switch (this.variant()) {
      case 'interno':
        return this.internal();
      case 'losdos':
        return null;
      default:
        return this.main();
    }
  });

  ngOnInit(): void {
    this.showNoticeOfAccountCreated();
    void this.load();
  }

  /**
   * Collects the notice creation left when it made the requester's account. It is shown only once,
   * when arriving at the ticket, and it does not travel in the URL.
   */
  private showNoticeOfAccountCreated(): void {
    const notice = this.tickets.takeNoticeOfAccountCreated();
    if (!notice) {
      return;
    }

    const texts = this.t().tickets;
    const text =
      notice.origin === 'ad'
        ? notice.notified
          ? texts.cuentaCreadaAvisada
          : texts.cuentaCreadaSinAviso
        : texts.cuentaCreadaLocal;

    this.toast.show({
      variant: notice.notified || notice.origin !== 'ad' ? 'exito' : 'atencion',
      text,
    });
  }

  protected t() {
    return this.texts.texts();
  }

  /** The number shown at the top: the one that was requested. */
  /**
   * **The number the viewer works with** (owner's decision, 2026-09-29): Development enters
   * through the internal one, so the internal one is their number; Support and the Administrator, through the main one. The
   * other goes next to it, as a reference and muted.
   */
  protected numberOfTop(): string {
    return this.numberOfMyTeam() ?? this.numberOfReference() ?? this.number();
  }

  /** The other ticket's number, the one that is not the viewer's: the reference. */
  protected numberOfReference(): string | null {
    return this.isDevelopment()
      ? (this.main()?.ticket.number ?? null)
      : (this.internal()?.ticket.number ?? null);
  }

  /** The number of the viewer's team ticket, if the ticket has both sides. */
  private numberOfMyTeam(): string | null {
    if (this.isDevelopment()) {
      return this.internal()?.ticket.number ?? null;
    }

    return this.main()?.ticket.number ?? null;
  }

  protected stateOfTop(): { state: string; text: string } | null {
    // **The chip is the one of the ticket whose number is shown**, not always the main one's. With Development
    // on the internal one, the header carries the `INT-…` and its status has to be the internal one's; otherwise, the
    // number and the chip contradict each other (decision 90 of `docs/modules/tickets.md`).
    const detail = this.detailOfTop();
    if (!detail) {
      return null;
    }

    // **With the same language as the rest of the screen**: if the user reads "Received" below, they cannot
    // read "New" above (docs/interfaz-y-experiencia.md, section 3.5). The appearance test found it,
    // looking for "Received" and finding "New".
    return {
      state: detail.ticket.state,
      text: labelOfState(this.t(), detail.ticket.state, this.isUser()),
    };
  }

  /** The detail corresponding to the header's number: the internal one or the main one. */
  private detailOfTop(): DetailOfTicket | null {
    const internal = this.internal();
    if (internal && this.numberOfTop() === internal.ticket.number) {
      return internal;
    }

    return this.main() ?? internal;
  }

  /**
   * Copies the number: it is what is said out loud and what is pasted into an email.
   *
   * If the browser does not allow using the clipboard, **it is said**: a button that does nothing and does not
   * say so is worse than not having it, because whoever presses it is left believing they already have it copied.
   */
  protected async copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(this.numberOfTop());
      this.toast.close();
      this.copied.set(true);
      setTimeout(() => this.copied.set(false), 2000);
    } catch {
      this.toast.show({ variant: 'atencion', text: this.t().tickets.copiarNoSePudo });
    }
  }

  protected goToTheInbox(): void {
    void this.router.navigate(['/my-tickets']);
  }

  /** Reads the ticket and its internal one again, after any change. */
  protected reclassifyActions(): readonly ActionMenuItem[] {
    return [
      {
        id: 'reclassify',
        label: this.t().tickets.reclasificar,
        disabled: this.reclassifying(),
      },
    ];
  }

  protected async openReclassification(): Promise<void> {
    try {
      const [response, categories, systemList] = await Promise.all([
        this.tickets.types(),
        this.tickets.categories(),
        this.systems.systemList(),
      ]);
      const current = this.main()?.ticket.requestType ?? 'incident';
      const others = response.types.filter((t) => t.active && t.code !== current);
      this.reclassifyTypes.set(others);
      this.reclassifyType.set(others[0]?.code ?? '');
      this.reclassifyReason.set('');
      this.reclassifySystem.set('');
      this.reclassifyCategory.set('');
      this.categories.set(categories.categories);
      this.systemList.set(systemList.systems);
      this.reclassifyOpen.set(true);
    } catch (error) {
      this.toast.show({ variant: 'error', text: this.texts.error(errorKey(error)) });
    }
  }

  protected optionsOfReclassification(): readonly SelectOption[] {
    return this.reclassifyTypes().map((t) => ({
      value: t.code,
      label:
        t.code === 'incident' ? this.t().tickets.tipoIncidente : this.t().tickets.tipoDesarrollo,
      group: this.t().tickets.tipoSolicitud,
    }));
  }

  protected optionsOfSystemReclassification(): readonly SelectOption[] {
    return [
      {
        value: '',
        label: this.t().tickets.elegirSistema,
        group: this.t().tickets.sistema,
        disabled: true,
      },
      ...this.systemList()
        .filter((s) => s.active !== false)
        .map((s) => ({ value: String(s.id), label: s.name, group: this.t().tickets.sistema })),
    ];
  }

  protected optionsOfCategoryReclassification(): readonly SelectOption[] {
    return [
      {
        value: '',
        label: this.t().tickets.elegirCategoria,
        group: this.t().tickets.categoria,
        disabled: true,
      },
      ...this.categories()
        .filter((c) => c.active)
        .map((c) => ({ value: String(c.id), label: c.name, group: this.t().tickets.categoria })),
    ];
  }

  protected changeTypeOfReclassification(value: string): void {
    this.reclassifyType.set(value);
    this.reclassifySystem.set('');
    this.reclassifyCategory.set('');
  }

  protected async confirmReclassification(): Promise<void> {
    const current = this.main();
    const isDevelopment = this.reclassifyType() === 'development';
    if (!current || !this.reclassifyType() || !this.reclassifyReason().trim()) {
      return;
    }
    if (isDevelopment && !this.reclassifySystem()) return;
    if (!isDevelopment && !this.reclassifyCategory()) return;
    this.reclassifying.set(true);
    try {
      const response = await this.tickets.reclassify(
        current.ticket.number,
        this.reclassifyType() as 'incident' | 'development',
        this.reclassifyReason().trim(),
        isDevelopment
          ? { systemId: Number(this.reclassifySystem()) }
          : { categoryId: Number(this.reclassifyCategory()) },
      );
      this.reclassifyOpen.set(false);
      this.toast.show({ variant: 'exito', text: this.t().tickets.reclasificado });
      await this.router.navigate(['/tickets', response.ticket.number]);
    } catch (error) {
      this.toast.show({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.reclassifying.set(false);
    }
  }

  protected async reload(): Promise<void> {
    await this.load(false);
  }

  private async load(withLoading = true): Promise<void> {
    if (withLoading) {
      this.loading.set(true);
    }

    try {
      const request = await this.tickets.record(this.number());

      if (request.ticket.internal) {
        // The internal one has been opened: its main one is the other side of the dual view.
        this.requestWasTheInternal = true;
        this.internal.set(request);
        this.main.set(
          request.ticket.parent ? await this.tickets.record(request.ticket.parent) : null,
        );
      } else {
        this.main.set(request);
        this.internal.set(
          request.ticket.child ? await this.tickets.record(request.ticket.child) : null,
        );
      }

      // **The default view is the role's** (owner's decision, 2026-09-27): Support enters
      // through the main one and Development through the internal one, which is the ticket each one works on. Both
      // can switch to "Both" or the other one.
      //
      // **Only when opening the ticket**: on a later reload —after assigning, commenting or moving— the
      // view the viewer chose is kept. Returning to the default one took Support out of the
      // internal one right after reassigning it and the notice that it had been assigned was lost.
      if (withLoading) {
        this.changeVariant(this.viewOfEntry());
      }

      await this.loadOwners();
      await this.loadCategories();
    } catch (error) {
      this.main.set(null);
      this.internal.set(null);
      this.toast.show({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.loading.set(false);
    }
  }

  /** Who can be the assignee: the tickets module says so, which is this screen's API. */
  private async loadOwners(): Promise<void> {
    if (this.isUser()) {
      return;
    }

    try {
      this.owners.set(await this.tickets.owners());
    } catch {
      // Without the list assigning is impossible, but the ticket is still visible: it is not a screen failure.
    }
  }

  /**
   * The category catalog, which the record needs to be able to change classification.
   *
   * If it does not arrive, the ticket is still visible with the category it brings: only the ability to change it is lost.
   */
  private async loadCategories(): Promise<void> {
    try {
      this.categories.set((await this.tickets.categories()).categories);
    } catch {
      this.categories.set([]);
    }
  }
}
