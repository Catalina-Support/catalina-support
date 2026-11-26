import { Component, OnDestroy, OnInit, computed, inject, input, signal } from '@angular/core';
import { Router } from '@angular/router';

import { TranslationService } from '../../core/i18n/translation.service';
import { SessionService } from '../../core/services/session.service';
import { Area } from '../../shared/components/area';
import { Boton } from '../../shared/components/boton';
import { Dialogo } from '../../shared/components/dialogo';
import { Conmutador, type OpcionConmutador } from '../../shared/components/conmutador';
import { Estado } from '../../shared/components/estado';
import { Selector, type OpcionSelector } from '../../shared/components/selector';
import { claveDelError } from '../../shared/errores';
import { consultaDeAncho } from '../../shared/pantalla';
import { ToastService } from '../../shared/components/toast';
import { AccionesDelTicket } from './acciones-del-ticket';
import { etiquetaDeEstado } from './etiquetas';
import { TicketVista, type Responsables } from './ticket-vista';
import { TicketsService, type Categoria, type DetalleDeTicket, type TicketType } from './tickets.service';
import { SystemsService, type Sistema } from '../../shared/services/systems.service';

/** Las tres formas de mirar un detalle con interno. */
type FormaDeVer = 'principal' | 'losdos' | 'interno';

/**
 * El detalle de un ticket: **la pieza central**, y una sola pantalla para los cuatro papeles.
 *
 * Aquí vive **la vista doble** (`docs/interfaz-y-experiencia.md`, sección 5): cuando el ticket tiene
 * interno y quien mira puede verlo, aparece el conmutador —Principal · Los dos · Interno— y por
 * defecto se ven los dos, porque quien está ahí quiere las dos cosas. **En móvil y tableta vertical
 * «Los dos» no se ofrece**: no caben dos columnas y se cambia entre Principal e Interno. **Si no hay
 * interno no aparece nada**: no hay nada que comparar.
 *
 * El usuario **nunca ve el interno** —ni el conmutador, ni la columna—: lo que ve es su principal con
 * lo que Soporte le haya escrito (`docs/usuarios-y-permisos.md`, regla 1 de la sección 3).
 */
@Component({
  selector: 'app-ticket-page',
  imports: [AccionesDelTicket, Area, Boton, Conmutador, Dialogo, Estado, Selector, TicketVista],
  templateUrl: './ticket-page.html',
})
export class TicketPage implements OnInit, OnDestroy {
  /** El número que viene en la dirección: `ACME-2026-0042` o `INT-ACME-2026-0042`. */
  readonly numero = input.required<string>();

  private readonly tickets = inject(TicketsService);
  private readonly systems = inject(SystemsService);
  private readonly textos = inject(TranslationService);
  private readonly sesion = inject(SessionService);
  private readonly router = inject(Router);

  /** El principal, si lo hay: es el que se pide o el padre de un interno. */
  protected readonly principal = signal<DetalleDeTicket | null>(null);
  protected readonly interno = signal<DetalleDeTicket | null>(null);

  protected readonly cargando = signal(true);
  private readonly toast = inject(ToastService);
  protected readonly responsables = signal<Responsables>({ main: [], internal: [] });
  /** El catálogo de categorías, que la ficha necesita para poder cambiar la clasificación. */
  protected readonly categorias = signal<readonly Categoria[]>([]);
  protected readonly forma = signal<FormaDeVer>('principal');
  protected readonly copiado = signal(false);
  private ultimaFormaIndividual: Exclude<FormaDeVer, 'losdos'> | null = null;

  /** Las dos conversaciones caben como comparación desde 1152 px (decisión 8B). */
  private readonly consultaDeComparacion = consultaDeAncho(1152);
  protected readonly cabeLaComparacion = signal(this.consultaDeComparacion?.matches ?? true);
  private readonly alCambiarElAncho = (evento: MediaQueryListEvent): void => {
    this.cabeLaComparacion.set(evento.matches);
    if (!evento.matches && this.forma() === 'losdos') {
      this.forma.set(this.ultimaFormaIndividual ?? this.vistaDeEntrada());
    }
  };

  protected readonly esUsuario = computed(() => this.sesion.usuario()?.role === 'usuario');

  /** Desarrollo entra por el interno: es el ticket con el que trabaja. */
  protected readonly esDesarrollo = computed(() => this.sesion.usuario()?.role === 'desarrollo');
  protected readonly esAdministrador = this.sesion.esAdministrador;

  /** La reclasificación es una acción del Administrador. */
  protected readonly reclassifying = signal(false);
  protected readonly reclassifyOpen = signal(false);
  protected readonly reclassifyType = signal('');
  protected readonly reclassifyReason = signal('');
  protected readonly reclassifyTypes = signal<readonly TicketType[]>([]);
  protected readonly reclassifySystem = signal('');
  protected readonly reclassifyCategory = signal('');
  protected readonly sistemas = signal<readonly Sistema[]>([]);

  /** El principal no puede cerrarse mientras su interno no esté resuelto. */
  protected readonly cierreBloqueado = computed(() => {
    const interno = this.interno();
    return interno !== null && interno.ticket.state !== 'resuelto';
  });

  /** Si hay interno y quien mira puede verlo: sólo entonces existe la vista doble. */
  protected readonly hayInterno = computed(() => !this.esUsuario() && this.interno() !== null);

  /**
   * La vista con la que se abre el ticket.
   *
   * **Y si se ha pedido el interno, se enseña el interno** aunque seas Soporte: es lo que espera
   * cualquiera que pulse el enlace de un `INT-…` (decisión del responsable, 2026-09-27).
   */
  private vistaDeEntrada(): FormaDeVer {
    if (!this.hayInterno()) {
      return 'principal';
    }

    // Lo que se ha pedido manda: si la dirección era la de un `INT-…`, se enseña el interno.
    if (this.interno() !== null && this.principal() !== null && this.pedidoEraElInterno) {
      return 'interno';
    }

    return this.esDesarrollo() ? 'interno' : 'principal';
  }

  /** Si el número que se abrió era el del interno y no el del principal. */
  private pedidoEraElInterno = false;

  protected readonly opcionesDeVista = computed<readonly OpcionConmutador[]>(() => {
    const opciones: OpcionConmutador[] = [
      { valor: 'principal', etiqueta: this.t().tickets.vistaPrincipal },
    ];
    if (this.cabeLaComparacion()) {
      opciones.push({ valor: 'losdos', etiqueta: this.t().tickets.vistaDoble });
    }
    opciones.push({ valor: 'interno', etiqueta: this.t().tickets.vistaInterna });
    return opciones;
  });

  constructor() {
    this.consultaDeComparacion?.addEventListener('change', this.alCambiarElAncho);
  }

  ngOnDestroy(): void {
    this.consultaDeComparacion?.removeEventListener('change', this.alCambiarElAncho);
  }

  protected clasesDePagina(): string {
    const base = 'flex flex-col gap-6';
    return this.forma() === 'losdos'
      ? `${base} h-[calc(100dvh-4.5rem)] min-h-0 w-full max-w-none overflow-hidden`
      : `${base} mx-auto max-w-[88rem]`;
  }

  protected cambiarForma(valor: string): void {
    const forma = valor as FormaDeVer;
    if (forma !== 'losdos') {
      this.ultimaFormaIndividual = forma;
    }
    this.forma.set(forma);
  }

  /**
   * El ticket que se está mirando cuando **sólo se ve uno**, que es el que lleva el desplegable de
   * acciones en la fila de arriba (decisión 78).
   *
   * Con el conmutador en «Los dos» devuelve nulo a propósito: ahí no hay un solo ticket, y cada
   * columna lleva su propio desplegable en su cabecera, porque cada uno tiene su estado y desde un
   * control de arriba no se sabría a cuál se le cambia.
   */
  protected readonly detalleUnico = computed<DetalleDeTicket | null>(() => {
    switch (this.forma()) {
      case 'interno':
        return this.interno();
      case 'losdos':
        return null;
      default:
        return this.principal();
    }
  });

  ngOnInit(): void {
    this.mostrarAvisoDeCuentaCreada();
    void this.cargar();
  }

  /**
   * Recoge el aviso que dejó el alta cuando creó la cuenta del solicitante. Se muestra una sola vez,
   * al llegar al ticket, y no viaja en la URL.
   */
  private mostrarAvisoDeCuentaCreada(): void {
    const aviso = this.tickets.tomarAvisoDeCuentaCreada();
    if (!aviso) {
      return;
    }

    const textos = this.t().tickets;
    const texto =
      aviso.origin === 'ad'
        ? aviso.notified
          ? textos.cuentaCreadaAvisada
          : textos.cuentaCreadaSinAviso
        : textos.cuentaCreadaLocal;

    this.toast.mostrar({
      forma: aviso.notified || aviso.origin !== 'ad' ? 'exito' : 'atencion',
      texto,
    });
  }

  protected t() {
    return this.textos.textos();
  }

  /** El número que se enseña arriba: el que se ha pedido. */
  /**
   * **El número con el que trabaja quien mira** (decisión del responsable, 2026-09-29): Desarrollo entra
   * por el interno, así que el interno es su número; Soporte y el Administrador, por el principal. El
   * otro va al lado, como referencia y en apagado.
   */
  protected numeroDeArriba(): string {
    return this.numeroDeMiEquipo() ?? this.numeroDeReferencia() ?? this.numero();
  }

  /** El número del otro ticket, el que no es el de quien mira: la referencia. */
  protected numeroDeReferencia(): string | null {
    return this.esDesarrollo()
      ? (this.principal()?.ticket.number ?? null)
      : (this.interno()?.ticket.number ?? null);
  }

  /** El número del ticket del equipo de quien mira, si el ticket tiene los dos lados. */
  private numeroDeMiEquipo(): string | null {
    if (this.esDesarrollo()) {
      return this.interno()?.ticket.number ?? null;
    }

    return this.principal()?.ticket.number ?? null;
  }

  protected estadoDeArriba(): { estado: string; texto: string } | null {
    // **El chip es el del ticket cuyo número se enseña**, no siempre el del principal. Con Desarrollo
    // en el interno, la cabecera lleva el `INT-…` y su estado tiene que ser el del interno; si no, el
    // número y el chip se contradicen (decisión 90 de `docs/modules/tickets.md`).
    const detalle = this.detalleDeArriba();
    if (!detalle) {
      return null;
    }

    // **Con el mismo lenguaje que el resto de la pantalla**: si el usuario lee «Recibido» abajo, no
    // puede leer «Nuevo» arriba (docs/interfaz-y-experiencia.md, sección 3.5). Lo encontró la prueba
    // de aspecto, que buscaba «Recibido» y encontró «Nuevo».
    return {
      estado: detalle.ticket.state,
      texto: etiquetaDeEstado(this.t(), detalle.ticket.state, this.esUsuario()),
    };
  }

  /** El detalle que corresponde al número de la cabecera: el interno o el principal. */
  private detalleDeArriba(): DetalleDeTicket | null {
    const interno = this.interno();
    if (interno && this.numeroDeArriba() === interno.ticket.number) {
      return interno;
    }

    return this.principal() ?? interno;
  }

  /**
   * Copia el número: es lo que se dice en voz alta y lo que se pega en un correo.
   *
   * Si el navegador no deja usar el portapapeles, **se dice**: un botón que no hace nada y no lo
   * cuenta es peor que no tenerlo, porque quien lo pulsa se queda creyendo que ya lo tiene copiado.
   */
  protected async copiar(): Promise<void> {
    try {
      await navigator.clipboard.writeText(this.numeroDeArriba());
      this.toast.cerrar();
      this.copiado.set(true);
      setTimeout(() => this.copiado.set(false), 2000);
    } catch {
      this.toast.mostrar({ forma: 'atencion', texto: this.t().tickets.copiarNoSePudo });
    }
  }

  protected irALaBandeja(): void {
    void this.router.navigate(['/my-tickets']);
  }

  /** Vuelve a leer el ticket y su interno, después de cualquier cambio. */
  protected async abrirReclasificacion(): Promise<void> {
    try {
      const [respuesta, categorias, sistemas] = await Promise.all([
        this.tickets.tipos(),
        this.tickets.categorias(),
        this.systems.sistemas(),
      ]);
      const actual = this.principal()?.ticket.requestType ?? 'incidente';
      const otros = respuesta.types.filter((t) => t.active && t.code !== actual);
      this.reclassifyTypes.set(otros);
      this.reclassifyType.set(otros[0]?.code ?? '');
      this.reclassifyReason.set('');
      this.reclassifySystem.set('');
      this.reclassifyCategory.set('');
      this.categorias.set(categorias.categories);
      this.sistemas.set(sistemas.systems);
      this.reclassifyOpen.set(true);
    } catch (error) {
      this.toast.mostrar({ forma: 'error', texto: this.textos.error(claveDelError(error)) });
    }
  }

  protected opcionesDeReclasificacion(): readonly OpcionSelector[] {
    return this.reclassifyTypes().map((t) => ({
      valor: t.code,
      etiqueta: t.code === 'incidente' ? this.t().tickets.tipoIncidente : this.t().tickets.tipoDesarrollo,
      grupo: this.t().tickets.tipoSolicitud,
    }));
  }

  protected opcionesDeSistemaReclasificacion(): readonly OpcionSelector[] {
    return [
      { valor: '', etiqueta: this.t().tickets.elegirSistema, grupo: this.t().tickets.sistema, deshabilitado: true },
      ...this.sistemas().filter((s) => s.active !== false).map((s) => ({ valor: String(s.id), etiqueta: s.name, grupo: this.t().tickets.sistema })),
    ];
  }

  protected opcionesDeCategoriaReclasificacion(): readonly OpcionSelector[] {
    return [
      { valor: '', etiqueta: this.t().tickets.elegirCategoria, grupo: this.t().tickets.categoria, deshabilitado: true },
      ...this.categorias().filter((c) => c.active).map((c) => ({ valor: String(c.id), etiqueta: c.name, grupo: this.t().tickets.categoria })),
    ];
  }

  protected cambiarTipoDeReclasificacion(valor: string): void {
    this.reclassifyType.set(valor);
    this.reclassifySystem.set('');
    this.reclassifyCategory.set('');
  }

  protected async confirmarReclasificacion(): Promise<void> {
    const actual = this.principal();
    const esDesarrollo = this.reclassifyType() === 'desarrollo';
    if (!actual || !this.reclassifyType() || !this.reclassifyReason().trim()) {
      return;
    }
    if (esDesarrollo && !this.reclassifySystem()) return;
    if (!esDesarrollo && !this.reclassifyCategory()) return;
    this.reclassifying.set(true);
    try {
      const respuesta = await this.tickets.reclasificar(
        actual.ticket.number,
        this.reclassifyType() as 'incidente' | 'desarrollo',
        this.reclassifyReason().trim(),
        esDesarrollo
          ? { systemId: Number(this.reclassifySystem()) }
          : { categoryId: Number(this.reclassifyCategory()) },
      );
      this.reclassifyOpen.set(false);
      this.toast.mostrar({ forma: 'exito', texto: this.t().tickets.reclasificado });
      await this.router.navigate(['/tickets', respuesta.ticket.number]);
    } catch (error) {
      this.toast.mostrar({ forma: 'error', texto: this.textos.error(claveDelError(error)) });
    } finally {
      this.reclassifying.set(false);
    }
  }

  protected async recargar(): Promise<void> {
    await this.cargar(false);
  }

  private async cargar(conCargando = true): Promise<void> {
    if (conCargando) {
      this.cargando.set(true);
    }

    try {
      const pedido = await this.tickets.ficha(this.numero());

      if (pedido.ticket.internal) {
        // Se ha abierto el interno: su principal es el otro lado de la vista doble.
        this.pedidoEraElInterno = true;
        this.interno.set(pedido);
        this.principal.set(
          pedido.ticket.parent ? await this.tickets.ficha(pedido.ticket.parent) : null,
        );
      } else {
        this.principal.set(pedido);
        this.interno.set(
          pedido.ticket.child ? await this.tickets.ficha(pedido.ticket.child) : null,
        );
      }

      // **La vista por defecto es la del papel** (decisión del responsable, 2026-09-27): Soporte entra
      // por el principal y Desarrollo por el interno, que es el ticket con el que cada uno trabaja. Los
      // dos pueden cambiar a «Los dos» o al otro con el conmutador.
      //
      // **Sólo al abrir el ticket**: en una recarga posterior —después de asignar, comentar o mover— se
      // conserva la vista que eligió quien mira. Volver a la de por defecto sacaba a Soporte del
      // interno justo después de reasignarlo y se perdía el aviso de que se había asignado.
      if (conCargando) {
        this.cambiarForma(this.vistaDeEntrada());
      }

      await this.cargarResponsables();
      await this.cargarCategorias();
    } catch (error) {
      this.principal.set(null);
      this.interno.set(null);
      this.toast.mostrar({ forma: 'error', texto: this.textos.error(claveDelError(error)) });
    } finally {
      this.cargando.set(false);
    }
  }

  /** Quién puede ser responsable: lo dice el módulo de tickets, que es la API de esta pantalla. */
  private async cargarResponsables(): Promise<void> {
    if (this.esUsuario()) {
      return;
    }

    try {
      this.responsables.set(await this.tickets.responsables());
    } catch {
      // Sin la lista no se puede asignar, pero el ticket se sigue viendo: no es un fallo de la pantalla.
    }
  }

  /**
   * El catálogo de categorías, que la ficha necesita para poder cambiar la clasificación.
   *
   * Si no llega, el ticket se sigue viendo con la categoría que trae: sólo se pierde poder cambiarla.
   */
  private async cargarCategorias(): Promise<void> {
    try {
      this.categorias.set((await this.tickets.categorias()).categories);
    } catch {
      this.categorias.set([]);
    }
  }
}
