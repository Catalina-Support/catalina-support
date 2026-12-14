import { Routes } from '@angular/router';

import { Shell } from './core/components/shell';
import { installationChecked, installationWithoutSeal } from './core/guards/installation.guard';
import {
  withAccountOwn,
  withRole,
  startAccordingRole,
  sessionActive,
  withoutInboxOfAdministrator,
} from './core/guards/session.guard';
import { pendingChangesGuard } from './core/guards/pending-changes.guard';

/**
 * The routes, in two groups.
 *
 * **The session screens are full-screen** —sign in, forgot password and set password—:
 * there is no shell, because there is nobody inside yet. Everything else goes **inside the
 * shell**, with its sidebar.
 *
 * **Routes are in English and lowercase**, even though the product language is Spanish
 * (docs/modules/auth.md, decision 21). Each screen is loaded with `loadComponent`, so the one that
 * is not visited is not downloaded (docs/architecture.md, section 6).
 *
 * And above all is **the first start**: while the installation is not sealed, there is no
 * door to enter through and the only thing that makes sense is to configure it. That is why everything else lives
 * under the `instalacionComprobada` guard, and `/setup` lives outside, with its own guard in the other direction
 * (`docs/first-start.md`, sections 2 and 6).
 */
export const routes: Routes = [
  // --- The first-start wizard, without shell: there is nothing to navigate ---
  {
    path: 'setup',
    canActivate: [installationWithoutSeal],
    loadComponent: () => import('./core/pages/setup-page').then((m) => m.SetupPage),
  },

  // --- Everything else: if the installation is not sealed, this leads to /setup ---
  {
    path: '',
    canActivate: [installationChecked],
    children: [
      // --- Full-screen: there is no session here yet ---
      {
        path: 'login',
        loadComponent: () => import('./core/pages/login-page').then((m) => m.LoginPage),
      },
      {
        path: 'forgot-password',
        loadComponent: () =>
          import('./core/pages/forgot-password-page').then((m) => m.ForgotPasswordPage),
      },
      {
        // The same screen serves the invitation link and the recovery link: in both cases
        // you arrive without knowing the password (docs/modules/auth.md, decision 23).
        path: 'set-password',
        loadComponent: () =>
          import('./core/pages/set-password-page').then((m) => m.SetPasswordPage),
      },

      // --- Inside the shell: you must have signed in ---
      {
        path: '',
        component: Shell,
        canActivate: [sessionActive],
        children: [
          {
            // The root **is not a screen**: it dispatches each role to its own. The provisional
            // home disappeared with the product screens (docs/interface-and-experience.md, section 4.4).
            path: '',
            canActivate: [startAccordingRole],
            children: [],
          },
          {
            path: 'change-password',
            loadComponent: () =>
              import('./core/pages/change-password-page').then((m) => m.ChangePasswordPage),
          },
          {
            path: 'forbidden',
            loadComponent: () => import('./core/pages/forbidden-page').then((m) => m.ForbiddenPage),
          },
          {
            path: 'dashboard',
            canActivate: [withRole('support', 'development', 'administrator')],
            loadComponent: () =>
              import('./modules/dashboard/dashboard-page').then((m) => m.DashboardPage),
          },
          {
            // The Development board: its own module and API prefix. Support without the Admin
            // capability has no entry here (docs/modules/kanban.md, section 2).
            path: 'kanban',
            canActivate: [withRole('development', 'administrator')],
            loadComponent: () =>
              import('./modules/kanban/kanban-page').then((m) => m.KanbanPage),
          },
          {
            // The inbox: **"mine"** for the user, Support and Development —assigned, watched, opened
            // or commented—. The pure Administrator does not use it: `/tickets` is their only list.
            path: 'my-tickets',
            data: { list: 'mios' },
            canActivate: [withoutInboxOfAdministrator],
            loadComponent: () => import('./modules/tickets/inbox-page').then((m) => m.InboxPage),
          },
          {
            // The two "all" lists, only for Support and Development, which are the two roles that
            // can see everything (decision 52 of docs/modules/tickets.md). **They go before `tickets/:number`**:
            // otherwise, `main` would be read as a ticket number.
            path: 'tickets',
            data: { list: 'general' },
            canActivate: [withRole('support', 'development', 'administrator')],
            loadComponent: () => import('./modules/tickets/inbox-page').then((m) => m.InboxPage),
          },
          {
            // **The old tags screen now lives inside Categories**: the redirect keeps bookmarks
            // working without a second catalogue to maintain.
            path: 'tags',
            redirectTo: '/tickets/categories',
            pathMatch: 'full',
          },
          {
            // **The category and tag catalog**: a screen of the `tickets` module and not a
            // Settings section (decision 64). Support, which maintains it, and the Administrator, which
            // also removes, can see it. **It goes before `tickets/:number`**: otherwise, `categories` would be read as a
            // ticket number and the detail would answer "that ticket does not exist".
            path: 'tickets/categories',
            canActivate: [withRole('administrator', 'development')],
            loadComponent: () =>
              import('./modules/tickets/categories-page').then((m) => m.CategoriesPage),
          },
          {
            // The creation form: User, Support, Development and the Administrator create tickets
            // (the operational roles also on behalf of someone else). It has no menu entry: the
            // button lives in Tickets, except for the User, whose only list is My tickets.
            path: 'tickets/new',
            canActivate: [withRole('user', 'support', 'development', 'administrator')],
            loadComponent: () =>
              import('./modules/tickets/new-ticket-page').then((m) => m.NewTicketPage),
          },
          {
            // The detail, and **an internal one is the same**: it is read by its number, with the dual
            // view toggle when the ticket has an internal one (docs/interface-and-experience.md, sections 3.4 and 5).
            path: 'tickets/:number',
            loadComponent: () => import('./modules/tickets/ticket-page').then((m) => m.TicketPage),
          },
          {
            // The own profile: anyone changes it, except the factory account, which has no profile
            // (docs/modules/users.md, section 8).
            path: 'profile',
            canActivate: [withAccountOwn],
            loadComponent: () => import('./modules/users/profile-page').then((m) => m.ProfilePage),
          },
          {
            // User administration requires the Administrator capability.
            path: 'users',
            canActivate: [withRole('administrator')],
            loadComponent: () => import('./modules/users/users-page').then((m) => m.UsersPage),
          },
          {
            // An account's record: **only an Administrator** (docs/modules/users.md, decision 2).
            path: 'users/:id',
            canActivate: [withRole('administrator')],
            loadComponent: () => import('./modules/users/user-page').then((m) => m.UserPage),
          },
          {
            // The email editor: **a screen of the `mail` module**, to which Settings links.
            // Calling `/api/mail/**` from `settings` would break the hard modularity rule
            // (docs/modules/mail.md, decision 15).
            path: 'mail',
            canActivate: [withRole('administrator')],
            canDeactivate: [pendingChangesGuard],
            loadComponent: () => import('./modules/mail/emails-page').then((m) => m.EmailsPage),
          },
          {
            // The installation settings: **only an Administrator**
            // (docs/modules/settings.md, section 6).
            path: 'settings',
            canActivate: [withRole('administrator')],
            canDeactivate: [pendingChangesGuard],
            loadComponent: () => import('./core/pages/settings-page').then((m) => m.SettingsPage),
          },
        ],
      },
    ],
  },

  // Any address that does not exist leads to the home, which already decides whether to sign in.
  { path: '**', redirectTo: '' },
];
