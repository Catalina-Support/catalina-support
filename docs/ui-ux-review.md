# Revisión UI/UX de las vistas

> **Estado:** as-built
> **Última actualización:** 2026-11-30

## Progreso de implementación

Implementado en esta entrega:

- pluralización de tickets, etiquetas y cuentas;
- menú de acciones accesibles en Users;
- navegación por secciones en Settings;
- chips de filtros activos, contador de resultados, botón explícito de carga y resumen móvil colapsable en Tickets;
- tarjetas de tipo de solicitud y barra sticky en Nuevo ticket;
- presets de fecha, estado vacío de SLA y etiquetas de comparación en Dashboard;
- mostrar/ocultar contraseña en Login;
- CTA de la siguiente acción del ticket junto al selector de estado;
- menús de acciones en Systems, Classification y sus etiquetas;
- tarjeta de instalación PWA en Settings;
- tabla accesible de datos del gráfico Created and closed;
- búsqueda de plantillas en Correos, con pestañas Editor/Vista previa por idioma;
- vistas guardadas de filtros en Tickets;
- contador de coincidencias en vivo y filtros de sin asignar/adjuntos;
- barra sticky de cambios pendientes y aviso beforeunload en Settings;
- paleta global (Ctrl/Cmd+K o /), búsqueda de tickets, usuarios y secciones de Settings, y atajo n para nuevo ticket;
- atajos `g d`, `g t` y `?` con ayuda;
- Reclassify dentro de «Más acciones»;
- guardia CanDeactivate con confirmación y beforeunload;
- endpoint dedicado `GET /api/tickets/count` para el contador en vivo;
- filtros de SLA en riesgo/vencido, aplicados también al contador;
- diálogo propio de cambios pendientes en el shell, con CanDeactivate y beforeunload;
- acciones masivas de asignar, pasar a En progreso, resolver y cerrar, con selección por página y resumen de fallos;
- auditoría de contraste del texto secundario en los siete temas: todos superan 4.5:1;
- matriz E2E de 9 configuraciones de pantalla en Chromium, WebKit y Firefox.

Pendiente para las siguientes entregas:

- ninguno de los puntos de esta revisión.

## Alcance

Revisión visual y funcional de las vistas principales, con especial atención a tickets:

- escritorio a 1554 px y móvil a 390 px;
- roles Administrador y Usuario;
- login, Dashboard, Tickets, búsqueda, ficha del ticket, vista dual
  Main/Both/Internal, nuevo ticket, Users, Systems, Classification, Settings y
  Correos.

La instalación de desarrollo está sellada, por lo que `/setup` no se revisó
visualmente; se revisó su estructura en el código y no forma parte de las
recomendaciones prioritarias.

La base visual es sólida: jerarquía limpia, buen uso del color, tabla/cards
responsive, navegación por rol y una ficha de ticket bien separada entre
conversación y metadatos. Las mejoras son de **eficiencia, claridad y
accesibilidad**, no una reescritura.

## 1. Diagnóstico general

Los tres problemas que más se repiten:

1. **Demasiadas acciones compiten con el mismo peso visual.** En Usuarios hay
   tres botones grandes por fila; en Sistemas/Clasificación se repiten
   «Rename/Retire»; en la ficha del ticket, «Reclassify» está separado del resto.
2. **Falta de contexto persistente en listas y filtros.** Después de filtrar no
   se ve un resumen de filtros aplicados ni el número de resultados. En móvil,
   la lista de tickets es muy larga y repite «Summary» y «Last action» en cada
   tarjeta.
3. **Estados vacíos y de guardado poco explícitos.** El Dashboard muestra
   tarjetas de SLA con «—» sin explicar por qué; Settings y Correos tienen
   varios «Guardar» sin indicador global de cambios sin guardar.

## 2. Prioridades recomendadas

| Prioridad | Mejora | Impacto |
| --- | --- | --- |
| **P0** | Acción principal clara en la ficha del ticket | Reduce clics y errores al cambiar estado |
| **P0** | Chips de filtros activos + contador de resultados | Evita perder el contexto de la búsqueda |
| **P0** | Densidad móvil de la lista de tickets | Reduce scroll y fatiga |
| **P0** | Validación inline y protección de cambios sin guardar | Evita pérdida de trabajo |
| **P1** | Agrupar acciones secundarias en menús | Limpia Usuarios y catálogos |
| **P1** | Navegación por secciones en Settings | Hace manejable la página larga |
| **P1** | Estado vacío del SLA en Dashboard | Evita interpretar «—» como error |
| **P1** | Formulario de nuevo ticket guiado | Menos dudas y tickets mal clasificados |
| **P2** | Vistas guardadas, acciones masivas y atajos | Acelera el triaje diario |
| **P2** | Instalación PWA visible en Ajustes | Mejora la adopción en móvil |

## 3. Tickets: lista

**Lo que funciona:** el número y el estado dominan, la prioridad es
reconocible, el SLA está en la columna correcta y la tabla se convierte en
tarjetas en móvil.

**Mejoras concretas:**

- **Filtros visibles:** al aplicar búsqueda, mostrar chips (`Estado: En espera`,
  `Prioridad: Crítica`, `Categoría: Red`) con una «×» para quitarlos y un
  contador «24 tickets». Hoy el modal se cierra y no queda rastro.
- **Búsqueda más directa en escritorio:** sustituir el botón «Search» por un
  campo de búsqueda visible + botón «Filtros». En móvil, mantener el botón pero
  con un badge que indique filtros activos.
- **Orden visible:** hoy el orden está escondido en el modal. Añadir un selector
  «Ordenar por: Prioridad / Última actualización / SLA» en la cabecera.
- **Resultado y paginación:** mostrar «20 de 137» y un botón explícito «Cargar
  más» además del scroll infinito, para no perder la posición y permitir teclado.
- **Señal de fila abrible:** añadir un chevron discreto o un «Abrir» en hover;
  hoy solo el cursor y el fondo indican que se puede pulsar.
- **Reducir ruido de la columna Summary:** «Summary» y «Last action» son textos
  de IA y ocupan varias líneas. Opciones:
  - mostrar solo uno por defecto;
  - indicar «Generado por IA» con icono/tooltip;
  - permitir ocultar la columna con un selector de densidad.
- **Móvil:** las tarjetas repiten «Summary:», «Last action:» y fecha, generando
  listas de más de 6.000 px. Recomendaciones:
  - mostrar subject + estado/prioridad + una sola línea de resumen;
  - desplegar «Última acción» bajo demanda;
  - cabecera sticky con búsqueda/filtros;
  - tabs rápidos «Todos / Sin asignar / Esperando respuesta / En riesgo de SLA».
- **Accesibilidad del SLA:** el color por sí solo no comunica el tramo. Añadir
  `aria-label` completo («SLA, aviso 1, quedan 1 h 20 m») y tooltip; los iconos
  de pausa/finalizado no distinguen los cuatro tramos.

## 4. Tickets: ficha

**Lo que funciona:** conversación y metadatos bien separados, referencia
interno/principal útil y vista dual Main/Both/Internal.

**Mejoras:**

- **Acción principal contextual.** En vez de obligar a abrir el desplegable,
  mostrar un CTA según rol y estado:
  - «Resolver» para Soporte en progreso;
  - «Cerrar» cuando ya está resuelto;
  - «Reabrir» para cerrado;
  - «Escalar a Desarrollo» cuando corresponda.
  Las acciones secundarias siguen en el menú.
- **Reclassify fuera del nivel principal:** es poco frecuente y potencialmente
  destructiva; moverla a «Más acciones» y pedir confirmación explicando qué
  ocurre con el ticket anterior y el nuevo.
- **Estado legible, no necesariamente editable.** En la vista de Usuario el
  estado aparece como desplegable; si no puede cambiarlo, debe ser un chip. Si
  puede, mostrarlo como acción explícita «Cambiar estado».
- **Composer sticky:** en hilos largos el campo queda al final. Hacerlo sticky o
  añadir un botón flotante «Responder» que lleve al composer y mantenga el foco.
- **Toolbar del editor:** `N`, `C`, `S`, `¶`, `1.`, `•` y el lápiz son
  crípticos. Usar iconos convencionales (B, I, U, listas, enlace), tooltips y
  separar «Adjuntar» del formato.
- **Edición de categoría/subcategoría:** los selectores del panel derecho
  parecen editarse directamente, sin señal de guardado ni cancelación. Usar un
  lápiz/modo «Editar clasificación» con confirmación.
- **Historial escaneable:** agrupar por día, separar comentarios de eventos del
  sistema y ofrecer «Ver solo comentarios».
- **Empty space del panel derecho:** en tickets cortos sobra espacio. Hacer el
  panel colapsable o mover «What the ticket is about» debajo de la conversación
  cuando no haya contenido suficiente.
- **SLA interno:** indicar «SLA del principal CS-…» cuando sea heredado.
- **Móvil:** la cabecera acumula número, estado, copiar, reloj, switch,
  acciones y Reclassify en varias filas. Priorizar número + estado, una fila de
  acciones principales y el resto en «Más».

## 5. Nuevo ticket

- **Tipo de solicitud como dos tarjetas** («Incident» / «Development») en vez de
  un select, con una frase de ayuda por opción.
- **Campos obligatorios visibles** y validación inline: Subject,
  Category/Subcategory y Description; no esperar al submit.
- **Explicar la prioridad:** si el usuario puede elegirla, mostrar qué implica
  («Crítica: respuesta objetivo en X h») y cómo afecta al SLA. Si no debería
  elegirla, ocultarla.
- **Categoría/subcategoría como combobox con búsqueda**, no un select largo;
  mostrar Subcategory solo después de Category y conservar la elección.
- **Placeholder guiado en Description:** «¿Qué ocurrió? ¿Desde cuándo? ¿Qué
  esperabas? Pasos para reproducirlo».
- **Adjuntos más visibles:** drag-and-drop, pegar imágenes y límites de tamaño
  antes de subir.
- **Barra inferior sticky** con «Crear ticket», «Cancelar» y protección de
  cambios sin guardar.
- **Confirmación después de crear:** número, resumen, canal de respuesta y
  enlace «Ver mi ticket».

## 6. Búsqueda y filtros

- **No cerrar el modal solo con «Search»:** en escritorio aplicar filtros de
  checkboxes/segmentos de inmediato y mantener el botón para confirmar.
- **Contador en vivo** («12 coincidencias») antes de aplicar.
- **Secciones colapsables** y dos columnas en escritorio: Básicos,
  Clasificación, Fechas, Personas.
- **Filtros útiles para Soporte:** «Sin asignar», «Asignados a mí», «Esperando al
  usuario», «SLA en riesgo», «Con adjuntos».
- **Guardar búsquedas:** «Mis tickets sin resolver», «Críticos de esta semana»
  como vistas reutilizables.

## 7. Dashboard

- **Tarjetas de SLA vacías con «—»:** explicar «Sin hitos de SLA en este
  periodo; los tickets anteriores a la versión 1.0 no tienen métricas» o
  ocultarlas hasta que haya datos.
- **Apply solo en una fila:** colocarlo al final de la misma fila de filtros o
  aplicar automáticamente.
- **Presets de fecha:** Últimos 7 días, 30 días, Este mes, Personalizado.
- **Deltas claros:** «+16» sin «vs periodo anterior» ni dirección semántica es
  ambiguo. Etiquetar y usar flecha; no depender solo del color.
- **Gráfica Created and closed:** etiquetas de fecha cortadas («2026-11-…») y
  ceros repetidos. Mostrar solo etiquetas seleccionadas, tooltip por barra y una
  tabla accesible.
- **Unificar «Request type»** con las demás distribuciones (texto frente a
  barras).
- **Exportación:** mantener XLSX como acción secundaria clara y mostrar estado
  de descarga.

## 8. Users, Systems y Classification

- **Usuarios:** quitar los tres botones grandes por fila. «Abrir» como enlace de
  fila y «Desactivar»/«Cambiar contraseña» en menú de acciones. Añadir búsqueda
  con debounce, contador y chips de rol/origen/estado.
- **Sistemas/Clasificación:** corregir pluralización («1 tickets» → «1 ticket»).
- **Acciones repetidas:** «Rename/Retire» en cada fila satura. Usar menú `⋯` y
  confirmación con impacto («3 tickets usan esta categoría»).
- **Estado del sistema:** mostrar «Activo/Inactivo» como chip y permitir
  cambiarlo desde el menú; hoy «Active» aparece como texto suelto.
- **Buscar y ordenar** en listas largas; agrupar alfabéticamente y mostrar
  primero las de uso.
- **Empty states** con acción principal, no solo texto.

## 9. Settings y Correos

- **Settings con navegación por secciones:** Instalación, Marca, Autenticación,
  Correo, IA, Reportería. Tabs laterales o índice sticky.
- **Barra de guardado global/sticky** con «Cambios sin guardar» y «Guardar
  cambios»; los botones por tarjeta no dan señal global de riesgo.
- **Advertir al salir con cambios sin guardar.**
- **Correos:** separar «Editor» y «Vista previa» en tabs, marcar plantillas
  modificadas, búsqueda/filtro por idioma y confirmar «Back to the factory one».
- **Editor HTML crudo:** ofrecer editor visual o ayuda de marcadores más clara;
  mantener HTML como opción avanzada.

## 10. Login y shell

- **Login:** composición limpia pero con mucho espacio vacío y selector de tema
  separado de la tarjeta. Moverlo al pie de la tarjeta o al footer; añadir
  mostrar/ocultar contraseña, aviso de Caps Lock y resumen de error.
- **SSO:** si la instalación usa Keycloak/AD, el botón debe ser la acción
  principal o estar separado del formulario local.
- **Shell:** valorar header más compacto y accesos rápidos (Nuevo ticket,
  búsqueda) en la barra superior.
- **PWA:** ya es instalable, pero no hay punto visible que lo explique. Añadir
  una tarjeta «Instalar aplicación» en Ajustes o menú de usuario, con
  instrucciones para iOS/Android/escritorio y `beforeinstallprompt` en Chromium.

## 11. Accesibilidad visual y de interacción

- Revisar contraste de textos `text-apagado` y etiquetas pequeñas.
- Los estados de SLA no deben depender solo del color; añadir descripción
  accesible del tramo.
- Los gráficos deben tener alternativa textual/tabla y no depender solo de la
  altura de las barras.
- Aumentar a 44 px los objetivos táctiles pequeños.
- Verificar foco visible en tablas, modales y menús.
- Mantener `th`, `aria-sort` y anunciar cambios de resultados.

## 12. Qué conservar

- La navegación por rol y el cambio de etiqueta contextual («Waiting for you»,
  «Received»).
- La tabla convertida en tarjetas en móvil, con la misma información esencial.
- El detalle a dos columnas y la vista dual Main/Both/Internal.
- Los chips de estado/prioridad, el número de ticket como elemento dominante y
  la colocación actual del SLA.
- La búsqueda por número/asunto/texto y la persistencia de la posición al volver
  del detalle.

## 13. Orden de implementación sugerido

1. **Quick wins (1–2 días):** pluralización, chips de filtros, contador de
   resultados, CTA contextual, validación inline, estado vacío de SLA y
   tooltips accesibles.
2. **Sprint de tickets:** densidad móvil, composer sticky, toolbar comprensible,
   reorganización de acciones de la ficha y filtros rápidos.
3. **Sprint de administración:** menús de acciones en Users/Systems/
   Classification, navegación y guardado en Settings, editor/preview en Correos.
4. **Sprint de reporting:** presets de fecha, estado vacío explicado, gráficos
   accesibles y deltas claros.
5. **Sprint de productividad:** vistas guardadas, acciones masivas, atajos de
   teclado y búsqueda global.

La aplicación no necesita un rediseño visual grande; necesita **reducir la
carga de decisión** en cada pantalla y **hacer visible el contexto** de lo que
el usuario está filtrando, editando o esperando.

## Verificación final

- Frontend: 297 unit tests passed.
- Backend: full `go test ./...` passed.
- E2E: 307 passed, 11 skipped; includes the responsive matrix across Chromium, WebKit and Firefox.
- Production build completed.
