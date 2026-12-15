# Kanban: the Development board

## 1. Purpose and scope

The Kanban module is the working board of the Development team. It shows the two ticket families
Development works on:

- **Development tickets**: main tickets with `request_type = development`, the only family that can
  be created directly from the board.
- **Internal Incident tickets**: `internal_tickets` whose main ticket has `request_type = incident`.

It does not show Incident main tickets owned by Support. The board is an operational view: it groups
tickets by state, shows the assigned person, priority, tags and the inherited SLA, and lets a
Development user move a ticket through the transitions the tickets module already allows.

The board is **not** a second ticket editor. Comments, attachments, history, editing and escalation
continue in the ticket detail. The board opens that detail when a card is clicked.

This document is `as-built`: it describes the implemented board and its verification.

## 2. Access and permissions

| Role | Board | Move cards | Assign |
| --- | --- | --- | --- |
| User | No | — | — |
| Support | No | — | — |
| Development | Yes | Yes | Yes |
| Administrator | Yes | Yes | Yes |
| Support + Admin | Yes | Yes, through the Admin capability | Yes |
| Development + Admin | Yes | Yes | Yes |

- The Administrator sees **the same board** as Development, not the Support queue and not all main
  tickets.
- Any Development user may move any card on the board, regardless of who is assigned. This is the
  current permission matrix: Development writes internal Incident and Development tickets.
- The board does not create a new permission. The backend of the tickets module remains the
  authority for each movement; the board only offers the movements that role can make now.
- The route and the menu entry are convenience. A Support user who types `/kanban` or calls
  `/api/kanban` receives `403`.

## 3. Columns and states

| Column | Keys | Stored state | Notes |
| --- | --- | --- | --- |
| **Pending** | `pending` | `new`, `assigned` | Merged. The card shows “Unassigned” or the assignee. It is a source column: it is never a drop target. |
| **In progress** | `progress` | `in_progress` | Work has started. |
| **Waiting** | `waiting` | `waiting` | Development waits for the requester; on an internal ticket it waits for Support. |
| **Resolved** | `resolved` | `resolved` | On an internal ticket it means Development finished; the main ticket may still be open. |
| **Closed** | `closed` | `closed` | Always visible. Shows every closed ticket that matches the filters; no 30-day window. On an internal ticket it is read-only because Support closes the main ticket. |

- The board never shows `escalated`. That state belongs to Incident main tickets, which are outside
  the board.
- `assigned` is reached by assignment, not by choosing it. A card in `new` becomes `assigned` inside
  the Pending column when it receives an assignee; it does not change column.
- There is no transition back to `new` or `assigned`. Pending is therefore one-way: no card can be
  dragged into it.
- An internal ticket presented as `closed` is a projection: the row remains `resolved` and
  `internal_tickets.closed_at` is set when the main ticket closes. It cannot be moved, reopened or
  closed from the board.
- A Development ticket closed from the board can be reopened to In progress.

## 4. Board behavior

### 4.1 Default view

- It opens with **all tickets of the team** and the five columns, including Closed.
- The order inside every column is priority (critical, high, medium, low) and then the most recently
  updated first. The order is automatic; there is no manual reordering in 2.0.
- The four active columns show up to **25 cards**; the header shows the total and the rest is
  consulted in Tickets. The **Closed** column shows its total and loads the remaining tickets
  incrementally when the column is scrolled to the end. It also offers a **Load more** button as the
  keyboard-accessible fallback.
- The board refreshes when it opens, when **Refresh** is pressed and when the tab becomes visible
  again. It does not poll and it has no real-time updates.
- A refresh does not interrupt an active drag or an open dialog.

### 4.2 Filters

| Filter | Values | Effect |
| --- | --- | --- |
| Type | All, Development, Internal | Limits the families shown. With Internal, the create button is hidden because the board only creates Development tickets. |
| Mine | On/off | Only cards assigned to the signed-in user. It is the assignment, not watching, requesting or commenting. |
| Priority | All, Low, Medium, High, Critical | One priority at a time. |
| Search | Text | Number, subject, escalation reason, category and tags, as in the tickets list. |

- The filters live in the URL (`type`, `mine`, `priority`, `q`) so a refresh or a shared
  link keeps the same board.
- Changing a filter reloads the board; typing in the search field is debounced.
- An unknown type or priority is rejected with `400`.

### 4.3 Card

Each card carries:

- The family: **Development** or **Internal**.
- The number (`DEV-…` or `INT-…`).
- The subject.
- The priority.
- The assignee, or **Unassigned**.
- The ticket tags.
- On internal cards, the main ticket number and the inherited SLA clock. Development tickets have
  no SLA and show no clock.
- On Development cards with user stories, `2/5 historias` / `2/5 stories`: the done/total story
  progress. It is read-only on the board.
- On hover or keyboard focus, the **More actions** button.

The card does not carry the description, comments, attachments or AI summaries. Clicking it opens
`/tickets/{number}`. A click that follows a drag does not open the detail.

### 4.4 Drag and drop

- A card can be dragged only when the backend sent at least one allowed move for it.
- On drag over a column, the board checks whether the column's target state is in `card.moves`.
  Pending has no target state and never accepts a drop.
- Dropping on an allowed column does one of two things:
  - If the move needs no text, it is applied immediately.
  - If it needs a comment or a resolution result, the move dialog opens.
- Dropping on a column that is not allowed shows “That status change is not possible” and does not
  call the API.
- After a successful move the board reloads the affected data and shows a confirmation toast.
- After a failed move the board shows the translated error and reloads, so the card does not stay in
  a state the server did not accept.

### 4.5 Card menu

The **More actions** button opens an accessible dialog with:

- **Open ticket**: navigates to the ticket detail.
- **Assign**: opens the assignee selector with the active Development accounts. The current assignee
  is preselected. This is how a `new` card becomes `assigned` without leaving Pending.
- **Move to…**: lists only the states in `card.moves`. Each choice follows the same rules as a drop.
  This is the alternative for touch devices and keyboard users.

### 4.6 Move dialog

- The title says which state the ticket moves to.
- **Comment** is required when the move requires it: closing always, resolving always in the board,
  and returning an internal ticket to Support always.
- **Resolution** is shown only when the move is an internal resolution. The options come from the
  backend: `work` and `returned` from In progress or Waiting; only `returned` from Pending.
- The confirm button is disabled while the request is running.
- A missing required text is shown next to the field and is also rejected by the backend.
- Closing an internal ticket is not offered; the internal ticket reaches Resolved and Support closes
  the main ticket.

### 4.7 Empty, loading and error states

- **Loading**: the board keeps its layout and shows a compact skeleton in each column.
- **Empty column**: “No tickets”.
- **No results after a filter**: the empty columns and a short explanation.
- **Load error**: a notice above the board with **Retry**; previous data is kept when it exists.
- **Move or assign error**: a toast with the translated key and a reload of the board.
- **No active Development accounts**: the assign dialog explains it and does not offer an empty
  selector.

## 5. Creating a ticket from the board

- The header has **New Development ticket**, except when the Type filter is Internal.
- It opens the existing creation screen at `/tickets/new?from=kanban&type=development`.
  The creation screen preselects Development when that type is active; if it is not, it falls back
  to the configured default.
- After a successful creation it returns to `/kanban`. If an attachment fails, it stays on the
  creation screen with the existing message, because the ticket already exists.
- The board does not create internal Incident tickets: they are born from the escalation of an
  Incident main ticket.
- The return path is an enum (`from=kanban`), not an arbitrary URL.

## 6. Data model and dependencies

The module has **no tables**. It reads and moves through the `tickets` module:

- `tickets.List` with the board filters.
- `tickets.BoardMoves` to know which movements the current role can make.
- `tickets.MoveWithResolution`, `tickets.Reopen` and `tickets.Assign` to act.
- `tickets.Assignees` for the Development accounts.

The module is wired in `main.go` through an interface declared in the Kanban service and an adapter
that translates between the two modules. The Kanban module does not read the tickets tables.

### 6.1 Tickets support added for the board

The tickets module gains these internal filters and helpers. They do not change the public ticket
API or the state model:

- `AssigneeID *int64`: filters by assignee without the Support inbox rule that forces Incident-only.
  This is what makes “Mine” work for Support + Admin across both families.
- `SkipSummaries bool`: avoids computing the two AI summaries on board queries, which do not show
  them.
- `Order = "board"`: priority and then `updated_at DESC`, with a stable tie-breaker.
- `BoardMoves(ticket, actor)`: the matrix of board movements.
- `KanbanClosed(filters, actor)`: returns one page of closed tickets from both board families with
  the board order, used by the Closed column.

## 7. API

All routes require a signed-in session and the Development role or the Admin capability. Errors use
the global `{"error":"key"}` shape.

### `GET /api/kanban/board`

Query:

| Parameter | Values | Default |
| --- | --- | --- |
| `type` | empty / `development` / `internal` | empty: both |
| `mine` | `1` | off |
| `priority` | `low` / `medium` / `high` / `critical` | empty: all |
| `q` | text, at most 200 characters | empty |

Response:

```json
{
  "columns": [
    { "key": "pending",  "states": ["new", "assigned"], "total": 3, "cards": [] },
    { "key": "progress", "states": ["in_progress"],    "total": 1, "cards": [] },
    { "key": "waiting",  "states": ["waiting"],        "total": 0, "cards": [] },
    { "key": "resolved", "states": ["resolved"],       "total": 0, "cards": [] },
    { "key": "closed",   "states": ["closed"],         "total": 40, "cards": [] }
  ],
  "limit": 25,
  "generatedAt": "2026-12-12T15:00:00Z"
}
```

The `closed` column is always present. Its `total` is every closed ticket matching the filters, and
`cards` is only the first page.

A card:

```json
{
  "number": "DEV-2026-0001",
  "internal": false,
  "requestType": "development",
  "subject": "Add the export button",
  "state": "in_progress",
  "priority": "high",
  "assignee": { "id": 2, "name": "Ada", "lastName": "Lovelace" },
  "tags": ["reports"],
  "parent": "IN-2026-0001",
  "sla": {
    "totalSeconds": 86400,
    "remainingSeconds": 7200,
    "notice1Seconds": 28800,
    "notice2Seconds": 7200,
    "notice1Sent": true,
    "notice2Sent": false,
    "paused": false,
    "finalized": false,
    "pausedReason": ""
  },
  "updatedAt": "2026-12-12T14:00:00Z",
  "storyProgress": { "done": 2, "total": 5 },
  "moves": [
    { "to": "waiting",  "requiresComment": false, "resolutions": [], "reopen": false },
    { "to": "resolved", "requiresComment": true,  "resolutions": ["work", "returned"], "reopen": false }
  ]
}
```

- `assignee`, `parent`, `sla` and `storyProgress` are omitted when not applicable. `sla` and
  `parent` exist only on internal tickets; `storyProgress` only on Development tickets with
  stories.
- `tags` and `moves` are always arrays, never `null`.
- `total` counts every matching ticket in that column, not only the returned cards.
- `storyProgress` is the same read-only count in board and card responses (move, reopen, assign).
  The board computes it in one grouped query for the page.

### `GET /api/kanban/closed`

Returns one incremental page of the Closed column. It takes the same `type`, `mine`, `priority` and
`q` filters, plus `offset` and `limit` (default 25, maximum 100).

```json
{
  "cards": [],
  "total": 40,
  "offset": 25,
  "limit": 25,
  "hasMore": false
}
```

`total` is every closed ticket matching the filters. The screen appends each page to the Closed
column as the user scrolls; the button is the same load for keyboard users.

### `GET /api/kanban/assignees`

```json
{ "assignees": [{ "id": 2, "name": "Ada", "lastName": "Lovelace" }] }
```

It returns only active Development accounts.

### `POST /api/kanban/{number}/move`

Body:

```json
{ "to": "resolved", "comment": "…", "resolution": "work", "reopen": false }
```

- `to` is one of `in_progress`, `waiting`, `resolved`, `closed`.
- `reopen` is true only with `to = in_progress`; it calls the ticket reopen action.
- `resolution` is accepted only on an internal resolution and is `work` or `returned`.
- Closing always requires a comment. Resolving in the board also requires a comment. Returning an
  internal ticket requires a comment.
- Response: `{ "card": { … } }`.

### `POST /api/kanban/{number}/assign`

Body:

```json
{ "assigneeId": 2 }
```

Response: `{ "card": { … } }`.

### `POST /api/kanban/{number}/reopen`

No body. Response: `{ "card": { … } }`.

### Error keys

| Status | Key |
| --- | --- |
| 400 | `kanban.filter.type`, `kanban.filter.priority`, `kanban.request.invalid` |
| 403 | `auth.forbidden` |
| 404 | `tickets.notFound` |
| 422 | `tickets.transition.notAllowed`, `tickets.state.unknown`, `tickets.cierre.sinComentario`, `tickets.comment.required`, `tickets.devolution.commentRequired`, `tickets.resolution.unknown`, `tickets.assignee.unknown`, `tickets.closed` |
| 500 | `kanban.unavailable` |

## 8. Board movement matrix

`BoardMoves` is computed by the tickets module and travels in each card. It is the single source of
truth for the screen.

### Internal Incident

| From | To | Comment | Resolution |
| --- | --- | --- | --- |
| `new`, `assigned` | `in_progress` | no | — |
| `new`, `assigned` | `resolved` | yes | `returned` |
| `in_progress` | `waiting` | no | — |
| `in_progress` | `resolved` | yes | `work`, `returned` |
| `waiting` | `in_progress` | no | — |
| `waiting` | `resolved` | yes | `work`, `returned` |
| `resolved` | `in_progress` | no | — |
| `closed` | — | — | — |

### Development

| From | To | Comment | Reopen |
| --- | --- | --- | --- |
| `new`, `assigned` | `in_progress` | no | no |
| `new`, `assigned` | `closed` | yes | no |
| `in_progress` | `waiting` | no | no |
| `in_progress` | `resolved` | yes | no |
| `in_progress` | `closed` | yes | no |
| `waiting` | `in_progress` | no | no |
| `waiting` | `resolved` | yes | no |
| `waiting` | `closed` | yes | no |
| `resolved` | `in_progress` | no | no |
| `resolved` | `closed` | yes | no |
| `closed` | `in_progress` | no | yes |

The tickets backend still validates every movement. The board matrix is a view of those rules, not a
replacement.

## 9. Version 2.0 and schema

- The application version becomes **2.0**.
- The board still has no tables of its own. `v2.0.sql` adds the three story tables owned by the
  tickets module, described in `docs/modules/tickets.md`, section 37.
- `v2.0.sql` also adds two read indexes for the board:
  - `tickets (request_type, state, updated_at DESC)`
  - `internal_tickets (state, updated_at DESC)`
- The migration is applied by the normal migration runner and is recorded in `schema_migrations`.
  A published database receives the usual pre-migration backup.

## 10. Acceptance criteria

1. Development and Administrator can open `/kanban`; Support without Admin cannot.
2. The Administrator sees Development plus internal Incident tickets, never Support's main queue.
3. The five columns appear in order; Closed is always visible and its total counts every matching closed ticket.
4. Pending contains `new` and `assigned` cards and shows the assignee or “Unassigned”.
5. Cards carry the agreed fields; SLA appears only on internal cards and Development cards with
   stories show their done/total progress.
6. The default order is priority and last update; the four active columns are capped at 25 cards,
   while Closed loads pages incrementally and shows its full total.
7. Type, Mine, Priority and Search filter the board and live in the URL.
8. Mine filters by assignment, including for Support + Admin.
9. A card can be dragged only to a state in its `moves`; Pending rejects every drop.
10. Moves that need a comment or resolution open the dialog and reject empty required text.
11. Closing, reopening, resolving and assigning produce the same ticket state and history as the
    ticket detail.
12. An internal closed card is read-only; a Development closed card can be reopened.
13. The create button opens the existing form with Development preselected and returns to the board.
14. The board refreshes manually and on tab focus; it does not poll.
15. Keyboard and touch users can do everything through the card menu.
16. The version reads 2.0 and `v2.0.sql` is recorded.
17. Unit tests, boundary checks, build and the Kanban/Tickets interface tests pass.

## 11. Out of scope for 2.0

- Manual ordering or persisted card position.
- Pagination for the four active columns (the Closed column loads incrementally).
- Real-time updates, websockets or polling.
- Comments, attachments, editing or escalation inside the card.
- Creating internal Incident tickets from the board.
- Board access for Support without the Admin capability.
- Swimlanes, WIP limits, bulk actions and export.
- Native drag on touch; the menu is the accessible and mobile path.

## 12. Decision record

The project owner decided, in the review of 2026-12-12:

1. The board is a full module with its own backend `/api/kanban` and frontend module.
2. The Administrator sees the same Development board, not all tickets.
3. Pending merges `new` and `assigned`.
4. Drag only allows valid transitions and opens the existing confirmation when text is needed.
5. Order is automatic by priority and last update.
6. The default view is all team tickets, with Mine as a filter.
7. Closed is always visible, shows every closed ticket that matches the filters, and loads them incrementally.
8. Refresh is manual and on tab focus, without polling.
9. The card is compact, with SLA only on internal tickets.
10. Filters are type, Mine, priority and search.
11. The create button opens the existing form and returns to the board.
12. Any Development user can move any board card, as the current permission matrix allows.
13. The version of this delivery is 2.0.
14. On 2026-12-14 the owner changed the Closed column: always visible, full count and infinite
    scroll with incremental loading. No 30-day window remains.

## 13. Amendments

- **2026-12-12.** Approved design written before implementation. The owner approved it through the
  implementation plan of the same date. No code existed for this module when the document was
  created.
- **2026-12-12.** Implemented and verified. The document now describes the code, and the
  implementation followed the approved design without scope changes. The version moved to 2.0 and
  `v2.0.sql` added the two read indexes; no tables or columns changed.
- **2026-12-14.** Owner change: the Closed column is always visible, shows the full matching count and
  loads all closed tickets incrementally on scroll. The 30-day window and the “Show closed” filter
  were removed; the board gained `/api/kanban/closed`.

## 14. Implementation and verification

The module is implemented in `backend/modules/kanban` and `frontend/src/app/modules/kanban`, with
the adapter in `backend/main.go`. The frontend speaks only to `/api/kanban/**`; the boundary checker
includes `kanban`.

Verified on 2026-12-14:

- **Backend tests**: `go test ./...` passed. New tests cover the board movement matrix, the board
  scope and roles, the filters and limits, the controller validation, and the repository board order.
- **Backend static check**: `go vet ./...` passed.
- **Frontend tests**: `npm test -- --watch=false` passed, including the Kanban service, the column
  rules and the page (columns, filters, closed incremental loading, move dialog, assignment and
  creation link).
- **Build**: `npm run build` passed; the boundary check and its tests passed.
- **Migration**: `v2.0.sql` applied in development after a verified pre-migration backup, and
  `schema_migrations` records 2.0.
- **Interface**: the Playwright Kanban spec passed on PC and mobile: a Development user moves a
  card from the menu, the state is checked through the API, the Closed column is always visible, the create
  button is hidden with the Internal filter, and the creation screen preselects Development and
  links back to the board. The invalid-drop case passed on PC. A screenshot check at 1280 px and
  390 px confirmed the columns, cards, controls and horizontal scroll.
- **Version**: the public brand reads `v2.0`.

Known limits are those in section 11 and are intentional for 2.0.

## Document control

> **State:** as-built
> **Last updated:** 2026-12-14
>
> **Version 2.0, extended on 2026-12-14.** Cards now show the done/total story progress of
> Development tickets; the board still does not read or sign stories.
