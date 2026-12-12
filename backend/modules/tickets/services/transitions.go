package services

import (
	"errors"
	"strings"

	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// UpdateInput is what can be changed in a ticket: the subject, the description, the category, and the
// tags. The escalation reason **is not edited**, and the state goes through its own actions
// (docs/modules/tickets.md, section 2.1).
//
// The category and tags use pointers because this is the `PATCH` that already existed: nil is “do not
// touch it”, and that distinguishes correcting the category from leaving it as it was.
type UpdateInput struct {
	Subject     string
	Description string
	CategoryID  *int64
	// A nil SubcategoryID is “do not touch it”; when the category changes, the service revalidates it anyway.
	SubcategoryID *int64
	Tags          *[]string
}

// Update changes the subject or the description, and leaves the mark of the field that was touched.
//
// **A closed ticket is not edited**: it is reopened first (decision 31). It is the same rule that was already
// decided for comments, and it does not leave two ways of saying the same thing.
func (s *Service) Update(number string, input UpdateInput, actor auth.Identity) (Ticket, error) {
	ticket, err := s.tickets.ByNumber(number)
	if err != nil {
		return Ticket{}, translateTicket(err)
	}

	detail, err := s.detailOfMain(ticket, actor)
	if err != nil {
		return Ticket{}, err
	}

	if !canEdit(actor, detail.Ticket) {
		return Ticket{}, ErrForbidden
	}
	if ticket.State == repositories.StateClosed {
		return Ticket{}, ErrClosed
	}

	// The subject is plain text and the description is **formatted text**: sanitization applies only to the
	// description, and if it does not pass, nothing is stored (docs/modules/tickets.md, section 2.3).
	subject := strings.TrimSpace(input.Subject)
	description := strings.TrimSpace(input.Description)
	if subject == "" {
		return Ticket{}, ErrSubjectRequired
	}
	if description == "" {
		return Ticket{}, ErrBodyRequired
	}
	if description, err = SanitizeBody(description); err != nil {
		return Ticket{}, err
	}

	// **The mention is also valid in the description** (docs/modules/tickets.md, decision 58), when creating it
	// and when editing it. Only what is really being written is validated: if the `PATCH` changes the
	// subject and leaves the description as it was, no account is demanded of a text that is not touched.
	previouss := MencionesOfBody(ticket.Description)
	menciones := MencionesOfBody(description)
	descriptionChanged := ticket.Description != description

	if descriptionChanged {
		if err := s.validateMenciones(menciones, previouss, actor); err != nil {
			return Ticket{}, err
		}
	}

	// **The category and subcategory are changed with the same rules as at creation**, and they are changed by
	// whoever can edit the ticket: the requester on their own and Support. Development does not write on the
	// main ticket (docs/users-and-permissions.md, rule 2 of section 3).
	category := detail.Ticket.Category
	categoryCambia := false
	var categoryElegida *repositories.TicketCategory

	if input.CategoryID != nil {
		cambiada, err := s.categoryToTicket(*input.CategoryID)
		if err != nil {
			return Ticket{}, err
		}

		categoryElegida = &cambiada
		category = toCategory(cambiada)
		categoryCambia = ticket.CategoryID == nil || *ticket.CategoryID != cambiada.ID
	}

	// The subcategory is resolved together with the effective category. If the `PATCH` does not bring it and the
	// category does not change, it stays as it was; if the category changes, it is revalidated: a category
	// with active subcategories requires it, and one without them clears whatever there was.
	subcategoryID := ticket.SubcategoryID
	subcategoryCambia := false

	if input.SubcategoryID != nil || categoryCambia {
		base := categoryElegida
		if base == nil {
			current, err := s.categoryToTicket(*ticket.CategoryID)
			if err != nil {
				return Ticket{}, err
			}
			base = &current
		}

		elegida, err := s.subcategoryToTicket(*base, input.SubcategoryID)
		if err != nil {
			return Ticket{}, err
		}

		subcategoryID = idOfSubcategory(elegida)
		subcategoryCambia = !sameID(ticket.SubcategoryID, subcategoryID)
	}

	tags := detail.Ticket.Tags
	tagsCambian := input.Tags != nil

	if tagsCambian {
		effectiveCategory := ticket.CategoryID
		if categoryCambia && categoryElegida != nil {
			effectiveCategory = &categoryElegida.ID
		}
		tags, err = s.tagsOfCatalog(*input.Tags, actor, effectiveCategory)
		if err != nil {
			return Ticket{}, err
		}
	}

	// A category change may leave tags that do not belong to the new category. They are removed
	// instead of keeping a ticket classified outside its category.
	if categoryCambia {
		tags = s.tagsOfTheCategory(tags, categoryElegida)
	}

	now := s.now()
	subjectCambia := ticket.Subject != subject
	cambio := subjectCambia || descriptionChanged || categoryCambia || subcategoryCambia || tagsCambian
	if !cambio {
		return detail.Ticket, nil
	}

	if ticket.Subject != subject {
		ticket.Subject = subject
		ticket.SubjectEditedAt = &now
	}
	if ticket.Description != description {
		ticket.Description = description
		ticket.DescriptionEditedAt = &now
	}
	if categoryCambia {
		ticket.CategoryID = &category.ID
	}
	if subcategoryCambia {
		ticket.SubcategoryID = subcategoryID
	}

	err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		if err := s.tickets.UpdateTicket(tx, ticket); err != nil {
			return err
		}

		// Tags are fully replaced, like the text: removing one is removing it from the list.
		if tagsCambian || categoryCambia {
			if err := s.categories.ReplaceTags(tx, ticket.ID, tags, ticket.CategoryID, ticket.RequestType, actor.ID); err != nil {
				return err
			}
		}

		if err := s.conversation.AddHistory(tx, repositories.Anotar(
			repositories.DestinationOfMain(ticket.ID),
			&actor.ID,
			"edited",
			"",
			"",
			"",
		)); err != nil {
			return err
		}

		// Editing the description readjusts observers like a comment: new mentions are
		// added and those no body of the thread mentions anymore are removed (decision 63).
		return s.synchronizeObservers(
			tx,
			repositories.DestinationOfMain(ticket.ID),
			ticket.Description,
			previouss,
			menciones,
			actor.ID,
		)
	})
	if err != nil {
		return Ticket{}, err
	}

	// The tagging notice goes only to whoever is mentioned **again**, and after saving: the
	// email is a notice, not the action.
	s.notifyTagged(number, ticket.Subject, diferencia(menciones, previouss))

	// The edition always counts as the last movement, but **Summary is only recalculated when the
	// text that feeds it changes**: the subject or the description (docs/modules/tickets.md, section 22).
	kinds := []string{KindLastAction}
	if subjectCambia || descriptionChanged {
		kinds = append([]string{KindSummary}, kinds...)
	}
	s.requestToEngine(number, kinds...)

	updated, err := s.detailOfMain(ticket, actor)
	if err != nil {
		return Ticket{}, err
	}

	return updated.Ticket, nil
}

// tagsOfCatalog normalizes the arriving list and checks that every tag belongs to the ticket's
// category. Tags are never created from a ticket.
func (s *Service) tagsOfCatalog(tags []string, actor auth.Identity, categoryID *int64) ([]string, error) {
	_ = actor

	normalizadas, err := NormalizeTags(tags)
	if err != nil {
		return nil, err
	}
	if len(normalizadas) == 0 {
		return normalizadas, nil
	}
	if categoryID == nil {
		return nil, ErrTagDesconocida
	}

	for _, tag := range normalizadas {
		if _, err := s.categories.TagNameByNormalized(tag, categoryID); err != nil {
			if errors.Is(err, repositories.ErrTagNotFound) {
				return nil, ErrTagDesconocida
			}
			return nil, err
		}
	}

	return normalizadas, nil
}

// tagsOfTheCategory keeps only the tags that exist in the new category. It is used when a ticket
// changes category so that no tag remains attached to the wrong classification.
func (s *Service) tagsOfTheCategory(tags []string, category *repositories.TicketCategory) []string {
	if category == nil {
		return nil
	}
	kept := make([]string, 0, len(tags))
	for _, tag := range tags {
		if _, err := s.categories.TagNameByNormalized(tag, &category.ID); err == nil {
			kept = append(kept, tag)
		}
	}
	return kept
}

// tagsEqual compares two tag lists **regardless of order**: `TagsByTicket` returns them
// by name, and what matters is the set, not how it comes.
func tagsEqual(a, other []string) bool {
	if len(a) != len(other) {
		return false
	}

	views := make(map[string]int, len(a))
	for _, tag := range a {
		views[tag]++
	}
	for _, tag := range other {
		views[tag]--
		if views[tag] < 0 {
			return false
		}
	}

	return true
}

// UpdateTags changes **only the tags** of a ticket, and it is what allows Development to tag
// from the internal ticket (decision 85): tags are **the main ticket's** and the internal ticket inherits them
// (decision 67), so they are applied to the main ticket even if the number that arrives is the internal ticket's.
//
// The door is the same as the rest of the classification: whoever can edit the ticket. Development
// does not write on the main ticket —with the main ticket's number it receives `403`, as with the subject—, but **on
// the internal ticket it can tag**, which is what 85 recognizes. The internal ticket's number is resolved
// with `byNumber`, the same mechanism that assign and move use, and not with a new one.
//
// The catalog is curated as in `Update`: whoever is not the Administrator chooses from the ones that exist, and a
// tag that does not exist responds `422` (`tickets.etiqueta.desconocida`).
func (s *Service) UpdateTags(number string, tags []string, actor auth.Identity) (Ticket, error) {
	main, isInternal, _, err := s.byNumber(number)
	if err != nil {
		return Ticket{}, err
	}

	if isInternal {
		// The internal ticket belongs to Development; Support reads and comments only.
		if !canManageTicketTags(actor, Ticket{Internal: true}) {
			return Ticket{}, ErrForbidden
		}

		internal, _, err := s.tickets.InternalByTicket(main.ID)
		if err != nil {
			return Ticket{}, err
		}
		if internal.State == repositories.StateClosed {
			return Ticket{}, ErrClosed
		}
	} else {
		detail, err := s.detailOfMain(main, actor)
		if err != nil {
			return Ticket{}, err
		}

		if !canManageTicketTags(actor, detail.Ticket) {
			return Ticket{}, ErrForbidden
		}
		if main.State == repositories.StateClosed {
			return Ticket{}, ErrClosed
		}
	}

	tags, err = s.tagsOfCatalog(tags, actor, main.CategoryID)
	if err != nil {
		return Ticket{}, err
	}

	// If the list is the same, there is nothing to save: an “edited” that did not happen is not recorded, nor is the
	// summary requested from the engine again.
	currents, err := s.categories.TagsByTicket(main.ID)
	if err != nil {
		return Ticket{}, err
	}
	if tagsEqual(currents, tags) {
		return s.ticketOf(number, actor)
	}

	// **Tags live on the main ticket** (decision 67): they are replaced by its identifier, which is
	// what `byNumber` resolves whether the number was the main ticket's or the internal ticket's.
	err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		if err := s.categories.ReplaceTags(tx, main.ID, tags, main.CategoryID, main.RequestType, actor.ID); err != nil {
			return err
		}

		return s.conversation.AddHistory(tx, repositories.Anotar(
			repositories.DestinationOfMain(main.ID),
			&actor.ID,
			"edited",
			"",
			"",
			"",
		))
	})
	if err != nil {
		return Ticket{}, err
	}

	// Tagging is one more movement, and the engine counts it in the last action (docs/modules/ai.md,
	// decision 4).
	s.requestToEngine(number, KindLastAction)

	return s.ticketOf(number, actor)
}

// Assign sets the assignee. Distribution decides the starting point, not the destination: reassigning is always
// possible (docs/modules/tickets.md, section 3.3).
func (s *Service) Assign(number string, assigneeID int64, actor auth.Identity) (Ticket, error) {
	ticket, internal, _, err := s.byNumber(number)
	if err != nil {
		return Ticket{}, err
	}

	if !s.canAssign(actor, Ticket{Internal: internal, RequestType: ticket.RequestType}) {
		return Ticket{}, ErrForbidden
	}

	// Who can be the assignee: on the main ticket, a Support technician; on the internal ticket, someone from
	// Development (decision 33).
	role := auth.RoleSupport
	if internal || ticket.RequestType == "development" {
		role = auth.RoleDevelopment
	}

	candidates, err := s.accounts.ActiveByRole(role)
	if err != nil {
		return Ticket{}, err
	}

	var elegido *auth.Account
	for i := range candidates {
		if candidates[i].ID == assigneeID {
			elegido = &candidates[i]
			break
		}
	}
	if elegido == nil {
		return Ticket{}, ErrAssigneeUnknown
	}

	err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		if internal {
			ticketInternal, _, err := s.tickets.InternalByTicket(ticket.ID)
			if err != nil {
				return err
			}

			from, to := "", ""
			if ticketInternal.State == repositories.StateNew {
				from, to = ticketInternal.State, repositories.StateAssigned
				ticketInternal.State = repositories.StateAssigned
			}
			ticketInternal.AssigneeID = &elegido.ID
			if err := s.tickets.UpdateInternal(tx, ticketInternal); err != nil {
				return err
			}

			return s.conversation.AddHistory(tx, repositories.Anotar(
				repositories.DestinationOfInternal(ticketInternal.ID),
				&actor.ID,
				"assigned",
				from,
				to,
				elegido.FullName(),
			))
		}

		from, to := "", ""
		if ticket.State == repositories.StateNew {
			from, to = ticket.State, repositories.StateAssigned
			ticket.State = repositories.StateAssigned
		}
		ticket.AssigneeID = &elegido.ID
		if err := s.tickets.UpdateTicket(tx, ticket); err != nil {
			return err
		}

		return s.conversation.AddHistory(tx, repositories.Anotar(
			repositories.DestinationOfMain(ticket.ID),
			&actor.ID,
			"assigned",
			from,
			to,
			elegido.FullName(),
		))
	})
	if err != nil {
		return Ticket{}, err
	}

	// Assigning is one more movement, and the engine counts it in the last action (decision 4).
	s.requestToEngine(number, KindLastAction)

	return s.ticketOf(number, actor)
}

// Move takes a ticket to another state, with what that movement drags: the history, what is
// synchronized with the main ticket, and, if it comes, **a comment**.
//
// The transition table in `docs/modules/tickets.md`, section 3, is the one that rules: what is not
// there cannot be done, and neither can it be done by whoever is not in the row.
//
// **A ticket is not closed without saying why** (decision 81): when closing, `comment` is mandatory —it is
// moved by Support, Development on the internal ticket, or the requester, and all three through the same path— and
// it stays **as a conversation comment** written by whoever closes. Without it, the response is
// `tickets.cierre.sinComentario`. In the other states the comment is optional, and if it comes it is stored
// anyway; if it does not come, nothing changes compared to before.
func (s *Service) Move(number, to, comment string, actor auth.Identity) (Ticket, error) {
	return s.MoveWithResolution(number, to, comment, "", actor)
}

// MoveWithResolution is Move with the result of an internal resolution. The result is only accepted
// when resolving an internal ticket: `work` for finished work and `returned` for “this is not a code
// change”. The main ticket carries no result.
func (s *Service) MoveWithResolution(number, to, comment, resolutionKind string, actor auth.Identity) (Ticket, error) {
	ticket, internal, _, err := s.byNumber(number)
	if err != nil {
		return Ticket{}, err
	}

	if !stateValid(to, internal) {
		return Ticket{}, ErrStateUnknown
	}

	// The state one starts from is **the moved ticket's**: on an internal ticket, its own, which does not
	// have to be the main ticket's.
	internalCurrent, there_isInternal, err := s.tickets.InternalByTicket(ticket.ID)
	if err != nil {
		return Ticket{}, err
	}

	from := ticket.State
	if internal {
		// The internal ticket's closure is shared: while the main ticket is closed, the internal ticket does not
		// move even if the table still says `resolved`.
		if internalCurrent.ClosedAt != nil || ticket.State == repositories.StateClosed {
			return Ticket{}, ErrClosed
		}
		from = internalCurrent.State
	}

	// The result only exists in the resolution of an internal ticket.
	if to == repositories.StateResolved && internal {
		if resolutionKind == "" {
			resolutionKind = ResolutionTrabajo
		}
		if resolutionKind != ResolutionTrabajo && resolutionKind != ResolutionReturned {
			return Ticket{}, ErrResolutionUnknown
		}
		if resolutionKind == ResolutionReturned && strings.TrimSpace(comment) == "" {
			return Ticket{}, ErrDevolucionWithoutComment
		}
	} else if resolutionKind != "" {
		return Ticket{}, ErrResolutionUnknown
	}

	// First, whether that movement exists: what is not in the table is not done, no matter who
	// requests it. Then, whether it is for whoever requests it: that is already a permission, and it is answered differently. The comment
	// is requested **after the permission**: whoever cannot close the ticket is not corrected on the text.
	if !transitionExists(internal, from, to) {
		return Ticket{}, ErrTransitionNotAllowed
	}
	if !s.canRelocateWithResult(actor, ticket, internal, from, to, resolutionKind) {
		return Ticket{}, ErrForbidden
	}

	// **The main ticket is not closed with the internal ticket unresolved**: closure is shared and the internal ticket
	// must have reached `resolved` before.
	if !internal && to == repositories.StateClosed && there_isInternal && internalCurrent.State != repositories.StateResolved {
		return Ticket{}, ErrCierreWithInternalPending
	}

	text, menciones, err := s.prepararCommentOfMovimiento(to, comment, actor)
	if err != nil {
		return Ticket{}, err
	}

	err = s.relocate(ticket, internalCurrent, internal, to, actor, text, menciones, resolutionKind)
	if err != nil {
		return Ticket{}, err
	}

	s.avisarMovimiento(ticket, internalCurrent, internal, from, to)

	// Whoever was just tagged in the movement's comment receives the same notice as in a
	// comment: it is one more comment (decision 81).
	s.notifyTagged(number, ticket.Subject, menciones)

	// **The last action** is rewritten with every movement (docs/modules/ai.md, decision 4), and
	// on an internal ticket that returns the main ticket there are **two** tickets that have changed: the internal ticket and its
	// main ticket. Both are requested.
	s.requestToEngine(number, KindLastAction)
	if internal && ticket.State != from {
		s.requestToEngine(ticket.Number, KindLastAction)
	}

	return s.ticketOf(number, actor)
}

// ticketOf re-reads the ticket after a change: it answers with what really exists, not with
// what we believed would be left.
func (s *Service) ticketOf(number string, actor auth.Identity) (Ticket, error) {
	detail, err := s.ByNumber(number, actor)
	if err != nil {
		return Ticket{}, err
	}

	return detail.Ticket, nil
}

// prepararCommentOfMovimiento prepares the comment that accompanies a state change.
//
// **Closing requires saying it** (decision 81): without a comment —neither empty, nor only spaces— it is rejected with
// `tickets.cierre.sinComentario`, and the server rejects it, not the screen. In the other states the
// comment is optional and, without it, there is nothing to prepare.
//
// When it comes, it goes through **the same as a normal comment**: it is sanitized like the body of any
// comment (the allowlist of section 2.3) and its mentions are validated like those of any
// body (decision 59). That is why whoever closes **can keep tagging** with their notice if they are Support or
// Development, and the requester keeps the same rule as when commenting: they do not introduce new mentions.
func (s *Service) prepararCommentOfMovimiento(to, comment string, actor auth.Identity) (string, []int64, error) {
	text := strings.TrimSpace(comment)

	if to == repositories.StateClosed && text == "" {
		return "", nil, ErrCierreWithoutComment
	}
	if text == "" {
		return "", nil, nil
	}

	sanitized, err := SanitizeBody(text)
	if err != nil {
		return "", nil, err
	}

	menciones := MencionesOfBody(sanitized)
	if err := s.validateMenciones(menciones, nil, actor); err != nil {
		return "", nil, err
	}

	return sanitized, menciones, nil
}

// commentOfMovimiento writes, inside the movement's transaction, the comment that
// accompanies it. Without text it writes nothing: a movement's comment only exists if it comes.
//
// `previouss` is empty because it is a new comment: all its mentions are new and whoever is
// tagged becomes an observer of the ticket, as in any comment (decision 63).
func (s *Service) commentOfMovimiento(tx *gorm.DB, destination repositories.Destination, text string, actor auth.Identity, description string, menciones []int64) (*int64, error) {
	if text == "" {
		return nil, nil
	}

	created, err := s.writeCommentInTx(tx, destination, text, actor, description, nil, menciones)
	if err != nil {
		return nil, err
	}

	return &created.ID, nil
}

// relocate makes the state change and its effects, all in one transaction: **the state, the closing
// comment, and what is synchronized with the main ticket, or nothing** (decision 81).
func (s *Service) relocate(main repositories.Ticket, internalCurrent repositories.InternalTicket, isInternal bool, to string, actor auth.Identity, comment string, menciones []int64, resolutionKind string) error {
	return s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		now := s.now()

		if isInternal {
			internal, _, err := s.tickets.InternalByTicket(main.ID)
			if err != nil {
				return err
			}

			from := internal.State
			internal.State = to
			if to == repositories.StateResolved {
				internal.ResolvedAt = &now
				kind := resolutionKind
				internal.ResolutionKind = &kind
			}
			if from == repositories.StateResolved && to == repositories.StateInProgreso {
				internal.ResolvedAt = nil
				internal.ResolutionKind = nil
			}
			if err := s.tickets.UpdateInternal(tx, internal); err != nil {
				return err
			}

			// The comment goes before the history entry so that on the timeline the why is read
			// first and the closure after.
			commentID, err := s.commentOfMovimiento(tx, repositories.DestinationOfInternal(internal.ID), comment, actor, "", menciones)
			if err != nil {
				return err
			}

			evento := ""
			detail := ""
			if to == repositories.StateResolved && resolutionKind == ResolutionReturned {
				evento = "returned"
				detail = "devuelto a Soporte"
			}
			if err := s.historyOfStateWithEvento(tx, repositories.DestinationOfInternal(internal.ID), &actor.ID, from, to, evento, detail, commentID); err != nil {
				return err
			}

			return s.synchronizeWithTheMain(tx, main, internal, from, to)
		}

		from := main.State
		main.State = to
		if to == repositories.StateResolved {
			main.ResolvedAt = &now
			// Resolving clears the previous closure: a reopened ticket cannot keep saying that it was
			// closed, and the history already records when each thing happened.
			main.ClosedAt = nil
		}
		if to == repositories.StateClosed {
			main.ClosedAt = &now
		}
		if to == repositories.StateInProgreso && from == repositories.StateResolved {
			main.ResolvedAt = nil
		}

		if err := s.tickets.UpdateTicket(tx, main); err != nil {
			return err
		}

		// **Resolving the main ticket resolves the open internal ticket**: closure is no longer an independent
		// matter of the internal ticket, and thus no internal ticket is left in progress with the main ticket waiting to be closed.
		if to == repositories.StateResolved && internalCurrent.ID != 0 && internalCurrent.State != repositories.StateResolved {
			previous := internalCurrent.State
			kind := ResolutionCierreMain
			internalCurrent.State = repositories.StateResolved
			internalCurrent.ResolvedAt = &now
			internalCurrent.ResolutionKind = &kind
			internalCurrent.ClosedAt = nil
			if err := s.tickets.UpdateInternal(tx, internalCurrent); err != nil {
				return err
			}
			if err := s.conversation.AddHistory(tx, repositories.Anotar(
				repositories.DestinationOfInternal(internalCurrent.ID),
				nil,
				"resolved",
				previous,
				repositories.StateResolved,
				"lo provocó la resolución del principal "+main.Number,
			)); err != nil {
				return err
			}
		}

		// **Closing the main ticket closes the resolved internal ticket**: the internal ticket's state remains
		// resolved and `closed_at` is the shared closure.
		if to == repositories.StateClosed && internalCurrent.ID != 0 && internalCurrent.ClosedAt == nil {
			internalCurrent.ClosedAt = &now
			if err := s.tickets.UpdateInternal(tx, internalCurrent); err != nil {
				return err
			}
			if err := s.conversation.AddHistory(tx, repositories.Anotar(
				repositories.DestinationOfInternal(internalCurrent.ID),
				nil,
				"closed",
				repositories.StateResolved,
				repositories.StateClosed,
				"cierre compartido con el principal "+main.Number,
			)); err != nil {
				return err
			}
		}

		// The main ticket's description counts as a body of its thread, as in a normal comment:
		// the observer readjustment needs it (decision 63).
		commentID, err := s.commentOfMovimiento(tx, repositories.DestinationOfMain(main.ID), comment, actor, main.Description, menciones)
		if err != nil {
			return err
		}

		if err := s.historyOfState(tx, repositories.DestinationOfMain(main.ID), &actor.ID, from, to, commentID); err != nil {
			return err
		}
		return s.recordSLAMilestone(tx, main, to, now)
	})
}

// synchronizeWithTheMain applies rules 2 and 5: the main ticket stops saying “Development has it”
// when the internal ticket returns to Support. **It only acts from `escalated`**: a main ticket `resolved` or
// `closed` is never moved by a change in the internal ticket.
func (s *Service) synchronizeWithTheMain(tx *gorm.DB, main repositories.Ticket, internal repositories.InternalTicket, from, to string) error {
	devuelve := false

	switch {
	// Rule 2: if the internal ticket waits for Support, the main ticket moves to `in_progress`.
	case to == repositories.StateWaiting:
		devuelve = true

	// Rule 5: when the internal ticket is resolved, the main ticket returns to Support, which is who explains
	// to the user what was done.
	case to == repositories.StateResolved && from != repositories.StateResolved:
		devuelve = true
	}

	if !devuelve || main.State != repositories.StateEscalated {
		return nil
	}

	previous := main.State
	main.State = repositories.StateInProgreso

	if err := s.tickets.UpdateTicket(tx, main); err != nil {
		return err
	}

	// **The actor is nil**: nobody requested that movement, the internal ticket causes it. In the transition
	// table it is “System”, and in the history it is read as “the system”.
	detail := "lo provocó el ticket interno " + internal.Number

	return s.conversation.AddHistory(tx, repositories.Anotar(
		repositories.DestinationOfMain(main.ID),
		nil,
		"state",
		previous,
		repositories.StateInProgreso,
		detail,
	))
}

// Escalate escalates a main ticket: it creates the internal ticket or reopens it, and leaves the main ticket in `escalated`.
func (s *Service) Escalate(number, reason string, actor auth.Identity) (Ticket, error) {
	// Escalating belongs to Support; the Administrator can operate every ticket in 1.4.
	if !actor.Can(auth.RoleSupport, auth.RoleAdministrator) {
		return Ticket{}, ErrForbidden
	}

	razon := strings.TrimSpace(reason)
	if razon == "" {
		return Ticket{}, ErrEscalationReasonRequired
	}

	main, err := s.tickets.ByNumber(number)
	if err != nil {
		return Ticket{}, translateTicket(err)
	}

	// A closed ticket is not escalated: to escalate it again, it is first reopened.
	if main.State == repositories.StateClosed {
		return Ticket{}, ErrClosed
	}
	if main.RequestType == "development" {
		return Ticket{}, ErrForbidden
	}

	internal, there_is, err := s.tickets.InternalByTicket(main.ID)
	if err != nil {
		return Ticket{}, err
	}

	config, err := s.config.TicketSettings()
	if err != nil {
		return Ticket{}, err
	}

	// The new internal ticket is distributed **if the Administrator has turned it on**: it comes off.
	var responsable *auth.Account
	if !there_is {
		responsable, err = s.repartir(config.InternalAssignment, auth.RoleDevelopment, true)
		if err != nil {
			return Ticket{}, err
		}
	}

	number = repositories.NumberOfInternal(main.Number)

	err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		if there_is {
			// The same internal ticket, not a new one: it returns to `in_progress` even if it was resolved
			// or had the main ticket's shared closure.
			previous := internal.State
			internal.State = repositories.StateInProgreso
			internal.ResolvedAt = nil
			internal.ClosedAt = nil
			internal.ResolutionKind = nil

			if err := s.tickets.UpdateInternal(tx, internal); err != nil {
				return err
			}

			return s.historyOfState(tx, repositories.DestinationOfInternal(internal.ID), &actor.ID, previous, repositories.StateInProgreso)
		}

		internalState := stateForAssignee(responsable)
		created, err := s.tickets.CreateInternal(tx, repositories.CreateInternalInput{
			TicketID:         main.ID,
			Number:           number,
			State:            internalState,
			EscalationReason: razon,
			CreatedByID:      actor.ID,
			AssigneeID:       idOf(responsable),
		})
		if err != nil {
			return err
		}
		internal = created

		return s.conversation.AddHistory(tx, repositories.Anotar(
			repositories.DestinationOfInternal(internal.ID),
			&actor.ID,
			"created",
			"",
			internalState,
			"",
		))
	})
	if err != nil {
		return Ticket{}, err
	}

	// The main ticket remains `escalated`, and that is recorded in **both** histories.
	if main.State != repositories.StateEscalated {
		previous := main.State
		main.State = repositories.StateEscalated
		// Re-escalating a resolved main ticket takes it out of `resolved`: the date stops applying and the
		// history keeps the first resolved.
		main.ResolvedAt = nil

		err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
			if err := s.tickets.UpdateTicket(tx, main); err != nil {
				return err
			}

			return s.historyOfState(tx, repositories.DestinationOfMain(main.ID), &actor.ID, previous, repositories.StateEscalated)
		})
		if err != nil {
			return Ticket{}, err
		}
	}

	// **The reason for a re-escalation goes as a comment on the internal ticket** (decision 30): the original
	// reason is the justification of the first time and is not rewritten.
	//
	// The reason is plain text and is not sanitized —Support cannot have their explanation rejected for
	// carrying a `<`—, but the comment it lands in is HTML: it is escaped when writing it, which is the same thing
	// the migration does with comments that already existed.
	if there_is {
		if _, err := s.writeComment(repositories.DestinationOfInternal(internal.ID), TextLikeHtml(razon), actor, "", nil, nil); err != nil {
			return Ticket{}, err
		}
	}

	s.avisarEscalated(number, main, razon, internal)

	// Escalating moves **two** tickets: Last action is requested for both. The internal ticket's stable Summary is
	// generated only when creating it from escalationReason; a re-escalation adds a comment
	// and does not change that original source.
	s.requestToEngine(main.Number, KindLastAction)
	if there_is {
		s.requestToEngine(internal.Number, KindLastAction)
	} else {
		s.requestToEngine(internal.Number, KindSummary, KindLastAction)
	}

	return s.ticketOf(number, actor)
}

// Reopen reopens a closed main ticket and clears the resolution and closure dates.
//
// The history keeps when each thing happened: what is cleared are the dates the screen shows
// as “resolved on…”, which otherwise would tell an old truth (docs/modules/tickets.md, section 3.1).
func (s *Service) Reopen(number string, actor auth.Identity) (Ticket, error) {
	ticket, err := s.tickets.ByNumber(number)
	if err != nil {
		return Ticket{}, translateTicket(err)
	}

	detail, err := s.detailOfMain(ticket, actor)
	if err != nil {
		return Ticket{}, err
	}

	// On Incident, Support and the requester reopen. On Development, Development reopens.
	can := actor.IsAdministrator()
	if ticket.RequestType == "development" {
		can = can || actor.Role == auth.RoleDevelopment
	} else {
		can = can || actor.Role == auth.RoleSupport || (actor.Role == auth.RoleUser && isSuyo(actor, detail.Ticket))
	}
	if !can {
		return Ticket{}, ErrForbidden
	}

	if ticket.State != repositories.StateClosed {
		return Ticket{}, ErrTransitionNotAllowed
	}

	previous := ticket.State
	ticket.State = repositories.StateInProgreso
	ticket.ResolvedAt = nil
	ticket.ClosedAt = nil

	err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		if err := s.tickets.UpdateTicket(tx, ticket); err != nil {
			return err
		}
		if err := s.historyOfState(tx, repositories.DestinationOfMain(ticket.ID), &actor.ID, previous, repositories.StateInProgreso); err != nil {
			return err
		}
		if err := s.tickets.ClearClosure(tx, ticket.ID); err != nil {
			return err
		}

		// Closure was shared: on reopening the main ticket, the internal ticket stops being closed, but
		// keeps its resolved state.
		internal, there_is, err := s.tickets.InternalByTicket(ticket.ID)
		if err != nil {
			return err
		}
		if there_is && internal.ClosedAt != nil {
			internal.ClosedAt = nil
			if err := s.tickets.UpdateInternal(tx, internal); err != nil {
				return err
			}
			if err := s.conversation.AddHistory(tx, repositories.Anotar(
				repositories.DestinationOfInternal(internal.ID),
				&actor.ID,
				"reopened",
				repositories.StateClosed,
				repositories.StateResolved,
				"reabierto con el principal "+ticket.Number,
			)); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return Ticket{}, err
	}

	s.requestToEngine(number, KindLastAction)

	reabierto, err := s.ByNumber(number, actor)
	if err != nil {
		return Ticket{}, err
	}

	return reabierto.Ticket, nil
}

// canAssign applies the matrix: Support assigns the Incident main ticket; Development assigns
// internal Incident and Development tickets; the Administrator can assign any ticket.
func (s *Service) canAssign(actor auth.Identity, ticket Ticket) bool {
	if actor.IsAdministrator() {
		return true
	}
	if ticket.Internal {
		return actor.Role == auth.RoleDevelopment
	}
	if ticket.RequestType == "development" {
		return actor.Role == auth.RoleDevelopment
	}
	return actor.Role == auth.RoleSupport
}

// transitionExists says whether that movement is in the table, for anyone.
//
// It is separate from permissions on purpose: a movement that does not exist is a typo —422—, and one that
// exists but is not for whoever requests it is a permission —403—. Mixing them leaves the frontend unable to know whether
// it is showing an extra button or someone asked for something that is not theirs.
func transitionExists(isInternal bool, from, to string) bool {
	if isInternal {
		switch {
		case to == repositories.StateInProgreso:
			// `resolved → in_progress` reopens the internal ticket; the main ticket does not change.
			return from == repositories.StateNew || from == repositories.StateAssigned ||
				from == repositories.StateWaiting || from == repositories.StateResolved
		case to == repositories.StateWaiting:
			return from == repositories.StateInProgreso
		case to == repositories.StateResolved:
			// `new → resolved` is only valid with result `returned`. The permission is checked by
			// `canRelocateInternalWithResult`.
			return from == repositories.StateNew || from == repositories.StateAssigned ||
				from == repositories.StateInProgreso || from == repositories.StateWaiting
		}

		return false
	}

	switch {
	case to == repositories.StateInProgreso:
		// `escalated → in_progress` is caused by the internal ticket; `closed → in_progress` is reopening, which has
		// its own action. `resolved → in_progress` is Support's manual return.
		return from == repositories.StateNew || from == repositories.StateAssigned ||
			from == repositories.StateWaiting || from == repositories.StateResolved
	case to == repositories.StateWaiting:
		return from == repositories.StateInProgreso
	case to == repositories.StateResolved:
		return from == repositories.StateInProgreso || from == repositories.StateWaiting
	case to == repositories.StateClosed:
		return from == repositories.StateNew || from == repositories.StateAssigned ||
			from == repositories.StateInProgreso || from == repositories.StateWaiting ||
			from == repositories.StateResolved
	}

	// `escalated` and reopening are not requested here: they have their own action.
	return false
}

// canRelocate is the transition table, with who can do each row.
func (s *Service) canRelocate(actor auth.Identity, ticket repositories.Ticket, isInternal bool, from, to string) bool {
	return s.canRelocateWithResult(actor, ticket, isInternal, from, to, "")
}

func (s *Service) canRelocateWithResult(actor auth.Identity, ticket repositories.Ticket, isInternal bool, from, to, resolutionKind string) bool {
	if isInternal {
		return s.canRelocateInternalWithResult(actor, from, to, resolutionKind)
	}

	return s.canRelocateMain(actor, ticket, from, to)
}

func (s *Service) canRelocateMain(actor auth.Identity, ticket repositories.Ticket, from, to string) bool {
	if actor.IsAdministrator() {
		return true
	}
	isSupport := actor.Role == auth.RoleSupport
	isDevelopment := actor.Role == auth.RoleDevelopment
	isRequester := actor.Role == auth.RoleUser && ticket.RequesterID == actor.ID

	if ticket.RequestType == "development" {
		switch to {
		case repositories.StateInProgreso, repositories.StateWaiting, repositories.StateResolved:
			return isDevelopment
		case repositories.StateClosed:
			return isDevelopment
		}
		return false
	}

	switch to {
	case repositories.StateInProgreso, repositories.StateWaiting, repositories.StateResolved:
		return isSupport
	case repositories.StateClosed:
		return isSupport || isRequester
	}

	return false
}

func (s *Service) canRelocateInternal(actor auth.Identity, from, to string) bool {
	return s.canRelocateInternalWithResult(actor, from, to, "")
}

func (s *Service) canRelocateInternalWithResult(actor auth.Identity, from, to, resolutionKind string) bool {
	if actor.IsAdministrator() {
		return true
	}
	// Support has read-only access to the internal ticket; it may only comment.
	isDevelopment := actor.Role == auth.RoleDevelopment

	switch to {
	case repositories.StateInProgreso:
		return isDevelopment
	case repositories.StateWaiting:
		return isDevelopment
	case repositories.StateResolved:
		if resolutionKind == ResolutionReturned {
			return isDevelopment
		}
		return isDevelopment && from != repositories.StateNew && from != repositories.StateAssigned
	}

	return false
}

// historyOfState records a state change. If nothing changes, it records nothing.
func (s *Service) historyOfState(tx *gorm.DB, destination repositories.Destination, actorID *int64, from, to string, commentID ...*int64) error {
	return s.historyOfStateWithEvento(tx, destination, actorID, from, to, "", "", commentID...)
}

// historyOfStateWithEvento allows an event different from the one dictated by the state: `returned` for
// an internal resolution returned to Support, with its detail. The rest of the movements use the event
// derived from the state.
func (s *Service) historyOfStateWithEvento(tx *gorm.DB, destination repositories.Destination, actorID *int64, from, to, eventoForzado, detail string, commentID ...*int64) error {
	if from == to {
		return nil
	}

	evento := "state"
	switch to {
	case repositories.StateResolved:
		evento = "resolved"
	case repositories.StateClosed:
		evento = "closed"
	case repositories.StateInProgreso:
		if from == repositories.StateClosed {
			evento = "reopened"
		}
	}
	if eventoForzado != "" {
		evento = eventoForzado
	}

	input := repositories.Anotar(destination, actorID, evento, from, to, detail)
	if len(commentID) > 0 {
		input.CommentID = commentID[0]
	}
	return s.conversation.AddHistory(tx, input)
}

// stateValid says whether that state exists for that ticket type.
func stateValid(state string, internal bool) bool {
	states := repositories.StatesOfMain
	if internal {
		states = repositories.StatesOfInternal
	}

	for _, conocido := range states {
		if conocido == state {
			return true
		}
	}

	return false
}

// byNumber brings the ticket and, if the number belongs to an internal ticket, also its main ticket.
func (s *Service) byNumber(number string) (repositories.Ticket, bool, bool, error) {
	number = strings.TrimSpace(number)

	if strings.HasPrefix(number, "INT-") {
		internal, err := s.tickets.InternalByNumber(number)
		if err != nil {
			return repositories.Ticket{}, true, true, translateTicket(err)
		}

		main, err := s.tickets.ByID(internal.TicketID)
		if err != nil {
			return repositories.Ticket{}, true, true, translateTicket(err)
		}

		return main, true, true, nil
	}

	main, err := s.tickets.ByNumber(number)
	if err != nil {
		return repositories.Ticket{}, false, false, translateTicket(err)
	}

	_, there_is, err := s.tickets.InternalByTicket(main.ID)
	if err != nil {
		return repositories.Ticket{}, false, false, err
	}

	return main, false, there_is, nil
}
