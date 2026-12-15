# Development flow

[Incident flow](incident-flow.md) · [State diagram](flujo_desarrollo.drawio)

## 1. Purpose

Development requests are software changes, improvements or work that belongs to the Development team
from the start. They are not incidents waiting for triage. The requester opens a ticket, chooses
**Development**, and Development owns it from that moment.

## 2. Creation and numbering

- The requester chooses Incident or Development when opening the ticket. If only one type is active,
  the type is fixed and cannot be changed.
- Development tickets are created with their own prefix and yearly sequence, for example
  `DEV-2026-0001`. Incident numbers are independent.
- Prefixes and the default type are configured by the Administrator. Disabling a type does not hide
  existing tickets or change their numbers.
- A Development ticket is a main ticket only. It has no internal ticket and no escalation reason.
- It is assigned directly to an active Development technician by round robin. If none is available,
  it remains unassigned in the Development queue.
- The requester receives the normal creation notice. Support is not notified.

## 3. States

| From | To | Who | Type |
| --- | --- | --- | --- |
| — | `nuevo` | Requester or Development | Manual |
| `nuevo` | `asignado` | Automatic or Development | First assignment |
| `asignado` | `en progreso` | Development | Manual |
| `nuevo` | `en progreso` | Development | Manual |
| `asignado` | `cerrado` | Development or Administrator | Manual |
| `en progreso` | `en espera` | Development | Manual |
| `en espera` | `en progreso` | Development, or automatically when the requester comments | Manual/Auto |
| `en progreso` | `resuelto` | Development | Manual |
| `en espera` | `resuelto` | Development | Manual |
| abierto | `cerrado` | Development or requester | Manual |
| `resuelto` | `cerrado` | Development or requester | Manual |
| `resuelto` | `en progreso` | Development | Manual |
| `cerrado` | `en progreso` | Development | Manual |

There is no `escalado`, no internal ticket, no `devuelto` and no `cierre_principal` in this flow.
`asignado` means that a Development technician already has the ticket but work has not started.
Closing does not have an internal-pending guard because there is no internal ticket.

## 4. Conversation and permissions

- Development can write public comments or private notes on the ticket. The requester only writes public comments.
- Support can read Development tickets in the global `/tickets` list and comment there, with attachments, but cannot edit, assign, tag, change priority or move them.
- The Administrator reads and writes all tickets, can create and assign them, and is the only role that can reclassify them.
- Development can assign a Development technician, move states, resolve, close and reopen. The Administrator can do the same and also create tickets.
- Only Development closes or reopens the ticket. When Development is waiting for an answer, a new
  requester comment moves the ticket back to `en progreso`.
- A new public comment sends the comment notice: a requester comment notifies the assigned
  Development technician (or the active Development team when there is no active assignee) and the
  main observers; a staff comment notifies the requester and the responsible staff. A private note
  uses the private notice and never reaches the requester.

## 5. Reclassification

A wrong type is corrected by an Administrator:

1. The current ticket is closed as **reclassified**; it keeps its number and full history.
2. A new ticket is created with the target type and its new number.
3. The new ticket copies subject, description, description attachments, priority, classification,
   tags and requester. Comments and history are not copied.
4. Both tickets are linked through `previous_ticket_id`.
5. The new ticket starts in `nuevo`, assigned to the target team, with a first private comment from
   the Administrator linking to the previous ticket.

The previous ticket remains closed and immutable. The new ticket is the active one. The full
technical contract is in [tickets](modules/tickets.md).

## 6. What Development does not do

- It does not resolve the requester's incident flow.
- It does not use internal tickets.
- It does not escalate to Support. If the request is not development work, the Administrator
  reclassifies it to Incident; if work already started, the old ticket is closed as reclassified and
  a new Incident is created.

## 1.0 Systems

- The ticket uses a **System**, not a Category.
- Tags can be **global Development tags** or tags of the selected system; both are maintained by
  Development or the Administrator.
- The requester does not close or reopen the ticket; that belongs to Development.
- Reclassification from Incident to Development requires choosing a system.

## Document control

> **State:** as-built
> **Last updated:** 2026-11-25
>
> **Version 1.0.** Development is a separate flow. It uses one main ticket, no internal ticket, no
> escalation and a direct public conversation between Development and the requester. Support does not
> participate in or access these tickets.

> **Version 1.4 amendment, implemented on 2026-12-11.** Support can read Development tickets and
> comment there, including attachments, but cannot edit, assign, tag, change priority or move them.
> Development writes and moves Development tickets; the Administrator can do everything and can
> create Development tickets. The current matrix is `docs/users-and-permissions.md`, section 3.
