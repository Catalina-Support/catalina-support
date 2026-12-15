import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject, signal } from '@angular/core';

import type { PersonCandidate } from '../../shared/people';
import { firstValueFrom } from 'rxjs';

/** An account, reduced to what is shown inside a ticket. */
export interface Person {
  readonly id: number;
  readonly name: string;
  readonly lastName: string;
  readonly email?: string;
  readonly role: string;
}

/**
 * A catalog category: the ticket's **what it is**.
 *
 * It comes whole —with its name and its status— because the screen shows it, chooses it and, if the
 * viewer maintains the catalog, edits it. `tickets` is **how many tickets use it**, which is what is needed
 * to retire it with judgment and to show it in "Categories and tags"
 * (`docs/modules/tickets.md`, section 2.3.2).
 */
export interface Category {
  readonly id: number;
  readonly developmentOnly?: boolean;
  readonly name: string;
  /** Whether it is still offered when creating a ticket. **Retiring is deactivating** (decision 66). */
  readonly active: boolean;
  readonly tickets: number;
  /**
   * The subcategories that hang from it. **An empty array is a valid state**: the category has
   * no subcategories and the ticket is not required to choose any.
   */
  readonly subcategories: readonly Subcategory[];
}

/**
 * A catalog subcategory: the second level of the ticket's "what it is".
 *
 * `tickets` is how many main tickets use it. It is only offered if it is active; tickets that already
 * had it keep it even if it is retired.
 */
export interface Subcategory {
  readonly id: number;
  readonly categoryId: number;
  readonly name: string;
  readonly active: boolean;
  readonly tickets: number;
}

/**
 * The subcategory **as it travels inside a ticket**: its identifier, its category and its name.
 */
export interface SubcategoryOfTicket {
  readonly id: number;
  readonly categoryId: number;
  readonly name: string;
  readonly active?: boolean;
}

/**
 * The category **as it travels inside a ticket**: its identifier and its name.
 *
 * It does not carry the ticket count —that belongs to the catalog, which is what counts it— and it does carry `active`,
 * which is what makes it possible to know whether the ticket's category is retired without requesting the whole catalog.
 */
export interface CategoryOfTicket {
  readonly id: number;
  readonly name: string;
  readonly active?: boolean;
  readonly developmentOnly?: boolean;
}

/**
 * A tag that already exists and how many tickets carry it.
 *
 * There is no tag catalog: this is what has been used, and it is shown to suggest it while
 * typing (`docs/modules/tickets.md`, section 2.3.2).
 */
export interface Tag {
  readonly id?: number;
  readonly tag: string;
  readonly tickets: number;
  readonly categoryId?: number;
}

/** A ticket, main or internal (`docs/modules/tickets.md`, section 2.1). */
/**
 * A ticket status change.
 *
 * **The status is accepted in `state` and in `to`** —the backend accepts both, and says so in its own
 * comment—: `state` is what the screen sent from the start and `to` is the name set by the
 * document's endpoint table. `comment` is **required when closing** (decision 81) and optional in
 * the other statuses.
 */
export interface ChangeOfState {
  readonly state?: string;
  readonly to?: string;
  readonly comment?: string;
  /** Only when resolving an internal one: `work` or `returned`. */
  readonly resolutionKind?: 'work' | 'returned';
}

export interface TicketLink {
  readonly id: number;
  readonly number: string;
}

export interface TicketType {
  readonly code: 'incident' | 'development';
  readonly prefix: string;
  readonly active: boolean;
  readonly isDefault: boolean;
}

export interface SLAStatus {
  readonly totalSeconds: number;
  readonly remainingSeconds: number;
  readonly notice1Seconds: number;
  readonly notice2Seconds: number;
  readonly notice1Sent: boolean;
  readonly notice2Sent: boolean;
  readonly paused: boolean;
  readonly finalized?: boolean;
  readonly pausedReason?: 'waiting' | 'resolved' | 'closed';
}

export interface Ticket {
  readonly number: string;
  readonly internal: boolean;
  /** Request type. On an internal one it is read from the main one. */
  readonly requestType?: 'incident' | 'development';
  readonly previousTicket?: TicketLink;
  readonly reclassifiedTo?: TicketLink;
  readonly subject: string;
  readonly description: string;
  readonly state: string;
  readonly priority?: Priority;
  /**
   * The case's **category**: the ticket's *what it is*. It is required and the internal one inherits it when
   * read, so it always comes here —the backend cannot leave a ticket unclassified—, but it is
   * declared optional in case an old response does not bring it (`docs/modules/tickets.md`, decision 67).
   */
  readonly category?: CategoryOfTicket;
  /** SLA visible only on Incident main tickets. */
  readonly sla?: SLAStatus;
  /**
   * The case's **subcategory**. Null when the category has no subcategories. The internal one inherits
   * it when read, just like the category.
   */
  readonly subcategory?: SubcategoryOfTicket;
  /** The case's **tags**, already normalized: lowercase and hyphenated (`red-wifi`). */
  readonly tags?: readonly string[];
  /** The escalation reason. Only on internal ones. */
  readonly escalationReason?: string;
  /** The main ticket's number, on internal ones. */
  readonly parent?: string;
  /** The internal ticket's number, on main ones that have one. */
  readonly child?: string;
  readonly requester?: Person;
  readonly createdBy?: Person;
  readonly assignee?: Person;
  readonly subjectEditedAt?: string;
  readonly descriptionEditedAt?: string;
  readonly resolvedAt?: string;
  readonly closedAt?: string;
  /** Result of resolving an internal one: work, returned or main_close. */
  readonly resolutionKind?: 'work' | 'returned' | 'main_closure';
  readonly createdAt: string;
  readonly updatedAt: string;

  /**
   * The two fields the AI engine writes: **Summary** and **Last action**
   * (`docs/modules/ai.md`). They always travel, even if empty: the status says whether they are being
   * written, whether the engine is unavailable or whether they failed.
   */
  readonly insights?: Insights;
}

/**
 * Someone who **watches** the ticket: the account, who tagged it and when.
 *
 * The account comes whole —and not only its name— because that is what is needed to paint it and to
 * remove it: the cross sends **the account identifier**, which is of the person being talked about.
 */
export interface Observer {
  readonly id: number;
  readonly account: Person;
  readonly addedBy?: Person;
  readonly createdAt?: string;
}

/** The two insights of a ticket. */
export interface Insights {
  readonly summary: Summary;
  readonly lastAction: Summary;
}

/** An engine summary in the global language and the error key if it could not be written. */
export interface Summary {
  /** `pending`, `ready`, `error` or `no_engine`. Empty: from a ticket that has never requested a summary. */
  readonly state: string;
  readonly text?: string;
  readonly language?: string;
  readonly errorKey?: string;
}

/** A comment in the conversation. */
export interface Comment {
  readonly id: number;
  readonly author?: Person;
  readonly body: string;
  readonly visibility: 'public' | 'private';
  readonly edited: boolean;
  readonly deleted: boolean;
  readonly createdAt: string;
}

/** An attachment. The file does not travel here: this is what the screen shows. */
export interface Attachment {
  readonly id: number;
  readonly filename: string;
  readonly contentType: string;
  readonly size: number;
  readonly commentId?: number;
  readonly uploadedBy?: Person;
  readonly createdAt: string;
}

/** What the system did, for the timeline. */
export interface EntryOfHistory {
  readonly id: number;
  readonly event: string;
  readonly fromState?: string;
  readonly toState?: string;
  readonly detail?: string;
  /** Null means "the system did it". */
  readonly actor?: Person;
  readonly createdAt: string;
}

/** A ticket with everything that hangs from it. */
export interface DetailOfTicket {
  readonly ticket: Ticket;
  readonly comments: readonly Comment[];
  readonly attachments: readonly Attachment[];
  readonly history: readonly EntryOfHistory[];
  readonly capabilities?: {
    readonly aiWriting: boolean;
    readonly canComment?: boolean;
    readonly canEdit?: boolean;
    readonly canAssign?: boolean;
    readonly canChangeState?: boolean;
    readonly canChangePriority?: boolean;
    readonly canManageTags?: boolean;
  };
  /**
   * Who **watches** the ticket: the technicians and developers who have been tagged
   * (`docs/modules/tickets.md`, section 2.3.1). **It is not the same as the assignee**: the ticket has
   * at most one assignee and many watchers.
   *
   * It goes in the **record root**, next to the comments and the history —which is what hangs from the
   * ticket—, and **not** in the paginated lists: there it would be a query per page for data that is not
   * used.
   */
  readonly observers?: readonly Observer[];
}

/** Capabilities the server exposes for one user story. */
export interface StoryCapabilities {
  readonly canEdit: boolean;
  readonly canDelete: boolean;
  readonly canToggleDone: boolean;
  readonly canSign: boolean;
  readonly canRevoke: boolean;
}

/** One electronic signature of a story PDF. */
export interface StorySignature {
  readonly id: number;
  readonly documentVersion: number;
  readonly signer?: Person;
  readonly signerRole: 'requester' | 'developer';
  readonly certificateSubject: string;
  readonly certificateIssuer: string;
  readonly certificateSerial: string;
  readonly certificateThumbprint: string;
  readonly certificateValidFrom: string;
  readonly certificateValidTo: string;
  readonly signedAt: string;
  readonly revokedAt?: string;
  readonly revokedBy?: Person;
  readonly revocationComment?: string;
  readonly canDownload: boolean;
}

/** A user story as the ticket detail reads it. */
export interface UserStory {
  readonly id: number;
  readonly ticketId: number;
  readonly code: string;
  readonly title: string;
  readonly role: string;
  readonly want: string;
  readonly reason: string;
  readonly acceptanceCriteria: string;
  readonly done: boolean;
  readonly locked: boolean;
  readonly signedByRequester: boolean;
  readonly signedByDeveloper: boolean;
  readonly currentDocumentVersion: number;
  readonly createdAt: string;
  readonly updatedAt: string;
  readonly signatures: readonly StorySignature[];
  readonly capabilities: StoryCapabilities;
}

/** The content of a user story that is created or edited. */
export interface StoryInput {
  readonly title: string;
  readonly role: string;
  readonly want: string;
  readonly reason: string;
  readonly acceptanceCriteria: string;
}

/** A page of the inbox. */
export interface PageOfTickets {
  readonly tickets: readonly Ticket[];
  readonly total: number;
  readonly page: number;
  readonly perPage: number;
}

/** The inbox filters. Empty means "no filter". */
export interface FiltersOfInbox {
  /** `principal`, `interno` or empty: both, which is what the Administrator sees. */
  readonly type: string;
  readonly state: string;
  readonly q: string;
  readonly page: number;
  readonly priorities?: readonly Priority[];
  readonly order?: 'priority' | 'updated';
  /**
   * **The category** being filtered by, with its identifier as text (filters travel as
   * strings). Empty is "all" (`docs/interface-and-experience.md`, section 3.3).
   */
  readonly category?: string;
  /**
   * **The subcategory** being filtered by, with its identifier as text. It combines with the
   * category; the list's creation form clears it when the category changes.
   */
  readonly subcategory?: string;
  /** **The tag** being filtered by, as written. Empty is "all". */
  readonly tag?: string;
  /**
   * **Only mine**: what is assigned to the viewer or where they currently appear as a watcher
   * (`docs/modules/tickets.md`, section 29). It is what makes the inbox personal.
   */
  readonly mine?: boolean;
  /**
   * **Which part of "mine"**: `assigned` (what is assigned to me), `watching` (what I watch) or empty
   * (all of mine). It only qualifies when the list is "mine" (`mine`), which is how the backend serves it
   * (`docs/modules/tickets.md`, decision 62).
   */
  readonly view?: string;
  readonly unassigned?: boolean;
  readonly hasAttachments?: boolean;
  readonly sla?: 'risk' | 'expired';
}

/** The starting filters. */
export const FILTERS_EMPTY: FiltersOfInbox = {
  type: '',
  state: '',
  q: '',
  page: 1,
  order: 'priority',
};

export type Priority = 'low' | 'medium' | 'high' | 'critical';

/** What is needed to create a ticket. */
export interface CreationOfTicket {
  readonly requestType?: 'incident' | 'development';
  readonly subject: string;
  readonly description: string;
  readonly priority?: Priority;
  /**
   * **The category**, required: there is no unclassified ticket (`docs/modules/tickets.md`, decision
   * 65). Its identifier is sent, not its name, so that renaming the category does not touch the tickets.
   */
  readonly categoryId?: number;
  /**
   * **The subcategory**, required only when the chosen category has active subcategories.
   * Its identifier is sent, not its name.
   */
  readonly subcategoryId?: number;
  /** The ticket's tags, already normalized by the screen. Optional. */
  readonly tags?: readonly string[];
  /** Support and Development: the ticket belongs to someone else, identified by their email. */
  readonly requesterEmail?: string;
  /** The origin chosen for a new requester: local, ad or keycloak. */
  readonly requesterOrigin?: string;
  /** First and last names for when the requester's account does not exist and has to be created. */
  readonly requesterName?: string;
  readonly requesterLastName?: string;
}

/** What creation answered about the requester's account (docs/modules/tickets.md, section 35). */
export interface NoticeOfAccountCreated {
  readonly created: boolean;
  readonly notified: boolean;
  readonly origin: string;
}

/** The ticket types, for the filter. */
export const TYPE_MAIN = 'principal';
export const TYPE_INTERNAL = 'interno';

export type EditorOfWriting = 'description' | 'comment';

/**
 * The only service of the frontend `tickets` module.
 *
 * **All module calls go through here**, and they all go to `/api/tickets/**`: it is the hard modularity
 * rule (`docs/architecture.md`, section 4). Components do not use `HttpClient`
 * directly, so the API shape is changed in a single place.
 *
 * Errors are **not translated here**: they travel as keys and the screen translates them
 * (`docs/interface-and-experience.md`, section 8).
 */
@Injectable({ providedIn: 'root' })
export class TicketsService {
  private readonly http = inject(HttpClient);

  /** The inbox, with its filters and its pagination. */
  list(filters: FiltersOfInbox, perPage = 20): Promise<PageOfTickets> {
    let params = new HttpParams()
      .set('page', String(filters.page))
      // The screen loads small, stable blocks as it approaches the end of what is already visible.
      .set('perPage', String(perPage));

    if (filters.type) {
      params = params.set('type', filters.type);
    }
    if (filters.state) {
      params = params.set('state', filters.state);
    }
    if (filters.q.trim()) {
      params = params.set('q', filters.q.trim());
    }
    // **The two new filters really travel**, like the view: when a filter stays on the
    // screen and not in the request, the list shows the same as always and nobody notices
    // (`docs/interface-and-experience.md`, section 3.3).
    if (filters.category) {
      params = params.set('category', filters.category);
    }
    if (filters.subcategory) {
      params = params.set('subcategory', filters.subcategory);
    }
    if (filters.tag?.trim()) {
      params = params.set('tag', filters.tag.trim());
    }
    if (filters.mine) {
      params = params.set('mine', '1');
    }
    // **The view really travels**: without this the "Assigned · Watching · All" chip changed the
    // filter on the screen and requested the same as always. The interface test found it.
    if (filters.view) {
      params = params.set('view', filters.view);
    }
    for (const priority of filters.priorities ?? []) {
      params = params.append('priority', priority);
    }
    if (filters.order) {
      params = params.set('order', filters.order);
    }
    if (filters.unassigned) {
      params = params.set('unassigned', '1');
    }
    if (filters.hasAttachments) {
      params = params.set('hasAttachments', '1');
    }
    if (filters.sla) {
      params = params.set('sla', filters.sla);
    }

    return firstValueFrom(this.http.get<PageOfTickets>('/api/tickets', { params: params }));
  }

  /** The number of tickets matching a set of filters, without loading tickets. */
  async count(filters: FiltersOfInbox): Promise<number> {
    let params = new HttpParams();
    if (filters.type) params = params.set('type', filters.type);
    if (filters.state) params = params.set('state', filters.state);
    if (filters.q.trim()) params = params.set('q', filters.q.trim());
    if (filters.category) params = params.set('category', filters.category);
    if (filters.subcategory) params = params.set('subcategory', filters.subcategory);
    if (filters.tag?.trim()) params = params.set('tag', filters.tag.trim());
    if (filters.mine) params = params.set('mine', '1');
    if (filters.view) params = params.set('view', filters.view);
    if (filters.unassigned) params = params.set('unassigned', '1');
    if (filters.hasAttachments) params = params.set('hasAttachments', '1');
    if (filters.sla) params = params.set('sla', filters.sla);
    for (const priority of filters.priorities ?? []) params = params.append('priority', priority);
    const response = await firstValueFrom(
      this.http.get<{ total: number }>('/api/tickets/count', { params }),
    );
    return response.total;
  }

  improveWriting(
    number: string,
    editor: EditorOfWriting,
    draft: string,
    previousSuggestion?: string,
  ): Promise<{ text: string }> {
    return firstValueFrom(
      this.http.post<{ text: string }>(`/api/tickets/${number}/writing/improve`, {
        editor,
        draft,
        ...(previousSuggestion ? { previousSuggestion } : {}),
      }),
    );
  }

  /**
   * Adds someone as a watcher **by hand**, without needing to tag them in a comment
   * (decision 74).
   *
   * Support and Development —both teams— do it, and only active technicians and developers count,
   * which is the same rule as for tagging. Whoever is added this way **ends up the same** as whoever arrived through
   * a mention: they are all watchers.
   */
  addObserver(number: string, account: number): Promise<{ ticket: Ticket }> {
    return firstValueFrom(
      this.http.post<{ ticket: Ticket }>(`/api/tickets/${number}/observers`, {
        accountId: account,
      }),
    );
  }

  /**
   * Removes someone from the watchers.
   *
   * **Any technician or developer** can do it, not only whoever tagged them (decision 63), and
   * **removing wins**: if the comment that mentions them is saved again, they do not come back.
   */
  removeObserver(number: string, account: number): Promise<{ status: string }> {
    // **It answers `{"status":"ok"}`**, not the record: the screen reloads on its own when done. Before
    // it was typed as if it returned the ticket, and that was a lie (found by whoever wrote the
    // adjacent `POST`, comparing with the code).
    return firstValueFrom(
      this.http.delete<{ status: string }>(`/api/tickets/${number}/observers/${account}`),
    );
  }

  /** Creates a ticket. `requesterId` is for Support: it creates it on behalf of someone else. */
  types(): Promise<{ types: readonly TicketType[] }> {
    return firstValueFrom(this.http.get<{ types: readonly TicketType[] }>('/api/tickets/types'));
  }

  updateTypes(types: readonly TicketType[]): Promise<{ types: readonly TicketType[] }> {
    return firstValueFrom(
      this.http.put<{ types: readonly TicketType[] }>('/api/tickets/types', { types }),
    );
  }

  reclassify(
    number: string,
    requestType: 'incident' | 'development',
    reason: string,
    options: { categoryId?: number; subcategoryId?: number } = {},
  ): Promise<{ ticket: Ticket }> {
    return firstValueFrom(
      this.http.post<{ ticket: Ticket }>(`/api/tickets/${number}/reclassify`, {
        requestType,
        reason,
        ...options,
      }),
    );
  }

  create(creation: CreationOfTicket): Promise<{
    ticket: Ticket;
    warning?: string;
    requesterCreated?: boolean;
    requesterNotified?: boolean;
    requesterOrigin?: string;
  }> {
    return firstValueFrom(
      this.http.post<{
        ticket: Ticket;
        warning?: string;
        requesterCreated?: boolean;
        requesterNotified?: boolean;
        requesterOrigin?: string;
      }>('/api/tickets', creation),
    );
  }

  /**
   * The notice that creation made the requester's account. It lives here so that the creation screen
   * leaves it and the ticket screen picks it up when navigating, without passing it through the URL.
   */
  private readonly noticeAccount = signal<NoticeOfAccountCreated | null>(null);

  notifyAccountCreated(notice: NoticeOfAccountCreated): void {
    this.noticeAccount.set(notice);
  }

  takeNoticeOfAccountCreated(): NoticeOfAccountCreated | null {
    const notice = this.noticeAccount();
    this.noticeAccount.set(null);
    return notice;
  }

  changePriority(
    number: string,
    priority: Priority,
  ): Promise<{ ticket: Ticket; warning?: string }> {
    return firstValueFrom(
      this.http.patch<{ ticket: Ticket; warning?: string }>(
        `/api/tickets/${number}/actions/priority`,
        {
          priority,
        },
      ),
    );
  }

  /**
   * Who can be the assignee, by ticket type.
   *
   * It is provided by **this module** and not by `users`: the screen can only talk to its own API
   * (`docs/architecture.md`, section 4).
   */
  owners(): Promise<{ main: readonly Person[]; internal: readonly Person[] }> {
    return firstValueFrom(
      this.http.get<{ main: readonly Person[]; internal: readonly Person[] }>(
        '/api/tickets/assignees',
      ),
    );
  }

  /** Search active accounts for the requester picker. */
  searchRequesters(
    query: string,
    origin: string,
  ): Promise<{ requesters: readonly PersonCandidate[] }> {
    return firstValueFrom(
      this.http.get<{ requesters: readonly PersonCandidate[] }>('/api/tickets/requesters', {
        params: { q: query, origin },
      }),
    );
  }

  /** A ticket's record, with its conversation, its attachments and its history. */
  record(number: string): Promise<DetailOfTicket> {
    return firstValueFrom(this.http.get<DetailOfTicket>(`/api/tickets/${number}`));
  }

  // ------------------------------------------------------------------ the catalog

  /**
   * The category catalog.
   *
   * **Anyone who has signed in** sees it: the creation form needs it to be able to classify
   * (`docs/modules/tickets.md`, section 5). The backend returns retired ones to whoever maintains the
   * catalog, and here no distinction is made: the screen decides what to offer in each place.
   */
  categories(): Promise<{ categories: readonly Category[] }> {
    return firstValueFrom(
      this.http.get<{ categories: readonly Category[] }>('/api/tickets/categories'),
    );
  }

  createCategory(name: string, developmentOnly = false): Promise<{ category: Category }> {
    return firstValueFrom(
      this.http.post<{ category: Category }>('/api/tickets/categories', { name, developmentOnly }),
    );
  }

  /** Marks or unmarks a category as development. */
  changeCategoryDevelopment(id: number, developmentOnly: boolean): Promise<{ category: Category }> {
    return firstValueFrom(
      this.http.patch<{ category: Category }>(`/api/tickets/categories/${id}`, {
        name: '',
        developmentOnly,
      }),
    );
  }

  /** Renames a category. Support and the Administrator maintain it. */
  renameCategory(id: number, name: string): Promise<{ category: Category }> {
    return firstValueFrom(
      this.http.patch<{ category: Category }>(`/api/tickets/categories/${id}`, { name }),
    );
  }

  /**
   * Retires a category or puts it back.
   *
   * It goes through its own route and not the `PATCH`, like an account's status: **retiring is only
   * the Administrator's business** and mixing it with the name would let Support do it by accident
   * (`docs/modules/tickets.md`, decision 64).
   */
  changeStateOfCategory(id: number, active: boolean): Promise<{ category: Category }> {
    return firstValueFrom(
      this.http.post<{ category: Category }>(`/api/tickets/categories/${id}/state`, { active }),
    );
  }

  /** Creates a subcategory inside a category. Only the Administrator maintains it. */
  createSubcategory(categoryId: number, name: string): Promise<{ subcategory: Subcategory }> {
    return firstValueFrom(
      this.http.post<{ subcategory: Subcategory }>(
        `/api/tickets/categories/${categoryId}/subcategories`,
        { name },
      ),
    );
  }

  /** Renames a subcategory. Only the Administrator maintains it. */
  renameSubcategory(id: number, name: string): Promise<{ subcategory: Subcategory }> {
    return firstValueFrom(
      this.http.patch<{ subcategory: Subcategory }>(`/api/tickets/subcategories/${id}`, { name }),
    );
  }

  /**
   * Retires a subcategory or puts it back.
   *
   * **Retiring is deactivating it**: it stops being offered when creating a ticket, and tickets that have it
   * keep it. Like categories, it is only for the Administrator.
   */
  changeStateOfSubcategory(id: number, active: boolean): Promise<{ subcategory: Subcategory }> {
    return firstValueFrom(
      this.http.post<{ subcategory: Subcategory }>(`/api/tickets/subcategories/${id}/state`, {
        active,
      }),
    );
  }

  /** Tags that belong to one development category. */
  categoryTags(categoryId: number): Promise<{ tags: readonly Tag[] }> {
    return firstValueFrom(
      this.http.get<{ tags: readonly Tag[] }>('/api/tickets/tags', {
        params: { categoryId: String(categoryId) },
      }),
    );
  }

  /** Creates a tag of one development category. */
  createCategoryLabel(categoryId: number, tag: string): Promise<{ tag: Tag }> {
    return firstValueFrom(this.http.post<{ tag: Tag }>('/api/tickets/tags', { tag, categoryId }));
  }

  /**
   * Renames a tag **in every ticket that carries it**.
   *
   * That is what makes it maintainable: a tag lives in many tickets. The route uses its identifier.
   */
  renameLabel(id: number, tag: string): Promise<{ tag: Tag }> {
    return firstValueFrom(this.http.patch<{ tag: Tag }>(`/api/tickets/tags/${id}`, { tag }));
  }

  /**
   * Retires a tag **and removes it from its tickets**.
   *
   * Only the Administrator can retire it, as with retiring a category (decision 73).
   */
  removeLabel(id: number): Promise<{ status: string }> {
    return firstValueFrom(this.http.delete<{ status: string }>(`/api/tickets/tags/${id}`));
  }

  /**
   * Changes the main ticket's subject, description, **category or tags**.
   *
   * It is the same `PATCH` for the four things because it is the same ticket edit
   * (`docs/modules/tickets.md`, section 5): the record uses it for classification and the edit form
   * for the text.
   */
  edit(
    number: string,
    changes: {
      subject?: string;
      description?: string;
      categoryId?: number;
      subcategoryId?: number;
      tags?: readonly string[];
    },
  ): Promise<{ ticket: Ticket }> {
    return firstValueFrom(this.http.patch<{ ticket: Ticket }>(`/api/tickets/${number}`, changes));
  }

  /** Sets the assignee. */
  assign(number: string, assigneeId: number): Promise<{ ticket: Ticket }> {
    return firstValueFrom(
      this.http.post<{ ticket: Ticket }>(`/api/tickets/${number}/assign`, { assigneeId }),
    );
  }

  /**
   * Moves the status: `in_progress`, `waiting`, `resolved` or `closed`.
   *
   * **When closing, the comment is required** (decision 81): without it the backend answers **422**, and with
   * it **it remains as a conversation comment**, which is what is read to know why it was
   * closed. In the other statuses it is optional.
   *
   * **`escalated` and reopening do not go through here**: they have their own action (`escalar` and `reabrir`), because the
   * backend does not accept them as a status move.
   */
  moveState(number: string, change: ChangeOfState): Promise<{ ticket: Ticket }> {
    return firstValueFrom(
      this.http.post<{ ticket: Ticket }>(`/api/tickets/${number}/state`, change),
    );
  }

  /** Escalates to Development. The escalation reason is required. */
  escalate(number: string, escalationReason: string): Promise<{ ticket: Ticket }> {
    return firstValueFrom(
      this.http.post<{ ticket: Ticket }>(`/api/tickets/${number}/escalate`, { escalationReason }),
    );
  }

  /** Reopens a closed ticket. */
  reopen(number: string): Promise<{ ticket: Ticket }> {
    return firstValueFrom(this.http.post<{ ticket: Ticket }>(`/api/tickets/${number}/reopen`, {}));
  }

  /** Writes a comment. */
  comment(
    number: string,
    body: string,
    visibility: 'public' | 'private' = 'public',
  ): Promise<{ comment: Comment }> {
    return firstValueFrom(
      this.http.post<{ comment: Comment }>(`/api/tickets/${number}/comments`, { body, visibility }),
    );
  }

  /** Changes a comment's text: only its author. */
  editComment(
    number: string,
    id: number,
    body: string,
    visibility?: 'public' | 'private',
  ): Promise<{ comment: Comment }> {
    return firstValueFrom(
      this.http.patch<{ comment: Comment }>(`/api/tickets/${number}/comments/${id}`, {
        body,
        visibility,
      }),
    );
  }

  /** Deletes a comment: the text is emptied and the mark remains. */
  removeComment(number: string, id: number): Promise<unknown> {
    return firstValueFrom(this.http.delete(`/api/tickets/${number}/comments/${id}`));
  }

  /** Uploads an attachment, with the comment it belongs to if there is one. */
  attach(number: string, file: File, commentId?: number): Promise<{ attachment: Attachment }> {
    const data = new FormData();
    data.append('file', file, file.name);
    if (commentId) {
      data.append('commentId', String(commentId));
    }

    return firstValueFrom(
      this.http.post<{ attachment: Attachment }>(`/api/tickets/${number}/attachments`, data),
    );
  }

  /**
   * Fetches an attachment's file.
   *
   * **You cannot link to the attachment's address**: the download goes through the permission
   * check and needs the session header, and an `<a href>` does not carry it. So the file is
   * requested as data and the screen decides whether to show it or save it.
   */
  download(number: string, id: number): Promise<Blob> {
    return firstValueFrom(
      this.http.get(`/api/tickets/${number}/attachments/${id}`, { responseType: 'blob' }),
    );
  }

  /** The user stories of a Development ticket and whether the actor may create another. */
  stories(number: string): Promise<{ stories: UserStory[]; canCreate: boolean }> {
    return firstValueFrom(
      this.http.get<{ stories: UserStory[]; canCreate: boolean }>(`/api/tickets/${number}/stories`),
    );
  }

  createStory(number: string, input: StoryInput): Promise<{ story: UserStory }> {
    return firstValueFrom(
      this.http.post<{ story: UserStory }>(`/api/tickets/${number}/stories`, input),
    );
  }

  editStory(
    number: string,
    id: number,
    input: StoryInput,
  ): Promise<{ story: UserStory }> {
    return firstValueFrom(
      this.http.patch<{ story: UserStory }>(`/api/tickets/${number}/stories/${id}`, input),
    );
  }

  setStoryDone(number: string, id: number, done: boolean): Promise<{ story: UserStory }> {
    return firstValueFrom(
      this.http.post<{ story: UserStory }>(`/api/tickets/${number}/stories/${id}/done`, { done }),
    );
  }

  deleteStory(number: string, id: number): Promise<unknown> {
    return firstValueFrom(this.http.delete(`/api/tickets/${number}/stories/${id}`));
  }

  /** The unsigned PDF preview of the story's current content. */
  storyPDF(number: string, id: number): Promise<Blob> {
    return firstValueFrom(
      this.http.get(`/api/tickets/${number}/stories/${id}/pdf`, { responseType: 'blob' }),
    );
  }

  /** Signs the story PDF with the PKCS#12 certificate and its password. */
  signStory(
    number: string,
    id: number,
    file: File,
    password: string,
  ): Promise<{ story: UserStory }> {
    const data = new FormData();
    data.append('file', file, file.name);
    data.append('password', password);
    return firstValueFrom(
      this.http.post<{ story: UserStory }>(`/api/tickets/${number}/stories/${id}/sign`, data),
    );
  }

  revokeStorySignatures(
    number: string,
    id: number,
    comment: string,
  ): Promise<{ story: UserStory }> {
    return firstValueFrom(
      this.http.post<{ story: UserStory }>(
        `/api/tickets/${number}/stories/${id}/signatures/revoke`,
        { comment },
      ),
    );
  }

  /** The cumulative signed PDF of one signature. */
  storySignatureFile(number: string, id: number, signatureId: number): Promise<Blob> {
    return firstValueFrom(
      this.http.get(`/api/tickets/${number}/stories/${id}/signatures/${signatureId}/file`, {
        responseType: 'blob',
      }),
    );
  }
}
