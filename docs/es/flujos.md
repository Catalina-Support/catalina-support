# Flujos

[English](../en/flujos.md) · **Español**

> **Estado:** as-built
> **Última actualización:** 2026-11-25
>
> **Versión 1.0.4, implementada y verificada el 2026-11-24.** El interno termina en `resuelto` y el
> cierre es compartido; el principal no se cierra con el interno pendiente; resolver el principal
> resuelve el interno; «no es un cambio de código» es una devolución con resultado `devuelto`; y la
> respuesta del solicitante sí devuelve el principal de `en espera` a `en progreso`.
>
> **Propuesta del 2026-10-30, aprobada, implementada y verificada.** La sección 3.2 permite que Soporte abra el ticket a nombre de una
> persona sin cuenta, creándola en el mismo paso. La cuenta local no recibe acceso; con AD se exige
> que la persona esté en el directorio. El recorrido y los correos no cambian.
>
> **Enmienda implementada para 1.0.0, 2026-10-14.** La sección 14 incorpora el aviso único a todo
> Soporte activo cuando un ticket llega por primera vez a prioridad crítica. No se modifica código
> antes de implementarla. El responsable la aprobó explícitamente.
>
> **Enmendado el 2026-10-07**, conforme a la propuesta aprobada del 2026-10-06: todos los correos de
> los recorridos usan el idioma global vigente al enviarse. Los grupos de destinatarios se forman
> una sola vez, sin consultar ni separar preferencias personales. Los recorridos, destinatarios y
> datos de cada aviso no cambian.
>
> **Enmendado el 2026-09-26**, al repartir las listas de tickets: donde estos recorridos decían «la
> bandeja de Soporte» o «la bandeja de Desarrollo» ahora hay **dos sitios** —**Mis tickets** (lo mío) y
> las listas del todo, **Tickets principales** y **Tickets internos**—, y **asignarse un ticket se hace
> dentro del ticket** y no desde la lista (`docs/modules/tickets.md`, decisiones 50 a 53). **Los
> recorridos y los correos no cambian**: cambia dónde se ve cada cosa.
>
> **Pasa a as-built el 2026-09-25**: los recorridos paso a paso y sus correos **están implementados y
> verificados** —el recorrido entero de un ticket, con el escalado, la devolución a Soporte y los
> siete avisos, tiene su caso de interfaz—. Se cambia el estado, no el contenido.
>
> Aprobado por el responsable el 2026-09-22, tras repasarlo en forma de preguntas mientras se
> escribía. El repaso destapó un hueco que no era de este documento sino de los dos anteriores —la
> **devolución a Soporte** que `propósito-y-alcance.md` prometía y no tenía puerta en
> `modules/tickets.md`— y de ahí salieron la **regla 8**, el cambio de la **regla 5** y el **séptimo aviso**
> por correo.
>
> Con este documento, **la cadena de producto está completa**: `auth`, `users` y `tickets` pueden
> implementarse en ese orden. Queda `ambientes.md` para el despliegue y las pruebas.

## 1. Alcance de este documento

Cuenta **paso a paso** qué pasa desde que alguien pide algo hasta que el ticket se cierra, quién
hace cada cosa, qué se ve en la pantalla, qué correo sale y qué queda en el historial. Es el
documento que se lee para construir las pantallas y los correos.

Da por escritos los permisos (`docs/usuarios-y-permisos.md`), los estados, las transiciones y los
endpoints (`docs/modules/tickets.md`) y el producto (`docs/propósito-y-alcance.md`). **No los repite**: si
algo se contradice, mandan esos tres.

Está **as-built**: describe los recorridos y correos que ejecuta hoy la aplicación.

## 2. Cómo leerlo

Cada flujo lleva lo mismo, en el mismo orden:

| | |
| --- | --- |
| **Quién** | Los papeles que intervienen |
| **Paso a paso** | Lo que ocurre, en orden |
| **Se ve** | Lo que cambia en la pantalla |
| **Correo** | Qué aviso sale y a quién |
| **Historial** | Qué queda registrado |

Una regla que vale para todos: **el correo es un aviso, no la acción**. Si un aviso no sale, lo que
el flujo cuenta ya ha pasado (docs/arquitectura.md, sección 9).

## 3. Alta de un ticket

**Quién**: el usuario, o Soporte en su nombre.

### 3.1 Lo crea el usuario

1. Entra y pulsa «Nuevo ticket».
2. Escribe **asunto** y **descripción**, **elige la categoría** —es obligatoria: sin ella no hay ticket
   (`docs/modules/tickets.md`, decisión 65)—, pone las **etiquetas** que quiera y adjunta lo que tenga
   (capturas, sobre todo). La categoría la puede corregir Soporte después; las etiquetas, también.
3. Guarda.

**Se ve**: el ticket aparece en «Mis tickets» del solicitante con su número (`ACME-2026-0042`), en
estado `nuevo`, y **ya asignado al técnico al que le tocaba el turno** —así que ese técnico lo tiene
también en **su** «Mis tickets», y los demás lo ven en **Tickets principales**, que es la lista de
todo lo que hay (2026-09-26).

**Correo**: **al técnico asignado**, «Ticket nuevo: ACME-2026-0042», con el asunto y el enlace. Si no
hay ningún técnico activo, el ticket se queda sin responsable y **no se avisa a nadie**: aparece en
**Tickets principales** para que alguien lo coja, y queda en el log.

**El reparto es por turnos** entre los técnicos activos, y vale también para los tickets que crea
Soporte en nombre de otro (`docs/modules/tickets.md`, sección 3.3). Se puede reasignar a mano
después.

**Historial**: `creado`, con el usuario como actor.

### 3.2 Lo crea Soporte en nombre de otro

Igual, con dos diferencias: Soporte **elige al solicitante** (la persona a la que está ayudando) y
el ticket queda con **creador** y **solicitante** distintos.

**Si la persona no tiene cuenta**, Soporte escribe también su nombre y apellidos. Con el método
local se crea una cuenta `usuario` **sin contraseña y sin correo de alta**: sirve para identificarla
y avisarla, pero **no le da acceso**. Con AD la persona tiene que estar en el directorio y la cuenta
se crea o vincula desde allí; con Keycloak tiene que existir ya en el reino. El ticket y la cuenta
se crean en el mismo paso (`docs/modules/tickets.md`, sección 35; `docs/modules/users.md`, sección
18).

**Se ve**: el ticket aparece en **Tickets principales** —la lista de todo lo que hay—, en el «Mis
tickets» del técnico al que le tocó el turno y **también en «Mis tickets» del solicitante** cuando
tenga acceso, porque es su ticket: lo verá y podrá responder.

**Correo**: a Soporte, igual que en 3.1. **Al solicitante no se le avisa de que se ha creado**: no lo
creó él, y un correo diciendo «has creado un ticket» sería ruido. Sí recibe los avisos posteriores
del ticket, que es lo que dice el producto.

## 4. Triaje y atención en Soporte

**Quién**: Soporte.

1. Soporte ve el ticket nuevo —en **Tickets principales** si no es suyo, o en **Mis tickets** si le
tocó el turno— y **lo lee**.
2. **Se lo asigna desde el propio ticket**, con el selector de responsables de su ficha (o lo comenta
y pregunta al usuario antes de nada).
3. Pasa el ticket a **`en progreso`** mientras lo trabaja.

De ahí salen tres caminos, y **Soporte elige**:

### 4.1 Se resuelve sin escalar

4. Soporte pasa el ticket a **`resuelto`** y escribe qué se hizo.
5. Soporte —o el usuario— lo **cierra**.

**Correo**: al usuario, «Tu ticket ACME-2026-0042 está resuelto» y después «…se ha cerrado».

### 4.2 Hace falta algo del usuario

4. Soporte pasa el ticket a **`en espera`** y pregunta en la conversación.
5. El usuario responde cuando puede.
6. Soporte **resuelve desde `en espera`** (no hace falta pasar por `en progreso`) o **escala**.

**Correo**: al usuario, el cambio a `en espera` («necesitamos algo de ti»). Es el único aviso que
existe para pedirle algo: no hay recordatorios ni plazos.

**El estado sí cambia solo cuando el usuario escribe**: un comentario nuevo del solicitante en un
principal `en espera` lo devuelve a `en progreso` en la misma transacción, y deja el historial con
el solicitante como actor. No se manda un correo extra por esa reactivación.

### 4.3 No se puede resolver: se escala

Ver la sección 5.

### 4.4 El ticket no debía existir

Si es un duplicado, una prueba o algo creado por error, Soporte —o el usuario, si es suyo— **lo
cierra sin resolverlo**. No hay estado `cancelado`: el historial dice que se cerró sin pasar por
`resuelto`, y eso es toda la diferencia que hace falta.

## 5. Escalado a Desarrollo

**Quién**: Soporte escala. Desarrollo recibe.

1. Soporte **escala** el ticket y **escribe el motivo**: qué se probó, qué se descartó y qué hace
   falta. **El motivo es obligatorio**: sin él, el escalado es «pásalo tú».
2. El sistema **crea el ticket interno** (`INT-ACME-2026-0042`) con ese motivo, en estado `nuevo`.
3. El principal pasa a **`escalado`**.

**Se ve**: el principal sigue en las listas de Soporte, ahora en `escalado`; el interno aparece en
**Tickets internos** —y en el «Mis tickets» de Desarrollo cuando tiene responsable—. Al ser la
primera escalación, el interno nace.

**Correo**: a Desarrollo, «Escalado: INT-ACME-2026-0042», con el motivo.

**Historial**: `escalado` en los dos tickets, con Soporte como actor.

**Cómo se lee el interno**: Desarrollo lee el principal (la conversación con el usuario incluida)
pero **no escribe en él**. Todo lo que tenga que decir va en el interno, y es Soporte quien decide
qué traslada al usuario.

## 6. Trabajo en Desarrollo

**Quién**: Desarrollo.

1. Ve el interno —en **Tickets internos** o en **Mis tickets** si ya es suyo—, **se lo asigna desde el
   propio ticket** y lo pasa a **`en progreso`**.
2. Si al mirarlo cree que **no es un cambio de código** —es algo que Soporte puede resolver—, lo
   **resuelve con resultado `devuelto`** y un comentario que lo explique. **El principal vuelve a
   manos de Soporte** (regla 8), y Soporte recibe el mismo aviso de «ha vuelto a tu bandeja». El
   interno no se cierra: queda `resuelto` y su `closed_at` compartido llegará al cerrar el principal.
3. Si necesita algo de Soporte (una prueba, un dato, una confirmación), pasa el interno a
   **`en espera`** y lo pide en la conversación.

**Se ve**: el principal pasa a **`en progreso`** mientras el interno está `en espera`: lo que se
espera es cosa de Desarrollo, y el usuario no tiene por qué ver el ticket como «escalado» para
siempre.

**Correo**: **a Soporte**, «Desarrollo necesita algo en INT-ACME-2026-0042». Es el único aviso que
avisa hacia dentro del nivel 2, y sin él el ticket puede quedarse parado esperando a alguien que no
sabe que le toca.

4. Cuando Soporte responde, el interno vuelve a `en progreso`.
5. Desarrollo **resuelve** el interno, con un comentario que explica qué se hizo. Ese comentario lo
   lee Soporte, no el usuario: vive en el ticket interno.

**Se ve**: el principal vuelve a **`en progreso`**, en la bandeja de Soporte. El caso no se cierra
desde Desarrollo: **vuelve al nivel 1**, que es quien habla con el usuario.

**Correo**: **a Soporte**, «El ticket ACME-2026-0042 ha vuelto a tu bandeja». Sin este aviso, un caso
que Desarrollo ya terminó puede quedarse sin explicar al usuario.

6. **Soporte lee el interno**, escribe en el principal qué se hizo —en palabras del usuario, no notas
   técnicas— y **resuelve** el principal.

**Correo**: al usuario, «Tu ticket ACME-2026-0042 está resuelto». Y desde ahí, lo cierra Soporte o el
propio usuario.

**Por qué el último paso es de Soporte**: Desarrollo no tiene contacto con el usuario, así que la
explicación que él lee no puede salir del ticket interno. Es la regla 5, y es la razón de que
Desarrollo no resuelva el principal.

## 7. Cierre y reapertura

### 7.1 Cierre

**Quién**: Soporte o el solicitante.

1. El principal está `resuelto`.
2. Soporte —o el usuario— **lo cierra**.

**Correo**: al usuario, «Tu ticket se ha cerrado».

**El interno no se cierra.** Su ciclo termina en `resuelto`; el cierre del principal marca
`closed_at` en el interno y la pantalla lo enseña como cerrado, pero no cambia su estado almacenado.
**El principal no se cierra mientras el interno no esté resuelto**: la interfaz no ofrece cerrar y
el backend responde `tickets.close.internalPending` si se intenta.

### 7.2 Reapertura

**Quién**: Soporte o el solicitante, sobre un ticket `cerrado`.

1. Se reabre: el principal vuelve a **`en progreso`**.
2. Se limpian `resolved_at` y `closed_at` del principal, y `closed_at` del interno: la pantalla no
   puede decir «resuelto el…» con una fecha de la vez anterior. El historial conserva cuándo pasó
   cada cosa.
3. El interno sigue `resuelto`; si hay que seguir trabajándolo, Desarrollo lo reabre a
   `en progreso` y el principal **no** cambia.

**Para volver a escalar hay que reabrir primero**: un ticket cerrado no se escala.

## 8. Re-escalado

**Quién**: Soporte, sobre un principal en `resuelto` (o ya reabierto).

1. Soporte **vuelve a escalar**, con su motivo otra vez.
2. El **mismo ticket interno** —no uno nuevo— vuelve a **`en progreso`**, aunque estuviera `resuelto`
   o con el cierre compartido del principal.
3. El principal pasa a `escalado`; si venía de `resuelto`, se limpia `resolved_at`.

**Correo**: a Desarrollo, el aviso de escalado **otra vez**: el trabajo ha vuelto a aparecer, y eso
es lo que el aviso significa.

## 9. Lo que se decidió al repasar este documento

Al escribirlo salió un hueco que no era de este documento, sino de los dos anteriores: las reglas de
sincronización **no tenían puerta para la «devolución a Soporte»** que `docs/propósito-y-alcance.md`
promete —el caso en que Desarrollo mira el interno y concluye que no es un cambio de código—, y
tampoco decían quién explica al usuario qué se hizo. Las dos cosas obligaron a enmendar
`docs/propósito-y-alcance.md` y `docs/modules/tickets.md`.

| # | Decisión | Quedó así |
| --- | --- | --- |
| 1 | **La devolución a Soporte** | **No es un cambio de código** resuelve el interno con resultado `devuelto` (no lo cierra) y **devuelve el principal a `en progreso`** si estaba escalado. Es la **regla 8**, actualizada en 1.0.4 |
| 2 | **Quién resuelve el principal** | **Soporte, siempre**, y manualmente. El interno resuelto devuelve el principal a `en progreso` si estaba escalado; nunca lo resuelve. El principal no se cierra con el interno pendiente |
| 3 | **Comentar en un ticket cerrado** | No se puede: para seguir hablando hay que reabrirlo |
| 4 | **Plazo para reabrir** | Ninguno: se puede reabrir un ticket cerrado haga el tiempo que haga |
| 5 | **El ticket creado en nombre de otro** | Lo ve el solicitante en «Mis tickets» y no recibe aviso de su creación: no lo creó él |
| 6 | **El formato de los correos** | Texto plano, con el número, el asunto y el enlace |
| 7 | **El aviso a Soporte cuando el ticket vuelve** | **Séptimo aviso**: cubre los caminos por los que el principal vuelve a Soporte (Desarrollo resolvió el interno con `trabajo`, o lo devolvió con `devuelto`) |
| 8 | **Asignarse el interno** | Desarrollo puede asignarse los internos, y Soporte puede asignárselos a alguien |
| 9 | **Dónde se asignan los tickets** | **Dentro del ticket**, en su ficha: en el principal reasigna Soporte a cualquier técnico, y en el interno Soporte y Desarrollo a cualquier desarrollador. **La bandeja no asigna** (decisión del responsable, 2026-09-26) |

## 10. Lo que NO se automatiza

Nada de lo que sigue existe, y está escrito para que no se dé por hecho:

- **Recordatorios por plazo**: si un ticket lleva días `en espera`, nadie lo recuerda por correo.
- **Escalado automático por tiempo**: un ticket no sube a Desarrollo porque se haya tardado.
- **Cierre automático**: un ticket `resuelto` no se cierra solo pasados unos días.
- **Aviso a Desarrollo por cada comentario de Soporte**: sólo por el escalado.
- **Reapertura automática** cuando el usuario responde: si el ticket está cerrado, hay que reabrirlo.

## 11. Flujos que no están aquí

- **Cuentas**: alta, primer acceso, olvido y reseteo de contraseña, y la convivencia de los tres
  métodos de entrada. Están en `docs/usuarios-y-permisos.md`, secciones 4 a 9.
- **Despliegue y pruebas**: van en `docs/ambientes.md`.

## 12. Qué habilita este documento

Con este documento aprobado, **la cadena de producto está completa**: `auth`, `users` y `tickets`
pueden implementarse en ese orden, y las pantallas y los correos tienen su recorrido escrito. Queda
`ambientes.md` para el despliegue y las pruebas, que es el último.

## 13. Idioma único en todos los avisos

Los avisos y correos de los seis recorridos no cambian de momento, destinatarios ni datos. Cambia
únicamente la elección de plantilla: cada envío usa el idioma global que esté activo al enviarse.
Cuando hay varias personas, se envía un solo grupo y ya no se separa por idioma de cuenta.

Un cambio global sólo entra en vigor después de confirmar las once traducciones, de modo que ningún
recorrido puede mandar una mezcla de idiomas. El responsable lo confirmó el 2026-10-06. El repaso
confirmó que una sesión abierta adopta el cambio en su siguiente petición y que ningún flujo conserva
un idioma personal. La regla se implementó y verificó el 2026-10-07.

## 14. Primera llegada a prioridad crítica

Crear un ticket crítico o cambiar uno abierto desde baja, media o alta a crítica genera un único
aviso durante toda la vida del principal. Lo reciben todas las cuentas activas de Soporte. Bajar la
prioridad y volver a crítica no repite el envío; guardar crítica sobre crítica tampoco.

Primero se guardan prioridad e historial y después se intenta enviar. Si el correo falla, la API
confirma el cambio y además comunica el fallo del aviso para que la persona no crea que se envió.
No hay reintento automático ni cola nueva. Este aviso no asigna, escala, cambia estado ni altera los
avisos existentes.


## 15. Flujo 1.0.4: cierre compartido y devolución

**Implementado y verificado el 2026-11-24.**

1. El interno no tiene `cerrado`: termina en `resuelto`. Si Soporte resuelve el principal con el
   interno abierto, este pasa a `resuelto` con resultado `cierre_principal`.
2. El principal no se cierra mientras el interno no esté resuelto. Cuando se cierra, el interno
   recibe `closed_at` y se presenta como cerrado sin cambiar su estado.
3. «No es un cambio de código» deja el interno en `resuelto` con resultado `devuelto` y pide
   explicación. No cuenta como resolución de Desarrollo.
4. La vuelta manual del principal `resuelto → en progreso` es de Soporte; el primer `resuelto`
   queda en el historial.
5. Un movimiento posterior del interno no cambia un principal `resuelto`; si el interno se reabre,
   el cierre del principal vuelve a quedar bloqueado hasta que se resuelva.


## 16. Recorrido completo, permisos y diagrama

[Diagrama de estados](flujos-tickets.drawio) · formato draw.io, junto a este documento.

### 16.1 Un caso que pasa por todos los estados

El mismo ticket puede recorrer los seis estados del principal y los cuatro del interno. Este es el
recorrido mínimo, con una sola vuelta por cada estado:

| # | Quién | Acción | Tipo | Dónde | Resultado |
| --- | --- | --- | --- | --- | --- |
| 0 | Usuario | Crea el ticket | Manual | Principal | `nuevo` |
| 1 | Soporte | Empieza a trabajarlo | Manual | Principal | `en progreso` |
| 2 | Soporte | Pide información al usuario | Manual | Principal | `en espera` |
| 3 | Solicitante | Responde con un comentario | **Automático** | Principal | `en espera → en progreso` |
| 4 | Soporte | Escala con motivo | Manual | Principal + interno | `escalado`; interno `nuevo` |
| 5 | Desarrollo | Empieza el interno | Manual | Interno | `nuevo → en progreso` |
| 6 | Desarrollo | Pide algo a Soporte | Manual | Interno | `en progreso → en espera`; **el principal pasa automáticamente a `en progreso`** |
| 7 | Soporte | Responde en el interno | Manual | Interno | `en espera → en progreso` |
| 8 | Desarrollo | Resuelve el trabajo | Manual | Interno | `resuelto` (`trabajo`) |
| 9 | Soporte | Resuelve el principal | Manual | Principal | `resuelto`; el interno ya estaba resuelto |
| 10 | Soporte o solicitante | Cierra el principal | Manual | Principal | `cerrado`; **el interno recibe `closed_at` automáticamente** |
| 11 | Soporte o solicitante | Reabre el principal | Manual | Principal | `cerrado → en progreso`; **el interno pierde `closed_at` automáticamente** y sigue `resuelto` |

Estados visitados: principal `nuevo`, `en progreso`, `en espera`, `escalado`, `resuelto` y
`cerrado`; interno `nuevo`, `en progreso`, `en espera` y `resuelto`. El interno **no guarda**
`cerrado`: en el paso 10 se presenta como cerrado porque su `closed_at` está puesto, pero sigue
siendo `resuelto`.

Variantes que no forman parte del recorrido mínimo:

- **Devolución**: en el paso 5 o 7, Desarrollo o Soporte resuelven con resultado `devuelto`; el
  interno queda `resuelto` y el principal vuelve a `en progreso` si estaba `escalado`.
- **Vuelta manual**: después del paso 9, Soporte puede devolver el principal de `resuelto` a
  `en progreso` sin cerrarlo. El historial conserva el primer `resuelto`.
- **Reapertura del interno**: después de `resuelto`, Desarrollo puede devolverlo a `en progreso`;
  el principal no cambia, aunque esté `resuelto`.

### 16.2 Quién puede mover estados

| Acción | Usuario solicitante | Soporte | Desarrollo | Administrador | Automático |
| --- | --- | --- | --- | --- | --- |
| Crear el principal | ✅ | ✅ (en nombre de otro) | ✅ | — | — |
| `nuevo → en progreso` | — | ✅ | — | — | — |
| `en progreso → en espera` | — | ✅ | — | — | — |
| `en espera → en progreso` | — | ✅ | — | — | ✅ al comentar el solicitante |
| Escalar | — | ✅ | — | — | — |
| `resuelto → escalado` | — | ✅ | — | — | — |
| Resolver el principal | — | ✅ | — | — | — |
| `resuelto → en progreso` | — | ✅ | — | — | — |
| Cerrar el principal | ✅ (el suyo) | ✅ | — | — | — |
| Reabrir el principal | ✅ (el suyo) | ✅ | — | — | — |
| Interno `nuevo → en progreso` | — | — | ✅ | — | — |
| Interno `en progreso → en espera` | — | — | ✅ | — | — |
| Interno `en espera → en progreso` | — | ✅ | ✅ | — | — |
| Interno → `resuelto` (`trabajo`) | — | — | ✅ | — | — |
| Interno → `resuelto` (`devuelto`) | — | ✅ | ✅ | — | — |
| Interno `resuelto → en progreso` | — | — | ✅ | — | — |
| Interno `cerrado` | — | — | — | — | ✅ al cerrar el principal |
| Resolver el interno al resolver el principal | — | — | — | — | ✅ `cierre_principal` |

Asignar responsable **no cambia el estado**: en el principal lo hace Soporte; en el interno,
Soporte y Desarrollo. El cierre del principal exige que no haya interno o que esté `resuelto`; si
no, responde `tickets.close.internalPending`.

### 16.3 Quién puede comentar

| Comentario | Usuario solicitante | Soporte | Desarrollo | Administrador |
| --- | --- | --- | --- | --- |
| Principal, público | ✅ (sólo el suyo) | ✅ | ❌ | ❌ |
| Principal, nota privada | ❌ | ✅ | ✅ | ❌ |
| Interno | ❌ | ✅ | ✅ | ❌ |
| Principal cerrado | ❌ | ❌ | ❌ | ❌ |
| Interno con cierre compartido | ❌ | ❌ | ❌ | ❌ |

Desarrollo **no publica en el principal**: si comenta allí, el backend fuerza la nota privada. El
Usuario no puede escribir en el interno ni elegir nota privada. El Administrador lee y no comenta.
