import { Component, OnDestroy, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

import { TranslationService } from '../i18n/translation.service';
import { BrandService, logoDeFabrica, type Marca } from '../services/brand.service';
import { SessionService } from '../services/session.service';
import { SetupService } from '../services/setup.service';
import type { CorreoEscrito } from '../services/setup.service';
import {
  SettingsService,
  type Configuracion,
  type CatalogoLocalDeIA,
  type BorradorDeIdioma,
  type DirectorioEscrito,
  type KeycloakEscrito,
  type TipoDeSolicitud,
} from '../services/settings.service';
import { Aviso } from '../../shared/components/aviso';
import { Boton } from '../../shared/components/boton';
import { Campo } from '../../shared/components/campo';
import { Selector, type OpcionSelector } from '../../shared/components/selector';
import { Tarjeta } from '../../shared/components/tarjeta';
import { Toast } from '../../shared/components/toast';
import { Dialogo } from '../../shared/components/dialogo';
import { claveDelError, memoriaDelError } from '../../shared/errores';
import { interpolar } from '../../shared/textos';

/**
 * La lista corta de zonas horarias, **sólo si el navegador no sabe darlas**.
 *
 * `Intl.supportedValuesOf('timeZone')` existe en los navegadores modernos y trae el catálogo IANA
 * entero, que es lo que se quiere. Un navegador que no lo traiga —o que lo anuncie y falle— se queda
 * con esta docena de zonas habituales, elegidas para que las horas de la casa estén: `America/Guayaquil`
 * y `Etc/GMT+5`, que es su desfase. **La pantalla no se queda sin poder configurarse** por eso.
 */
/** Los desfases fijos, que el catálogo del navegador no ofrece: `Etc/GMT+5` es UTC-5. */
const DESFASES_FIJOS: readonly string[] = Array.from({ length: 12 }, (_, i) => i + 1).flatMap(
  (horas) => [`Etc/GMT+${horas}`, `Etc/GMT-${horas}`],
);

const ZONAS_DE_RESPALDO: readonly string[] = [
  'UTC',
  'Etc/GMT+5',
  'America/Guayaquil',
  'America/Bogota',
  'America/Lima',
  'America/Mexico_City',
  'America/New_York',
  'America/Chicago',
  'America/Los_Angeles',
  'America/Sao_Paulo',
  'Europe/London',
  'Europe/Madrid',
  'Asia/Tokyo',
  'Australia/Sydney',
];

/**
 * Las zonas que ofrece el navegador, o la lista corta si no las sabe dar.
 *
 * Se comprueba que exista **y que devuelva algo**: hay entornos que exponen la función y contestan
 * vacío, y una lista vacía dejaría el campo sin nada que elegir. En cualquier duda, la lista corta.
 */
function zonasDelNavegador(): readonly string[] {
  try {
    const soportado = (Intl as unknown as { supportedValuesOf?: (clave: string) => string[] })
      .supportedValuesOf;
    const zonas = soportado?.('timeZone');
    if (zonas && zonas.length > 0) {
      // **Los desfases fijos se añaden a mano**: `Intl.supportedValuesOf` sólo trae zonas canónicas y
      // deja fuera `Etc/GMT±N`, que es como se expresa «UTC-5» sin horario de verano. Se ofrecen los
      // doce de cada lado, y la pantalla enseña el desfase de cada uno para no tener que adivinarlo.
      return [...zonas, ...DESFASES_FIJOS];
    }
  } catch {
    // Un navegador que la anuncia pero falla cae a la lista corta: esto no puede romper la pantalla.
  }

  return ZONAS_DE_RESPALDO;
}

/**
 * Un texto de zona listo para buscar: en minúsculas y con los separadores del nombre (`/`, `_`, `-`)
 * convertidos en espacios, para que «new york» encuentre `America/New_York`.
 */
function paraBuscar(texto: string): string {
  return texto.toLowerCase().replace(/_/g, ' ').replace(/\//g, ' ').replace(/-/g, ' ');
}

/**
 * La pantalla de Configuración: la marca de la instalación.
 *
 * Vive en `core` porque **es de la instalación y no de un módulo**: es la excepción que recoge
 * `docs/arquitectura.md`, sección 4. La ve sólo un Administrador, y lo comprueba el backend en cada
 * petición: la guarda de la ruta es comodidad, no seguridad.
 *
 * Tiene **el nombre de la instalación** —lo que se lee donde antes decía «Catalina Support»—, **el
 * logo** con sus dos huecos, **el color institucional** con vista previa antes de guardar, **el
 * idioma** y **el prefijo y el reparto** de los tickets (`docs/modules/settings.md`).
 */
@Component({
  selector: 'app-settings-page',
  imports: [RouterLink, Aviso, Boton, Campo, Dialogo, Selector, Tarjeta, Toast],
  templateUrl: './settings-page.html',
})
export class SettingsPage implements OnDestroy {
  protected readonly interpolar = interpolar;
  private readonly ajustes = inject(SettingsService);
  private readonly textos = inject(TranslationService);
  private readonly marca = inject(BrandService);
  private readonly sesion = inject(SessionService);
  private readonly setup = inject(SetupService);

  protected readonly configuracion = signal<Configuracion | null>(null);
  protected readonly cargando = signal(true);
  protected readonly guardando = signal(false);
  protected readonly mensaje = signal<{ forma: 'exito' | 'error'; texto: string } | null>(null);
  protected readonly borradoresIdioma = signal<readonly BorradorDeIdioma[]>([]);
  protected readonly confirmacionCosto = signal(false);

  /** El nombre que se está escribiendo, antes de guardarlo. */
  protected readonly nombreElegido = signal('');

  /**
   * **Si hay algo que guardar en la instalación**: el nombre o el idioma. La tarjeta lleva los dos
   * (decisión del responsable, 2026-09-29) y tiene un solo botón, así que el botón se enciende con
   * cualquiera de los dos.
   */
  protected readonly cambioDeInstalacionPendiente = computed(() => {
    const configuracion = this.configuracion();
    if (!configuracion) {
      return false;
    }

    return (
      this.nombreElegido().trim() !== configuracion.name || this.idioma() !== configuracion.language
    );
  });

  /** El color que se está eligiendo, y **cómo quedaría de verdad**, resuelto por el backend. */
  protected readonly colorElegido = signal('#1d4ed8');
  protected readonly colorResuelto = signal<Marca['colors'] | null>(null);

  /** El archivo elegido para cada hueco, antes de subirlo. */

  protected readonly cambioDeColorPendiente = computed(
    () =>
      this.colorElegido().toLowerCase() !==
      (this.configuracion()?.primaryColor ?? '').toLowerCase(),
  );

  // --- Cómo se entra: el método y las dos configuraciones ---
  protected readonly metodo = signal('local');
  protected readonly dirServidor = signal('');
  protected readonly dirPuerto = signal('');
  protected readonly dirTls = signal(false);
  protected readonly dirCuenta = signal('');
  protected readonly dirContrasena = signal('');
  protected readonly dirBase = signal('');
  protected readonly dirFiltro = signal('');
  protected readonly dirUsuario = signal('');
  protected readonly dirCorreo = signal('');
  protected readonly dirNombre = signal('');
  protected readonly dirApellidos = signal('');
  protected readonly dirId = signal('');
  protected readonly kcEmisor = signal('');
  protected readonly kcInterno = signal('');
  protected readonly kcCliente = signal('');
  protected readonly kcSecreto = signal('');
  protected readonly kcVuelta = signal('');
  protected readonly correoHost = signal('');
  protected readonly correoPuerto = signal('');
  protected readonly correoModo = signal<'starttls' | 'tls_direct' | 'plain'>('starttls');
  protected readonly correoInseguroAceptado = signal(false);
  protected readonly correoUsuario = signal('');
  protected readonly correoContrasena = signal('');
  protected readonly correoNombre = signal('');
  protected readonly correoCorreo = signal('');
  protected readonly correoDestinoPrueba = signal('');

  /** Indica si los campos escritos están completos y permite mostrar el aviso antes de guardar. */
  protected readonly directorioConfigurado = computed(
    () => this.dirServidor().trim() !== '' && this.dirBase().trim() !== '',
  );

  /** Lo mismo con Keycloak: sin emisor, cliente y vuelta no hay camino. */
  protected readonly keycloakConfigurado = computed(
    () =>
      this.kcEmisor().trim() !== '' &&
      this.kcCliente().trim() !== '' &&
      this.kcVuelta().trim() !== '',
  );

  /** Si hay algo que guardar en cómo se entra. */
  protected readonly cambioDeEntradaPendiente = computed(() => {
    const configuracion = this.configuracion();
    if (!configuracion) {
      return false;
    }

    // La contraseña y el secreto cuentan **sólo si se han escrito**: vacío quiere decir «no lo
    // cambies», y por eso dejarlos vacíos no marca el cambio como pendiente.
    return (
      this.metodo() !== configuracion.entryMethod ||
      this.dirServidor().trim() !== configuracion.directory.host ||
      this.dirPuerto().trim() !== configuracion.directory.port ||
      this.dirTls() !== configuracion.directory.useTls ||
      this.dirCuenta().trim() !== configuracion.directory.bindDn ||
      this.dirBase().trim() !== configuracion.directory.searchBase ||
      this.dirFiltro().trim() !== configuracion.directory.userFilter ||
      this.dirUsuario().trim() !== (configuracion.directory.attrUsername ?? '') ||
      this.dirCorreo().trim() !== configuracion.directory.attrEmail ||
      this.dirNombre().trim() !== configuracion.directory.attrName ||
      this.dirApellidos().trim() !== configuracion.directory.attrLastName ||
      this.dirId().trim() !== configuracion.directory.attrId ||
      this.dirContrasena() !== '' ||
      this.kcEmisor().trim() !== configuracion.keycloak.issuer ||
      this.kcInterno().trim() !== (configuracion.keycloak.internalIssuer ?? '') ||
      this.kcCliente().trim() !== configuracion.keycloak.clientId ||
      this.kcVuelta().trim() !== configuracion.keycloak.redirectUri ||
      this.kcSecreto() !== ''
    );
  });

  /** El idioma de la instalación y la numeración */
  protected readonly idioma = signal('es');
  protected readonly prefijo = signal('');
  protected readonly tiposSolicitud = signal<readonly TipoDeSolicitud[]>([]);
  protected readonly guardandoTipos = signal(false);
  protected readonly tiposOriginales = signal('');
  private tiposCargados = false;
  protected readonly asignacionPrincipal = signal('por_turnos');
  protected readonly avisoPrincipal = signal('al_asignado');
  protected readonly asignacionInterno = signal('ninguna');
  protected readonly avisoInterno = signal('a_nadie');

  /**
   * La zona horaria de la instalación.
   *
   * **Se elige de la lista, nunca se escribe**: el buscador sólo filtra, y lo que se guarda es el
   * nombre IANA de la opción pulsada.
   */
  protected readonly zonaElegida = signal('');
  /** Lo que se escribe en el buscador de zonas. No se guarda: es una lupa, no el valor. */
  protected readonly busquedaZona = signal('');
  /** La dirección pública que se está escribiendo, antes de guardarla. */
  protected readonly direccionPublica = signal('');

  // --- El motor de IA: la dirección y el modelo ---
  protected readonly iaDireccion = signal('http://ai:8080');
  protected readonly iaModelo = signal('qwen2.5-1.5b-instruct');
  protected readonly iaModo = signal<'local' | 'remote' | 'provider'>('local');
  protected readonly iaProveedor = signal('local');
  protected readonly iaAutenticacion = signal<'none' | 'bearer' | 'header' | 'basic'>('none');
  protected readonly iaCabecera = signal('');
  protected readonly iaCredencial = signal('');
  protected readonly iaPrivacidad = signal(false);
  protected readonly iaAceleracion = signal<'auto' | 'cpu' | 'nvidia'>('auto');
  protected readonly iaCredencialPuesta = signal(false);
  protected readonly catalogoIA = signal<CatalogoLocalDeIA | null>(null);
  protected readonly errorCatalogoIA = signal('');
  protected readonly refrescandoCatalogo = signal(false);
  protected readonly licenciasAceptadas = signal<ReadonlySet<string>>(new Set());
  protected readonly confirmacionModelo = signal<{ id: string; parcial: boolean } | null>(null);
  private refrescoIA: ReturnType<typeof setInterval> | null = null;

  /** Las zonas que se ofrecen: las del navegador, o la lista corta si no las sabe dar. */
  protected readonly zonas = signal<readonly string[]>(zonasDelNavegador());

  /** Las zonas que pasan el buscador. Sin texto se enseña la lista entera, dentro de su tope. */
  protected readonly zonasFiltradas = computed(() => {
    const texto = this.busquedaZona().trim();
    if (texto === '') {
      return this.zonas();
    }

    const buscado = paraBuscar(texto);
    return this.zonas().filter((zona) => paraBuscar(zona).includes(buscado));
  });

  /**
   * La hora que es ahora mismo en la zona elegida, con su desfase respecto a UTC.
   *
   * El desfase sale de `Intl.DateTimeFormat` con `timeZoneName: 'shortOffset'` —así el horario de
   * verano de quien lo tenga se respeta solo, porque lo resuelve el navegador— y la hora con el
   * mismo formateador. **Si la zona no vale, no se enseña nada**: `Intl` lanza y aquí se recoge, que
   * una zona rara en la base no puede dejar la pantalla a medias.
   */
  protected readonly horaDeLaZona = computed(() => {
    const zona = this.zonaElegida().trim();
    if (zona === '') {
      return '';
    }

    try {
      const ahora = new Date();
      const idioma = this.textos.idioma();
      const hora = new Intl.DateTimeFormat(idioma, {
        hour: '2-digit',
        minute: '2-digit',
        timeZone: zona,
      }).format(ahora);
      const desfase =
        new Intl.DateTimeFormat(idioma, { timeZoneName: 'shortOffset', timeZone: zona })
          .formatToParts(ahora)
          .find((parte) => parte.type === 'timeZoneName')?.value ?? '';

      return desfase === ''
        ? ''
        : interpolar(this.t().configuracion.horaDeLaZona, { hora, desfase });
    } catch {
      return '';
    }
  });

  /**
   * Si la dirección está puesta y **no va cifrada**.
   *
   * El aviso **no bloquea nada**: se puede guardar igual —para probarlo en local, por ejemplo—, pero
   * quien configura la instalación tiene que saber que así la contraseña y la sesión viajan sin
   * cifrar. Vacío no avisa: no hay nada que decir todavía.
   */
  protected readonly direccionInsegura = computed(() => {
    const direccion = this.direccionPublica().trim();
    return direccion !== '' && !direccion.toLowerCase().startsWith('https://');
  });

  /** Elige una zona de la lista. Se limpia el buscador para que la elegida se vea en su sitio. */
  protected elegirZona(zona: string): void {
    this.zonaElegida.set(zona);
    this.busquedaZona.set('');
  }

  /** Si hay algo que guardar en la numeración o el idioma: sin cambios, el botón está apagado. */
  protected readonly cambioDeIdiomaPendiente = computed(
    () => this.idioma() !== (this.configuracion()?.language ?? ''),
  );

  /** Si hay algo que guardar en la numeración: sin cambios, el botón está apagado. */
  protected readonly cambioDeNumeracionPendiente = computed(() => {
    const configuracion = this.configuracion();
    if (!configuracion) {
      return false;
    }

    return (
      this.asignacionPrincipal() !== configuracion.mainAssignment ||
      this.avisoPrincipal() !== configuracion.mainNotification ||
      this.asignacionInterno() !== configuracion.internalAssignment ||
      this.avisoInterno() !== configuracion.internalNotification
    );
  });

  protected readonly reporteCritica = signal(4);
  protected readonly reporteAlta = signal(24);
  protected readonly reporteMedia = signal(72);
  protected readonly reporteBaja = signal(120);
  protected readonly cambioDeReporteriaPendiente = computed(() => {
    const c = this.configuracion();
    return (
      !!c &&
      (this.reporteCritica() !== c.reportOverdueCriticalHours ||
        this.reporteAlta() !== c.reportOverdueHighHours ||
        this.reporteMedia() !== c.reportOverdueMediumHours ||
        this.reporteBaja() !== c.reportOverdueLowHours)
    );
  });

  /** **Si hay algo que guardar en la región y la dirección**: es la otra tarjeta, con su botón. */
  protected readonly cambioDeRegionPendiente = computed(() => {
    const configuracion = this.configuracion();
    if (!configuracion) {
      return false;
    }

    return (
      this.zonaElegida().trim() !== configuracion.timeZone ||
      this.direccionPublica().trim() !== configuracion.publicAppUrl
    );
  });

  /** **Si hay algo que guardar en el motor de IA**: su tarjeta, con su botón. */
  protected readonly cambioDeIAPendiente = computed(() => {
    const configuracion = this.configuracion();
    if (!configuracion) {
      return false;
    }

    return (
      this.iaDireccion().trim() !== configuracion.aiUrl ||
      this.iaModelo().trim() !== configuracion.aiModel ||
      this.iaAceleracion() !== (configuracion.ai?.accelerationMode || 'auto')
    );
  });

  /** La dirección del logo propio que se está enseñando, con su sello para no ver el viejo. */
  protected readonly versionDeLaMarca = this.marca.version;

  constructor() {
    void this.cargar();
  }

  protected t() {
    return this.textos.textos();
  }

  /**
   * La dirección de la vista previa de un hueco: la de la marca, o el logo de fábrica de ese tema.
   *
   * **El de fábrica que toca al hueco**, y no siempre el mismo: si la instalación no tiene logo
   * propio, lo que se ve en el hueco oscuro es el de fábrica oscuro.
   */
  protected vistaPrevia(oscuro: boolean): string {
    if (!this.marca.hayLogoPropio()) {
      return logoDeFabrica(oscuro);
    }

    return this.marca.urlDelLogo(oscuro);
  }

  protected hayLogoPropio(oscuro: boolean): boolean {
    const configuracion = this.configuracion();
    if (!configuracion) {
      return false;
    }

    return oscuro ? configuracion.brand.dark.filled : configuracion.brand.light.filled;
  }

  protected hayIconoPropio(): boolean {
    return this.configuracion()?.brand.siteIcon.filled ?? false;
  }

  protected vistaPreviaIcono(): string {
    return this.marca.urlDelIcono();
  }

  /** Un tamaño en algo que se lee: «203 KB», «1,2 MB». */
  protected peso(bytes: number | undefined): string {
    if (!bytes) {
      return '';
    }
    return bytes < 1024 * 1024
      ? `${Math.round(bytes / 1024)} KB`
      : `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  }

  /** Elige un archivo desde la vista previa y lo guarda inmediatamente. */
  protected elegirArchivo(oscuro: boolean, evento: Event): void {
    const entrada = evento.target as HTMLInputElement;
    const archivo = entrada.files?.[0] ?? null;
    if (!archivo) {
      return;
    }
    void this.pedir(
      () => this.marca.subirLogo(oscuro, archivo),
      this.t().configuracion.logoSubido,
      () => {
        entrada.value = '';
      },
    );
  }

  /** Quita el logo propio de un hueco y lo devuelve al de fábrica. */
  protected async volverAlDeFabrica(oscuro: boolean): Promise<void> {
    await this.pedir(() => this.marca.restablecerLogo(oscuro), this.t().configuracion.logoQuitado);
  }

  protected elegirIcono(evento: Event): void {
    const entrada = evento.target as HTMLInputElement;
    const archivo = entrada.files?.[0] ?? null;
    if (!archivo) return;
    void this.pedir(
      () => this.marca.subirIcono(archivo),
      this.t().configuracion.iconoSubido,
      () => (entrada.value = ''),
    );
  }

  protected async restaurarIcono(): Promise<void> {
    await this.pedir(() => this.marca.restablecerIcono(), this.t().configuracion.iconoQuitado);
  }

  /**
   * Pide al backend cómo quedaría ese color, **sin guardarlo**.
   *
   * La vista previa la resuelve el backend a propósito: la regla de qué se lee y qué no es una sola,
   * y tener una copia en el frontend es la forma segura de que un día digan cosas distintas.
   */
  protected async previsualizarColor(valor: string): Promise<void> {
    this.colorElegido.set(valor);

    if (!/^#[0-9a-fA-F]{6}$/.test(valor)) {
      this.colorResuelto.set(null);
      return;
    }

    try {
      const marca = await this.marca.previsualizarColor(valor);
      this.colorResuelto.set(marca.colors);
      this.aplicarVistaPrevia(marca.colors);
    } catch {
      // Si la vista previa no llega, se enseña el color elegido tal cual: la pantalla no se rompe.
      this.colorResuelto.set(null);
    }
  }

  /** Guarda la configuración entera, como manda un `PUT`. */
  protected async guardarColor(): Promise<void> {
    const configuracion = this.configuracion();
    if (!configuracion) {
      return;
    }

    await this.pedir(
      () =>
        this.ajustes.guardar({
          ...configuracion,
          primaryColor: this.colorElegido(),
        }),
      this.t().configuracion.marcaGuardada,
      () => {
        this.colorResuelto.set(null);
        // Y la marca se relee, para que el cambio se aplique en toda la aplicación ahora mismo.
        void this.marca.cargar();
      },
    );
  }

  /**
   * Guarda el nombre de la instalación.
   *
   * Es un `PUT`: va la configuración entera con el nombre nuevo. **Se vuelve a leer la marca** al
   * guardar, que es lo que hace que el nombre nuevo se vea en el menú, en la pantalla de entrada y en
   * la pestaña del navegador **sin recargar** (decisión del responsable, 2026-09-25).
   *
   * Si el campo se deja vacío, el backend guarda el nombre de fábrica: es lo que dice la ayuda del
   * campo, y por eso no se avisa de nada raro.
   */
  protected async guardarNombre(): Promise<void> {
    const configuracion = this.configuracion();
    if (!configuracion) {
      return;
    }

    if (this.idioma() !== configuracion.language) {
      if (this.nombreElegido().trim() !== configuracion.name) {
        try {
          const saved = await this.ajustes.guardar({
            ...configuracion,
            name: this.nombreElegido().trim(),
            language: configuracion.language,
          });
          this.configuracion.set(saved);
        } catch (error) {
          this.mensaje.set({ forma: 'error', texto: this.textoDelError(error) });
          return;
        }
      }
      await this.prepararIdioma(false, false);
      return;
    }
    await this.pedir(
      () =>
        this.ajustes.guardar({
          ...configuracion,
          name: this.nombreElegido().trim(),
          // El idioma sólo cambia mediante la aplicación atómica de las catorce plantillas.
          language: configuracion.language,
        }),
      this.t().configuracion.instalacionGuardada,
    );
  }

  protected async prepararIdioma(manual: boolean, confirmarCosto: boolean): Promise<void> {
    this.guardando.set(true);
    this.mensaje.set(null);
    this.confirmacionCosto.set(false);
    try {
      this.borradoresIdioma.set(
        await this.ajustes.borradoresDeIdioma(this.idioma(), {
          manual,
          confirmCommercialCost: confirmarCosto,
        }),
      );
    } catch (error) {
      if (claveDelError(error) === 'mail.translation.costConfirmationRequired')
        this.confirmacionCosto.set(true);
      else this.mensaje.set({ forma: 'error', texto: this.textoDelError(error) });
    } finally {
      this.guardando.set(false);
    }
  }

  protected editarBorrador(index: number, field: 'subject' | 'body', value: string): void {
    this.borradoresIdioma.update((items) =>
      items.map((item, i) =>
        i === index
          ? { ...item, [field === 'subject' ? 'draftSubject' : 'draftBody']: value }
          : item,
      ),
    );
  }

  protected async aplicarCambioDeIdioma(): Promise<void> {
    this.guardando.set(true);
    this.mensaje.set(null);
    try {
      await this.ajustes.aplicarIdioma(
        this.idioma(),
        this.borradoresIdioma().map((d) => ({
          key: d.key,
          subject: d.draftSubject,
          body: d.draftBody,
        })),
      );
      const current = this.configuracion();
      if (current) this.configuracion.set({ ...current, language: this.idioma() });
      this.borradoresIdioma.set([]);
      await this.marca.cargar();
      this.mensaje.set({ forma: 'exito', texto: this.t().configuracion.instalacionGuardada });
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textoDelError(error) });
    } finally {
      this.guardando.set(false);
    }
  }

  /**
   * Guarda el prefijo y el reparto.
   *
   * Es un `PUT`: va la configuración entera. El prefijo **no toca los números ya emitidos** —cada
   * ticket guarda el suyo— y eso se avisa antes de guardarlo, que es la duda que tiene cualquiera.
   */
  /**
   * Guarda la región y la dirección. El `PUT` manda **la configuración entera** —es un documento,
   * no un parche—, así que es el mismo guardado que el de la numeración: lo que cambia es qué botón
   * lo pide y qué se ha tocado.
   */
  protected async guardarRegion(): Promise<void> {
    await this.guardarLaConfiguracion(this.t().configuracion.regionGuardada);
  }

  protected readonly cambioTiposPendiente = computed(
    () => JSON.stringify(this.tiposSolicitud()) !== this.tiposOriginales(),
  );

  protected cambiarPrefijoTipo(code: string, valor: string): void {
    this.tiposSolicitud.update((tipos) =>
      tipos.map((t) => (t.code === code ? { ...t, prefix: valor.toUpperCase() } : t)),
    );
  }

  protected cambiarActivoTipo(code: string, activo: boolean): void {
    this.tiposSolicitud.update((tipos) =>
      tipos.map((t) => (t.code === code ? { ...t, active: activo } : t)),
    );
  }

  protected marcarPredeterminado(code: string): void {
    this.tiposSolicitud.update((tipos) =>
      tipos.map((t) => ({ ...t, isDefault: t.code === code })),
    );
  }

  protected async guardarTipos(): Promise<void> {
    this.guardandoTipos.set(true);
    this.mensaje.set(null);
    try {
      const respuesta = await this.ajustes.guardarTiposDeSolicitud(this.tiposSolicitud());
      this.tiposSolicitud.set(respuesta.types);
      this.tiposOriginales.set(JSON.stringify(respuesta.types));
      this.mensaje.set({ forma: 'exito', texto: this.t().configuracion.tiposGuardados });
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textoDelError(error) });
    } finally {
      this.guardandoTipos.set(false);
    }
  }

  protected async guardarNumeracion(): Promise<void> {
    await this.guardarLaConfiguracion(this.t().configuracion.numeracionGuardada);
  }

  protected async guardarReporteria(): Promise<void> {
    await this.guardarLaConfiguracion(this.t().configuracion.reporteriaGuardada);
  }

  /** Guarda el motor de IA: la dirección y el modelo. */
  protected async guardarIA(): Promise<void> {
    this.guardando.set(true);
    this.mensaje.set(null);
    try {
      const ia = await this.ajustes.probarYActivarIA({
        mode: this.iaModo(),
        provider: this.iaProveedor(),
        baseUrl: this.iaDireccion().trim(),
        model: this.iaModelo().trim(),
        authType: this.iaAutenticacion(),
        authHeader: this.iaCabecera().trim(),
        credential: this.iaCredencial(),
        privacyConfirmed: this.iaModo() === 'local' || this.iaPrivacidad(),
        language: this.configuracion()?.language ?? this.idioma(),
        accelerationMode: this.iaAceleracion(),
      });
      this.ponerConfiguracionDeIA(ia);
      this.setup.marcarIAConfigurada();
      this.mensaje.set({ forma: 'exito', texto: this.t().configuracion.motorGuardado });
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textoDelError(error) });
    } finally {
      this.guardando.set(false);
    }
  }

  /**
   * Guarda lo que pida la tarjeta que lo pide. El `PUT` manda **la configuración entera** —es un
   * documento, no un parche—, así que sólo cambia **el mensaje con el que se confirma**, que es lo que
   * lee quien acaba de pulsar.
   */
  private async guardarLaConfiguracion(mensaje: string): Promise<void> {
    const configuracion = this.configuracion();
    if (!configuracion) {
      return;
    }

    await this.pedir(
      () =>
        this.ajustes.guardar({
          ...configuracion,
          primaryColor: this.colorElegido(),
          language: configuracion.language,
          timeZone: this.zonaElegida().trim(),
          publicAppUrl: this.direccionPublica().trim(),
          numberPrefix: this.prefijo().trim(),
          mainAssignment: this.asignacionPrincipal(),
          mainNotification: this.avisoPrincipal(),
          internalAssignment: this.asignacionInterno(),
          internalNotification: this.avisoInterno(),
          reportOverdueCriticalHours: this.reporteCritica(),
          reportOverdueHighHours: this.reporteAlta(),
          reportOverdueMediumHours: this.reporteMedia(),
          reportOverdueLowHours: this.reporteBaja(),
          // **El motor de IA también va aquí**: es un `PUT` entero, así que la configuración se
          // manda completa con lo que hay en pantalla, y guardar la región no borra lo escrito en
          // la tarjeta del motor.
          aiUrl: this.iaDireccion().trim(),
          aiModel: this.iaModelo().trim(),
        }),
      mensaje,
    );
  }

  /** Los dos idiomas de la instalación. */
  protected opcionesDeIdioma(): readonly OpcionSelector[] {
    return [
      { valor: 'es', etiqueta: this.t().idioma.es, grupo: this.t().configuracion.idioma },
      { valor: 'en', etiqueta: this.t().idioma.en, grupo: this.t().configuracion.idioma },
    ];
  }

  /** Las opciones del reparto: repartir o no repartir, y nada más. */
  protected opcionesDeAsignacion(): readonly OpcionSelector[] {
    return [
      {
        valor: 'por_turnos',
        etiqueta: this.t().configuracion.asignacionPorTurnos,
        grupo: this.t().configuracion.asignacion,
      },
      {
        valor: 'ninguna',
        etiqueta: this.t().configuracion.asignacionNinguna,
        grupo: this.t().configuracion.asignacion,
      },
    ];
  }

  /**
   * Las opciones del aviso.
   *
   * **Avisar «al asignado» sin repartir no tiene sentido** —no hay a quién avisar—, así que esa opción
   * sale desactivada: la base tampoco la acepta, y la pantalla no ofrece algo que va a fallar
   * (`docs/modules/settings.md`, sección 5).
   */
  protected opcionesDeAviso(asignacion: string): readonly OpcionSelector[] {
    const reparte = asignacion === 'por_turnos';

    return [
      {
        valor: 'a_nadie',
        etiqueta: this.t().configuracion.avisoANadie,
        grupo: this.t().configuracion.aviso,
      },
      {
        valor: 'a_todo_el_equipo',
        etiqueta: this.t().configuracion.avisoATodoElEquipo,
        grupo: this.t().configuracion.aviso,
      },
      {
        valor: 'al_asignado',
        etiqueta: this.t().configuracion.avisoAlAsignado,
        grupo: this.t().configuracion.aviso,
        deshabilitado: !reparte,
      },
    ];
  }

  /** Cambiar el reparto arrastra el aviso: sin reparto, no se puede avisar al asignado. */
  protected cambiarAsignacion(tipo: 'principal' | 'interno', valor: string): void {
    if (tipo === 'principal') {
      this.asignacionPrincipal.set(valor);
      if (valor === 'ninguna' && this.avisoPrincipal() === 'al_asignado') {
        this.avisoPrincipal.set('a_nadie');
      }
      return;
    }

    this.asignacionInterno.set(valor);
    if (valor === 'ninguna' && this.avisoInterno() === 'al_asignado') {
      this.avisoInterno.set('a_nadie');
    }
  }

  /** Elegir muestra los campos; el método vigente sólo cambia al guardar datos válidos. */
  protected opcionesDeMetodo(): readonly OpcionSelector[] {
    return [
      {
        valor: 'local',
        etiqueta: this.t().configuracion.metodoLocal,
        grupo: this.t().configuracion.metodo,
      },
      {
        valor: 'ad',
        etiqueta: this.t().configuracion.metodoAD,
        grupo: this.t().configuracion.metodo,
      },
      {
        valor: 'keycloak',
        etiqueta: this.t().configuracion.metodoKeycloak,
        grupo: this.t().configuracion.metodo,
      },
    ];
  }

  protected opcionesDeCorreo(): readonly OpcionSelector[] {
    return [
      {
        valor: 'starttls',
        etiqueta: this.t().instalacion.correoStarttls,
        grupo: this.t().instalacion.correoSeguridad,
      },
      {
        valor: 'tls_direct',
        etiqueta: this.t().instalacion.correoTlsDirecto,
        grupo: this.t().instalacion.correoSeguridad,
      },
      {
        valor: 'plain',
        etiqueta: this.t().instalacion.correoSinCifrar,
        grupo: this.t().instalacion.correoSeguridad,
      },
    ];
  }

  protected cambiarModoCorreo(valor: string): void {
    this.correoModo.set(valor as 'starttls' | 'tls_direct' | 'plain');
    if (valor !== 'plain') this.correoInseguroAceptado.set(false);
  }

  protected async probarCorreo(): Promise<void> {
    this.guardando.set(true);
    this.mensaje.set(null);
    try {
      const resultado = await this.ajustes.probarCorreo(this.correoEscrito());
      this.mensaje.set({
        forma: 'exito',
        texto: interpolar(this.t().instalacion.correoOk, { destinatario: resultado.recipient }),
      });
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textoDelError(error) });
    } finally {
      this.guardando.set(false);
    }
  }

  private correoEscrito(): CorreoEscrito {
    return {
      host: this.correoHost().trim(),
      port: this.correoPuerto().trim(),
      securityMode: this.correoModo(),
      insecureAccepted: this.correoModo() === 'plain' && this.correoInseguroAceptado(),
      user: this.correoUsuario().trim(),
      password: this.correoContrasena(),
      fromName: this.correoNombre().trim(),
      fromEmail: this.correoCorreo().trim(),
      testRecipient: this.correoDestinoPrueba().trim(),
    };
  }

  /** La explicación del método que está elegido, para que se lea qué significa. */
  protected ayudaDelMetodo(): string {
    switch (this.metodo()) {
      case 'ad':
        return this.t().configuracion.metodoADAyuda;
      case 'keycloak':
        return this.t().configuracion.metodoKeycloakAyuda;
      default:
        return this.t().configuracion.metodoLocalAyuda;
    }
  }

  /**
   * Guarda cómo se entra: el método y las dos configuraciones.
   *
   * Va en el mismo `PUT` que lo demás —la configuración es una— y **es lo que hace que el cambio valga
   * sin reiniciar nada**: el camino de entrada lee la base en cada intento
   * (`docs/modules/settings.md`, sección 5.8).
   */
  protected async guardarEntrada(): Promise<void> {
    const configuracion = this.configuracion();
    if (!configuracion) {
      return;
    }

    await this.pedir(
      () =>
        this.ajustes.guardar({
          ...configuracion,
          entryMethod: this.metodo(),
          directory: { ...configuracion.directory, ...this.directorioEscrito() },
          keycloak: { ...configuracion.keycloak, ...this.keycloakEscrito() },
        }),
      this.t().configuracion.entradaGuardada,
    );
  }

  /**
   * Prueba la conexión con el directorio **con lo que hay en pantalla**, antes de guardarlo.
   *
   * Es lo que evita guardar una configuración que no funciona y quedarse sin poder entrar: la prueba
   * la contesta el módulo `auth`, que es el que sabe hablar con un directorio
   * (`docs/modules/settings.md`, sección 5.8).
   */
  protected async probarDirectorio(): Promise<void> {
    await this.probar(
      () => this.ajustes.probarDirectorio(this.directorioEscrito()),
      this.t().configuracion.directorioOk,
    );
  }

  /** Lo mismo con Keycloak: se lee el reino y se comprueba que dice dónde está su pantalla. */
  protected async probarKeycloak(): Promise<void> {
    await this.probar(
      () => this.ajustes.probarKeycloak(this.keycloakEscrito()),
      this.t().configuracion.keycloakOk,
    );
  }

  /**
   * Prueba el motor de IA **con lo que hay en pantalla**: se le pregunta a su comprobación de salud.
   *
   * Si el campo está vacío, el backend prueba **la dirección guardada**, que es lo que permite
   * comprobar el motor ya configurado sin volver a escribirlo.
   */
  protected async probarIA(): Promise<void> {
    await this.guardarIA();
  }

  protected opcionesDeModoIA(): readonly OpcionSelector[] {
    return [
      {
        valor: 'local',
        etiqueta: this.t().configuracion.iaLocal,
        grupo: this.t().configuracion.motorDeIA,
      },
      {
        valor: 'remote',
        etiqueta: this.t().configuracion.iaRemota,
        grupo: this.t().configuracion.motorDeIA,
      },
      {
        valor: 'provider',
        etiqueta: this.t().configuracion.iaProveedor,
        grupo: this.t().configuracion.motorDeIA,
      },
    ];
  }
  protected cambiarModoIA(valor: string): void {
    const modo = valor as 'local' | 'remote' | 'provider';
    this.iaModo.set(modo);
    this.iaProveedor.set(
      modo === 'local' ? 'local' : modo === 'remote' ? 'openai-compatible' : 'openai',
    );
    if (modo === 'local') {
      this.iaDireccion.set('http://ai:8080');
      this.iaModelo.set('qwen2.5-1.5b-instruct');
      this.iaAutenticacion.set('none');
      this.iaPrivacidad.set(false);
      void this.cargarCatalogoIA();
    } else {
      this.iaDireccion.set('');
      this.iaAutenticacion.set('bearer');
    }
  }
  protected opcionesDeProveedorIA(): readonly OpcionSelector[] {
    return ['openai', 'claude', 'deepseek', 'openai-compatible'].map((valor) => ({
      valor,
      etiqueta: valor === 'openai-compatible' ? this.t().configuracion.iaCompatible : valor,
      grupo: this.t().configuracion.iaProveedor,
    }));
  }
  protected opcionesDeAceleracionIA(): readonly OpcionSelector[] {
    const t = this.t().configuracion;
    return [
      { valor: 'auto', etiqueta: t.iaAceleracionAuto, grupo: t.iaAceleracion },
      { valor: 'cpu', etiqueta: t.iaAceleracionCPU, grupo: t.iaAceleracion },
      { valor: 'nvidia', etiqueta: t.iaAceleracionNVIDIA, grupo: t.iaAceleracion },
    ];
  }
  protected opcionesDeModeloLocal(): readonly OpcionSelector[] {
    return [
      {
        valor: 'qwen2.5-1.5b-instruct',
        etiqueta: 'Qwen2.5 1.5B · RAM 2 GiB · disk ~1.1 GB',
        grupo: this.t().configuracion.iaLocal,
      },
      {
        valor: 'qwen2.5-3b-instruct',
        etiqueta: 'Qwen2.5 3B · RAM 4 GiB · disk ~2.0 GB',
        grupo: this.t().configuracion.iaLocal,
      },
      {
        valor: 'qwen2.5-7b-instruct',
        etiqueta: 'Qwen2.5 7B · RAM 6 GiB · disk ~4.7 GB',
        grupo: this.t().configuracion.iaLocal,
      },
    ];
  }
  protected opcionesDeAuthIA(): readonly OpcionSelector[] {
    const t = this.t().configuracion;
    return [
      { valor: 'none', etiqueta: t.iaAuth_none, grupo: t.iaAutenticacion },
      { valor: 'bearer', etiqueta: t.iaAuth_bearer, grupo: t.iaAutenticacion },
      { valor: 'header', etiqueta: t.iaAuth_header, grupo: t.iaAutenticacion },
      { valor: 'basic', etiqueta: t.iaAuth_basic, grupo: t.iaAutenticacion },
    ];
  }
  protected formatoBytes(bytes: number): string {
    return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GiB`;
  }
  protected descripcionAceleracion(catalogo: CatalogoLocalDeIA): string {
    const configured =
      catalogo.accelerationMode === 'auto'
        ? this.t().configuracion.iaAceleracionAuto
        : catalogo.accelerationMode === 'nvidia'
          ? 'NVIDIA'
          : 'CPU';
    const effective = catalogo.effectiveAcceleration === 'nvidia' ? 'NVIDIA' : 'CPU';
    return `${configured} · ${effective}${catalogo.deviceName && catalogo.deviceName !== effective ? ` · ${catalogo.deviceName}` : ''}`;
  }
  protected aceptarLicencia(id: string, accepted: boolean): void {
    const next = new Set(this.licenciasAceptadas());
    accepted ? next.add(id) : next.delete(id);
    this.licenciasAceptadas.set(next);
  }
  protected async cargarCatalogoIA(): Promise<void> {
    if (this.refrescandoCatalogo()) return;
    this.refrescandoCatalogo.set(true);
    this.errorCatalogoIA.set('');
    try {
      await this.refrescarCatalogo();
    } catch (error) {
      this.errorCatalogoIA.set(this.textoDelError(error));
    } finally {
      this.refrescandoCatalogo.set(false);
    }
  }
  protected async descargarModelo(id: string): Promise<void> {
    await this.accionIA(async () => {
      this.iaModelo.set(id);
      await this.ajustes.descargarModelo(id, this.licenciasAceptadas().has(id));
      await this.refrescarCatalogo();
    });
  }
  protected async activarModelo(id: string): Promise<void> {
    await this.accionIA(async () => {
      await this.ajustes.activarModelo(id);
      this.iaModelo.set(id);
      this.iaDireccion.set('http://ai:8080');
      this.catalogoIA.set(await this.ajustes.modelosLocales());
    });
  }
  protected async desactivarModelo(id: string): Promise<void> {
    await this.accionIA(async () => {
      await this.ajustes.desactivarModelo(id);
      this.iaModelo.set('');
      this.catalogoIA.set(await this.ajustes.modelosLocales());
    });
  }
  protected pedirEliminarModelo(id: string): void {
    this.confirmacionModelo.set({ id, parcial: false });
  }
  protected async cancelarDescarga(id: string): Promise<void> {
    await this.accionIA(async () => {
      await this.ajustes.cancelarDescarga(id);
      await this.refrescarCatalogo();
    });
  }
  protected pedirEliminarParcial(id: string): void {
    this.confirmacionModelo.set({ id, parcial: true });
  }
  protected async confirmarEliminacion(): Promise<void> {
    const pendiente = this.confirmacionModelo();
    if (!pendiente) return;
    this.confirmacionModelo.set(null);
    await this.accionIA(async () => {
      if (pendiente.parcial) {
        await this.ajustes.eliminarParcial(pendiente.id);
        await this.refrescarCatalogo();
      } else {
        await this.ajustes.eliminarModelo(pendiente.id);
        this.catalogoIA.set(await this.ajustes.modelosLocales());
      }
    });
  }
  protected async probarModeloActivo(): Promise<void> {
    await this.accionIA(async () => {
      const saludo = await this.ajustes.probarModeloActivo();
      this.mensaje.set({
        forma: 'exito',
        texto: this.interpolar(this.t().configuracion.iaSaludo, {
          modelo: saludo.modelName,
          saludo: saludo.greeting,
          aceleracion: `${saludo.effectiveAcceleration === 'nvidia' ? 'NVIDIA' : 'CPU'} · ${saludo.deviceName}`,
        }),
      });
    });
  }
  protected progreso(modelo: { downloadedBytes: number; downloadBytes: number }): number {
    return modelo.downloadBytes > 0
      ? Math.min(100, Math.round((modelo.downloadedBytes * 100) / modelo.downloadBytes))
      : 0;
  }
  private async refrescarCatalogo(): Promise<void> {
    const c = await this.ajustes.modelosLocales();
    this.catalogoIA.set(c);
    const activo = c.models.find((m) => m.active);
    if (activo) this.iaModelo.set(activo.id);
    const busy = c.models.some((m) =>
      ['downloading', 'validating', 'activating', 'testing'].includes(m.phase),
    );
    if (busy && !this.refrescoIA)
      this.refrescoIA = setInterval(() => void this.refrescarCatalogo(), 1000);
    if (!busy && this.refrescoIA) {
      clearInterval(this.refrescoIA);
      this.refrescoIA = null;
    }
  }
  ngOnDestroy(): void {
    if (this.refrescoIA) clearInterval(this.refrescoIA);
  }
  private async accionIA(action: () => Promise<void>): Promise<void> {
    this.guardando.set(true);
    this.mensaje.set(null);
    try {
      await action();
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textoDelError(error) });
    } finally {
      this.guardando.set(false);
    }
  }

  /** Lo que se ha escrito del directorio, sin los campos que la API no acepta de vuelta. */
  private directorioEscrito(): DirectorioEscrito {
    return {
      host: this.dirServidor().trim(),
      port: this.dirPuerto().trim(),
      useTls: this.dirTls(),
      bindDn: this.dirCuenta().trim(),
      searchBase: this.dirBase().trim(),
      userFilter: this.dirFiltro().trim(),
      attrUsername: this.dirUsuario().trim(),
      attrEmail: this.dirCorreo().trim(),
      attrName: this.dirNombre().trim(),
      attrLastName: this.dirApellidos().trim(),
      attrId: this.dirId().trim(),
      // Vacío quiere decir «no la cambies» y no «bórrala»: es lo mismo que hace el backend al guardar.
      bindPassword: this.dirContrasena(),
    };
  }

  private keycloakEscrito(): KeycloakEscrito {
    return {
      issuer: this.kcEmisor().trim(),
      internalIssuer: this.kcInterno().trim(),
      clientId: this.kcCliente().trim(),
      redirectUri: this.kcVuelta().trim(),
      clientSecret: this.kcSecreto(),
    };
  }

  /** Una prueba de conexión: no guarda nada y cuenta lo que ha pasado en el aviso de arriba. */
  private async probar(peticion: () => Promise<unknown>, exito: string): Promise<void> {
    this.guardando.set(true);
    this.mensaje.set(null);

    try {
      await peticion();
      this.mensaje.set({ forma: 'exito', texto: exito });
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textoDelError(error) });
    } finally {
      this.guardando.set(false);
    }
  }

  /** Deshace la vista previa: se vuelve al color que hay guardado. */
  protected descartarColor(): void {
    const configuracion = this.configuracion();
    if (!configuracion) {
      return;
    }

    this.colorElegido.set(configuracion.primaryColor);
    this.colorResuelto.set(null);
    this.aplicarVistaPrevia({
      light: configuracion.primaryColor,
      dark: configuracion.primaryColor,
      onLight: '#ffffff',
      onDark: '#0d0f12',
      isDefault: false,
    });
  }

  private async cargar(): Promise<void> {
    this.cargando.set(true);
    try {
      const configuracion = await this.ajustes.cargar();
      this.configuracion.set(configuracion);
      if (!this.tiposCargados) {
        try {
          const tipos = await this.ajustes.tiposDeSolicitud();
          this.tiposSolicitud.set(tipos.types);
          this.tiposOriginales.set(JSON.stringify(tipos.types));
          this.tiposCargados = true;
        } catch {
          // La tarjeta de tipos queda vacía; el resto de la configuración sigue disponible.
        }
      }
      this.ponerEntrada(configuracion);
      this.ponerCorreo(configuracion);
      this.nombreElegido.set(configuracion.name);
      this.colorElegido.set(configuracion.primaryColor);
      this.ponerNumeracion(configuracion);
      this.ponerReporteria(configuracion);
      this.ponerIA(configuracion);
      if (configuracion.ai?.mode) {
        this.ponerConfiguracionDeIA(configuracion.ai);
      }
      if (this.iaModo() === 'local') {
        await this.cargarCatalogoIA();
      }
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textoDelError(error) });
    } finally {
      this.cargando.set(false);
    }
  }

  /** Hace una petición que devuelve la configuración, y deja la pantalla al día. */
  private async pedir(
    peticion: () => Promise<Configuracion>,
    exito: string,
    despues?: () => void,
  ): Promise<void> {
    this.guardando.set(true);
    this.mensaje.set(null);

    try {
      const configuracion = await peticion();
      this.configuracion.set(configuracion);
      if (!this.tiposCargados) {
        try {
          const tipos = await this.ajustes.tiposDeSolicitud();
          this.tiposSolicitud.set(tipos.types);
          this.tiposOriginales.set(JSON.stringify(tipos.types));
          this.tiposCargados = true;
        } catch {
          // La tarjeta de tipos queda vacía; el resto de la configuración sigue disponible.
        }
      }
      this.ponerEntrada(configuracion);
      this.ponerCorreo(configuracion);
      this.nombreElegido.set(configuracion.name);
      this.colorElegido.set(configuracion.primaryColor);
      this.ponerNumeracion(configuracion);
      this.ponerReporteria(configuracion);
      this.ponerIA(configuracion);
      despues?.();
      this.mensaje.set({ forma: 'exito', texto: exito });
      void this.marca.cargar();
    } catch (error) {
      this.mensaje.set({ forma: 'error', texto: this.textoDelError(error) });
    } finally {
      this.guardando.set(false);
    }
  }

  private ponerReporteria(c: Configuracion): void {
    this.reporteCritica.set(c.reportOverdueCriticalHours);
    this.reporteAlta.set(c.reportOverdueHighHours);
    this.reporteMedia.set(c.reportOverdueMediumHours);
    this.reporteBaja.set(c.reportOverdueLowHours);
  }

  /** Deja los campos de la numeración con lo que hay guardado. */
  private ponerNumeracion(configuracion: Configuracion): void {
    this.idioma.set(configuracion.language);
    this.zonaElegida.set(configuracion.timeZone);
    this.direccionPublica.set(configuracion.publicAppUrl);
    this.prefijo.set(configuracion.numberPrefix);
    this.asignacionPrincipal.set(configuracion.mainAssignment);
    this.avisoPrincipal.set(configuracion.mainNotification);
    this.asignacionInterno.set(configuracion.internalAssignment);
    this.avisoInterno.set(configuracion.internalNotification);
  }

  /** Deja los campos del motor de IA con lo que hay guardado. */
  private ponerIA(configuracion: Configuracion): void {
    this.iaDireccion.set(configuracion.aiUrl ?? '');
    this.iaModelo.set(configuracion.aiModel ?? '');
  }

  private ponerCorreo(configuracion: Configuracion): void {
    this.correoHost.set(configuracion.mail.host);
    this.correoPuerto.set(configuracion.mail.port);
    this.correoModo.set(configuracion.mail.securityMode || 'starttls');
    this.correoInseguroAceptado.set(configuracion.mail.insecureAccepted);
    this.correoUsuario.set(configuracion.mail.user);
    this.correoContrasena.set('');
    this.correoNombre.set(configuracion.mail.fromName);
    this.correoCorreo.set(configuracion.mail.fromEmail);
  }

  private ponerConfiguracionDeIA(
    ia: import('../services/settings.service').ConfiguracionDeIA,
  ): void {
    if (ia.mode) this.iaModo.set(ia.mode);
    this.iaProveedor.set(ia.provider || (ia.mode === 'provider' ? 'openai' : 'local'));
    this.iaDireccion.set(ia.baseUrl || this.iaDireccion());
    this.iaModelo.set(ia.model || this.iaModelo());
    this.iaAutenticacion.set(ia.authType);
    this.iaCabecera.set(ia.authHeader);
    this.iaCredencial.set('');
    this.iaCredencialPuesta.set(ia.credentialSet);
    this.iaPrivacidad.set(ia.privacyConfirmed);
    this.iaAceleracion.set(ia.accelerationMode || 'auto');
  }

  /**
   * Deja los campos de cómo se entra con lo que hay guardado.
   *
   * **La contraseña y el secreto se dejan vacíos a propósito**: lo que llega es «hay uno puesto», nunca
   * el valor. Escribir en esos campos es cambiarlo; dejarlos vacíos es no tocarlo.
   */
  private ponerEntrada(configuracion: Configuracion): void {
    this.metodo.set(configuracion.entryMethod);
    this.dirServidor.set(configuracion.directory.host);
    this.dirPuerto.set(configuracion.directory.port);
    this.dirTls.set(configuracion.directory.useTls);
    this.dirCuenta.set(configuracion.directory.bindDn);
    this.dirContrasena.set('');
    this.dirBase.set(configuracion.directory.searchBase);
    this.dirFiltro.set(configuracion.directory.userFilter);
    this.dirUsuario.set(configuracion.directory.attrUsername ?? '');
    this.dirCorreo.set(configuracion.directory.attrEmail);
    this.dirNombre.set(configuracion.directory.attrName);
    this.dirApellidos.set(configuracion.directory.attrLastName);
    this.dirId.set(configuracion.directory.attrId);
    this.kcEmisor.set(configuracion.keycloak.issuer);
    this.kcInterno.set(configuracion.keycloak.internalIssuer ?? '');
    this.kcCliente.set(configuracion.keycloak.clientId);
    this.kcSecreto.set('');
    this.kcVuelta.set(configuracion.keycloak.redirectUri);
  }

  /** La vista previa se hace con las variables del tema: es exactamente lo que se va a ver. */
  private aplicarVistaPrevia(colors: Marca['colors']): void {
    const raiz = document.documentElement.style;
    raiz.setProperty('--institucional-claro', colors.light);
    raiz.setProperty('--institucional-oscuro', colors.dark);
    raiz.setProperty('--institucional-texto-claro', colors.onLight);
    raiz.setProperty('--institucional-texto-oscuro', colors.onDark);
  }

  private textoDelError(error: unknown): string {
    const key = claveDelError(error);
    const memory = memoriaDelError(error);
    if (key === 'settings.ai.insufficientMemory' && memory) {
      return interpolar(this.textos.error(key), {
        requerida: this.formatoBytes(memory.requiredBytes),
        disponible: this.formatoBytes(memory.availableBytes),
      });
    }
    return this.textos.error(key);
  }
}
