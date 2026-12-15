import {
  Component,
  OnDestroy,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  DomSanitizer,
  type SafeHtml,
  type SafeResourceUrl,
  type SafeUrl,
} from '@angular/platform-browser';

import { TranslationService } from '../../core/i18n/translation.service';
import { BrandService } from '../../core/services/brand.service';
import { SessionService } from '../../core/services/session.service';
import { Attachment, type TicketAttachment } from '../../shared/components/attachment';
import { Notice, type ScreenMessage } from '../../shared/components/notice';
import { Button } from '../../shared/components/button';
import { Field } from '../../shared/components/field';
import { Switch, type SwitchOption } from '../../shared/components/switch';
import { Dialog } from '../../shared/components/dialog';
import {
  EditorWithAttachments,
  isImage,
  isVideo,
  textAsHtml,
  type EditorPerson,
  type EditorWithAttachmentsTexts,
} from '../../shared/components/editor-with-attachments';
import { Status } from '../../shared/components/status';
import { Select, type SelectOption } from '../../shared/components/select';
import { Card } from '../../shared/components/card';
import { ToastService } from '../../shared/components/toast';
import { errorKey } from '../../shared/errors';
import { ActionsOfTicket, actionsAvailable, type ContextOfActions } from './ticket-actions';
import {
  labelOfState,
  dateHour,
  interpolate,
  nameOf,
  optionsOfCategory,
  optionsOfSubcategory,
  canEditTheTicket,
  canTagTheTicket,
  canBePreviewed,
  textOfSummary,
} from './tags';
import { ModalLabels } from './tags-modal';
import { SlaAccount } from './sla-account';
import { TicketStories } from './ticket-stories';
import { PendingAttachments, type PendingAttachment } from './pending-attachments';
import { ImproveWriting } from './improve-writing';
import {
  TicketsService,
  type Attachment as AttachmentOfTheApi,
  type Category,
  type Comment,
  type DetailOfTicket,
  type EntryOfHistory,
  type Insights,
  type Observer,
  type Person,
  type Priority,
  type Summary,
} from './tickets.service';

/** Who can be the assignee for each ticket type. */
export interface Owners {
  readonly main: readonly Person[];
  readonly internal: readonly Person[];
}

/**
 * How what the text names looks inside the conversation: the image and the video **with a limit of
 * 480 × 360** —a full-screen capture cannot eat the conversation— and **the click opens the large
 * viewer** to see them whole and download them (docs/modules/tickets.md, decisions 46 and 55).
 *
 * **The width is `min(100%, 480px)` and not `480px`**, and this is not a detail: `max-w-[480px]` only
 * limits, so on a 412 px wide phone the 480 image **went off the screen** and
 * widened the whole document. The Playwright layer found it: the click on a button in the same
 * card started failing because the page had horizontal scroll.
 */
/**
 * How a mention is painted: a person's name, marked.
 *
 * Colors come from the theme, like everything (`AGENTS.md`), and it does not carry `@` in front because the name already
 * reads on its own and the symbol would be confused with the editor button.
 */
const CLASS_OF_THE_MENTION =
  'rounded bg-superficie-suave px-1 font-medium text-primario ring-1 ring-borde';

const CLASS_OF_VISIBLE_CONTENT =
  'max-h-[360px] max-w-[min(100%,480px)] rounded-md border border-borde';

/** A video's frame: the limit above and, on top, the play button. */
const CLASS_OF_VIDEO = 'relative inline-flex max-w-full';

/** The center play button, which is what says that this is pressed to watch it. */
const CLASS_OF_BUTTON_OF_PLAY =
  'absolute inset-0 flex items-center justify-center rounded-md bg-black/30 text-white transition hover:bg-black/40';

/**
 * **How many times the record is read again waiting for the engine** (fifth amendment of 2026-09-29,
 * point 5): eight re-reads every `CADA_RECARGA_DEL_MOTOR`, about 64 s. The engine takes between 12 and 24
 * seconds per field and more if it has a queue, so the four attempts from before (32 s) fell
 * short and the field looked hung.
 */
const ATTEMPTS_OF_ENGINE = 8;

/** How often the record is re-read while the engine writes. */
const EACH_RELOAD_OF_ENGINE = 8000;

/** A line of the timeline: a comment or something the system did. */
interface Row {
  readonly key: string;
  readonly date: string;
  readonly comment?: Comment;
  readonly history?: EntryOfHistory;
}

/**
 * The only action still living in the conversation: deleting a comment.
 *
 * The actions that **move the ticket** —start, ask, escalate, resolve, close, reopen— went
 * to the `app-ticket-actions` dropdown (decision 78), which is the same in the two places
 * it lives. Deleting a comment belongs to a comment, not to the ticket, so it stays here.
 */
type Action = 'borrarComentario';

interface Pending {
  readonly action: Action;
  readonly commentID?: number;
}

/**
 * The ticket view: **the conversation on the left and the record with the actions on the right**
 * (`docs/interface-and-experience.md`, section 3.4), on mobile one after another.
 *
 * It is the same piece for the main and the internal one: an internal ticket's detail **is the same
 * detail**, with its number and its conversation (section 3.7). What changes is what can be done
 * inside, and that depends on the role and the status: **the interface does not offer what cannot be done**
 * (section 4.3), instead of offering it and letting the backend reject it.
 */
@Component({
  selector: 'app-ticket-view',
  imports: [
    ActionsOfTicket,
    Attachment,
    Notice,
    Button,
    Field,
    Switch,
    Dialog,
    EditorWithAttachments,
    Status,
    ModalLabels,
    SlaAccount,
    TicketStories,
    ImproveWriting,
    RouterLink,
    Select,
    Card,
  ],
  templateUrl: './ticket-view.html',
})
export class TicketView implements OnDestroy {
  readonly detail = input.required<DetailOfTicket>();

  /**
   * **Only the conversation**, without the record.
   *
   * It is what is used in the dual view (owner's decision, 2026-09-27): with the two
   * conversations and the two records, the screen looks saturated; in "Both" what has been said is read
   * and, to act or look at the record, that ticket is chosen with the switch.
   */
  readonly onlyTheConversation = input(false);

  /** Whether the main ticket cannot be closed because its internal one is still pending. */
  readonly closureBlocked = input(false);

  /**
   * Whether this view paints **its own header** with the number and the status.
   *
   * Only in the dual view: with a single ticket, the page header already paints them, and having them twice
   * was what the owner saw in `CS-2026-0017` (decision 74).
   */
  readonly withHeader = input(false);
  readonly owners = input<Owners>({ main: [], internal: [] });
  /**
   * The category catalog, which is what the record needs to be able to change it. The detail loads it
   * and passes it to the two halves of the dual view: the category belongs to the main ticket and **the internal
   * one inherits it** (decision 67), so both screens show the same one.
   */
  readonly categories = input<readonly Category[]>([]);
  /** What has just been done on this ticket: the screen reads it again. */
  readonly change = output<void>();

  private readonly tickets = inject(TicketsService);
  private readonly texts = inject(TranslationService);
  private readonly pendingAttachments = inject(PendingAttachments);
  private readonly brand = inject(BrandService);
  private readonly session = inject(SessionService);
  private readonly sanitizer = inject(DomSanitizer);

  /** The text of the comment being written, ready to save. */
  protected readonly comment = signal('');
  protected readonly visibilityComment = signal<'public' | 'private'>('public');

  /** The comment writing box, which is what has the text and its files. */
  private readonly commentEditor = viewChild<EditorWithAttachments>('commentEditor');

  /** The description editor, when the ticket is being edited. */
  private readonly descriptionEditor = viewChild<EditorWithAttachments>('descriptionEditor');

  /** And the one of the comment being edited: only one is edited at a time. */
  private readonly editEditor = viewChild<EditorWithAttachments>('editEditor');

  /**
   * **The files that did not upload**, with the comment they were going to.
   *
   * The comment is already published when this fills up, so it is not deleted: it is said what is missing and
   * it can be retried, which is what avoids ending up with the comment written twice
   * (docs/modules/tickets.md, decision 44).
   */
  protected readonly attachmentsThatMissing = signal<
    readonly { file: File; commentID: number | undefined }[]
  >([]);

  protected readonly working = signal(false);
  private readonly toast = inject(ToastService);
  private readonly summariesLocales = signal<Insights | undefined>(undefined);

  protected readonly editing = signal<number | null>(null);
  protected readonly textEdited = signal('');
  protected readonly visibilityEdited = signal<'public' | 'private'>('public');

  /**
   * **The subject and the description are edited where they are read** (decision 74): each has its pencil and its
   * own state, because they are two independent edits and only one is done at a time. Before, both lived
   * in a dialog with a single "Edit", and that is why it was not found.
   */
  protected readonly editingSubject = signal(false);
  protected readonly subjectEdited = signal('');
  protected readonly editingDescription = signal(false);
  protected readonly descriptionEdited = signal('');

  /**
   * The people search to **add a watcher from their list** (decision 74): it opens with
   * "Add" and lets you choose whoever does not watch yet, filtering by name or email.
   */
  protected readonly choosingObserver = signal(false);
  protected readonly searchingObserver = signal('');

  /** The comment waiting for confirmation to be deleted: the only window left here. */
  protected readonly pending = signal<Pending | null>(null);
  protected readonly chosen = signal('');

  /**
   * Whether the **reassignment modal** is open (fifth amendment of 2026-09-29, point 2), which the
   * button next to the assignee's name opens.
   */
  protected readonly showingAssignment = signal(false);

  /**
   * The category being shown in the record.
   *
   * It is only needed for the dropdown: the ticket reloads whole with each change, so the
   * real category is always the detail's. **Tags are no longer edited here one by one**:
   * they live in their modal and are saved **at once** (decision 82), so the source of what is shown
   * is still what the ticket has.
   */
  protected readonly categoryChosen = signal('');
  protected readonly subcategoryChosen = signal('');
  protected readonly priorityChosen = signal<Priority>('medium');
  protected readonly editingPriority = signal(false);

  /**
   * Whether the **tags modal** is open (decision 82), which is where all of them are checked and unchecked
   * and saved at once. It lives here because the record is what sends the `PATCH` and reports the result.
   */
  protected readonly showingLabels = signal(false);

  /**
   * The addresses of the already uploaded attachments, **by identifier**.
   *
   * An attachment **cannot be linked with its API address**: the download goes through the permission
   * check and needs the session header, and the browser does not send it when painting an `<img>`.
   * So the file is requested with `HttpClient`, wrapped in a browser `blob:` address and
   * **that** is what is painted. It is cached by identifier to avoid requesting the same twice, and it is
   * released when the screen is destroyed (section 2.3).
   */
  private readonly addresses = signal<ReadonlyMap<number, string>>(new Map());

  /** The same addresses by file name, which is how the text names them. */
  protected readonly addressesByName = computed<ReadonlyMap<string, string>>(() => {
    const byName = new Map<string, string>();

    for (const attachment of this.detail().attachments) {
      const url = this.addresses().get(attachment.id);
      if (url) {
        byName.set(attachment.filename, url);
      }
    }

    return byName;
  });

  /** Those being requested right now, to avoid requesting the same twice. */
  private readonly asking = new Set<number>();

  /** The addresses this screen has created, to release them on exit. */
  private readonly created = new Set<string>();

  /**
   * An attachment's preview.
   *
   * The addresses are sanitized by hand (`blob:` is what the browser gives for a file just
   * fetched, and Angular blocks it by default): the production CSP already allows `blob:` in
   * `img-src` and `frame-src`, so showing it is exactly what is wanted.
   */
  protected readonly viewPreview = signal<{
    attachment: AttachmentOfTheApi;
    name: string;
    url: string;
    image: SafeUrl;
    frame: SafeResourceUrl;
    pdf: boolean;
    video: boolean;
  } | null>(null);

  private readonly language = this.texts.language;

  constructor() {
    // **The attachments the text names are requested as soon as it is known what text there is.** An attachment's
    // address cannot be linked from the API —the session header is needed—, so it has to be
    // fetched: without this, the text would keep its slot instead of its image.
    effect(() => {
      this.detail();
      const pending = this.pendingAttachments.of(this.detail().ticket.number);
      if (pending.length && !this.attachmentsThatMissing().length) {
        this.attachmentsThatMissing.set(pending);
      }
      this.requestTheThatNamesTheText();
    });

    // **The dropdown's category catches up with the ticket**: whoever saves, reloads, and this leaves
    // the selector with what has really been saved, without inventing state.
    effect(() => {
      const ticket = this.detail().ticket;
      this.categoryChosen.set(ticket.category ? String(ticket.category.id) : '');
      this.subcategoryChosen.set(ticket.subcategory ? String(ticket.subcategory.id) : '');
      this.priorityChosen.set(ticket.priority ?? 'medium');
      this.summariesLocales.set(ticket.insights);
    });

    // **The engine writes in the background: the record reads itself again while anything is
    // pending** (fifth amendment of 2026-09-29, point 5). Being an effect on the detail, it covers
    // any reload —comment, edit, move the status, reopen— without repeating the call on each
    // action, and it stops as soon as both fields are `ready`.
    effect(() => {
      const detail = this.detail();
      const pendingList = this.summariesPendingList();

      if (!pendingList) {
        this.engineExhausted.set(false);
        this.stopTheWaitOfEngine();
        return;
      }

      // Another computation —the ticket has moved— opens a new wait and returns the whole margin.
      if (this.rereadOf !== detail.ticket.updatedAt) {
        this.rereadOf = detail.ticket.updatedAt;
        this.engineExhausted.set(false);
        this.attemptsOfEngine = 0;
      }

      this.scheduleTheRereadOfEngine();
    });
  }

  protected readonly ticket = computed(() => ({
    ...this.detail().ticket,
    insights: this.summariesLocales() ?? this.detail().ticket.insights,
  }));
  protected readonly role = computed(() => this.session.user()?.role ?? '');
  protected readonly isUser = computed(() => this.role() === 'user');
  protected readonly isSupport = computed(() => this.role() === 'support');
  protected readonly isDevelopment = computed(() => this.role() === 'development');
  protected readonly isAdministrator = computed(() => this.session.isAdministrator());
  /**
   * The pure Administrator is operational in 1.4: it can comment, edit, assign and move any ticket.
   * The tenant's operational limits are now expressed by the server's capability flags.
   */
  protected readonly readOnly = computed(() => false);
  protected readonly isOwn = computed(
    () => this.ticket().requester?.id === this.session.user()?.id,
  );
  protected readonly closed = computed(() => this.ticket().state === 'closed');

  /** The conversation with the interleaved history, in order: **a single timeline**. */
  protected readonly line = computed<Row[]>(() => {
    const detail = this.detail();

    const rows: Row[] = [
      ...detail.comments.map((comment) => ({
        key: `c-${comment.id}`,
        date: comment.createdAt,
        comment,
      })),
      ...detail.history.map((entry) => ({
        key: `h-${entry.id}`,
        date: entry.createdAt,
        history: entry,
      })),
    ];

    return rows.sort((one, other) => one.date.localeCompare(other.date));
  });

  /**
   * The attachments that go with the initial description and **the text does not name**.
   *
   * Those it does name are seen inside the text, in their place; the rest remain in their list at the end,
   * as until now (decision 49). It is what makes existing tickets and comments —whose
   * text references nothing— look exactly as before.
   */
  protected readonly attachmentsInitials = computed(() =>
    this.attachmentsStandalone(
      this.detail().attachments.filter((attachment) => !attachment.commentId),
      this.ticket().description,
    ),
  );

  /**
   * The description text and each comment's text, **painted with formatting and with their attachments in
   * place**: the image and the video inline, the PDF and the rest as links.
   *
   * It is computed once per conversation and not in the template: building the HTML node by node is work,
   * and a call from the template would do it on every change detection.
   */
  protected readonly bodies = computed<ReadonlyMap<number, SafeHtml>>(() => {
    const bodies = new Map<number, SafeHtml>();

    for (const comment of this.detail().comments) {
      bodies.set(comment.id, this.render(comment.body));
    }

    return bodies;
  });

  /** And the description's, which is the ticket's first message. */
  protected readonly bodyOfTheDescription = computed(() => this.render(this.ticket().description));

  protected readonly listOfOwners = computed<readonly SelectOption[]>(() => {
    const people =
      this.ticket().internal || this.ticket().requestType === 'development'
        ? this.owners().internal
        : this.owners().main;

    return people.map((person) => ({
      value: String(person.id),
      label: nameOf(person),
      group: this.t().tickets.responsable,
    }));
  });

  protected t() {
    return this.texts.texts();
  }

  /** Stable Summary of the original approach, generated both on main and internal tickets. */
  protected summary(): string {
    return textOfSummary(this.ticket().insights?.summary, this.texts.language(), this.t());
  }

  /** And the **last action**, which the engine always writes. */
  protected lastAction(): string {
    return textOfSummary(this.ticket().insights?.lastAction, this.texts.language(), this.t());
  }

  protected stateOfSummary(summary: Summary | undefined): string {
    if (summary?.state === 'pending') {
      // **It does not stay at "Generating…" forever**: if the re-reads ran out, the engine is not
      // answering and it is said, just as the backend does when it marks `no_engine`.
      return this.engineExhausted()
        ? this.t().tickets.resumenSinMotor
        : this.t().tickets.resumenPendiente;
    }
    if (summary?.state === 'error' || summary?.state === 'no_engine') {
      return summary.state === 'no_engine'
        ? this.t().tickets.resumenSinMotor
        : this.t().tickets.resumenError;
    }
    return '';
  }

  /**
   * Who can be tagged: **active technicians and developers** (decision 59), which are the
   * same ones that can be assignees. Those from both ticket types are joined and
   * duplicates removed: whoever can see a main ticket can see an internal one.
   */
  protected readonly peopleForTag = computed<readonly EditorPerson[]>(() => {
    const people = new Map<number, EditorPerson>();

    for (const person of [...this.owners().main, ...this.owners().internal]) {
      if (!people.has(person.id)) {
        // **With the email**, to be able to search by it when tagging by typing the at sign: with two
        // people with the same name, the email is the only thing that distinguishes them (decision 74).
        people.set(person.id, {
          id: person.id,
          name: nameOf(person),
          email: person.email,
        });
      }
    }

    return [...people.values()];
  });

  /** Tagging is for **Support and Development** (decision 59): the user and the Administrator, no. */
  protected readonly canTag = computed(
    () => !this.readOnly() && (this.isSupport() || this.isDevelopment()),
  );

  /** Those watching this ticket, which come with the record. */
  protected readonly observers = computed(() => this.detail().observers ?? []);

  /** And removing one: **any technician or developer** (decision 63). */
  protected async removeObserver(observer: Observer): Promise<void> {
    await this.act(async () => {
      await this.tickets.removeObserver(this.ticket().number, observer.account.id);

      return {
        variant: 'exito',
        text: interpolate(this.t().tickets.observadorQuitado, {
          who: this.nameOf(observer.account),
        }),
      };
    });
  }

  /**
   * Who can be added as a watcher: **active technicians and developers** who do not watch yet,
   * which are the same ones that can be assignees (decision 74). Those from both
   * ticket types are joined and duplicates removed, as in the list of who can be tagged.
   */
  protected readonly peopleForObserve = computed<readonly Person[]>(() => {
    const alreadyObserve = new Set(this.observers().map((observer) => observer.account.id));
    const people = new Map<number, Person>();

    for (const person of [...this.owners().main, ...this.owners().internal]) {
      if (!alreadyObserve.has(person.id) && !people.has(person.id)) {
        people.set(person.id, person);
      }
    }

    return [...people.values()];
  });

  /** And those that match what is written in the search box: **by name or by email**. */
  protected readonly peopleThatFit = computed<readonly Person[]>(() => {
    const written = this.searchingObserver().trim().toLowerCase();

    if (!written) {
      return this.peopleForObserve();
    }

    return this.peopleForObserve().filter(
      (person) =>
        nameOf(person).toLowerCase().includes(written) ||
        (person.email ?? '').toLowerCase().includes(written),
    );
  });

  /** Opens or closes the "Add" people search. */
  protected toggleSearchBoxOfObservers(): void {
    this.searchingObserver.set('');
    this.toast.close();
    this.choosingObserver.update((open) => !open);
  }

  /**
   * Adds someone as a watcher, **and it is saved immediately** (decision 74).
   *
   * Whoever is added this way **ends up the same as whoever arrived through a mention**: they are all watchers and the
   * list does not distinguish where each one came from (`docs/interface-and-experience.md`, section 3.3).
   */
  protected async addObserver(person: Person): Promise<void> {
    this.choosingObserver.set(false);
    this.searchingObserver.set('');

    await this.act(async () => {
      await this.tickets.addObserver(this.ticket().number, person.id);
      return { variant: 'exito', text: this.t().tickets.observadorAnadido };
    });
  }

  /**
   * **The engine summaries refresh themselves** (fifth amendment of 2026-09-29, point 5).
   *
   * The backend requests them again with every ticket movement, so the record can arrive with
   * either of the two fields as `pending`. Before, it was only read again when pressing "Summarize
   * again", and the field stayed at "Generating…" until a manual reload: the owner reported it
   * as a hang. While anything is pending the record is re-read every `CADA_RECARGA_DEL_MOTOR` and
   * **it stops as soon as both are `ready`**, with a limit on attempts so as not to poll forever.
   */
  private readonly summariesPendingList = computed(() => {
    const insights = this.ticket().insights;

    return this.isPending(insights?.summary) || this.isPending(insights?.lastAction);
  });

  /** The last update date with which waiting started: if it changes, it is another computation. */
  private rereadOf: string | null = null;

  /** Whether the re-reads ran out without the engine answering. */
  private readonly engineExhausted = signal(false);

  /** The re-reads this wait has done. Each new computation —another `updatedAt`— resets the count. */
  private attemptsOfEngine = 0;

  /** The timer for the next re-read, so as not to overlap two waits. */
  private timerOfEngine: ReturnType<typeof setTimeout> | null = null;

  /** Whether the engine is still writing this field. */
  private isPending(summary: Summary | undefined): boolean {
    return summary?.state === 'pending';
  }

  /** Schedules the record's next re-read, if it is due and there is room. */
  private scheduleTheRereadOfEngine(): void {
    if (this.timerOfEngine !== null || this.attemptsOfEngine >= ATTEMPTS_OF_ENGINE) {
      if (this.attemptsOfEngine >= ATTEMPTS_OF_ENGINE) {
        this.engineExhausted.set(true);
      }
      return;
    }

    this.timerOfEngine = setTimeout(async () => {
      this.timerOfEngine = null;
      this.attemptsOfEngine += 1;
      try {
        const detail = await this.tickets.record(this.ticket().number);
        this.summariesLocales.set(detail.ticket.insights);
      } catch {
        // A failed read does not erase the previous summary or the draft; there is another attempt.
      }
      if (this.summariesPendingList()) this.scheduleTheRereadOfEngine();
    }, EACH_RELOAD_OF_ENGINE);
  }

  /** Stops the wait and resets the count: nothing is pending anymore, or the screen is leaving. */
  private stopTheWaitOfEngine(): void {
    if (this.timerOfEngine !== null) {
      clearTimeout(this.timerOfEngine);
      this.timerOfEngine = null;
    }

    this.attemptsOfEngine = 0;
    this.rereadOf = null;
  }

  // ------------------------------------------------------------------ what can be done

  protected canComment(): boolean {
    if (this.readOnly() || this.closed()) {
      return false;
    }
    const capability = this.detail().capabilities?.canComment;
    if (capability !== undefined) {
      return capability;
    }

    if (this.ticket().internal) {
      return this.isSupport() || this.isDevelopment();
    }

    return (
      this.isAdministrator() ||
      this.isSupport() ||
      this.isDevelopment() ||
      (this.isUser() && this.isOwn())
    );
  }

  protected showSelectorOfVisibility(): boolean {
    const isDevelopmentDirect =
      !this.ticket().internal && this.ticket().requestType === 'development';
    return (
      !this.ticket().internal &&
      (this.isAdministrator() || this.isSupport() || (this.isDevelopment() && isDevelopmentDirect))
    );
  }

  protected labelOfComment(): string {
    const isDevelopmentDirect =
      !this.ticket().internal && this.ticket().requestType === 'development';
    return this.isDevelopment() && !this.ticket().internal && !isDevelopmentDirect
      ? this.t().tickets.comentarioInterno
      : this.t().tickets.escribirComentario;
  }

  protected optionsOfVisibility(): readonly SwitchOption[] {
    return [
      { value: 'public', label: this.t().tickets.publico },
      { value: 'private', label: this.t().tickets.privado },
    ];
  }

  protected canEdit(): boolean {
    if (this.readOnly() || this.closed()) return false;
    const capability = this.detail().capabilities?.canEdit;
    if (capability !== undefined) return capability;
    return canEditTheTicket({
      readOnly: this.readOnly(),
      closed: this.closed(),
      internal: this.ticket().internal,
      isSupport: this.isSupport(),
      isUser: this.isUser(),
      isOwn: this.isOwn(),
    });
  }

  protected canImproveWithIA(): boolean {
    return this.detail().capabilities?.aiWriting === true;
  }

  protected applyImprovementDescription(text: string): void {
    this.descriptionEdited.set(textAsHtml(text));
  }

  protected applyImprovementEdit(text: string): void {
    this.textEdited.set(textAsHtml(text));
  }

  protected applyImprovementComment(text: string): void {
    this.comment.set(textAsHtml(text));
  }

  protected showErrorOfWriting(text: string): void {
    this.toast.show({ variant: 'error', text });
  }

  /**
   * Whether this person can open **the tags modal**.
   *
   * It is not `puedeEditar()`: **both teams set tags** (decision 85), but each
   * from their ticket —Support on the main one and Development on the internal one—, and the tags seen
   * are always the main one's, which the internal one inherits (decision 67). The rule lives in
   * `puedeEtiquetarElTicket`, so as not to repeat it.
   */
  protected canOpenLabels(): boolean {
    if (this.readOnly() || this.closed()) return false;
    const capability = this.detail().capabilities?.canManageTags;
    if (capability !== undefined) return capability;
    return canTagTheTicket({
      readOnly: this.readOnly(),
      closed: this.closed(),
      internal: this.ticket().internal,
      isSupport: this.isSupport(),
      isDevelopment: this.isDevelopment(),
    });
  }

  protected canAssign(): boolean {
    if (this.readOnly() || this.closed()) {
      return false;
    }
    const capability = this.detail().capabilities?.canAssign;
    if (capability !== undefined) return capability;

    if (this.isAdministrator()) return true;
    if (this.ticket().internal) return this.isDevelopment();
    return this.ticket().requestType === 'development'
      ? this.isDevelopment()
      : this.isSupport();
  }

  protected canTouchComment(comment: Comment): boolean {
    return (
      !this.readOnly() &&
      !this.closed() &&
      !comment.deleted &&
      comment.author?.id === this.session.user()?.id
    );
  }

  /**
   * What is needed to know what actions can be done, **without repeating the rules**: they are decided by
   * `accionesDisponibles`, which is the same one the dropdown uses. Here it is only used for the
   * "there is nothing to do" notice, which stays in the actions card.
   */
  private readonly contextOfActions = computed<ContextOfActions>(() => ({
    ticket: this.ticket(),
    isSupport: this.isSupport(),
    isDevelopment: this.isDevelopment(),
    isUser: this.isUser(),
    isOwn: this.isOwn(),
    isAdministrator: this.isAdministrator(),
    canChangeState: this.detail().capabilities?.canChangeState ?? true,
    readOnly: this.readOnly(),
    closureBlocked: this.closureBlocked(),
  }));

  /**
   * Whether there is anything left to do with this ticket.
   *
   * It counts what still lives in the record —assign, edit— and **the status actions**, which now
   * are in the dropdown: without counting them, a closed ticket with only reopening left would say "there
   * is nothing to do" with the action in front of it (decision 78).
   */
  protected thereAreActions(): boolean {
    return (
      this.canAssign() || this.canEdit() || actionsAvailable(this.contextOfActions()).length > 0
    );
  }

  // ------------------------------------------------------------------ the conversation

  protected state(state: string): string {
    return labelOfState(this.t(), state, this.isUser());
  }

  protected optionsOfPriority(): readonly SelectOption[] {
    const p = this.t().tickets;
    return [
      { value: 'low', label: `↓ ${p.prioridadBaja}`, group: p.prioridad },
      { value: 'medium', label: `• ${p.prioridadMedia}`, group: p.prioridad },
      { value: 'high', label: `↑ ${p.prioridadAlta}`, group: p.prioridad },
      { value: 'critical', label: `! ${p.prioridadCritica}`, group: p.prioridad },
    ];
  }

  protected canChangePriority(): boolean {
    if (this.readOnly() || this.ticket().state === 'closed') return false;
    const capability = this.detail().capabilities?.canChangePriority;
    if (capability !== undefined) return capability;
    if (this.isAdministrator()) return true;
    if (this.ticket().internal) return this.isDevelopment();
    return this.ticket().requestType === 'development'
      ? this.isDevelopment()
      : this.isSupport();
  }

  protected when(iso: string): string {
    return dateHour(iso, this.language(), this.brand.zoneTime());
  }

  protected nameOf(person: { name: string; lastName: string } | undefined): string {
    return nameOf(person);
  }

  /** The sentence of a history entry: the whole text lives in the dictionary. */
  protected phrase(entry: EntryOfHistory): string {
    const texts = this.t();

    // **The user does not see "escalado"**: for them, the step to Development is "went to the technical team".
    // Without this, `in_progress` and `escalated` both read as "In progress" and look duplicated.
    const stepToTeam =
      this.isUser() && (entry.event === 'escalated' || entry.toState === 'escalated');
    if (stepToTeam) {
      return entry.actor
        ? interpolate(texts.historial.estadoAlEquipo, {
            who: this.nameOf(entry.actor),
          })
        : texts.historial.estadoAlEquipoSistema;
    }

    if (!entry.actor) {
      if (entry.event === 'estado') {
        return interpolate(texts.historial.estadoSistema, {
          state: this.state(entry.toState ?? ''),
        });
      }

      return texts.historial.creadoSistema;
    }

    const who = this.nameOf(entry.actor);
    const phrases: Record<string, string> = {
      created: texts.historial.creado,
      edited: texts.historial.editado,
      assigned: texts.historial.asignado,
      state: texts.historial.estado,
      escalated: texts.historial.escalated,
      resolved: texts.historial.resolved,
      closed: texts.historial.closed,
      reopened: texts.historial.reabierto,
      observer: texts.historial.observador,
      observer_added: texts.historial.observador_anadido,
      priority: texts.historial.prioridad,
    };

    return interpolate(phrases[entry.event] ?? texts.historial.creado, {
      who,
      detail: entry.detail ?? '',
      state: this.state(entry.toState ?? ''),
      fromValue: this.labelOfPriority(entry.fromState),
      until: this.labelOfPriority(entry.toState),
    });
  }

  private labelOfPriority(value?: string): string {
    const t = this.t().tickets;
    return (
      (
        {
          low: t.prioridadBaja,
          medium: t.prioridadMedia,
          high: t.prioridadAlta,
          critical: t.prioridadCritica,
        } as Record<string, string>
      )[value ?? ''] ??
      value ??
      ''
    );
  }

  /** A comment's text, already painted with formatting and with its attachments in place. */
  protected bodyOf(comment: Comment): SafeHtml {
    return this.bodies().get(comment.id) ?? '';
  }

  /**
   * A comment's attachments that **its text does not name**, which are the ones that go in the list at
   * the end (decision 49).
   */
  protected attachmentsOf(comment: Comment): readonly AttachmentOfTheApi[] {
    const own = this.detail().attachments.filter(
      (attachment) => attachment.commentId === comment.id,
    );

    return this.attachmentsStandalone(own, comment.body);
  }

  protected canBeViewed(attachment: TicketAttachment): boolean {
    return canBePreviewed(attachment.filename);
  }

  /** The rich-text editor texts of the writing box, which live in the dictionary. */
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

  /** The names of what is missing, to be able to say which one it is. */
  protected namesThatMissing(): string {
    return this.attachmentsThatMissing()
      .map((pending) => pending.file.name)
      .join(', ');
  }

  /**
   * Writes a comment, with its attachments if there are any.
   *
   * **The comment can go without text** if it carries files: "look at this" with the screenshot is what happens
   * every day, and forcing a sentence to send a screenshot is noise (decision 41). What
   * cannot be done is sending nothing: that is said before sending.
   *
   * **First the comment and then its files**, because the attachment needs its `commentId`. Since the
   * text references each file **by its name**, it does not have to be saved again after uploading them.
   * And if one fails, the comment **stays** —it is written and whoever wrote it has seen it—, the box
   * is emptied and the notice with the retry button remains (decision 44). The missing one's slot is also seen
   * **in the text**, marked, which is what decision 49 added.
   */
  protected async sendComment(): Promise<void> {
    const editor = this.commentEditor();

    if (!editor) {
      return;
    }

    const text = editor.html();
    const files = editor.files();

    if (!editor.textPlain() && !files.length) {
      this.toast.show({ variant: 'error', text: this.t().tickets.comentarioVacio });
      return;
    }

    await this.act(async () => {
      const isDevelopmentDirect =
        !this.ticket().internal && this.ticket().requestType === 'development';
      const visibility =
        this.isDevelopment() && !this.ticket().internal && !isDevelopmentDirect
          ? 'private'
          : this.visibilityComment();
      const response = await this.tickets.comment(this.ticket().number, text, visibility);
      const failed = await this.uploadCommentAttachments(response.comment.id, files);

      editor.clean();
      this.comment.set('');
      this.visibilityComment.set('public');
      this.attachmentsThatMissing.set(failed);
      this.pendingAttachments.set(this.ticket().number, failed);

      // With files that did not upload **nothing is said above**: it is said by the notice next to the
      // comment box, with the file name and its button. Two messages for the same thing are too many.
      if (failed.length) {
        return null;
      }

      return { variant: 'exito', text: this.t().tickets.comentarioEscrito };
    });
  }

  /**
   * Uploads again what did not upload, **to the same comment**.
   *
   * Nothing is written again: the comment is already in the conversation, and the only thing missing is the
   * file. When none is left, the notice disappears.
   */
  protected async retryAttachments(): Promise<void> {
    const pendingList = this.attachmentsThatMissing();
    if (!pendingList.length) {
      return;
    }

    await this.act(async () => {
      const failed: { file: File; commentID: number | undefined }[] = [];

      for (const pending of pendingList) {
        const [remaining] = await this.uploadCommentAttachments(pending.commentID, [pending.file]);
        if (remaining) {
          failed.push(remaining);
        }
      }

      this.attachmentsThatMissing.set(failed);
      this.pendingAttachments.set(this.ticket().number, failed);

      if (failed.length) {
        return null;
      }

      return { variant: 'exito', text: this.t().tickets.adjuntosSubidos };
    });
  }

  /**
   * Uploads those files to that comment and returns **those that did not upload**.
   *
   * Without a comment, the file hangs from the ticket: that is what happens with the description's.
   *
   * The error is not thrown upward on purpose: a file that does not upload **cannot bring down the
   * comment**, which is already published. What is lost, if anything, is the file, and that is told.
   */
  private async uploadCommentAttachments(
    commentID: number | undefined,
    files: readonly File[],
  ): Promise<{ file: File; commentID: number | undefined }[]> {
    const failed: { file: File; commentID: number | undefined }[] = [];

    for (const file of files) {
      try {
        await this.tickets.attach(this.ticket().number, file, commentID);
      } catch {
        failed.push({ file, commentID });
      }
    }

    return failed;
  }

  /** The subject pencil: it turns it into a field **in place**, with what is there now. */
  protected startEditOfSubject(): void {
    this.toast.close();
    this.subjectEdited.set(this.ticket().subject);
    this.editingSubject.set(true);
  }

  /**
   * And the description's, which is edited with the same editor with attachments as the comments, **where
   * it is read** (decision 74): the text and its files are changed there, not in a dialog.
   */
  protected startEditOfTheDescription(): void {
    this.toast.close();
    this.descriptionEdited.set(this.ticket().description);
    this.editingDescription.set(true);
  }

  /**
   * Saves the subject. The field closes before sending it —the new subject is read in the header as
   * soon as the reload arrives—, and if the `PATCH` fails, the error notice comes out above.
   */
  protected async saveSubject(): Promise<void> {
    const subject = this.subjectEdited().trim();

    if (!subject) {
      this.toast.show({ variant: 'error', text: this.t().tickets.obligatorios });
      return;
    }

    this.editingSubject.set(false);

    await this.act(async () => {
      await this.tickets.edit(this.ticket().number, { subject: subject });
      return { variant: 'exito', text: this.t().tickets.ticketActualizado };
    });
  }

  /**
   * Saves the description, **with its formatting**, and uploads the new files it carries.
   *
   * The description is written in an editor with attachments, so saving it can bring files that
   * are not uploaded yet: they are uploaded to the ticket —without a comment, since it is the description— and the text
   * keeps naming each one by its name. It leaves the mark that it was edited, and the backend sets that.
   */
  protected async saveDescription(): Promise<void> {
    const editor = this.descriptionEditor();
    const description = editor?.html() ?? '';
    const files = editor?.files() ?? [];

    if (!editor || (!editor.textPlain() && !files.length)) {
      this.toast.show({ variant: 'error', text: this.t().tickets.obligatorios });
      return;
    }

    this.editingDescription.set(false);

    await this.act(async () => {
      await this.tickets.edit(this.ticket().number, { description: description });

      const failed = await this.uploadCommentAttachments(undefined, files);
      if (failed.length) {
        return {
          variant: 'atencion',
          text: `${this.t().tickets.adjuntosQueFaltan} ${this.namesOf(failed.map((failed) => failed.file))}`,
        };
      }

      return { variant: 'exito', text: this.t().tickets.descripcionActualizada };
    });
  }

  protected startEdit(comment: Comment): void {
    this.editing.set(comment.id);
    this.textEdited.set(comment.body);
    this.visibilityEdited.set(comment.visibility ?? 'public');
  }

  /**
   * Saves a comment's text, **with its formatting**, and uploads the files added when
   * editing it.
   *
   * **Editing still requires text** (decision 42): leaving blank a comment that was already written is not
   * the same as being born without text, and what is wanted in that case is to delete it.
   */
  protected async saveEdit(comment: Comment): Promise<void> {
    const editor = this.editEditor();

    if (!editor || !editor.textPlain()) {
      this.toast.show({ variant: 'error', text: this.t().tickets.comentarioVacio });
      return;
    }

    const text = editor.html();
    const files = editor.files();

    await this.act(async () => {
      await this.tickets.editComment(
        this.ticket().number,
        comment.id,
        text,
        this.visibilityEdited(),
      );

      const failed = await this.uploadCommentAttachments(comment.id, files);
      if (failed.length) {
        // The comment is already saved and what is missing is the file: it is said which one and it can be
        // retried, just as when a new one is published (decision 44).
        this.attachmentsThatMissing.set(failed);
        this.pendingAttachments.set(this.ticket().number, failed);
        this.editing.set(null);
        return null;
      }

      this.editing.set(null);
      return { variant: 'exito', text: this.t().tickets.comentarioGuardado };
    });
  }

  // ------------------------------------------------------------------ the actions

  /**
   * Opens the window for a conversation action: today, only deleting a comment.
   *
   * Ticket actions no longer go through here —`app-ticket-actions` handles them—, but deleting a
   * comment belongs to a comment and not to the ticket, so it stays with the conversation.
   */
  protected open(action: Action, commentID?: number): void {
    this.toast.close();
    this.pending.set({ action, commentID });
  }

  protected closeDialog(): void {
    this.pending.set(null);
  }

  /** The title, the explanation and the button of the action that is waiting. */
  protected textOfTheActionAccording(): { title: string; help: string; button: string } {
    const texts = this.t().tickets;

    switch (this.pending()?.action) {
      case 'borrarComentario':
        return {
          title: texts.borrarPregunta,
          help: texts.borrarConsecuencia,
          button: texts.siBorrar,
        };
      default:
        return { title: '', help: '', button: '' };
    }
  }

  /** Does what the window was waiting for. */
  protected async confirm(): Promise<void> {
    const pending = this.pending();
    if (!pending) {
      return;
    }

    const number = this.ticket().number;
    this.closeDialog();

    await this.act(async () => {
      // The comment text is really emptied and the mark remains; the attachments stay.
      if (pending.commentID) {
        await this.tickets.removeComment(number, pending.commentID);
      }
      return { variant: 'exito', text: this.t().tickets.comentarioBorradoAviso };
    });
  }

  /**
   * A change made from the actions dropdown: the screen reads the ticket again.
   *
   * The dropdown lives in the column header when both are seen, and the notice of what happened
   * too: that is why the notice it shows is its own and this only requests the reload.
   */
  protected notifyOfChange(): void {
    this.change.emit();
  }

  /**
   * Opens the **reassignment modal** with the current assignee already chosen: changing it is a single
   * step, and whoever does not want to change anything cancels (fifth amendment of 2026-09-29, point 2).
   */
  protected openAssignment(): void {
    this.toast.close();
    const owner = this.ticket().assignee;
    this.chosen.set(owner ? String(owner.id) : '');
    this.showingAssignment.set(true);
  }

  /** Closes the modal without assigning. */
  protected closeAssignment(): void {
    this.showingAssignment.set(false);
  }

  /** Assigns the ticket to whoever was chosen in the list. */
  protected async assign(): Promise<void> {
    const person = Number(this.chosen());
    if (!person) {
      return;
    }

    const saved = await this.act(async () => {
      await this.tickets.assign(this.ticket().number, person);
      this.chosen.set('');
      return { variant: 'exito', text: this.t().tickets.asignado };
    });

    // **It only closes if it went well**: if the backend rejects it, the window stays open so
    // another person can be chosen without opening it again.
    if (saved) {
      this.showingAssignment.set(false);
    }
  }

  // ------------------------------------------------------------------ classification

  /**
   * The categories that can be chosen in the record: the **active** ones, plus the one the ticket already has
   * even if it is retired —otherwise, a ticket classified with a retired category would be unable to
   * show its own—.
   */
  protected readonly optionsOfCategoryOfTheRecord = computed<readonly SelectOption[]>(() => {
    const current = this.ticket().category;
    const categories = this.categories().filter(
      (category) => category.active || category.id === current?.id,
    );

    return optionsOfCategory(this.t(), categories);
  });

  /** The category chosen in the record, to know whether there is a pending change. */
  private readonly categoryOfTheRecord = computed(() =>
    this.categories().find((category) => String(category.id) === this.categoryChosen()),
  );

  /** Whether the chosen category has active subcategories, the record asks to choose one. */
  protected readonly subcategoryRequiredInTheRecord = computed(
    () =>
      (this.categoryOfTheRecord()?.subcategories ?? []).filter((subcategory) => subcategory.active)
        .length > 0,
  );

  /** The subcategories offered: the active ones of the chosen category and the one the ticket already has. */
  protected readonly optionsOfSubcategoryOfTheRecord = computed<readonly SelectOption[]>(() => {
    const category = this.categoryOfTheRecord();
    const ofTicket = this.ticket().subcategory;
    // The ticket's subcategory only counts if it belongs to the category being viewed: when changing
    // category, the previous one no longer belongs to this one and is not offered.
    const current = ofTicket && ofTicket.categoryId === category?.id ? ofTicket : undefined;
    const available = (category?.subcategories ?? []).filter(
      (subcategory) => subcategory.active || subcategory.id === current?.id,
    );

    // If the ticket has a retired subcategory and the catalog does not bring it, it is added to be able to
    // show it without inventing anything.
    if (current && !available.some((subcategory) => subcategory.id === current.id)) {
      return [
        {
          value: '',
          label: this.t().tickets.elegirSubcategoria,
          group: this.t().tickets.subcategoria,
          disabled: true,
        },
        ...optionsOfSubcategory(this.t(), [
          {
            id: current.id,
            categoryId: current.categoryId,
            name: current.name,
            active: current.active ?? false,
            tickets: 0,
          },
        ]),
      ];
    }

    return optionsOfSubcategory(this.t(), available, {
      value: '',
      label: this.t().tickets.elegirSubcategoria,
      group: this.t().tickets.subcategoria,
      disabled: true,
    });
  });

  /** The ticket's tags right now: it is the list shown and the one sent. */
  protected readonly labels = computed<readonly string[]>(() => this.ticket().tags ?? []);

  /**
   * **The category is changed on its own line and saved when chosen** (decision 74), except when the
   * new category has subcategories: then the change stays pending until one is chosen, and
   * the `PATCH` sends both together. This way a ticket is not saved halfway into a category that requires
   * a subcategory.
   *
   * **Only the classification** is sent —the backend leaves the tags as they were when they do not come in
   * the `PATCH`—, and this way a category change cannot overwrite another's tags.
   */
  protected async changeCategory(value: string): Promise<void> {
    this.categoryChosen.set(value);
    this.subcategoryChosen.set('');

    const category = Number(value);
    if (!category) {
      this.toast.show({ variant: 'error', text: this.texts.error('tickets.category.required') });
      return;
    }

    const chosen = this.categories().find((candidate) => candidate.id === category);
    const hasSubcategories = (chosen?.subcategories ?? []).some(
      (subcategory) => subcategory.active,
    );

    // The category with subcategories waits for the subcategory to be chosen; the one without them is
    // saved now, and the backend clears whatever there was.
    if (hasSubcategories) {
      return;
    }

    await this.act(async () => {
      await this.tickets.edit(this.ticket().number, { categoryId: category });
      return { variant: 'exito', text: this.t().tickets.categoriaCambiada };
    });
  }

  /**
   * The subcategory is saved when chosen. If the category was also pending, both go in the
   * same `PATCH`; if not, only the subcategory changes.
   */
  protected async changeSubcategory(value: string): Promise<void> {
    this.subcategoryChosen.set(value);

    const subcategory = Number(value);
    if (!subcategory) {
      return;
    }

    const category = Number(this.categoryChosen());
    const categoryPending = category !== this.ticket().category?.id;

    await this.act(async () => {
      await this.tickets.edit(
        this.ticket().number,
        categoryPending
          ? { categoryId: category, subcategoryId: subcategory }
          : { subcategoryId: subcategory },
      );
      return {
        variant: 'exito',
        text: categoryPending
          ? this.t().tickets.clasificacionCambiada
          : this.t().tickets.subcategoriaCambiada,
      };
    });
  }

  protected changePriority(value: string): void {
    this.priorityChosen.set(value as Priority);
  }

  protected openPriority(): void {
    this.priorityChosen.set(this.ticket().priority ?? 'medium');
    this.editingPriority.set(true);
    setTimeout(() => {
      const select = document.getElementById(
        `prioridad-${this.ticket().number}`,
      ) as HTMLSelectElement | null;
      if (select) select.value = this.priorityChosen();
    });
  }

  protected cancelPriority(): void {
    this.priorityChosen.set(this.ticket().priority ?? 'medium');
    this.editingPriority.set(false);
  }

  protected async savePriority(value?: string): Promise<void> {
    const selected = document.getElementById(
      `prioridad-${this.ticket().number}`,
    ) as HTMLSelectElement | null;
    const effective = selected?.value || value;
    if (effective) {
      this.priorityChosen.set(effective as Priority);
    }
    await this.act(async () => {
      const response = await this.tickets.changePriority(
        this.ticket().number,
        this.priorityChosen(),
      );
      this.editingPriority.set(false);
      if (response.warning) {
        this.toast.show({
          variant: 'atencion',
          text: this.t().tickets.prioridadAvisoFallido,
        });
      }
      return response.warning
        ? null
        : { variant: 'exito', text: this.t().tickets.prioridadGuardada };
    });
  }

  /**
   * Opens the **tags modal** (decision 82): all the catalog's, with their count, a search box and
   * checkboxes to check and uncheck several at once.
   */
  protected openLabels(): void {
    this.showingLabels.set(true);
  }

  /**
   * Saves **the whole list of checked tags in a single `PATCH`**.
   *
   * The backend **replaces** the ticket's tags with whatever arrives (`docs/modules/tickets.md`,
   * section 5), so it is enough to send the list that comes out of the modal. If saving goes well the
   * window closes; if it fails, it stays open —what is checked is not lost— and the error is reported in the record,
   * which is where it is already reported.
   */
  protected async saveLabels(labels: readonly string[]): Promise<void> {
    const saved = await this.act(async () => {
      await this.tickets.edit(this.ticket().number, { tags: labels });
      return { variant: 'exito', text: this.t().tickets.etiquetasCambiadas };
    });

    if (saved) {
      this.showingLabels.set(false);
    }
  }

  // ------------------------------------------------------------------ the attachments

  /**
   * An attachment's address, **requesting it if it is not there**: the file is fetched with `HttpClient` —the
   * download goes through the permission check and needs the session header— and is wrapped in
   * a browser `blob:` address. It is cached by identifier and released when the
   * screen is destroyed (decision 2.3).
   */
  private async addressOf(attachment: AttachmentOfTheApi): Promise<string> {
    const saved = this.addresses().get(attachment.id);
    if (saved) {
      return saved;
    }

    const data = await this.tickets.download(this.ticket().number, attachment.id);
    const url = URL.createObjectURL(data);

    this.created.add(url);
    this.addresses.update((addresses) => new Map(addresses).set(attachment.id, url));

    return url;
  }

  /** Fetches the attachments the text names that do not have an address yet, without repeating requests. */
  private requestTheThatNamesTheText(): void {
    const detail = this.detail();
    const names = new Set([
      ...this.namesInTheText(detail.ticket.description),
      ...detail.comments.flatMap((comment) => this.namesInTheText(comment.body)),
    ]);

    for (const attachment of detail.attachments) {
      if (
        !names.has(attachment.filename) ||
        this.addresses().has(attachment.id) ||
        this.asking.has(attachment.id)
      ) {
        continue;
      }

      this.asking.add(attachment.id);

      void this.addressOf(attachment)
        .catch(() => undefined)
        .finally(() => this.asking.delete(attachment.id));
    }
  }

  /** The file names a text names with `data-adjunto`. */
  private namesInTheText(html: string): readonly string[] {
    if (!html || !html.includes('data-adjunto')) {
      return [];
    }

    const container = document.createElement('div');
    container.innerHTML = html;

    return Array.from(container.querySelectorAll('[data-adjunto]'))
      .map((elemento) => elemento.getAttribute('data-adjunto') ?? '')
      .filter((name) => name !== '');
  }

  /**
   * The attachments in that list **that the text does not name**: those still shown in their list at
   * the end, with their buttons (decision 49).
   */
  private attachmentsStandalone(
    attachments: readonly AttachmentOfTheApi[],
    text: string,
  ): readonly AttachmentOfTheApi[] {
    const named = new Set(this.namesInTheText(text));

    return attachments.filter((attachment) => !named.has(attachment.filename));
  }

  /** The attachment of that ticket with that name. */
  private attachmentByName(name: string): AttachmentOfTheApi | undefined {
    return this.detail().attachments.find((attachment) => attachment.filename === name);
  }

  /**
   * Paints the text with formatting and **with each attachment resolved in its place**: the image and the video in
   * line, the PDF and the rest as links.
   *
   * It is built node by node instead of with a plain `[innerHTML]` because each `data-adjunto` has to be
   * **resolved** with the ticket's attachment list already read, and because what cannot be
   * resolved —a file that was named and did not upload— is marked in its slot (decision 44).
   *
   * Links **cannot be normal `<a href>` ones**: the download needs the session, so the click
   * is intercepted in the container (`alPulsarElTexto`).
   */
  private render(html: string): SafeHtml {
    const container = document.createElement('div');
    container.innerHTML = html ?? '';

    for (const link of Array.from(
      container.querySelectorAll<HTMLAnchorElement>('a[href^="/tickets/"]'),
    )) {
      link.setAttribute('target', '_blank');
      link.setAttribute('rel', 'noopener noreferrer');
    }

    for (const elemento of Array.from(container.querySelectorAll<HTMLElement>('[data-adjunto]'))) {
      const name = elemento.getAttribute('data-adjunto') ?? '';
      const attachment = this.attachmentByName(name);
      const url = attachment ? this.addressesByName().get(name) : undefined;

      if (!attachment) {
        elemento.replaceWith(this.missingMarker(name));
        continue;
      }

      if (!url) {
        // It is not there yet: the file is being fetched. It is said, instead of leaving a mute slot.
        elemento.replaceWith(this.textOfWait(name));
        continue;
      }

      if (elemento.tagName === 'IMG' || elemento.tagName === 'VIDEO') {
        const isVideo = elemento.tagName === 'VIDEO';

        elemento.setAttribute('src', isVideo ? `${url}#t=0.1` : url);
        elemento.setAttribute('class', CLASS_OF_VISIBLE_CONTENT);
        // **The name also goes in the frame**, which is what is pressed: the click works the same on the
        // file, on the video slot and on the play button.

        if (isVideo) {
          // **Without controls**: the video looks like a thumbnail and **plays in the viewer**, which
          // is where it is seen large and downloaded (decision 55). The first frame is requested with the
          // fragment `#t=0.1`, which is what makes one paint instead of a black rectangle.
          elemento.setAttribute('preload', 'metadata');
        } else {
          elemento.setAttribute('alt', name);
        }

        // **First the frame in its place, and then the media inside**: the other way around, moving the media takes it out
        // of the container and the `replaceWith` is left with nothing to replace (and the attachment disappears
        // from the painted text).
        const frame = this.visibleContentFrame(name, isVideo);
        elemento.replaceWith(frame);
        frame.appendChild(elemento);

        continue;
      }

      elemento.setAttribute('href', url);
      elemento.setAttribute('class', 'text-primario underline');
    }

    // **Mentions are painted as what they are**: a person's name, with its background, so that on
    // reading the comment it is seen at a glance who was called (docs/modules/tickets.md, decision 58).
    // The identifier is not shown: it is in the attribute, which is where the watchers list
    // comes from, and what serves the reader is the name.
    for (const mention of Array.from(container.querySelectorAll<HTMLElement>('[data-mencion]'))) {
      mention.setAttribute('class', CLASS_OF_THE_MENTION);
    }

    return this.sanitizer.bypassSecurityTrustHtml(container.innerHTML);
  }

  /**
   * The frame of what is seen: **the image or the video thumbnail inside a button**, which is what
   * opens the viewer.
   *
   * It is a real `button` —and not a `div` with a `(click)`— because this way it is reached with the tab key and
   * pressed with Enter, and it carries its accessible name: an image that is pressed and does not say it is pressed is an
   * image that nobody discovers with a screen reader (section 8).
   */
  private visibleContentFrame(name: string, isVideo: boolean): HTMLElement {
    const frame = document.createElement('button');
    frame.setAttribute('type', 'button');
    frame.setAttribute('data-adjunto', name);
    frame.setAttribute('class', isVideo ? CLASS_OF_VIDEO : 'inline-flex max-w-full');
    frame.setAttribute(
      'aria-label',
      `${isVideo ? this.t().tickets.verVideo : this.t().tickets.verImagen}: ${name}`,
    );

    if (isVideo) {
      const button = document.createElement('span');
      button.setAttribute('class', CLASS_OF_BUTTON_OF_PLAY);
      button.setAttribute('aria-hidden', 'true');
      button.textContent = '▶';
      frame.appendChild(button);
    }

    return frame;
  }

  /** The box of an attachment the text names and is not there: it did not upload (decision 44). */
  private missingMarker(name: string): HTMLElement {
    const brand = document.createElement('span');

    brand.setAttribute('data-adjunto-que-falta', name);
    brand.className =
      'mx-1 inline-flex items-center gap-1 rounded-md border border-aviso bg-aviso-suave px-2 py-0.5 text-xs text-aviso';
    brand.textContent = `⚠ ${this.t().tickets.adjuntoNoSubio}: ${name || '—'}`;

    return brand;
  }

  /** And what is shown while the file is being fetched. */
  private textOfWait(name: string): HTMLElement {
    const wait = document.createElement('span');

    wait.setAttribute('data-adjunto-trayendose', name);
    wait.className = 'mx-1 text-xs text-apagado';
    wait.textContent = this.t().tickets.trayendoAdjunto;

    return wait;
  }

  /**
   * The click inside formatted text: **an image opens the viewer**, a PDF too, and a Word or
   * an Excel **is downloaded**.
   *
   * It is intercepted here and not left to an `<a href>`, because the attachment address needs the
   * session header and the browser does not send it when following a link.
   */
  protected toClickTheText(event: Event): void {
    const target = (event.target as HTMLElement | null)?.closest('[data-adjunto]');
    if (!target) {
      return;
    }

    const attachment = this.attachmentByName(target.getAttribute('data-adjunto') ?? '');
    if (!attachment) {
      return;
    }

    event.preventDefault();

    // **The image, the video and the PDF open in the viewer** —large, with Download and Open in a
    // tab—, and everything else is downloaded (decisions 48 and 55). The video enters here since
    // 2026-09-26: before it sent its player and the viewer only came out when the browser did not know
    // how to play it.
    const isVideo = target.tagName === 'VIDEO' || Boolean(target.querySelector('video'));

    if (
      target.tagName === 'IMG' ||
      isImage(attachment.filename) ||
      this.isPdf(attachment) ||
      isVideo
    ) {
      void this.fetch(attachment, true);
      return;
    }

    void this.fetch(attachment, false);
  }

  private isPdf(attachment: TicketAttachment): boolean {
    return (
      attachment.contentType === 'application/pdf' ||
      attachment.filename.toLowerCase().endsWith('.pdf')
    );
  }

  /**
   * Fetches the file and saves it, or shows it in the viewer.
   *
   * The address is kept in the screen's cache and **is not released when closing the viewer**: the same
   * image may be painted inside the text, and removing its address would leave it broken. They are all
   * released together when the screen is destroyed.
   */
  protected async fetch(attachment: TicketAttachment, forView: boolean): Promise<void> {
    try {
      const url = await this.addressOf(attachment as AttachmentOfTheApi);

      if (forView) {
        this.viewPreview.set({
          attachment: attachment as AttachmentOfTheApi,
          name: attachment.filename,
          url,
          image: this.sanitizer.bypassSecurityTrustUrl(url),
          frame: this.sanitizer.bypassSecurityTrustResourceUrl(url),
          pdf: this.isPdf(attachment),
          video: isVideo(attachment.filename),
        });
        return;
      }

      const link = document.createElement('a');
      link.href = url;
      link.download = attachment.filename;
      link.click();
    } catch {
      this.toast.show({ variant: 'error', text: this.t().tickets.archivoNoTraido });
    }
  }

  /**
   * Opens the viewer's file in a tab: it is the way to see it at full size (decision 48).
   *
   * It is done with a real link —`target="_blank"` and `rel="noopener"`—, and not with `window.open`: it is
   * the same thing the browser does when someone presses "open in a tab", and with `noopener` the
   * new tab cannot touch the application's.
   */
  protected openInTab(): void {
    const view = this.viewPreview();
    if (!view) {
      return;
    }

    const link = document.createElement('a');
    link.href = view.url;
    link.target = '_blank';
    link.rel = 'noopener';
    link.click();
  }

  /** Downloads what the viewer is showing. */
  protected downloadOfViewer(): void {
    const view = this.viewPreview();
    if (view) {
      void this.fetch(view.attachment, false);
    }
  }

  protected closeViewPreview(): void {
    this.viewPreview.set(null);
  }

  /** The `blob:` addresses this screen has created are released on exit (section 2.3). */
  ngOnDestroy(): void {
    // And the engine wait is cut when leaving: the `setTimeout` must not outlive the screen.
    this.stopTheWaitOfEngine();

    for (const url of this.created) {
      URL.revokeObjectURL(url);
    }

    this.created.clear();
  }

  /** The names of some files, to be able to say which ones did not upload. */
  private namesOf(files: readonly File[]): string {
    return files.map((file) => file.name).join(', ');
  }

  /** Does the action and leaves the screen informed of what happened, good or bad. */
  /**
   * Does an action and leaves its result in the global toast.
   *
   * The message can be **null**: there are actions that already report where it happened —the comment published
   * with a file that did not upload says so next to its box, with its retry button—, and repeating it
   * above is noise and two places to read the same thing.
   *
   * It returns **whether it went well**, which is what the tags modal needs to close: if saving
   * failed, it stays open so as not to lose what is checked.
   */
  private async act(action: () => Promise<ScreenMessage | null>): Promise<boolean> {
    this.working.set(true);
    this.toast.close();

    try {
      const result = await action();
      if (result) this.toast.show(result);
      this.change.emit();
      return true;
    } catch (error) {
      this.toast.show({ variant: 'error', text: this.texts.error(errorKey(error)) });
      return false;
    } finally {
      this.working.set(false);
    }
  }
}
