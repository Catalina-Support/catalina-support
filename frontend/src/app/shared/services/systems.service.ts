import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';

export interface Sistema {
  readonly id: number;
  readonly name: string;
  readonly active?: boolean;
  readonly tickets?: number;
  readonly tags?: number;
}

export interface EtiquetaDeSistema {
  readonly id: number;
  readonly name: string;
  readonly tickets?: number;
}

@Injectable({ providedIn: 'root' })
export class SystemsService {
  private readonly http = inject(HttpClient);

  sistemas(): Promise<{ systems: readonly Sistema[] }> {
    return firstValueFrom(this.http.get<{ systems: readonly Sistema[] }>('/api/systems'));
  }

  crearSistema(name: string): Promise<Sistema> {
    return firstValueFrom(this.http.post<Sistema>('/api/systems', { name }));
  }

  actualizarSistema(id: number, name: string, active: boolean): Promise<Sistema> {
    return firstValueFrom(this.http.patch<Sistema>(`/api/systems/${id}`, { name, active }));
  }

  etiquetasDeSistema(id: number): Promise<{ tags: readonly EtiquetaDeSistema[] }> {
    return firstValueFrom(
      this.http.get<{ tags: readonly EtiquetaDeSistema[] }>(`/api/systems/${id}/tags`),
    );
  }

  crearEtiquetaDeSistema(id: number, name: string): Promise<EtiquetaDeSistema> {
    return firstValueFrom(
      this.http.post<EtiquetaDeSistema>(`/api/systems/${id}/tags`, { name }),
    );
  }

  renombrarEtiquetaDeSistema(tagId: number, name: string): Promise<void> {
    return firstValueFrom(this.http.patch<void>(`/api/systems/tags/${tagId}`, { name }));
  }

  borrarEtiquetaDeSistema(tagId: number): Promise<void> {
    return firstValueFrom(this.http.delete<void>(`/api/systems/tags/${tagId}`));
  }
}
