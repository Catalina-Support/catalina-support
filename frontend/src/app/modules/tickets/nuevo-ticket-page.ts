import { Component, OnInit, computed, inject, signal, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';

import { TranslationService } from '../../core/i18n/translation.service';
import { SessionService } from '../../core/services/session.service';
import { Aviso, type MensajeDePantalla } from '../../shared/components/aviso';
import { Boton } from '../../shared/components/boton';
import { Campo } from '../../shared/components/campo';
import {
  EditorConAdjuntos,
  type TextosDelEditorConAdjuntos,
} from '../../shared/components/editor-con-adjuntos';
import { Selector, type OpcionSelector } from '../../shared/components/selector';
import { Icono } from '../../shared/components/icono';
import { Tarjeta } from '../../shared/components/tarjeta';
import { Toast, ToastService } from '../../shared/components/toast';
import { claveDelError } from '../../shared/errores';
import { interpolar, opcionesDeCategoria, opcionesDeSubcategoria } from './etiquetas';
import { TicketsService, type Categoria, type Prioridad, type Subcategoria, type TicketType } from './tickets.service';
import { SystemsService, type Sistema } from '../../shared/services/systems.service';

/**
 * El alta de un ticket: **asunto, categoría y descripción, con los adjuntos dentro**.
 *
 * Es una pantalla y no un diálogo, al revés que el alta de una cuenta: aquí se escribe un texto largo
 * y se adjuntan archivos, y eso necesita sitio (`docs/interfaz-y-experiencia.md`, sección 3.7).
 *
 * **Soporte puede crear el ticket en nombre de otra persona** —es el caso de quien llama por
 * teléfono— y por eso su formulario lleva un campo con **el correo del solicitante**: el correo es el
 * identificador de las personas en este producto, y es lo que tiene a mano
 * (`docs/modules/tickets.md`, sección 5).
 *
 * **El alta estrena la clasificación** (sección 2.3.2): la **categoría es obligatoria** —no hay ticket
 * sin clasificar, y si el catálogo no tiene ninguna activa no se puede crear y se dice—. **Etiquetas no
 * se piden** (decisión 82): son de Soporte y Desarrollo, que las ponen en la ficha del ticket; quien
 * abre el ticket elige su categoría y ya.
 *
 * **El alta tiene un paso más que un comentario** (sección 2.3): el número no existe hasta que el
 * ticket se crea, y el adjunto cuelga de un ticket, así que primero se crea el ticket con su
 * descripción, después se suben sus archivos y después **se guarda la descripción otra vez** con las
 * referencias definitivas. La pantalla no lo enseña: la persona ve un solo botón de crear.
 *
 * Si algún archivo no sube, el ticket ya está creado y se dice: es la salida honrada, en vez de dejar
 * creyendo que no se creó nada.
 */
@Component({
  selector: 'app-nuevo-ticket-page',
  imports: [RouterLink, Aviso, Boton, Campo, EditorConAdjuntos, Selector, Tarjeta, Icono, Toast],
  templateUrl: './nuevo-ticket-page.html',
})
export class NuevoTicketPage implements OnInit {
  private readonly tickets = inject(TicketsService);
  private readonly systems = inject(SystemsService);
  private readonly textos = inject(TranslationService);
  private readonly sesion = inject(SessionService);
  private readonly router = inject(Router);

  protected readonly tipos = signal<readonly TicketType[]>([]);
  protected readonly tipoElegido = signal<'incidente' | 'desarrollo'>('incidente');
  protected readonly asunto = signal('');
  protected readonly descripcion = signal('');
  protected readonly solicitante = signal('');
  protected readonly solicitanteNombre = signal('');
  protected readonly solicitanteApellidos = signal('');
  protected readonly prioridad = signal<Prioridad>('medium');

  /** El catálogo, la categoría elegida y la subcategoría cuando la categoría la pide. */
  protected readonly categorias = signal<readonly Categoria[]>([]);
  protected readonly categoriaElegida = signal('');
  protected readonly subcategoriaElegida = signal('');
  protected readonly cargandoCategorias = signal(true);

  protected readonly sistemas = signal<readonly Sistema[]>([]);
  protected readonly sistemaElegido = signal('');
  protected readonly cargandoSistemas = signal(true);

  /** El editor de la descripción, que es quien tiene el texto y sus archivos. */
  private readonly elDeLaDescripcion = viewChild<EditorConAdjuntos>('elDeLaDescripcion');

  protected readonly trabajando = signal(false);
  protected readonly mensaje = signal<MensajeDePantalla | null>(null);
  protected readonly toast = signal<MensajeDePantalla | null>(null);
  private readonly avisos = inject(ToastService);

  /** El número del ticket recién creado, cuando los adjuntos no han subido todos. */
  protected readonly creado = signal('');

  /** Sólo Soporte crea un ticket para otra persona. */
  protected readonly puedeElegirSolicitante = computed(
    () => this.sesion.usuario()?.role === 'soporte',
  );

  /** Las categorías que se ofrecen: **sólo las activas** —las retiradas no se ofrecen al crear—. */
  protected readonly categoriasActivas = computed(() =>
    this.categorias().filter((categoria) => categoria.active),
  );

  /** La categoría elegida, si sigue en el catálogo. */
  private readonly categoriaSeleccionada = computed(() =>
    this.categoriasActivas().find((categoria) => String(categoria.id) === this.categoriaElegida()),
  );

  /** Las subcategorías activas de la categoría elegida: si hay alguna, elegir una es obligatorio. */
  protected readonly subcategoriasDisponibles = computed<readonly Subcategoria[]>(() =>
    (this.categoriaSeleccionada()?.subcategories ?? []).filter(
      (subcategoria) => subcategoria.active,
    ),
  );

  protected readonly subcategoriaObligatoria = computed(
    () => this.subcategoriasDisponibles().length > 0,
  );

  /** Si se puede crear un ticket: **sin ninguna categoría activa, no** (decisión 65). */
  protected readonly esDesarrollo = computed(() => this.tipoElegido() === 'desarrollo');

  protected readonly sistemasActivos = computed(() =>
    this.sistemas().filter((sistema) => sistema.active !== false),
  );

  protected readonly puedeCrearTicket = computed(() =>
    this.esDesarrollo() ? this.sistemasActivos().length > 0 : this.categoriasActivas().length > 0,
  );

  ngOnInit(): void {
    void this.cargarCategorias();
    void this.cargarSistemas();
    void this.cargarTipos();
  }

  /** Los tipos que este papel puede crear. Soporte sólo Incidente; Desarrollo sólo Desarrollo. */
  protected readonly tiposDisponibles = computed(() => {
    const rol = this.sesion.usuario()?.role;
    return this.tipos().filter((tipo) => {
      if (rol === 'soporte') return tipo.code === 'incidente';
      if (rol === 'desarrollo') return tipo.code === 'desarrollo';
      return true;
    });
  });

  protected readonly puedeElegirTipo = computed(() => this.tiposDisponibles().length > 1);

  protected opcionesDeTipo(): readonly OpcionSelector[] {
    return this.tiposDisponibles().map((tipo) => ({
      valor: tipo.code,
      etiqueta: tipo.code === 'incidente' ? this.t().tickets.tipoIncidente : this.t().tickets.tipoDesarrollo,
      grupo: this.t().tickets.tipoSolicitud,
    }));
  }

  protected elegirTipo(valor: string): void {
    this.tipoElegido.set(valor === 'desarrollo' ? 'desarrollo' : 'incidente');
    this.mensaje.set(null);
  }

  protected opcionesDeSistema(): readonly OpcionSelector[] {
    const textos = this.t();
    return [
      { valor: '', etiqueta: textos.tickets.elegirSistema, grupo: textos.tickets.sistema, deshabilitado: true },
      ...this.sistemasActivos().map((sistema) => ({
        valor: String(sistema.id),
        etiqueta: sistema.name,
        grupo: textos.tickets.sistema,
      })),
    ];
  }

  protected t() {
    return this.textos.textos();
  }

  /** Los textos del editor, que viven en el diccionario como todos. */
  protected textosDelEditor(): TextosDelEditorConAdjuntos {
    const textos = this.t();

    return {
      barra: textos.editor.barra,
      negrita: textos.editor.negrita,
      cursiva: textos.editor.cursiva,
      subrayado: textos.editor.subrayado,
      tachado: textos.editor.tachado,
      listaVinietas: textos.editor.listaVinietas,
      listaNumerada: textos.editor.listaNumerada,
      enlace: textos.editor.enlace,
      adjuntar: textos.editor.adjuntar,
      etiquetar: textos.tickets.etiquetar,
      etiquetarA: textos.tickets.etiquetarA,
      sinPersonas: textos.tickets.sinPersonas,
      direccion: textos.editor.direccion,
      direccionPoner: textos.editor.direccionPoner,
      direccionCancelar: textos.editor.direccionCancelar,
      direccionInvalida: textos.editor.direccionInvalida,
      avisoDeRechazo: textos.tickets.archivoRechazado,
      adjuntoNoSubio: textos.tickets.adjuntoNoSubio,
    };
  }

  /**
   * Las opciones del selector de categoría.
   *
   * La primera **no se puede elegir** y está vacía: así el selector arranca diciendo «Elige una
   * categoría» y la obligación se ve, en vez de venir una puesta que nadie ha decidido.
   */
  protected opcionesDeCategoria(): readonly OpcionSelector[] {
    const textos = this.t();

    return opcionesDeCategoria(textos, this.categoriasActivas(), {
      valor: '',
      etiqueta: textos.tickets.elegirCategoria,
      grupo: textos.tickets.categoria,
      deshabilitado: true,
    });
  }

  /** Las opciones de la subcategoría: la primera no se puede elegir y arranca vacía. */
  protected opcionesDeSubcategoria(): readonly OpcionSelector[] {
    const textos = this.t();

    return opcionesDeSubcategoria(textos, this.subcategoriasDisponibles(), {
      valor: '',
      etiqueta: textos.tickets.elegirSubcategoria,
      grupo: textos.tickets.subcategoria,
      deshabilitado: true,
    });
  }

  /** Al cambiar de categoría se limpia la subcategoría: la de antes puede no existir en la nueva. */
  protected elegirCategoria(valor: string): void {
    this.categoriaElegida.set(valor);
    this.subcategoriaElegida.set('');
  }

  protected opcionesDePrioridad(): readonly OpcionSelector[] {
    const p = this.t().tickets;
    return [
      { valor: 'low', etiqueta: p.prioridadBaja, grupo: p.prioridad },
      { valor: 'medium', etiqueta: p.prioridadMedia, grupo: p.prioridad },
      { valor: 'high', etiqueta: p.prioridadAlta, grupo: p.prioridad },
      { valor: 'critical', etiqueta: p.prioridadCritica, grupo: p.prioridad },
    ];
  }

  // ------------------------------------------------------------------ el alta

  /**
   * Da de alta el ticket, con lo que lleva dentro la descripción.
   *
   * Los tres pasos, en el orden que obliga el destino de los archivos: crear, subir y **volver a
   * guardar la descripción** para que quede con sus referencias definitivas
   * (`docs/modules/tickets.md`, sección 2.3).
   */
  protected async crear(): Promise<void> {
    const asunto = this.asunto().trim();
    const categoria = Number(this.categoriaElegida());
    const subcategoria = Number(this.subcategoriaElegida());
    const editor = this.elDeLaDescripcion();
    const descripcion = editor?.html() ?? '';
    const archivos = editor?.archivos() ?? [];

    if (!asunto || (!editor?.textoPlano() && !archivos.length)) {
      this.mensaje.set({ forma: 'error', texto: this.t().tickets.obligatorios });
      return;
    }

    const sistema = Number(this.sistemaElegido());
    if (this.esDesarrollo()) {
      if (!sistema) {
        this.mensaje.set({ forma: 'error', texto: this.textos.error('tickets.system.required') });
        return;
      }
    } else {
      // **La categoría es obligatoria** y el backend también la exige.
      if (!categoria) {
        this.mensaje.set({
          forma: 'error',
          texto: this.puedeCrearTicket()
            ? this.textos.error('tickets.category.required')
            : this.t().tickets.sinCategoriasActivas,
        });
        return;
      }
    }

    if (!this.esDesarrollo() && this.subcategoriaObligatoria() && !subcategoria) {
      this.mensaje.set({ forma: 'error', texto: this.textos.error('tickets.subcategory.required') });
      return;
    }

    this.trabajando.set(true);
    this.mensaje.set(null);

    const tipo = this.tiposDisponibles().find((t) => t.code === this.tipoElegido()) ?? this.tiposDisponibles()[0];
    try {
      const respuesta = await this.tickets.crear({
        requestType: tipo?.code,
        subject: asunto,
        description: descripcion,
        priority: this.prioridad(),
        ...(this.esDesarrollo() ? { systemId: sistema } : { categoryId: categoria }),
        ...(!this.esDesarrollo() && subcategoria ? { subcategoryId: subcategoria } : {}),
        requesterEmail: this.puedeElegirSolicitante() ? this.solicitante().trim() : undefined,
        requesterName: this.puedeElegirSolicitante() ? this.solicitanteNombre().trim() : undefined,
        requesterLastName: this.puedeElegirSolicitante()
          ? this.solicitanteApellidos().trim()
          : undefined,
      });

      const numero = respuesta.ticket.number;
      if (respuesta.requesterCreated) {
        this.tickets.avisarCuentaCreada({
          created: true,
          notified: Boolean(respuesta.requesterNotified),
          origin: respuesta.requesterOrigin ?? '',
        });
      }
      const fallidos = await this.subirAdjuntos(numero, archivos);

      // Si algún adjunto no subió, se queda en la pantalla diciéndolo: el ticket ya existe, y quien lo
      // creó tiene que enterarse antes de irse.
      if (fallidos.length) {
        this.creado.set(numero);
        this.avisos.mostrar({
          forma: 'atencion',
          texto: `${interpolar(this.t().tickets.creadoConAdjuntos, { numero })} ${fallidos.join(', ')}`,
        });
        return;
      }

      if (respuesta.warning) {
        this.creado.set(numero);
        this.toast.set({ forma: 'atencion', texto: this.t().tickets.prioridadAvisoFallido });
        return;
      }

      // **No hay que volver a guardar la descripción**, y es la gracia de que el texto referencie los
      // adjuntos por su nombre: el ticket se creó con las referencias ya puestas, y el adjunto que se
      // acaba de subir se encuentra por ese nombre. Antes de esto la descripción se guardaba dos veces
      // y el segundo guardado no cambiaba nada.
      // Y si todo fue bien, se va al ticket: es lo que quiere ver quien acaba de crearlo.
      await this.router.navigate(['/tickets', numero]);
    } catch (error) {
      this.avisos.mostrar({ forma: 'error', texto: this.textos.error(claveDelError(error)) });
    } finally {
      this.trabajando.set(false);
    }
  }

  private async cargarTipos(): Promise<void> {
    try {
      const respuesta = await this.tickets.tipos();
      this.tipos.set(respuesta.types);
      const disponibles = this.tiposDisponibles();
      const preferido = disponibles.find((tipo) => tipo.isDefault) ?? disponibles[0];
      if (preferido) this.tipoElegido.set(preferido.code);
    } catch {
      // El backend decide el tipo por defecto si no se puede cargar la lista.
    }
  }

  private async cargarSistemas(): Promise<void> {
    const rol = this.sesion.usuario()?.role;
    if (rol !== 'desarrollo' && rol !== 'administrador') {
      this.cargandoSistemas.set(false);
      return;
    }
    try {
      this.sistemas.set((await this.systems.sistemas()).systems);
    } catch {
      this.sistemas.set([]);
    } finally {
      this.cargandoSistemas.set(false);
    }
  }

  /** Trae el catálogo. Sin él no se puede clasificar, y se dice en vez de dejar crear a ciegas. */
  private async cargarCategorias(): Promise<void> {
    try {
      this.categorias.set((await this.tickets.categorias()).categories);
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textos.error(claveDelError(error)) });
    } finally {
      this.cargandoCategorias.set(false);
    }
  }

  /** Sube los adjuntos y devuelve los nombres de los que no han subido. */
  private async subirAdjuntos(numero: string, archivos: readonly File[]): Promise<string[]> {
    const fallidos: string[] = [];

    for (const archivo of archivos) {
      try {
        await this.tickets.adjuntar(numero, archivo);
      } catch {
        fallidos.push(archivo.name);
      }
    }

    return fallidos;
  }
}
