import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';

export interface System {
  readonly id: number;
  readonly name: string;
  readonly active?: boolean;
  readonly categoryId?: number;
  readonly categoryName?: string;
  readonly tickets?: number;
  readonly tags?: number;
}

export interface SystemTag {
  readonly id: number;
  readonly name: string;
  readonly tickets?: number;
}

@Injectable({ providedIn: 'root' })
export class SystemsService {
  private readonly http = inject(HttpClient);

  systemList(): Promise<{ systems: readonly System[] }> {
    return firstValueFrom(this.http.get<{ systems: readonly System[] }>('/api/systems'));
  }

  createSystem(name: string): Promise<System> {
    return firstValueFrom(this.http.post<System>('/api/systems', { name }));
  }

  updateSystem(id: number, name: string, active: boolean): Promise<System> {
    return firstValueFrom(this.http.patch<System>(`/api/systems/${id}`, { name, active }));
  }

  labelsGlobalDevelopment(): Promise<{ tags: readonly SystemTag[] }> {
    return firstValueFrom(
      this.http.get<{ tags: readonly SystemTag[] }>('/api/systems/global-tags'),
    );
  }

  createLabelGlobalDevelopment(name: string): Promise<SystemTag> {
    return firstValueFrom(this.http.post<SystemTag>('/api/systems/global-tags', { name }));
  }

  renameLabelGlobalDevelopment(tagId: number, name: string): Promise<void> {
    return firstValueFrom(this.http.patch<void>(`/api/systems/global-tags/${tagId}`, { name }));
  }

  removeLabelGlobalDevelopment(tagId: number): Promise<void> {
    return firstValueFrom(this.http.delete<void>(`/api/systems/global-tags/${tagId}`));
  }

  labelsOfSystem(id: number): Promise<{ tags: readonly SystemTag[] }> {
    return firstValueFrom(this.http.get<{ tags: readonly SystemTag[] }>(`/api/systems/${id}/tags`));
  }

  createLabelOfSystem(id: number, name: string): Promise<SystemTag> {
    return firstValueFrom(this.http.post<SystemTag>(`/api/systems/${id}/tags`, { name }));
  }

  renameLabelOfSystem(tagId: number, name: string): Promise<void> {
    return firstValueFrom(this.http.patch<void>(`/api/systems/tags/${tagId}`, { name }));
  }

  removeLabelOfSystem(tagId: number): Promise<void> {
    return firstValueFrom(this.http.delete<void>(`/api/systems/tags/${tagId}`));
  }
}
