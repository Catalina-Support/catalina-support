import { Component, OnInit, inject, signal } from '@angular/core';

import { TranslationService } from '../../core/i18n/translation.service';
import { Aviso } from '../../shared/components/aviso';
import { Boton } from '../../shared/components/boton';
import { Campo } from '../../shared/components/campo';
import { Tarjeta } from '../../shared/components/tarjeta';
import { claveDelError } from '../../shared/errores';
import { SystemsService, type EtiquetaDeSistema, type Sistema } from '../../shared/services/systems.service';

@Component({
  selector: 'app-systems-page',
  imports: [Aviso, Boton, Campo, Tarjeta],
  templateUrl: './systems-page.html',
})
export class SystemsPage implements OnInit {
  private readonly systems = inject(SystemsService);
  private readonly textos = inject(TranslationService);

  protected readonly sistemas = signal<readonly Sistema[]>([]);
  protected readonly seleccionado = signal<number | null>(null);
  protected readonly etiquetas = signal<readonly EtiquetaDeSistema[]>([]);
  protected readonly cargando = signal(true);
  protected readonly trabajando = signal(false);
  protected readonly nuevoSistema = signal('');
  protected readonly nuevoTag = signal('');
  protected readonly renombrando = signal<number | null>(null);
  protected readonly nombreEditado = signal('');
  protected readonly tagRenombrando = signal<number | null>(null);
  protected readonly nombreTagEditado = signal('');
  protected readonly mensaje = signal<{ forma: 'error' | 'exito' | 'atencion'; texto: string } | null>(null);

  ngOnInit(): void {
    void this.cargar();
  }

  protected t() {
    return this.textos.textos();
  }

  protected async cargar(): Promise<void> {
    this.cargando.set(true);
    try {
      const { systems } = await this.systems.sistemas();
      this.sistemas.set(systems);
      if (this.seleccionado() === null && systems.length) this.seleccionar(systems[0].id);
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textos.error(claveDelError(error)) });
    } finally {
      this.cargando.set(false);
    }
  }

  protected seleccionar(id: number): void {
    this.seleccionado.set(id);
    void this.cargarEtiquetas();
  }

  protected alternarSistema(id: number): void {
    if (this.seleccionado() === id) {
      this.seleccionado.set(null);
      this.etiquetas.set([]);
      return;
    }
    this.seleccionar(id);
  }

  private async cargarEtiquetas(): Promise<void> {
    const id = this.seleccionado();
    if (id === null) return;
    try {
      this.etiquetas.set((await this.systems.etiquetasDeSistema(id)).tags);
    } catch {
      this.etiquetas.set([]);
    }
  }

  protected async crearSistema(): Promise<void> {
    const nombre = this.nuevoSistema().trim();
    if (!nombre || this.trabajando()) return;
    this.trabajando.set(true);
    try {
      await this.systems.crearSistema(nombre);
      this.nuevoSistema.set('');
      await this.cargar();
      this.mensaje.set({ forma: 'exito', texto: this.t().tickets.sistemaCreado });
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textos.error(claveDelError(error)) });
    } finally {
      this.trabajando.set(false);
    }
  }

  protected empezarRenombrado(sistema: Sistema): void {
    this.renombrando.set(sistema.id);
    this.nombreEditado.set(sistema.name);
  }

  protected cancelarRenombrado(): void {
    this.renombrando.set(null);
    this.nombreEditado.set('');
  }

  protected async guardarRenombrado(sistema: Sistema): Promise<void> {
    const nombre = this.nombreEditado().trim();
    if (!nombre || this.trabajando()) return;
    this.trabajando.set(true);
    try {
      await this.systems.actualizarSistema(sistema.id, nombre, sistema.active !== false);
      this.cancelarRenombrado();
      await this.cargar();
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textos.error(claveDelError(error)) });
    } finally {
      this.trabajando.set(false);
    }
  }

  protected empezarRenombradoDeTag(tag: EtiquetaDeSistema): void {
    this.tagRenombrando.set(tag.id);
    this.nombreTagEditado.set(tag.name);
  }

  protected cancelarRenombradoDeTag(): void {
    this.tagRenombrando.set(null);
    this.nombreTagEditado.set('');
  }

  protected async guardarRenombradoDeTag(tag: EtiquetaDeSistema): Promise<void> {
    const nombre = this.nombreTagEditado().trim();
    if (!nombre || this.trabajando()) return;
    this.trabajando.set(true);
    try {
      await this.systems.renombrarEtiquetaDeSistema(tag.id, nombre);
      this.cancelarRenombradoDeTag();
      await this.cargarEtiquetas();
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textos.error(claveDelError(error)) });
    } finally {
      this.trabajando.set(false);
    }
  }

  protected async alternar(sistema: Sistema): Promise<void> {
    if (this.trabajando()) return;
    this.trabajando.set(true);
    try {
      await this.systems.actualizarSistema(sistema.id, sistema.name, sistema.active === false);
      await this.cargar();
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textos.error(claveDelError(error)) });
    } finally {
      this.trabajando.set(false);
    }
  }

  protected async crearTag(): Promise<void> {
    const id = this.seleccionado();
    const nombre = this.nuevoTag().trim();
    if (id === null || !nombre || this.trabajando()) return;
    this.trabajando.set(true);
    try {
      await this.systems.crearEtiquetaDeSistema(id, nombre);
      this.nuevoTag.set('');
      await this.cargarEtiquetas();
      await this.cargar();
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textos.error(claveDelError(error)) });
    } finally {
      this.trabajando.set(false);
    }
  }

  protected async borrarTag(tag: EtiquetaDeSistema): Promise<void> {
    if (this.trabajando()) return;
    this.trabajando.set(true);
    try {
      await this.systems.borrarEtiquetaDeSistema(tag.id);
      await this.cargarEtiquetas();
      await this.cargar();
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textos.error(claveDelError(error)) });
    } finally {
      this.trabajando.set(false);
    }
  }
}
