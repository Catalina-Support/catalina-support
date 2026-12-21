import { HttpClient, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';

export type Priority = 'low' | 'medium' | 'high' | 'critical';
export type Scope = '' | 'development' | 'internal';

export interface KanbanPerson {
  readonly id: number;
  readonly name: string;
  readonly lastName: string;
}

export interface KanbanWatcher extends KanbanPerson {
  readonly email: string;
  readonly role: string;
}

export interface KanbanTag {
  readonly tag: string;
  readonly tickets: number;
}

export interface KanbanCapabilities {
  readonly assign: boolean;
  readonly priority: boolean;
  readonly tags: boolean;
  readonly observers: boolean;
}

export interface KanbanQuickActions {
  readonly card: KanbanCard;
  readonly capabilities: KanbanCapabilities;
  readonly assignees: readonly KanbanPerson[];
  readonly observers: readonly KanbanWatcher[];
  readonly people: readonly KanbanWatcher[];
  readonly tags: readonly KanbanTag[];
}

export interface KanbanSla {
  readonly totalSeconds: number;
  readonly remainingSeconds: number;
  readonly notice1Seconds: number;
  readonly notice2Seconds: number;
  readonly notice1Sent: boolean;
  readonly notice2Sent: boolean;
  readonly paused: boolean;
  readonly finalized: boolean;
  readonly pausedReason: string;
}

export interface KanbanMove {
  readonly to: string;
  readonly requiresComment: boolean;
  readonly resolutions: readonly string[];
  readonly reopen: boolean;
}

export interface KanbanCard {
  readonly number: string;
  readonly internal: boolean;
  readonly requestType: 'incident' | 'development';
  readonly subject: string;
  readonly state: string;
  readonly priority: Priority;
  readonly assignee?: KanbanPerson;
  readonly tags: readonly string[];
  readonly parent?: string;
  readonly sla?: KanbanSla;
  readonly updatedAt: string;
  readonly moves: readonly KanbanMove[];
  readonly storyProgress?: { readonly done: number; readonly total: number };
}

export interface KanbanColumn {
  readonly key: string;
  readonly states: readonly string[];
  readonly total: number;
  readonly cards: readonly KanbanCard[];
}

export interface KanbanBoard {
  readonly columns: readonly KanbanColumn[];
  readonly limit: number;
  readonly generatedAt: string;
}

export interface KanbanFilters {
  readonly type: Scope;
  readonly mine: boolean;
  readonly priority: '' | Priority;
  readonly q: string;
}

export const FILTERS_EMPTY: KanbanFilters = {
  type: '',
  mine: false,
  priority: '',
  q: '',
};

export interface ClosedPageOfKanban {
  readonly cards: readonly KanbanCard[];
  readonly total: number;
  readonly offset: number;
  readonly limit: number;
  readonly hasMore: boolean;
}

export interface MoveOfKanban {
  readonly to: string;
  readonly comment: string;
  readonly resolution: string;
  readonly reopen: boolean;
}

/**
 * The only service of the Kanban module. Every call goes to `/api/kanban/**`; opening a ticket is a
 * route navigation, not a cross-module API call.
 */
@Injectable({ providedIn: 'root' })
export class KanbanService {
  private readonly http = inject(HttpClient);

  board(filters: KanbanFilters): Promise<KanbanBoard> {
    let params = new HttpParams();
    if (filters.type) params = params.set('type', filters.type);
    if (filters.mine) params = params.set('mine', '1');
    if (filters.priority) params = params.set('priority', filters.priority);
    if (filters.q.trim()) params = params.set('q', filters.q.trim());

    return firstValueFrom(this.http.get<KanbanBoard>('/api/kanban/board', { params }));
  }

  closed(filters: KanbanFilters, offset: number, limit = 25): Promise<ClosedPageOfKanban> {
    let params = new HttpParams().set('offset', String(offset)).set('limit', String(limit));
    if (filters.type) params = params.set('type', filters.type);
    if (filters.mine) params = params.set('mine', '1');
    if (filters.priority) params = params.set('priority', filters.priority);
    if (filters.q.trim()) params = params.set('q', filters.q.trim());

    return firstValueFrom(this.http.get<ClosedPageOfKanban>('/api/kanban/closed', { params }));
  }

  async assignees(): Promise<readonly KanbanPerson[]> {
    const response = await firstValueFrom(
      this.http.get<{ assignees: readonly KanbanPerson[] }>('/api/kanban/assignees'),
    );
    return response.assignees;
  }

  async move(number: string, move: MoveOfKanban): Promise<KanbanCard> {
    const response = await firstValueFrom(
      this.http.post<{ card: KanbanCard }>(`/api/kanban/${number}/move`, move),
    );
    return response.card;
  }

  async assign(number: string, assigneeId: number): Promise<KanbanCard> {
    const response = await firstValueFrom(
      this.http.post<{ card: KanbanCard }>(`/api/kanban/${number}/assign`, { assigneeId }),
    );
    return response.card;
  }

  quickActions(number: string): Promise<KanbanQuickActions> {
    return firstValueFrom(this.http.get<KanbanQuickActions>(`/api/kanban/${number}/actions`));
  }

  async changePriority(
    number: string,
    priority: Priority,
  ): Promise<{ card: KanbanCard; warning?: string }> {
    return firstValueFrom(
      this.http.patch<{ card: KanbanCard; warning?: string }>(
        `/api/kanban/${number}/priority`,
        { priority },
      ),
    );
  }

  async saveTags(number: string, tags: readonly string[]): Promise<KanbanCard> {
    const response = await firstValueFrom(
      this.http.patch<{ card: KanbanCard }>(`/api/kanban/${number}/tags`, { tags }),
    );
    return response.card;
  }

  async addObserver(number: string, accountId: number): Promise<void> {
    await firstValueFrom(
      this.http.post<{ status: string }>(`/api/kanban/${number}/observers`, { accountId }),
    );
  }

  async removeObserver(number: string, accountId: number): Promise<void> {
    await firstValueFrom(
      this.http.delete<{ status: string }>(`/api/kanban/${number}/observers/${accountId}`),
    );
  }

  async reopen(number: string): Promise<KanbanCard> {
    const response = await firstValueFrom(
      this.http.post<{ card: KanbanCard }>(`/api/kanban/${number}/reopen`, {}),
    );
    return response.card;
  }
}
