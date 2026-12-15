# Users and permissions

## 1. Scope of this document

It sets **who can do what**, **how one signs in**, **how accounts are managed** and the **coexistence
rules** among the three access methods. It does not define the ticket data model
(`modules/tickets.md`) nor the step-by-step flows (`incident-flow.md`).

It is **approved**, so it enables writing code (Rule 0 of `AGENTS.md`).
Section 11 lists the decisions I proposed, all of them confirmed.

## 2. The four roles

They come from `docs/purpose-and-scope.md`. Here only how each one signs in is added:

| Role | What it is | How it signs in |
| --- | --- | --- |
| **User** | Whoever needs attention. Creates tickets and replies. | Any of the three paths |
| **Technical Support** | First contact. Attends, escalates and manages account creation. | Any of the three paths |
| **Development** | Second level. Resolves what has been escalated. | Any of the three paths |
| **Administrator** | Manages accounts and, since 1.4, can operate every ticket. | Any of the three paths |

The role is **one per account** and it is not changed from the screen: it is decided when the account is
created (section 9).

## 3. The matrix: what each role can do

| Action | User | Support | Development | Administrator |
| --- | :---: | :---: | :---: | :---: |
| See their own tickets | ✅ | ✅ | ✅ | — |
| See **all** Incident main tickets | — | ✅ | ✅ (read-only) | ✅ |
| See **all** Incident internal tickets | — | ✅ (read-only) | ✅ | ✅ |
| See **all** Development tickets | — | ✅ (read-only) | ✅ | ✅ |
| See the **Kanban** board | — | — | ✅ | ✅ |
| Move cards on the **Kanban** board | — | — | ✅ | ✅ |
| See user stories on Development tickets | ✅ (their own) | ✅ (read-only) | ✅ | ✅ |
| Edit user stories on Development tickets | — | — | ✅ | ✅ |
| Sign a user story | ✅ (as requester) | ✅ (as requester) | ✅ (as assignee) | ✅ (as requester or assignee) |
| Revoke current story signatures | — | — | — | ✅ |
| Download signed story PDFs | ✅ (as requester) | ✅ (as requester or signer) | ✅ (as assignee or signer) | ✅ |
| Create their own ticket | ✅ | ✅ | ✅ | ✅ |
| Create a ticket **on behalf of another user** | — | ✅ | ✅ | ✅ |
| Comment and attach on an Incident main ticket | ✅ (their own) | ✅ | ✅ (read-only) | ✅ |
| Comment and attach on an Incident internal ticket | — | ✅ (read-only) | ✅ | ✅ |
| Comment and attach on a Development ticket | ✅ (their own) | ✅ (read-only) | ✅ | ✅ |
| Edit subject, description and category | ✅ (their own) | ✅ (Incident main) | ✅ (Development) | ✅ (main tickets) |
| Assign an assignee | — | ✅ (Incident main) | ✅ (internal Incident and Development) | ✅ (all) |
| Change state, priority and tags | ✅ (close/reopen own main) | ✅ (Incident main) | ✅ (internal Incident and Development) | ✅ (all) |
| **Escalate** to Development | — | ✅ | — | ✅ |
| **Reclassify** a ticket | — | — | — | ✅ |
| **Retire** a category from the catalog | — | — | — | ✅ |
| Maintain the category and tag catalog | — | — | Tags | ✅ |
| See the list of users (name and email) | — | ✅ | — | ✅ |
| Create a user | — | ✅ (`usuario` role only) | — | ✅ (any role) |
| Deactivate or reactivate an account | — | ✅ | — | ✅ |
| Change the **origin** or **role** of an account | — | — | — | ✅ |
| Configure the **installation** | — | — | — | ✅ |
| **Reset the password** of a user | — | ✅ | — | ✅ |

Rules that the matrix cannot express:

1. **The user only sees their own.** They see their main tickets and nothing else, not the internal ticket
   of their own incident, not Development tickets from other people and not the user directory.
2. **Every operational role and the Administrator can read every ticket.** The difference is the write
   scope: Support only writes the Incident main ticket; Development writes the Incident internal and
   Development tickets; the Administrator writes all. “Read-only” still allows comments and attachments
   inside a comment, but no edits, assignment, tags, priority or state changes.
3. **The creator does not obtain extra permissions.** Support can create a Development ticket and
   Development can create an Incident ticket, but after creation the role's write scope applies.
4. **“Mine” is the assigned subset.** Support and Development see in **My tickets** only what is
   assigned to them. The User sees what they requested, including tickets created on their behalf.
   Watching does not add a ticket to **My tickets**. The **Tickets** module shows every ticket,
   including the assigned ones.
5. **The Admin capability accumulates.** Support + Admin and Development + Admin have the full
   ticket scope of an Administrator while keeping their operating identity for creation and display.
6. **Being a watcher is not being the assignee.** A ticket has at most one assignee and many watchers;
   watching only adds visibility and notices, never permissions.
7. **Kanban is the Development board.** Development and the Administrator see Development tickets and internal Incident tickets there; Support without the Admin capability has no route or API access. The board does not create a new write permission: the tickets module keeps deciding each movement, and any Development user may move any card, as in the matrix above.
8. **Development has no internal ticket.** Its flow has only a main ticket. The Incident internal
   ticket is the escalation of an Incident and ends in `resuelto`; closing the main ticket sets its
   shared `closed_at`. The main ticket cannot be closed while its internal ticket is unresolved.
9. **`asignado` is a lifecycle state, not a permission.** It means that the ticket has a responsible
   person but work has not started. It is reached by assignment, and it does not change who can
   read, comment or modify the ticket.
10. **User stories belong to Development main tickets.** They are visible with the ticket, but only
    Development and the Administrator edit them. Signing uses a PKCS#12 certificate and its own
    password, not the account password; any account origin can sign. The Administrator revokes all
    current signatures with a comment. Signed PDFs are restricted to the current requester,
    current assignee, the Administrator and the people who signed that document. A story with
    signatures cannot be deleted; a closed ticket has read-only stories.

## 4. The three entry paths

| | Email and password | Active Directory | Keycloak |
| --- | --- | --- | --- |
| **Creation** | Administrator or Support do it | The same, validating that the person exists in the directory; or **automatic on the first sign-in** | Same as AD |
| **First sign-in** | The user receives an email to set their password | The account is created with the `usuario` role | Same as AD |
| **Password** | Stored by the application | **Managed by the domain**: the application does not intervene | Managed by Keycloak |
| **Identifier** | The email | Email + directory identifier | Email + Keycloak `sub` |

The only account that does **not** identify itself by its email is the factory one, which is entered by typing
`admin` (section 8). The sign-in form says "email or username" because of it.

Notes:

- **The email is the person's identifier**: with it one signs in, receives the notices and matches
  the local account with the directory one. It is unique across the whole system.
- From AD the **directory identifier** is also stored (the GUID or the account) and from Keycloak the
  **`sub`**. They are the ones that rule once the account is linked (rule 3 of section 5).
- AD is queried with **LDAP** using the credentials the user types: there is no other way of
  knowing who they are without asking the domain. Keycloak, through OIDC.
- **The three paths are not open at the same time** (amendment of 2026-09-25): the installation signs in through
  **only one**, the one that is set, and it is changed from Settings without restarting anything
  (`docs/modules/settings.md`, section 5.8). Where the two directory paths are configured —on the
  screen, not in the environment— is also there.

## 5. Coexistence rules

They are the ones that prevent the same person from ending up with two accounts, or with none.

0. **The installation signs in through one method at a time** (amendment of 2026-09-25). An administrator chooses
   `local`, `ad` or `keycloak` from Settings, and **the other two stay off**: it is not that they do not
   work, it is that the installation does not offer them. Changing it takes effect on the next sign-in, without
   restarting anything.
   - **With the method set to `ad` or to `keycloak`, local accounts do not get in** —Support and Development
     included—, because their password is from here and the installation's path is another one. **Nobody loses
     their account**: what is turned off is the door, and on returning to `local` everybody gets in again.
   - **The factory account always gets in**, whatever the method (section 8): it is the one that can
     put the method back where it was without touching the database by hand.
   - **A method that is not configured cannot be chosen**: the installation does not end up without a door
     because of an oversight, because the backend rejects it before saving it.
1. **The directory rules**, **when the directory is the installation's path**. If the person
   exists and is active in AD or Keycloak, they get in. The institutional configuration outweighs the
   local state of the account. And the other way around: with the method set to `local`, a directory account does not get in,
   because here there is no password of theirs to compare.
2. **It is linked by email, never duplicated.** If, on signing in for the first time through AD or Keycloak, an
   account with that email already exists, the access is linked to it: it keeps its roles, its tickets and
   its history.
3. **Once linked, the directory identifier rules**, not the email. If the email is changed in the directory,
   the account remains the same and the email is updated.
4. **One origin per account** (`local`, `ad`, `keycloak`), and it is set by the first path that is used. If the
   person exists in both directories, they get in through the one they use first and stay there.
5. **If the origin is `ad` or `keycloak`, there is no local password**, even if the account had one
   before. The origin rules.
6. **Local deactivation does not block a directory account.** If a user deactivated here
   is still active in AD or Keycloak, **they get back in and the account reactivates itself**. To really remove their
   access they must be deactivated **in the directory**. This rule does not apply to `local` accounts,
   which have no directory to ask: there deactivating does block, and reactivating is an explicit
   action.
7. **Changing the origin is an Administrator's action**, explicit and recorded. It never happens by
   signing in from somewhere else.

## 6. The session

- **The token travels in an `Authorization: Bearer …` header**, not in a cookie. The frontend stores it
  and attaches it to every request with an interceptor; **the browser sends nothing on its
  own**, which is what was being sought: everything that travels, travels because our code puts it there.
- **Where it is stored: `localStorage`.** It is a **conscious decision, contrary** to that of the sibling
  project Calibyou, where the token in `localStorage` was recorded as a security finding
  because **an XSS flaw can read it**. It is accepted in exchange for having nothing automatic in the
  browser, and it is compensated with what is already decided: a strict security policy in production
  (no inline or third-party scripts), no user content is painted as HTML —the
  comments are text and Angular escapes them— and `svg` files are forced to download.
- **The rule that goes with that**: **no third-party scripts are added to the application**. Any
  script that is loaded can read the token; an analytics tool, a support chat or a font with
  JavaScript would open through the door what we have just accepted through the window.
- **Duration of 10 hours**, without sliding renewal: one signs in once and it lasts the long working day.
  It is the simple thing, and what avoids session windows left open forever.
- **Inside the token goes the identifier of whoever has signed in**, and nothing else: **the account is read from the
  database on every request**, which is what allows knowing its role and whether it is still active. It costs one
  indexed query per request and in exchange **deactivating and changing role take effect
  instantly**.
- **Signing out deletes the token from the browser**, and that is enough because **the token cannot be
  revoked on the server**: if someone had copied the token, it would keep working for them until it
  expires. That is the price of not having a sessions table, and it is written here so that nobody takes it
  for granted.
- **The interceptor reads the token on every request**, it does not keep it in memory: thus, signing out in
  one tab leaves the others without a session as soon as they request something again, instead of leaving them
  working with a session that no longer exists.
- **There is nothing to protect against CSRF**: a request from another site cannot set the
  `Authorization` header, because it does not have the token. That is the advantage of the explicit token, and that is why
  the `Origin` check that had been planned disappears.
- The signing secret is an **environment variable** (`TOKEN_SECRET`), never a value in the code or
  in git. **The only setting changed from the application is the prefix of the ticket numbering**,
  and an Administrator changes it (it is in the matrix and in `docs/modules/tickets.md`, section 2.2).

## 7. Passwords, password changes and account emails

- **Minimum length 8, with no forced expiry and no security questions.** Expiry pushes
  people to invent variants of the same password, and security questions are a recovery path
  weaker than email. **The minimum was 12 and the owner lowered it to 8 on
  2026-09-25**: in an internal help desk the password is not what protects the system —what
  protects it is who has an account, and an account is deactivated in one click—, and a high minimum only achieves
  people writing the same phrase with a number behind it. **The factory credential** (section 8)
  remains the only exception, and for a practical reason: if it applied to it, the backend would not start
  in development.
- **It is the only rule**: no mandatory uppercase letters, numbers or symbols. A composition rule
  does not add real entropy and does add passwords written down on a piece of paper.
- They are stored **hashed** (`bcrypt`), never in the clear and never reversibly encrypted.
- **Creation**: an email is sent with a **one-time link** so that the user sets their
  password. **It expires after 24 hours.** Without that step the account is no use for signing in, so creation
  and password are the same thing.
- **Change it whenever one wants**: a `local` user can change their password while signed in, without
  having to pretend they forgot it. With AD or Keycloak, no: the domain manages it.
- **Forgot it**: the same link as creation, with **1 hour** of expiry, because anyone can request that
  email and it is better for the window to be short.
- **Support or an administrator can trigger a reset** for someone who cannot get in. Support
  is who attends the user who calls saying they cannot get in, so it is who can best
  trigger it. The user receives the same email: **nobody assigns them a password or tells it to them over the
  phone**, which is how they leak.
- If the origin is AD or Keycloak, **nothing is sent**: the password belongs to the domain (rule 5).
- The account emails —**creation, recovery and the notice that the password has changed**—
  are **something different from the ticket notices**: those are **seven** and are listed in
  `docs/purpose-and-scope.md`. The detail of the three is in `docs/modules/auth.md`, section 7.
- Neither passwords, nor tokens, nor recovery links are written to the logs.

## 8. The factory administrator account

A new installation has nobody who can create users, so it is born with **a single
account**. It is the one that configures the system the first time: creating Technical Support, Development
and the rest of the people.

| | |
| --- | --- |
| **Identifier** | `admin`. A constant in the code: it is not an environment variable, because it never changes |
| **Password** | The `ADMIN_PASSWORD` environment variable |
| **Role** | `administrador` |
| **Email** | **None.** It is the only account that is not required to have one, and it does not matter: it does not need notices |
| **Where it lives** | **In the configuration, not in the database**: there is no row to create |

Details that matter:

- **In development** the password is `admin`, and it is in `config/env/dev.env`, which is versioned with
  the rest of the local container's credentials.
- **It does not exist as a row**: it is the only account that is not in the accounts table. One signs in with it
  because the application recognises `admin` and **compares the password with the environment variable**, not with
  anything stored in the database.
- **In production it is mandatory**: the backend **does not start** without `ADMIN_PASSWORD`, and its value lives
  only in `config/env/prod.env`, which is not versioned. **The production password is not written in
  this documentation**, which goes to the repository.
- **The password policy of section 7 does not apply to it**: it is a factory credential, and
  requiring a minimum from it would prevent starting in development.
- **The password is only changed in the configuration.** It cannot be changed from the application
  —there is nowhere to store it— nor recovered by email —it has none—. Changing it is editing the variable and
  restarting, and thus **access to the installation is never lost**. No "I forgot the
  administrator password".
- **Nobody seeds it**: there is nothing to seed. The rest of the accounts are created by a person,
  and this one exists from before the first start.
- **As it is not a row, it cannot appear in a ticket** as author, requester or assignee: the
  tickets point to accounts that exist. Its job is to get the system running, not to attend.
- **It can operate every ticket in 1.4**, including comments, assignment, states and creation, while
  keeping the highest **configuration** role (users, numbering and appearance).
- **It always gets in, whatever the entry method** (amendment of 2026-09-25), and that is why it is
  the first thing checked on signing in. It is what makes choosing the wrong method not leave the installation
  without an exit: with the method set to `keycloak` the sign-in screen has no form, so **its
  door is a discreet link** ("Sign in as administrator") that gets it out
  (`docs/modules/auth.md`, sections 5.0 and 9).

## 9. Lifecycle of an account

| Moment | How it works |
| --- | --- |
| **Creation** | Administrator or Support from the application (Support only with the `usuario` role), or automatic on the first sign-in through AD or Keycloak. The factory account (section 8) is the exception: it exists from the first start |
| **First sign-in** | Through the email link if it is local; direct if it comes from the directory |
| **Email change** | An Administrator changes it. If the account is from a directory, the directory rules |
| **Deactivation** | Administrator or Support do it. It blocks **instantly**: the account is checked on every request, so the next one it makes is no longer valid. On directory accounts it does not block if it is still active there (rule 6) |
| **Reactivation** | Automatic if the directory says it is active; explicit (Administrator or Support) on `local` accounts |

That is why the accounts table **does not have `deleted_at`**: it would be a column nobody would use.
| **Removal** | **It does not exist**: there is no removal action. A deactivated account remains readable through the tickets it has, and that is enough |

## 10. Where the permission is checked

- **In the backend, always.** Authorisation lives in `backend/shared/authz` and is applied with
  middlewares over the routes; no controller decides permissions on its own.
- **In the frontend, only to avoid showing what cannot be done.** Hiding a button is not a
  security measure: the decision is made in the backend.
- Modules involved: **`auth`** (signing in, signing out, passwords) and **`users`** (accounts, roles,
  deactivation). In the frontend, the session lives in `core` —guards, interceptor and sign-out—,
  because it is the shell and not a module screen; it is the exception already foreseen in
  `docs/architecture.md`.

## 11. What this document enables

This document, already approved, sets the permissions, the access and the lifecycle of the accounts, and
unblocks:

1. `modules/tickets.md` — data model, transitions and closed list of modules, which can now say who
   sees and who moves each thing.
2. `incident-flow.md` — the step-by-step flows, with the email notices.

With `modules/tickets.md` and `incident-flow.md` approved, **`auth` and `users` are the first modules that can be
implemented**, because they do not depend on any pending product decision.

## 12. Language is not a permission or a personal preference

- All accounts see the application and receive emails in the global language of the installation.
- Creating, synchronising or editing an account neither receives nor returns a language. Changing one's own profile is
  limited to first name and last name.
- The selector disappears from sign-in, menu, profile, creation and record. Only the Administrator changes the
  global language, and the factory account can do it when an update requires configuring AI.
- The existing personal column is removed from the model and from the APIs; the global language is not copied into
  each account.
- The global language does not modify roles, permissions, entry method, sessions or lifecycle.

This proposal replaces only the rules that attributed language and email to each account. The
owner confirmed it on 2026-10-06. The review confirmed that open sessions adopt the global
language on their next request, without changing permissions or closing the session. The rule was implemented and
verified on 2026-10-07.

## 13. Implementation: permission to improve a draft with AI

| Action | User | Support | Development | Administrator |
| --- | --- | --- | --- | --- |
| Improve with AI a description or comment that it can already write | No | Yes | Yes | No |

The permission requires both conditions: an admitted role and a current permission over the ticket and the editor.
It does not allow seeing a ticket, conversation or field that the account could not consult before. The backend
checks it on every request and responds 403 when it fails; the frontend only avoids offering an action
that will be rejected. The factory account keeps the Administrator capabilities and does not obtain
this operating permission.

## Ticket priority

| Action | User | Support | Development | Administrator |
| --- | --- | --- | --- | --- |
| Propose priority on creation | Yes | Yes, when creating on behalf of a User | No | No |
| Change the priority of an open ticket | No | Yes, on Incident main | Yes, on internal Incident and Development | Yes, on all |
| See priority and history | Its tickets | Yes | Yes, on every ticket | Yes |

Development's change modifies the same field of the main ticket. The User sees the current value and the
history with the previous priority, the new one, the author and the date, including the real name of whoever changed it.
Closing freezes the priority for all roles.

## 14. Cumulative administration

Ordinary accounts keep exactly one operating role: `usuario`, `soporte` or
`desarrollo`. Only Support and Development can additionally receive the administrative capability. The
permissions accumulate, but on tickets the operating role always rules: Support + Administrator
works as Support and Development + Administrator works as Development. Administration does not
mix both levels.

The factory account remains a pure Administrator, with no operating role and no ticket work. The
ordinary account that today has the exclusive `administrador` role becomes Support + Administrator when
the migration is applied. A User can never receive the administrative capability.

Only an Administrator other than the affected account grants or withdraws that capability. Switching between
Support and Development keeps it. AD and Keycloak synchronise the directory data, but keep
the local capability. The server resolves both dimensions again on every request, so the
change applies from the next request and the interface reflects it when navigating or reloading.

The factory account counts as an available Administrator. Withdrawing the capability from or deactivating the last
ordinary Administrator is allowed, with a confirmation that warns that only the factory account will remain.

Every grant and withdrawal leaves an immutable record with actor, affected account, action and instant,
visible in that account's record. The affected person receives on the next identity load a
notice with no email that remains until they close it explicitly.

The matrix of section 3 describes the operating permissions and the Administrator column. The
administrative capability accumulates in 1.4: Support + Admin and Development + Admin can read,
write, assign and create on every ticket, including the internal Incident and Development flows.
Their original role remains visible and is used for the operating labels, but it no longer narrows
their ticket permissions.

The migration, the constraints and the authorisation tests were verified on 2026-10-18.

## 15. Dashboard and reporting

User has no access. Support consults main and internal tickets; Development consults every ticket; a
pure Administrator consults everything. An operating account with the Admin capability accumulates the
total scope. Only an Administrator modifies the delay thresholds. Opening a row grants no new permissions: the ticket
record applies its normal authorisation again.

The backend resolves this scope on every endpoint. The real test confirmed 403 for User and the
forced internal type for Development; accounts with the administrative capability use the accumulated
scope defined in section 14.

## 16. Scope of "My tickets"

For Support and Development, **My tickets** is the personal queue of tickets **assigned** to the
account. Watching, opening or commenting does not add a ticket, and removing a watch does not remove
an assignment. Support gathers only Incident main tickets and Development gathers Incident internal
and Development tickets. The **Tickets** module shows every ticket, including those assigned to the
person. For the User, **My tickets** contains the tickets they requested, including those created on
their behalf. The Administrator has no personal queue.

The Admin capability does not modify this rule because on tickets the operating role rules. Access to the
rest continues in the general lists and each record applies its normal permissions again. The permissions
to assign, self-assign, watch or remove watchers are not modified.

## 17. Visibility of main-ticket comments

| Action | User | Support | Development | Pure Administrator |
| --- | :---: | :---: | :---: | :---: |
| Read public comment on the main ticket | Its ticket | Yes | Yes | Yes |
| Read private comment on the main ticket | No | Yes | Yes | Yes |
| Create public comment on the main ticket | Yes, on its ticket | Yes | No | Yes |
| Create private comment on the main ticket | No | Yes | Yes | Yes |
| Edit the body of a comment | Only its own public one | Only its own | Only its own private one | Only its own |
| Change Public / Private | No | Only its own | Only its own private one | Only its own |

The cumulative Admin capability grants the full Administrator scope in 1.4. Read-only access to
the Incident internal ticket and to Development tickets still allows commenting and attaching
inside the comment. Development keeps the prohibition to reply publicly on an Incident main
ticket; its comments there are private notes. The User cannot infer a private note through
conversation, searches, summaries, attachments, emails or differentiated responses: a direct
download returns 404.

## 18. Administrative modules and unified Tickets

| Module or action | User | Support | Development | Administrator capability |
| --- | :---: | :---: | :---: | :---: |
| My tickets | According to its tickets | Yes | Yes | Only if it also has an operating role |
| Tickets · Main | — | Yes | Yes | Yes |
| Tickets · Internal | — | Yes | Yes | Yes |
| Users and AD query | — | — | — | Yes |
| Classification: maintenance | — | — | — | Yes |
| Consult categories/tags to work | According to the form | Yes | Yes | According to its operating role |

Support without the Admin capability loses the list, record, creation, editing, activation, deactivation and AD
search of accounts. It keeps only limited people searches for those who are part of ticket
flows. The administration routes and endpoints require the Admin capability; hiding the menu is not the
security measure.

Classification separates operating consultation from maintenance. Support and Development continue reading and
assigning existing categories and tags inside the ticket. Only the Admin capability accesses the
administrative screen and can create, edit, activate or retire catalog entries.

The pure Administrator uses the operational **Tickets** module, with every action in 1.4, plus
Users, Classification and Settings. It has no personal queue. A combined account accumulates both
groups and sees, in this order: Dashboard, My tickets, Tickets, Classification, Users and Settings.

## Systems and the global list (1.0)

- `/tickets` shows every ticket to Support, Development and the Administrator. It is not scoped
  by assignment and has no Principal/Internal switch.
- Support reads the internal Incident and Development tickets; it can comment and attach there,
  but cannot assign or move them.
- The Administrator reads, writes, assigns and moves every ticket.
- Development reads Incident main tickets and can comment there; it writes and moves the internal
  Incident and Development tickets.
- `/systems` is visible to the Administrator and Development. Support has no access.
- Global Support tags are maintained by the Administrator. System tags are maintained by the
  Administrator and Development.
- A Development ticket requires a System and has no Category. An Incident requires a Category and has
  no System.
- The requester cannot close or reopen a Development ticket; only Development can.

## Document control

> **Version 1.0.** Development tickets are not visible to Support; the Administrator reclassifies.
>
> **State:** as-built
> **Last updated:** 2026-12-14
>
> **Version 1.4 amendment, implemented on 2026-12-11.** The permission matrix is the one in section 3:
> Support writes only Incident main tickets and has read-only access, with comments and attachments,
> to internal Incident and Development tickets; Development writes internal Incident and Development
> tickets and has read-only access, with comments and attachments, to Incident main tickets; the
> Administrator writes and creates everything. The Admin capability accumulates the full scope.
> **My tickets** contains only assigned tickets for Support and Development, and the tickets a User
> requested. **Tickets** contains every ticket. The New ticket button lives in Tickets, except for the
> User, whose only module remains My tickets.
>
> **Version 1.0, implemented and verified on 2026-11-24.** The internal ticket is not closed: it ends in `resuelto` and its close is shared. Support can only return it (`devuelto`); Development resolves `trabajo` or `devuelto` and reopens `resuelto → en progreso`.
>
> **Amendment approved, implemented and verified on 2026-10-20.** Section 18 reserves Users
> and Classification to the Administrator capability, without taking from the teams the catalogs
> needed to work on tickets. It also sets the access to the unified Tickets module.
>
> **Amendment approved, implemented and verified on 2026-10-19.** Section 17 adds private comments on the main ticket
> for Support and Development, without granting Development public replies or exposing content to the
> User. The owner closed and approved 1A–26A; reading was checked with both roles.
>
> **Amendment approved, implemented and verified on 2026-10-19.** Section 16 restricts **My tickets** to current
> assignment or watching, without opening, comments or unassigned tickets. The operating role sets
> the level even with the Admin capability.
>
> **Implemented and verified on 2026-10-18.** Section 15 sets the access and scope of the Dashboard
> without modifying the operating ticket permissions.
>
> **Implemented on 2026-10-18.** The previous model treated `usuario`, `soporte`,
> `desarrollo` and `administrador` as four mutually exclusive roles. Section 14 describes
> separating the operating role from the administrative capability and accumulating their permissions.
>
> **Amendment implemented for 1.0.0, 2026-10-14.** The final section adds the agreed priority
> permissions: the User proposes on creation; Support corrects on the main ticket; Development corrects the
> shared value only from an internal ticket it has access to; the Administrator keeps read-only
> access. The owner approved it explicitly.
>
> **Amendment implemented and verified on 2026-10-08.** Only Support and Development can
> improve with AI the drafts of the editors they are already allowed. The backend enforces it and the
> interface hides it from the User and the Administrator; it grants no new permissions on tickets.
>
> **Amended on 2026-10-07**, in accordance with the approved proposal of 2026-10-06: language stopped
> belonging to the accounts. It is single for the whole installation and only the Administrator changes
> it from Settings. Data, API, session and screens already comply with this rule.
>
> **Amended on 2026-09-29 (second time)**: **the password is only changed on local accounts**
> (owner's decision). The button that sends the link is renamed **"Change password"** —that is what it
> does— and **it is only shown for accounts with origin `local`**: with Active Directory or Keycloak the
> password **is checked by the directory**, so offering it would be a false promise. **And the server
> guarantees it**, not just the screen: requesting the link of a directory account responds **422** with
> `users.password.notLocal`. It fits a rule that was already in the database: **a directory account cannot
> have a password** (`users_directory_has_no_password`).
>
> **Amended on 2026-09-29**: **the catalog is maintained only by the Administrator** —create, rename and
> retire, categories and tags— (decision 83 of `docs/modules/tickets.md`, owner's decision).
> **Support and Development use it** —they classify tickets and filter— but **they do not change it**. This corrects the two
> rows of the matrix and **decision 73**, which was my proposal and is now decided the other way round.
>
> **Amended on 2026-09-27 (third time)**: **tags are also maintained** —create and rename,
> Support and Administrator; **retire, only the Administrator**—, with the two new rows of the matrix
> (decision 73 of `docs/modules/tickets.md`). This was the rule initially implemented; the
> amendment of 2026-09-29 that appears just above replaced it with decision 83 and closed the matter:
> today only the Administrator maintains the whole catalog.
>
> **Amended on 2026-12-08 (version 1.1):** Development may create and rename tags and retire empty
> tags. Retiring a tag that still has tickets remains Administrator-only; the API answers
> `409 tickets.tag.inUse`. Development reaches the catalogue through the tags-only view of Categories.
>
> **Amended on 2026-09-27 (second time)**, when **categories and tags** came in: the matrix
> debuts three rows —choosing them, maintaining the catalog and **retiring a category, which is only the
> Administrator's**—. **Every ticket is born with a category**: it is mandatory and it is chosen by whoever opens it.
>
> **Amended on 2026-09-27**, when **mentions and watchers** came in: the matrix debuts the two
> rows of **tagging** and **removing a watcher** (Support and Development), and the new rule 3 states what
> can be most confusing: **being a watcher is not being the assignee**. **The assignee is still
> optional**, as it was.
>
> **Amended on 2026-09-26**, when distributing the ticket lists: the row "see their own tickets"
> then defined one's own by assignment, opening and comments. **Section 16 replaced that
> rule on 2026-10-19** with current assignment or watching for the teams, and
> Support and Development debut **two lists where they see everything** (Main tickets and Internal tickets)
> in addition to their inbox. **No permission changes**: what changes is where each role sees what it
> could already see (`docs/modules/tickets.md`, decisions 51 and 52).
>
> **Amended on 2026-09-25**, when the owner lowered **the minimum password length
> from 12 to 8 characters** (section 7), which is the only rule of the policy.
>
> **Amended on 2026-09-25**, when the owner asked that **the installation sign in through one method at a
> time** (section 5): the three paths of section 4 **no longer coexist**. The one that is set is the
> only one attended, and with the method set to `ad` or `keycloak` **local accounts —Support and
> Development included— cannot get in**; the factory account can, always, because it is the only
> door that cannot be closed (section 8). The amendment is told in full in
> `docs/modules/settings.md`, section 5.8, and in `docs/modules/auth.md`, sections 5.0 and 5.5.
>
> **Amended on 2026-09-24**, when `tickets` began to be implemented: the matrix debuts the row of
> **reopening the internal ticket** (Support), which is the missing half of "closing the internal one": the
> transition exists in `docs/modules/tickets.md`, section 3.2 —`cerrado` → `en progreso`, and it is equivalent to
> escalating again— and here it was not seen.
>
> Approved by the owner on 2026-09-22, with the seven decisions of the former section 10
> confirmed as they were proposed. It unblocks `modules/tickets.md` and `incident-flow.md`, and with them the
> `auth` and `users` modules, which are the first that can be implemented. **It does not enable writing
> code on its own** (Rule 0 of `AGENTS.md`).
>
> **Amended on 2026-09-22** in two things, when writing `docs/modules/tickets.md`:
>
> 1. The action of **closing the internal ticket** was added to the matrix (Development and Support): it was
>    decided that its closing is manual, not a consequence of closing the main ticket. **In 1.0.4 the
>    internal ticket is no longer closed**: it ends in `resuelto` and its close is shared with the main
>    ticket.
> 2. The action of **configuring the numbering prefix** was added (only Administrator), and
>    section 6 no longer says that the prefix is server configuration: it is changed from the
>    application.
> 3. **Section 8** was added, the factory administrator account, which is entered by typing
>    `admin` and whose password comes from `ADMIN_PASSWORD` and is applied on every start. Section 4
>    records that it is the only account that is not identified by its email.
> 8. When starting `docs/modules/auth.md`: **the session stops travelling in a cookie** and becomes a token in
>    `localStorage` sent in the `Authorization` header. It is chosen this way so that the browser does not
>    send anything on its own, in exchange for an XSS being able to read the token; the compensations and the
>    rule of not adding third-party scripts are written in section 6.
> 7. When documenting the users module: the `administrador` role now **sees the tickets in read-only
>    mode**, internal ones included, and its factory account does not exist as a row.
> 6. When documenting the users module: the **role change** was added to the matrix (Administrator),
>    the **removal** was taken out of the account lifecycle —it is only deactivated—, and the factory account stopped being a
>    row: **it lives in the configuration**.
> 5. When starting `docs/modules/auth.md` the **session duration was changed to 10 hours** and
>    what a stateless token implies was written: **the session cannot be revoked on the server**, so
>    signing out deletes the token from the browser but does not invalidate it. The account is read on every
>    request, so deactivating someone **blocks them instantly**.
> 4. When reviewing `docs/modules/tickets.md` the **password reset** was added to the matrix, which
>    **Support and the administrators** can trigger, and section 7 records the three ways of touching a
>    password: creation, one's own change and the reset (which sends email and never assigns a
>    password by hand).

> **Version 2.0 amendment, implemented on 2026-12-12.** Adds the **Kanban** board for Development and
> the Administrator, including Support+Admin and Development+Admin. The board does not create a new
> permission: it reads and moves through the tickets module, and any Development user may move any
> board card. Support without the Admin capability has no route or API access. The Administrator sees
> the Development board, not the Support queue.

> **Version 2.0, story amendment of 2026-12-14.** Development and the Administrator edit user stories;
> the requester and assignee sign their own role. Signing uses a PKCS#12 certificate and its password,
> not the account password, and does not depend on the account origin. Only the Administrator revokes
> current signatures. Signed PDFs remain restricted; Support sees the story and metadata, not the file.
