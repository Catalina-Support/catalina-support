import { Component, OnInit, computed, inject, signal, viewChild } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';

import { TranslationService } from '../../core/i18n/translation.service';
import { SessionService } from '../../core/services/session.service';
import { Notice, type ScreenMessage } from '../../shared/components/notice';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import {
  EditorWithAttachments,
  type EditorWithAttachmentsTexts,
} from '../../shared/components/editor-with-attachments';
import { Select, type SelectOption } from '../../shared/components/select';
import { Icon } from '../../shared/components/icon';
import { Card } from '../../shared/components/card';
import { Toast, ToastService } from '../../shared/components/toast';
import { Dialog } from '../../shared/components/dialog';
import { PersonOriginFields } from '../../shared/components/person-origin-fields';
import type { PersonCandidate } from '../../shared/people';
import { errorKey } from '../../shared/errors';
import { interpolate, optionsOfCategory, optionsOfSubcategory } from './tags';
import {
  TicketsService,
  type Category,
  type Priority,
  type Subcategory,
  type TicketType,
} from './tickets.service';

/**
 * Ticket creation: **subject, category and description, with the attachments inside**.
 *
 * It is a screen and not a dialog, unlike account creation: here a long text is written
 * and files are attached, and that needs room (`docs/interface-and-experience.md`, section 3.7).
 *
 * **Support can create the ticket on behalf of someone else** —the case of someone calling by
 * phone— and that is why their form carries a field with **the requester's email**: the email is the
 * identifier of people in this product, and it is what they have at hand
 * (`docs/modules/tickets.md`, section 5).
 *
 * **Creation debuts the classification** (section 2.3.2): the **category is required** —there is no ticket
 * without classification, and if the catalog has no active one it cannot be created and it is said—. **Tags are not
 * requested** (decision 82): they belong to Support and Development, who set them on the ticket's record; whoever
 * opens the ticket chooses its category and that is it.
 *
 * **Creation has one more step than a comment** (section 2.3): the number does not exist until the
 * ticket is created, and the attachment hangs from a ticket, so first the ticket is created with its
 * description, then its files are uploaded and then **the description is saved again** with the
 * final references. The screen does not show it: the person sees a single create button.
 *
 * If any file does not upload, the ticket is already created and it is said: it is the honest way out, instead of leaving
 * them believing that nothing was created.
 */
@Component({
  selector: 'app-new-ticket-page',
  imports: [
    RouterLink,
    Notice,
    Button,
    Field,
    EditorWithAttachments,
    Select,
    Card,
    Icon,
    Toast,
    Dialog,
    PersonOriginFields,
  ],
  templateUrl: './new-ticket-page.html',
})
export class NewTicketPage implements OnInit {
  private readonly tickets = inject(TicketsService);
  private readonly texts = inject(TranslationService);
  private readonly session = inject(SessionService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);

  protected readonly types = signal<readonly TicketType[]>([]);
  protected readonly typeChosen = signal<'incident' | 'development'>('incident');
  protected readonly subject = signal('');
  protected readonly description = signal('');
  protected readonly requester = signal('');
  protected readonly requesterOrigin = signal('local');
  protected readonly requesterName = signal('');
  protected readonly requesterLastNames = signal('');
  protected readonly requesterPickerOpen = signal(false);
  protected readonly requesterQuery = signal('');
  protected readonly requesterResults = signal<readonly PersonCandidate[]>([]);
  protected readonly searchingRequesters = signal(false);
  protected readonly requesterSearchError = signal('');
  protected readonly newRequesterEmail = signal('');
  private requesterSearchTimer: ReturnType<typeof setTimeout> | null = null;
  private requesterSearchVersion = 0;
  protected readonly priority = signal<Priority>('medium');

  /** The catalog, the chosen category and the subcategory when the category asks for it. */
  protected readonly categories = signal<readonly Category[]>([]);
  protected readonly categoryChosen = signal('');
  protected readonly subcategoryChosen = signal('');
  protected readonly loadingCategories = signal(true);

  /** The description editor, which is what has the text and its files. */
  private readonly descriptionEditor = viewChild<EditorWithAttachments>('descriptionEditor');

  protected readonly working = signal(false);
  protected readonly message = signal<ScreenMessage | null>(null);
  protected readonly toast = signal<ScreenMessage | null>(null);
  private readonly notices = inject(ToastService);

  /** The number of the newly created ticket, when not all attachments have uploaded. */
  protected readonly created = signal('');

  /** Support, Development and the Administrator create tickets for someone else. */
  protected readonly canChooseRequester = computed(() => {
    const role = this.session.user()?.role;
    return role === 'support' || role === 'development' || role === 'administrator';
  });

  /** The module that opened the form: Tickets, My tickets, or the Kanban board. */
  protected readonly backRoute = computed(() => {
    const from = this.route.snapshot.queryParamMap.get('from');
    if (from === 'kanban') return '/kanban';
    return from === 'general' || this.session.user()?.role !== 'user'
      ? '/tickets'
      : '/my-tickets';
  });

  protected optionsOfRequesterOrigin(): readonly SelectOption[] {
    const texts = this.t().tickets;
    return [
      { value: 'local', label: texts.origenBaseDeDatos, group: texts.origenSolicitante },
      { value: 'ad', label: texts.origenActiveDirectory, group: texts.origenSolicitante },
      { value: 'keycloak', label: texts.origenKeycloak, group: texts.origenSolicitante },
    ];
  }

  protected readonly requesterLabel = computed(() => {
    const email = this.requester().trim();
    if (!email) return '';
    const name = `${this.requesterName().trim()} ${this.requesterLastNames().trim()}`.trim();
    return name ? `${name} · ${email}` : email;
  });

  protected readonly newRequesterEmailIsValid = computed(() =>
    /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(this.newRequesterEmail().trim()),
  );

  protected readonly canUseRequester = computed(() =>
    this.requesterOrigin() === 'local'
      ? this.newRequesterEmailIsValid() &&
        this.requesterName().trim() !== '' &&
        this.requesterLastNames().trim() !== ''
      : this.requester().trim() !== '',
  );

  protected openRequesterPicker(): void {
    this.requesterQuery.set(this.requester());
    this.requesterResults.set([]);
    this.requesterSearchError.set('');
    this.requesterPickerOpen.set(true);
  }

  protected searchRequesters(query: string): void {
    const text = query.trim();
    this.requesterQuery.set(text);
    if (text.includes('@')) this.newRequesterEmail.set(text);
    this.requesterSearchError.set('');
    this.requesterSearchVersion++;
    const version = this.requesterSearchVersion;
    if (this.requesterSearchTimer) clearTimeout(this.requesterSearchTimer);
    if ([...text].length < 3) {
      this.requesterResults.set([]);
      this.searchingRequesters.set(false);
      return;
    }
    this.requesterSearchTimer = setTimeout(async () => {
      this.searchingRequesters.set(true);
      try {
        const result = await this.tickets.searchRequesters(text, this.requesterOrigin());
        if (version === this.requesterSearchVersion) this.requesterResults.set(result.requesters);
      } catch (error) {
        if (version === this.requesterSearchVersion) {
          this.requesterResults.set([]);
          this.requesterSearchError.set(this.texts.error(errorKey(error)));
        }
      } finally {
        if (version === this.requesterSearchVersion) this.searchingRequesters.set(false);
      }
    }, 300);
  }

  protected chooseRequester(person: PersonCandidate): void {
    this.requester.set(person.email);
    this.requesterName.set(person.name);
    this.requesterLastNames.set(person.lastName);
    this.requesterOrigin.set(person.origin);
    this.newRequesterEmail.set(person.email);
    this.requesterPickerOpen.set(false);
  }

  protected changeRequesterOrigin(origin: string): void {
    this.requesterOrigin.set(origin);
    this.requesterSearchVersion++;
    if (this.requesterSearchTimer) clearTimeout(this.requesterSearchTimer);
    this.requester.set('');
    this.requesterName.set('');
    this.requesterLastNames.set('');
    this.requesterQuery.set('');
    this.requesterResults.set([]);
    this.requesterSearchError.set('');
    this.newRequesterEmail.set('');
  }

  protected createRequesterFromPicker(): void {
    if (!this.canUseRequester()) return;
    if (this.requesterOrigin() === 'local') {
      this.requester.set(this.newRequesterEmail().trim());
    }
    this.requesterPickerOpen.set(false);
  }

  protected clearRequester(): void {
    this.requester.set('');
    this.requesterName.set('');
    this.requesterLastNames.set('');
    this.requesterOrigin.set('local');
    this.newRequesterEmail.set('');
    this.requesterPickerOpen.set(false);
  }

  /** The categories offered: **only the active ones** —retired ones are not offered when creating—. */
  protected readonly categoriesActive = computed(() =>
    this.categories().filter((category) => category.active),
  );

  /** Development only accepts categories with the development mark; Incident accepts all active. */
  protected readonly categoriesForCreation = computed(() =>
    this.categoriesActive().filter(
      (category) => !this.isDevelopment() || category.developmentOnly === true,
    ),
  );

  /** The chosen category, if it is still in the catalog. */
  private readonly categorySelected = computed(() =>
    this.categoriesForCreation().find((category) => String(category.id) === this.categoryChosen()),
  );

  /** The active subcategories of the chosen category: if there is any, choosing one is required. */
  protected readonly subcategoriesAvailable = computed<readonly Subcategory[]>(() =>
    (this.categorySelected()?.subcategories ?? []).filter((subcategory) => subcategory.active),
  );

  protected readonly subcategoryRequired = computed(() => this.subcategoriesAvailable().length > 0);

  /** Whether a ticket can be created: **without any active category, no** (decision 65). */
  protected readonly isDevelopment = computed(() => this.typeChosen() === 'development');

  protected readonly canCreateTicket = computed(() => this.categoriesForCreation().length > 0);

  ngOnInit(): void {
    void this.loadCategories();
    void this.loadTypes();
  }

  /** The active types can be created by every role; the Administrator also receives retired ones. */
  protected readonly typesAvailable = computed(() => this.types().filter((type) => type.active));

  protected readonly canChooseType = computed(() => this.typesAvailable().length > 1);

  protected optionsOfType(): readonly SelectOption[] {
    return this.typesAvailable().map((type) => ({
      value: type.code,
      label:
        type.code === 'incident' ? this.t().tickets.tipoIncidente : this.t().tickets.tipoDesarrollo,
      group: this.t().tickets.tipoSolicitud,
    }));
  }

  protected chooseType(value: string): void {
    this.typeChosen.set(value === 'development' ? 'development' : 'incident');
    this.categoryChosen.set('');
    this.subcategoryChosen.set('');
    this.message.set(null);
  }

  protected t() {
    return this.texts.texts();
  }

  /** The editor texts, which live in the dictionary like all of them. */
  protected editorTexts(): EditorWithAttachmentsTexts {
    const texts = this.t();

    return {
      toolbar: texts.editor.barra,
      bold: texts.editor.negrita,
      italic: texts.editor.cursiva,
      underline: texts.editor.subrayado,
      strikethrough: texts.editor.tachado,
      bulletList: texts.editor.listaVinietas,
      numberedList: texts.editor.listaNumerada,
      link: texts.editor.enlace,
      attach: texts.editor.adjuntar,
      tag: texts.tickets.etiquetar,
      tagTO: texts.tickets.etiquetarA,
      withoutPeople: texts.tickets.sinPersonas,
      address: texts.editor.direccion,
      addressPut: texts.editor.direccionPoner,
      addressCancel: texts.editor.direccionCancelar,
      addressInvalid: texts.editor.direccionInvalida,
      rejectionNotice: texts.tickets.archivoRechazado,
      attachmentNotUploaded: texts.tickets.adjuntoNoSubio,
    };
  }

  /**
   * The category selector options.
   *
   * The first one **cannot be chosen** and is empty: this way the selector starts by saying "Choose a
   * category" and the requirement is visible, instead of coming with one set that nobody decided.
   */
  protected optionsOfCategory(): readonly SelectOption[] {
    const texts = this.t();

    return optionsOfCategory(texts, this.categoriesForCreation(), {
      value: '',
      label: texts.tickets.elegirCategoria,
      group: texts.tickets.categoria,
      disabled: true,
    });
  }

  /** The subcategory options: the first cannot be chosen and starts empty. */
  protected optionsOfSubcategory(): readonly SelectOption[] {
    const texts = this.t();

    return optionsOfSubcategory(texts, this.subcategoriesAvailable(), {
      value: '',
      label: texts.tickets.elegirSubcategoria,
      group: texts.tickets.subcategoria,
      disabled: true,
    });
  }

  /** Changing the category clears the subcategory: the previous one may not exist in the new one. */
  protected chooseCategory(value: string): void {
    this.categoryChosen.set(value);
    this.subcategoryChosen.set('');
  }

  protected optionsOfPriority(): readonly SelectOption[] {
    const p = this.t().tickets;
    return [
      { value: 'low', label: p.prioridadBaja, group: p.prioridad },
      { value: 'medium', label: p.prioridadMedia, group: p.prioridad },
      { value: 'high', label: p.prioridadAlta, group: p.prioridad },
      { value: 'critical', label: p.prioridadCritica, group: p.prioridad },
    ];
  }

  // ------------------------------------------------------------------ creation

  /**
   * Creates the ticket, with what the description carries inside.
   *
   * The three steps, in the order the files' destination forces: create, upload and **save the
   * description again** so that it is left with its final references
   * (`docs/modules/tickets.md`, section 2.3).
   */
  protected async create(): Promise<void> {
    const subject = this.subject().trim();
    const category = Number(this.categoryChosen());
    const subcategory = Number(this.subcategoryChosen());
    const editor = this.descriptionEditor();
    const description = editor?.html() ?? '';
    const files = editor?.files() ?? [];

    if (!subject || (!editor?.textPlain() && !files.length)) {
      this.message.set({ variant: 'error', text: this.t().tickets.obligatorios });
      return;
    }

    if (!category) {
      this.message.set({
        variant: 'error',
        text: this.canCreateTicket()
          ? this.texts.error('tickets.category.required')
          : this.t().tickets.sinCategoriasActivas,
      });
      return;
    }

    if (this.subcategoryRequired() && !subcategory) {
      this.message.set({
        variant: 'error',
        text: this.texts.error('tickets.subcategory.required'),
      });
      return;
    }

    this.working.set(true);
    this.message.set(null);

    const type =
      this.typesAvailable().find((t) => t.code === this.typeChosen()) ?? this.typesAvailable()[0];
    try {
      const response = await this.tickets.create({
        requestType: type?.code,
        subject: subject,
        description: description,
        priority: this.priority(),
        categoryId: category,
        ...(subcategory ? { subcategoryId: subcategory } : {}),
        requesterEmail: this.canChooseRequester() ? this.requester().trim() : undefined,
        requesterOrigin: this.canChooseRequester() ? this.requesterOrigin() : undefined,
        requesterName: this.canChooseRequester() ? this.requesterName().trim() : undefined,
        requesterLastName: this.canChooseRequester() ? this.requesterLastNames().trim() : undefined,
      });

      const number = response.ticket.number;
      if (response.requesterCreated) {
        this.tickets.notifyAccountCreated({
          created: true,
          notified: Boolean(response.requesterNotified),
          origin: response.requesterOrigin ?? '',
        });
      }
      const failed = await this.uploadAttachments(number, files);

      // If any attachment did not upload, it stays on the screen saying so: the ticket already exists, and whoever
      // created it has to find out before leaving.
      if (failed.length) {
        this.created.set(number);
        this.notices.show({
          variant: 'atencion',
          text: `${interpolate(this.t().tickets.creadoConAdjuntos, { number })} ${failed.join(', ')}`,
        });
        return;
      }

      if (response.warning) {
        this.created.set(number);
        this.toast.set({ variant: 'atencion', text: this.t().tickets.prioridadAvisoFallido });
        return;
      }

      // **There is no need to save the description again**, and that is the beauty of the text referencing
      // attachments by name: the ticket was created with the references already in place, and the attachment just
      // uploaded is found by that name. Before this the description was saved twice
      // and the second save changed nothing.
      // And if everything went well, it goes back to the board that opened the form, or to the
      // ticket detail when the form was opened from Tickets.
      if (this.route.snapshot.queryParamMap.get('from') === 'kanban') {
        await this.router.navigate(['/kanban']);
      } else {
        await this.router.navigate(['/tickets', number]);
      }
    } catch (error) {
      this.notices.show({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }

  private async loadTypes(): Promise<void> {
    try {
      const response = await this.tickets.types();
      this.types.set(response.types);
      const available = this.typesAvailable();
      const requested = this.route.snapshot.queryParamMap.get('type');
      const requestedType =
        requested === 'incident' || requested === 'development'
          ? available.find((type) => type.code === requested)
          : undefined;
      const preferred = requestedType ?? available.find((type) => type.isDefault) ?? available[0];
      if (preferred) this.typeChosen.set(preferred.code);
    } catch {
      // The backend decides the default type if the list cannot be loaded.
    }
  }

  /** Fetches the catalog. Without it, classification is impossible, and it is said instead of letting creation go blind. */
  private async loadCategories(): Promise<void> {
    try {
      this.categories.set((await this.tickets.categories()).categories);
    } catch (error) {
      this.message.set({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.loadingCategories.set(false);
    }
  }

  /** Uploads the attachments and returns the names of those that did not upload. */
  private async uploadAttachments(number: string, files: readonly File[]): Promise<string[]> {
    const failed: string[] = [];

    for (const file of files) {
      try {
        await this.tickets.attach(number, file);
      } catch {
        failed.push(file.name);
      }
    }

    return failed;
  }
}
