import { Component, computed, inject, input, output, signal } from '@angular/core';

import { TranslationService } from '../../core/i18n/translation.service';
import { SessionService } from '../../core/services/session.service';
import { TextArea } from '../../shared/components/text-area';
import { Notice, type ScreenMessage } from '../../shared/components/notice';
import { ToastService } from '../../shared/components/toast';
import { Button } from '../../shared/components/button';
import { Dialog } from '../../shared/components/dialog';
import { Switch, type SwitchOption } from '../../shared/components/switch';
import { Select, type SelectOption } from '../../shared/components/select';
import { errorKey } from '../../shared/errors';
import { STATES_OF_INTERNAL, STATES_OF_MAIN, labelOfState, interpolate } from './tags';
import { TicketsService, type Ticket } from './tickets.service';

/**
 * The actions that **move the ticket**.
 *
 * They still exist, but **are no longer shown**: since the owner's correction of 2026-09-29
 * (decision 80) the dropdown presents **statuses**, not actions, and these are only the permission
 * table from which the reachable statuses come. This way the rules —what each role can do in each
 * status— live in a single place and are not duplicated.
 *
 * The non-status ones —assign, comment, edit— are not here; they live where they are used.
 */
export type ActionOfState =
  | 'empezar'
  | 'preguntarAlUsuario'
  | 'pedirAlgo'
  | 'escalar'
  | 'devolver'
  | 'resolver'
  | 'cerrar'
  | 'reabrir';

/** What is needed to know about the ticket and the viewer to decide **what can be done** now. */
export interface ContextOfActions {
  readonly ticket: Ticket;
  readonly isSupport: boolean;
  readonly isDevelopment: boolean;
  readonly isUser: boolean;
  readonly isOwn: boolean;
  readonly isAdministrator: boolean;
  readonly canChangeState: boolean;
  readonly readOnly: boolean;
  /** The main ticket has an internal one that is not resolved yet: it cannot be closed. */
  readonly closureBlocked: boolean;
}

/**
 * The actions that **can be done right now**, in the order they are offered.
 *
 * They are exactly the rules the separate buttons already had —`puedeEmpezar()`,
 * `puedePreguntarAlUsuario()`, `puedeEscalar()`, `puedeResolver()`, `puedeCerrar()`,
 * `puedeReabrir()`…— and **no more**. The interface does not offer what the backend would reject
 * (`docs/interface-and-experience.md`, section 4.3).
 *
 * It lives here, and not in the view, so that **the two places where the control appears** —the top
 * row with a single ticket and each column's header with both— use the same rules without
 * duplicating them (decision 78).
 */
export function actionsAvailable(context: ContextOfActions): readonly ActionOfState[] {
  const { ticket, isUser, isOwn, readOnly, closureBlocked } = context;
  const isSupport = context.isSupport || context.isAdministrator;
  const isDevelopment = context.isDevelopment || context.isAdministrator;

  if (!context.canChangeState) return [];
  if (
    !ticket.internal &&
    ticket.requestType !== 'development' &&
    context.isDevelopment &&
    !context.isAdministrator
  ) {
    return [];
  }
  if (ticket.internal && context.isSupport && !context.isAdministrator) return [];

  const state = ticket.state;
  const internal = ticket.internal;
  const isDevelopmentDirect = !internal && ticket.requestType === 'development';
  const closed = state === 'closed';
  const inRunning = state === 'in_progress' || state === 'waiting';
  const actions: ActionOfState[] = [];

  if (isDevelopmentDirect) {
    // Development flow: closing and reopening is only for Development.
    if (
      isDevelopment &&
      (state === 'new' || state === 'assigned' || state === 'waiting' || state === 'resolved')
    ) {
      actions.push('empezar');
    }
    if (isDevelopment && state === 'in_progress') {
      actions.push('preguntarAlUsuario');
    }
    if (isDevelopment && inRunning) {
      actions.push('resolver');
    }
    if (!closed && !readOnly && isDevelopment) {
      actions.push('cerrar');
    }
    if (closed && isDevelopment) {
      actions.push('reabrir');
    }
    return actions;
  }

  // Starting to work on it: `nuevo → en progreso`, and on the internal one also Support's answer.
  if (
    internal
      ? (isDevelopment && (state === 'new' || state === 'assigned' || state === 'resolved')) ||
        (isSupport && state === 'waiting')
      : (isSupport || isDevelopment) &&
        (state === 'new' || state === 'assigned' || state === 'waiting' || state === 'resolved')
  ) {
    actions.push('empezar');
  }

  // Asking for something: from the user, from Support; from Support, from Development.
  if (!internal && isSupport && state === 'in_progress') {
    actions.push('preguntarAlUsuario');
  }
  if (internal && isDevelopment && state === 'in_progress') {
    actions.push('pedirAlgo');
  }

  // Escalating to Development, and its return —"it is not a code change"—, which only exist on one side.
  if (!internal && isSupport && !closed) {
    actions.push('escalar');
  }
  // Returning is Support's: it resolves the internal one with result `returned`. Development resolves with
  // "Resolve", where it chooses the result.
  if (internal && isSupport && !closed && state !== 'resolved') {
    actions.push('devolver');
  }

  if (internal ? isDevelopment && inRunning : (isSupport || isDevelopment) && inRunning) {
    actions.push('resolver');
  }

  // The internal one is no longer closed: its last status is `resolved` and closing is shared with the
  // main one. The main one is not closed while the internal one is not resolved.
  const canClose =
    !internal &&
    !closed &&
    !readOnly &&
    !closureBlocked &&
    state !== 'escalated' &&
    (isSupport || isDevelopment || (isUser && isOwn));
  if (canClose) {
    actions.push('cerrar');
  }

  if (closed && !internal && (isSupport || isDevelopment || (isUser && isOwn))) {
    actions.push('reabrir');
  }

  return actions;
}

/**
 * **Which status each action leads to**: the mapping set by decision 80, which exists so that
 * translating actions into statuses loses nothing.
 *
 * "Start" is `in_progress`; "Ask the user" and "I need something from Support" are both `en
 * espera` —each in its ticket type—; "Escalate" is `escalated`; "Resolve" is `resolved`;
 * "Close" is `closed`; "Reopen" is `in_progress` from `closed`; and "It is not a code change"
 * is also `resolved`, with result `returned` (rule 8 of section 3.3).
 */
const STATE_OF_THE_ACTION: Readonly<Record<ActionOfState, string>> = {
  empezar: 'in_progress',
  preguntarAlUsuario: 'waiting',
  pedirAlgo: 'waiting',
  escalar: 'escalated',
  devolver: 'resolved',
  resolver: 'resolved',
  cerrar: 'closed',
  reabrir: 'in_progress',
};

/**
 * **The statuses the ticket can move to now**, which is what the dropdown shows
 * (decision 80).
 *
 * No rule is recalculated: the available actions are translated with the mapping above and
 * duplicates are removed —"Return" and "Resolve" both lead to `resolved` on an internal one—. The order is
 * the canonical one for the ticket type, so that the list always reads the same and does not depend on the order
 * in which the actions were gathered.
 */
export function statesAvailable(context: ContextOfActions): readonly string[] {
  const reachable = new Set(actionsAvailable(context).map((action) => STATE_OF_THE_ACTION[action]));
  const order = context.ticket.internal ? STATES_OF_INTERNAL : STATES_OF_MAIN;

  return order.filter((state) => reachable.has(state));
}

/** What the confirmation window for a status says: which one it moves to, why and what it asks for. */
interface WindowOfState {
  /** The title: "Move the ticket to "…"?", with the status name interpolated. */
  readonly title: string;
  /** The explanation of what is going to happen, with the help that already existed. */
  readonly explanation: string;
  /** A second explanation, when the change drags something else along —the return to Support—. */
  readonly consequence: string;
  /** The text it asks for, if it does: the reason, the question, the closing comment… */
  readonly field: string;
  /** Whether that text is required to be able to confirm. */
  readonly required: boolean;
}

/**
 * The control to **change the ticket's status**, in a single dropdown.
 *
 * The owner's correction of 2026-09-29 (decision 80) changed what it shows: **it is not a list
 * of actions, it is the list of statuses** the ticket can move to now, with **the current one as
 * first option**, checked and impossible to choose. It works the same for main and internal tickets,
 * and each choice **is confirmed in a single window**, which says which one it moves to and, if that transition
 * needs a text, asks for it right there —the reason when escalating, what was done when resolving, the question
 * or what is needed from Support when going on hold, and the comment when closing, which is required
 * (decision 81)—.
 *
 * The component is the same in the two places it lives —the page's top row when a
 * single ticket is seen and each column's header when both are seen—, because it receives the ticket and
 * **inside** it has the dropdown and its window. This way there are no two copies of the same logic or two
 * ways to move a ticket. And **when choosing, the dropdown returns to its place**: it is a control
 * command, not a field with a value.
 */
@Component({
  selector: 'app-ticket-actions',
  imports: [TextArea, Notice, Button, Switch, Dialog, Select],
  templateUrl: './ticket-actions.html',
})
export class ActionsOfTicket {
  /** The ticket whose status is changed. The ticket is enough: the number and status come here. */
  readonly ticket = input.required<Ticket>();

  /** Whether the main ticket cannot be closed because its internal one is not resolved. */
  readonly closureBlocked = input(false);

  /** What has just been done: whoever set it reads the ticket again. */
  readonly change = output<void>();

  private readonly tickets = inject(TicketsService);
  private readonly texts = inject(TranslationService);
  private readonly session = inject(SessionService);

  protected readonly working = signal(false);

  /** The action result, in the shell's global toast. */
  private readonly toast = inject(ToastService);

  /**
   * The notice that a required text is missing, which is painted **inside the window**.
   *
   * It goes apart from the toast because the window's ✕ and "Cancel" close and **cannot erase the
   * result** of a change that was already made: when the window closes after confirming, the success
   * notice has to remain visible.
   */
  protected readonly errorOfTheWindow = signal<string | null>(null);

  /** The status waiting for its confirmation window. `null` means none is open. */
  protected readonly pending = signal<string | null>(null);
  protected readonly text = signal('');
  protected readonly result = signal<'work' | 'returned'>('work');

  /**
   * How many times it has returned to the current status option.
   *
   * It is not business data: it is what makes **the dropdown return to its place** after each
   * choice. The options' `[selected]` is only rewritten when the expression changes, so with
   * the same value the control would keep showing the last chosen status; by changing the value of the
   * current option, Angular returns it to it. And the value is changed, the control is not recreated, so as not to
   * lose focus.
   */
  private readonly generation = signal(0);

  protected t() {
    return this.texts.texts();
  }

  protected readonly isUser = computed(() => this.session.user()?.role === 'user');
  protected readonly isSupport = computed(() => this.session.user()?.role === 'support');
  protected readonly isDevelopment = computed(() => this.session.user()?.role === 'development');
  protected readonly isAdministrator = computed(() => this.session.isAdministrator());
  /** The pure Administrator is operational in 1.4; the server capability still governs the screen. */
  protected readonly readOnly = computed(() => false);
  protected readonly isOwn = computed(
    () => this.ticket().requester?.id === this.session.user()?.id,
  );
  protected readonly canChangeState = computed(() => {
    if (this.isAdministrator()) return true;
    if (this.ticket().internal) return this.isDevelopment();
    if (this.ticket().requestType === 'development') return this.isDevelopment();
    return this.isSupport() || (this.isUser() && this.isOwn());
  });

  /** What decides **what can be done**, without repeating any rule in the view. */
  private readonly context = computed<ContextOfActions>(() => ({
    ticket: this.ticket(),
    isSupport: this.isSupport(),
    isDevelopment: this.isDevelopment(),
    isUser: this.isUser(),
    isOwn: this.isOwn(),
    isAdministrator: this.isAdministrator(),
    canChangeState: this.canChangeState(),
    readOnly: this.readOnly(),
    closureBlocked: this.closureBlocked(),
  }));

  /** **Only reachable statuses**: neither those already past nor those this role cannot move. */
  protected readonly states = computed<readonly string[]>(() => statesAvailable(this.context()));

  /** The next action worth offering as a primary button. */
  protected readonly primaryAction = computed<ActionOfState | null>(() => {
    const actions = actionsAvailable(this.context());
    const order: ActionOfState[] = [
      'reabrir',
      'resolver',
      'cerrar',
      'escalar',
      'empezar',
      'preguntarAlUsuario',
      'pedirAlgo',
      'devolver',
    ];
    return order.find((action) => actions.includes(action)) ?? null;
  });

  /**
   * The value of **the current status option**, which is the first and cannot be chosen.
   *
   * It carries the generation count so that it **changes on every choice**: it is what forces the
   * dropdown to return to its place instead of keeping the last chosen status (see `generacion`).
   * Choosing it does nothing: it is not a destination, it is where the ticket is.
   */
  protected readonly valueOfStateCurrent = computed(() => `actual:${this.generation()}`);

  /**
   * The dropdown options: **the current status first**, checked and impossible to choose, and
   * behind it **only the reachable statuses**. If there are none, the component shows nothing.
   */
  protected readonly options = computed<readonly SelectOption[]>(() => {
    const group = this.labelOfControl();

    return [
      {
        value: this.valueOfStateCurrent(),
        label: this.labelOf(this.ticket().state),
        group,
        disabled: true,
      },
      ...this.states().map((state) => ({
        value: state,
        label: this.labelOf(state),
        group,
      })),
    ];
  });

  /** The result only appears when resolving an internal one, and Development chooses it. */
  protected readonly optionsResult = computed<readonly SwitchOption[]>(() => {
    if (!this.ticket().internal || this.pending() !== 'resolved' || !this.isDevelopment()) {
      return [];
    }

    return [
      { value: 'work', label: this.t().tickets.resultadoTrabajo },
      { value: 'returned', label: this.t().tickets.resultadoDevuelto },
    ];
  });

  /**
   * The dropdown's accessible name.
   *
   * **The accessible label** is `tickets.estadoDelTicket` ("Ticket status"): the control changes the
   * status, and its name has to say so (`accionesDelTicket` was from when it chose actions). While the
   * owner confirms the new key, this one is reused, which is the one already in place
   * (`AGENTS.md`: texts are not written inside the component).
   */
  protected labelOfControl(): string {
    return this.t().tickets.estadoDelTicket;
  }

  /** A status name, with the same language as the rest of the screen and the role. */
  protected labelOf(state: string): string {
    return labelOfState(this.t(), state, this.isUser());
  }

  /**
   * When choosing a status: **the dropdown returns to its place** and **a single window** opens —the one
   * that confirms the change and, if needed, asks for the text—. Everything goes through here, including `in_progress`:
   * there are no changes that are made without confirming.
   */
  protected primaryLabel(action: ActionOfState): string {
    const texts = this.t().tickets;
    switch (action) {
      case 'empezar':
        return texts.empezar;
      case 'preguntarAlUsuario':
        return texts.preguntarAlUsuario;
      case 'pedirAlgo':
        return texts.pedirAlgo;
      case 'escalar':
        return texts.escalar;
      case 'devolver':
        return texts.devolver;
      case 'resolver':
        return texts.resolver;
      case 'cerrar':
        return texts.cerrar;
      case 'reabrir':
        return texts.reabrir;
      default:
        return '';
    }
  }

  protected startPrimary(action: ActionOfState): void {
    this.choose(STATE_OF_THE_ACTION[action]);
  }

  protected choose(value: string): void {
    this.toast.close();
    this.errorOfTheWindow.set(null);

    // The current status is not a destination: if it is chosen, nothing happens.
    if (!value || value.startsWith('actual:')) {
      return;
    }

    // **It returns to its place**: it is a control command, not a field with a value. The value of the
    // current option is changed so that Angular returns it to it.
    this.generation.update((howMany) => howMany + 1);

    this.text.set('');
    this.pending.set(value);
    // Support can only return; Development chooses in the window.
    this.result.set(this.ticket().internal && this.isSupport() ? 'returned' : 'work');
  }

  protected closeDialog(): void {
    this.pending.set(null);
    this.text.set('');
    // Only what belongs to the window is cleared: the result of a change already made stays where it is read.
    this.errorOfTheWindow.set(null);
  }

  /**
   * What the window of the waiting status says: which one it moves to, with what help it is explained and
   * what text it asks for.
   *
   * **The texts live in the dictionary** and the ones already there for each action are reused
   * (`AGENTS.md`). The reason for each one:
   *
   * · `escalated` asks for the reason, with the escalation help.
   * · `resolved` asks what has been done, with the resolve help.
   * · `waiting` on a main ticket is **asking the user**: it asks for the question.
   * · `waiting` on an internal one is **returning the case to Support without closing it** (rule 2): it asks what is
   *   needed and the return help explains it.
   * · `closed` **always** asks for the comment (decision 81), and on an internal one that was not resolved
   *   it also **returns the case to Support** (rule 8): that is why it carries the second explanation.
   * · `in_progress` from `closed` is **reopening it**; from `new` or `waiting` it only confirms.
   */
  protected readonly window = computed<WindowOfState>(() => {
    const state = this.pending();
    const texts = this.t().tickets;
    const fromValue = this.ticket().state;
    const internal = this.ticket().internal;

    if (!state) {
      return { title: '', explanation: '', consequence: '', field: '', required: false };
    }

    const title = interpolate(texts.pasarA, { state: this.labelOf(state) });

    switch (state) {
      case 'escalated':
        return {
          title,
          explanation: texts.escalarAyuda,
          consequence: '',
          field: texts.motivo,
          required: true,
        };

      case 'resolved':
        // Support does not resolve work: its "Resolved" is the return to Support (`returned`), and the
        // window says so, so that it does not look like it can consider Development's work finished.
        return {
          title,
          explanation:
            internal && this.isSupport() ? texts.devolverConsecuencia : texts.resolverAyuda,
          consequence: '',
          field: texts.queSeHizo,
          required: true,
        };

      case 'waiting':
        // **"On hold" only confirms** (owner's decision, 2026-09-29, decision 88): before
        // it asked for the text —the question to the user, or what you need from Support— and now it asks nothing. The
        // window still **says what is going to happen**, which is what is needed to decide.
        // **The only status that asks for text is "Closed"** (the closing comment, decision 81).
        return internal
          ? {
              title,
              explanation: texts.devolverConsecuencia,
              consequence: '',
              field: '',
              required: false,
            }
          : {
              title,
              explanation: texts.preguntarConsecuencia,
              consequence: '',
              field: '',
              required: false,
            };

      case 'closed':
        return {
          title,
          // Closing always asks for the reason, and it stays in the conversation (decision 81).
          explanation: texts.cierreAyuda,
          consequence: '',
          field: texts.comentarioDelCierre,
          required: true,
        };

      case 'in_progress':
        return {
          title,
          // Reopening and starting explain their own thing: both leave the ticket in progress, and they do not
          // mean the same.
          explanation:
            fromValue === 'closed' || fromValue === 'resolved'
              ? texts.reabrirAyuda
              : texts.empezarConsecuencia,
          consequence: '',
          field: '',
          required: false,
        };

      default:
        return { title, explanation: '', consequence: '', field: '', required: false };
    }
  });

  /**
   * Makes the change the window was waiting for.
   *
   * **Nothing is sent without the required text**: when closing, without a comment, the same notice
   * that translates the backend's `422` is shown (`tickets.cierre.sinComentario`), and the change does not go out. It is the
   * same rule as the required category: what cannot be missing is checked where it is written.
   */
  protected async confirm(): Promise<void> {
    const state = this.pending();
    if (!state) {
      return;
    }

    const number = this.ticket().number;
    const text = this.text().trim();

    if (this.window().required && !text) {
      this.errorOfTheWindow.set(
        state === 'closed'
          ? this.texts.error('tickets.cierre.sinComentario')
          : this.t().tickets.comentarioVacio,
      );
      return;
    }
    if (this.ticket().internal && state === 'resolved' && this.result() === 'returned' && !text) {
      this.errorOfTheWindow.set(this.texts.error('tickets.devolution.commentRequired'));
      return;
    }

    this.closeDialog();

    await this.act(async () => {
      switch (state) {
        // Escalating has its own door in the backend —it creates or reopens the internal one and requires a reason—, so
        // it does not go through the status change, even though it is the `escalated` status (decision 80).
        case 'escalated':
          await this.tickets.escalate(number, text);
          return { variant: 'exito', text: this.t().tickets.escaladoAviso };

        // Reopening a closed main ticket also has its own action in the backend: `cerrado → en
        // progreso` is not done through the status change.
        case 'in_progress':
          if (this.ticket().state === 'closed') {
            await this.tickets.reopen(number);
            return { variant: 'exito', text: this.t().tickets.reabiertoAviso };
          }

          await this.tickets.moveState(number, { to: 'in_progress' });
          return { variant: 'exito', text: this.t().tickets.estadoCambiado };

        // The text goes **in the same status change**, and not in a separate comment: that is what the
        // endpoint asks for and what makes closing store the reason as a conversation comment.
        // When closing it goes **always**; in the others, only if it has been written.
        case 'resolved':
          await this.tickets.moveState(number, this.changeTO(state, text));
          return { variant: 'exito', text: this.t().tickets.resueltoAviso };

        case 'waiting':
          await this.tickets.moveState(number, this.changeTO(state, text));
          return { variant: 'exito', text: this.t().tickets.estadoCambiado };

        case 'closed':
          await this.tickets.moveState(number, this.changeTO(state, text));
          return { variant: 'exito', text: this.t().tickets.cerradoAviso };

        default:
          return null;
      }
    });
  }

  /**
   * The body of the status change: `{ to }` and, when there is something to say, `{ to, comment }`.
   *
   * The `comment` also goes in the statuses that do not ask for it if it has been written —today that cannot happen,
   * because those do not show a field, but it is the rule— and **when closing it always goes**, which is what the
   * backend requires (decision 81).
   */
  private changeTO(
    state: string,
    text: string,
  ): {
    to: string;
    comment?: string;
    resolutionKind?: 'work' | 'returned';
  } {
    const change: { to: string; comment?: string; resolutionKind?: 'work' | 'returned' } = {
      to: state,
    };
    if (text || state === 'closed') {
      change.comment = text;
    }
    if (this.ticket().internal && state === 'resolved') {
      change.resolutionKind = this.result();
    }

    return change;
  }

  /** Makes the change and leaves the screen informed of what happened, good or bad. */
  private async act(action: () => Promise<ScreenMessage | null>): Promise<void> {
    this.working.set(true);
    this.toast.close();

    try {
      const result = await action();
      if (result) this.toast.show(result);
      this.change.emit();
    } catch (error) {
      this.toast.show({ variant: 'error', text: this.texts.error(errorKey(error)) });
    } finally {
      this.working.set(false);
    }
  }
}
