package services

import (
	"strings"

	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// Comment writes a comment in a ticket's conversation.
//
// **A closed ticket cannot be commented on** (decision 19): to keep talking, it must be reopened. And
// whoever writes is whoever can: the requester and Support on the main ticket, Support and Development on the
// internal one (docs/modules/tickets.md, section 4).
//
// **The text can be empty**: a comment can be only an attachment —“look at this” with the screenshot—, and
// it is a decision by the person in charge on 2026-09-25. Here there would be no way to check it even if
// we wanted to: **a comment's files are uploaded afterward**, with their `commentId`, so at this
// moment it is not known whether they will arrive. The rule “text **or** files” is upheld by the screen, which is
// the one that knows, and editing a comment does still require text (decisions 41 and 42).
func (s *Service) Comment(number, body string, actor auth.Identity) (Comment, error) {
	return s.CommentWithVisibility(number, body, "public", actor)
}

const (
	VisibilityPublic  = "public"
	VisibilityPrivate = "private"
)

func visibilityEffective(actor auth.Identity, isInternal bool, pedida string) string {
	return visibilityEffectiveOf(actor, isInternal, "incident", pedida)
}

func visibilityEffectiveOf(actor auth.Identity, isInternal bool, ticketRequestType, pedida string) string {
	if !isInternal && actor.Role == auth.RoleDevelopment && ticketRequestType != "development" {
		return VisibilityPrivate
	}
	return pedida
}

// CommentWithVisibility creates a public comment or a private note on the main ticket.
func (s *Service) CommentWithVisibility(number, body, visibility string, actor auth.Identity) (Comment, error) {
	if visibility == "" {
		visibility = VisibilityPublic
	}
	if visibility != VisibilityPublic && visibility != VisibilityPrivate {
		return Comment{}, ErrForbidden
	}
	text := strings.TrimSpace(body)

	// A comment's text is **formatted text** (docs/modules/tickets.md, section 2.3): if
	// it brings HTML that is not in the allowlist, it is reported and nothing is stored.
	if text != "" {
		sanitized, err := SanitizeBody(text)
		if err != nil {
			return Comment{}, err
		}
		text = sanitized
	}

	main, isInternal, _, err := s.byNumber(number)
	if err != nil {
		return Comment{}, err
	}

	// The internal ticket is read once and reused for closure, destination and the comment
	// notice. The main ticket's destination needs no internal row.
	var internal repositories.InternalTicket
	if isInternal {
		var there bool
		internal, there, err = s.tickets.InternalByTicket(main.ID)
		if err != nil {
			return Comment{}, err
		}
		if !there {
			return Comment{}, ErrTicketNotFound
		}
	}

	var destination repositories.Destination
	var convertido Ticket
	if isInternal {
		destination, convertido, err = s.destinationOfInternal(main, internal, actor)
	} else {
		destination, convertido, err = s.destinationOf(main, false, actor)
	}
	if err != nil {
		return Comment{}, err
	}

	if main.State == repositories.StateClosed {
		return Comment{}, ErrClosed
	}
	// On an Incident, Development collaborates on the main ticket only through internal notes. On Development
	// it can choose public or private, like Support on an Incident main ticket.
	visibility = visibilityEffectiveOf(actor, isInternal, convertido.RequestType, visibility)
	if isInternal && visibility != VisibilityPublic {
		return Comment{}, ErrForbidden
	}
	if visibility == VisibilityPrivate {
		if isInternal || !canComment(actor, convertido) || !actor.Can(auth.RoleSupport, auth.RoleDevelopment) {
			return Comment{}, ErrForbidden
		}
	} else if !canComment(actor, convertido) {
		return Comment{}, ErrForbidden
	}

	// The internal ticket's closure is shared: it marks `closed_at` when the main ticket is closed.
	if isInternal && internal.ClosedAt != nil {
		return Comment{}, ErrClosed
	}

	// **The mention is valid in any ticket body** (docs/modules/tickets.md, decision 58): the
	// editor only offers tagging in comments, but the backend cannot rely on that —a
	// direct API call puts the mention anywhere—, so it is checked here, one by one, and an
	// invalid one rejects the entire comment.
	menciones := MencionesOfBody(text)
	if err := s.validateMenciones(menciones, nil, actor); err != nil {
		return Comment{}, err
	}

	// Only the requester's response on the main ticket reactivates attention. The definitive
	// state check is done under lock inside the same transaction as the comment.
	reactivar := !isInternal && actor.ID == main.RequesterID
	comment, err := s.writeCommentWithVisibility(destination, text, visibility, actor, main.Description, nil, menciones, reactivar)
	if err != nil {
		return Comment{}, err
	}

	// Whoever was just tagged receives their notice, **once per person**. The general comment
	// notice carries the comment text and never its attachments; the private notice is staff-only
	// and explicitly excludes the requester.
	s.notifyTagged(number, main.Subject, menciones)
	if visibility == VisibilityPrivate {
		s.avisarCommentPrivate(main, actor, text)
	} else {
		s.avisarCommentPublic(main, internal, isInternal, actor, text)
	}

	// Commenting changes the last thing that happened, so **the last action is rewritten**
	// (docs/modules/ai.md, decision 4). The reason does not: what the ticket is about does not change because someone
	// replies. 1.0.3 stops requesting Summary here and on comment editing and deletion.
	s.requestToEngine(number, KindLastAction)

	return comment, nil
}

// writeComment stores the comment in the destination it is given and returns it already translated,
// **readjusting the observers in the same transaction** (docs/modules/tickets.md, decision 63).
//
// `previouss` are the mentions that body had before —empty in a new comment— and `nuevos`
// the ones it has now; `description` is the main ticket's description, which counts as one more body of
// its thread. A re-escalation's reason —plain text and without mentions— arrives all empty: it adds no
// one, and the readjustment removes no one who is still named.
//
// **Here the text arrives already prepared**: whoever writes through the API has sanitized it, and the only internal
// path —the reason for a re-escalation, which is plain text— escapes it before calling. Whoever has
// something to say to someone sanitizes: here there is no one to answer an error key to.
func (s *Service) writeComment(destination repositories.Destination, text string, actor auth.Identity, description string, previouss, nuevos []int64) (Comment, error) {
	return s.writeCommentWithVisibility(destination, text, VisibilityPublic, actor, description, previouss, nuevos, false)
}

func (s *Service) writeCommentWithVisibility(destination repositories.Destination, text, visibility string, actor auth.Identity, description string, previouss, nuevos []int64, reactivar bool) (Comment, error) {
	var created repositories.Comment
	err := s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		var main repositories.Ticket
		if reactivar {
			if destination.TicketID == nil {
				return repositories.ErrTicketNotFound
			}

			var err error
			main, err = s.tickets.ByIDForUpdate(tx, *destination.TicketID)
			if err != nil {
				return err
			}
		}

		var err error
		created, err = s.writeCommentInTxWithVisibility(tx, destination, text, visibility, actor, description, previouss, nuevos)
		if err != nil {
			return err
		}

		if reactivar && main.State == repositories.StateWaiting {
			from := main.State
			main.State = repositories.StateInProgreso
			if err := s.tickets.UpdateTicket(tx, main); err != nil {
				return err
			}
			if err := s.historyOfState(tx, destination, &actor.ID, from, main.State); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return Comment{}, err
	}

	return Comment{
		ID:         created.ID,
		Author:     accountOf(actor),
		Body:       created.Body,
		Visibility: created.Visibility,
		CreatedAt:  created.CreatedAt,
	}, nil
}

// writeCommentInTx writes the comment **inside a transaction that is already open** and leaves
// the observers readjusted in the same one.
//
// It exists because there are actions that cannot go in two transactions: **closing a ticket is the state
// change, the comment, the history, and what is synchronized with the main ticket, or nothing** (decision 81),
// and that is why the movement calls it from inside its own. `writeComment` is the same work with its
// own transaction, for the standalone comment.
//
// Here the text arrives already sanitized and with the mentions validated: it is the same thing a normal
// comment requires, done by whoever can reject it with an error key before opening the transaction.
func (s *Service) writeCommentInTx(tx *gorm.DB, destination repositories.Destination, text string, actor auth.Identity, description string, previouss, nuevos []int64) (repositories.Comment, error) {
	return s.writeCommentInTxWithVisibility(tx, destination, text, VisibilityPublic, actor, description, previouss, nuevos)
}

func (s *Service) writeCommentInTxWithVisibility(tx *gorm.DB, destination repositories.Destination, text, visibility string, actor auth.Identity, description string, previouss, nuevos []int64) (repositories.Comment, error) {
	comment := repositories.Comment{
		TicketID:         destination.TicketID,
		InternalTicketID: destination.InternalTicketID,
		AuthorID:         actor.ID,
		Body:             text,
		Visibility:       visibility,
	}

	created, err := s.conversation.CreateComment(tx, comment)
	if err != nil {
		return repositories.Comment{}, err
	}

	if err := s.synchronizeObservers(tx, destination, description, previouss, nuevos, actor.ID); err != nil {
		return repositories.Comment{}, err
	}

	return created, nil
}

// EditComment changes a comment's text. **Only its author**, and the comment is marked.
//
// **Here the text is mandatory** (decision 42): leaving a comment that was already written blank
// is not the same as being born without text —that is a comment that only carries an attachment—, and what
// is wanted in that case is to delete it, which is what deletion is for.
func (s *Service) EditComment(number string, commentID int64, body string, actor auth.Identity) (Comment, error) {
	return s.EditCommentWithVisibility(number, commentID, body, "", actor)
}

func (s *Service) EditCommentWithVisibility(number string, commentID int64, body, visibility string, actor auth.Identity) (Comment, error) {
	text := strings.TrimSpace(body)
	if text == "" {
		return Comment{}, ErrCommentRequired
	}

	// And here it is also formatted text: editing it cannot be the back door to sneak in HTML that
	// would have been rejected when it was written.
	sanitized, err := SanitizeBody(text)
	if err != nil {
		return Comment{}, err
	}
	text = sanitized

	main, isInternal, _, err := s.byNumber(number)
	if err != nil {
		return Comment{}, err
	}

	_, convertido, err := s.destinationOf(main, isInternal, actor)
	if err != nil {
		return Comment{}, err
	}

	destination, err := s.destinationByTicket(main.ID, isInternal)
	if err != nil {
		return Comment{}, err
	}

	comment, err := s.commentOfTicket(commentID, destination)
	if err != nil {
		return Comment{}, err
	}

	if comment.AuthorID != actor.ID {
		return Comment{}, ErrCommentNotYours
	}
	if comment.DeletedAt != nil {
		// What is deleted is deleted: it cannot be resurrected by editing it.
		return Comment{}, ErrCommentNotFound
	}
	if visibility == "" {
		visibility = comment.Visibility
	}
	visibility = visibilityEffectiveOf(actor, isInternal, convertido.RequestType, visibility)
	if visibility != VisibilityPublic && visibility != VisibilityPrivate {
		return Comment{}, ErrForbidden
	}
	if isInternal && visibility != VisibilityPublic {
		return Comment{}, ErrForbidden
	}
	if visibility == VisibilityPrivate {
		if isInternal || !canComment(actor, convertido) || !actor.Can(auth.RoleSupport, auth.RoleDevelopment) {
			return Comment{}, ErrForbidden
		}
	} else if !canComment(actor, convertido) {
		return Comment{}, ErrForbidden
	}

	// Editing a comment also tags: the mentions **before and now** are checked, because the
	// readjustment of decision 63 needs both —what is added is the new, and what is left over is
	// what no body of the thread names anymore—.
	previouss := MencionesOfBody(comment.Body)
	menciones := MencionesOfBody(text)
	if err := s.validateMenciones(menciones, previouss, actor); err != nil {
		return Comment{}, err
	}

	now := s.now()
	visibilityPrevious := comment.Visibility
	comment.Body = text
	comment.Visibility = visibility
	comment.EditedAt = &now

	err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		if err := s.conversation.UpdateComment(tx, comment); err != nil {
			return err
		}
		if visibilityPrevious != visibility {
			detail := visibilityPrevious + " -> " + visibility
			input := repositories.Anotar(destination, &actor.ID, "comment_visibility_changed", "", "", detail)
			input.CommentID = &comment.ID
			if err := s.conversation.AddHistory(tx, input); err != nil {
				return err
			}
		}

		return s.synchronizeObservers(tx, destination, main.Description, previouss, menciones, actor.ID)
	})
	if err != nil {
		return Comment{}, err
	}

	// Only what is mentioned **again** is notified: removing a mention sends no email.
	s.notifyTagged(number, main.Subject, diferencia(menciones, previouss))
	s.requestToEngine(number, KindLastAction)

	return Comment{
		ID:         comment.ID,
		Author:     accountOf(actor),
		Body:       comment.Body,
		Visibility: comment.Visibility,
		Edited:     true,
		CreatedAt:  comment.CreatedAt,
	}, nil
}

// DeleteComment deletes a comment: **empties the text** and leaves the mark.
//
// The row does not disappear —the conversation still records that there was a comment there— but the text is
// really emptied: if someone pasted something they should not have, deleting must delete
// (docs/modules/tickets.md, section 2.3). **The comment's attachments are not deleted**: they can be the
// proof of something, and whoever deletes their text is not asking for the file to disappear.
func (s *Service) DeleteComment(number string, commentID int64, actor auth.Identity) error {
	main, isInternal, _, err := s.byNumber(number)
	if err != nil {
		return err
	}

	destination, err := s.destinationByTicket(main.ID, isInternal)
	if err != nil {
		return err
	}

	comment, err := s.commentOfTicket(commentID, destination)
	if err != nil {
		return err
	}

	if comment.AuthorID != actor.ID {
		return ErrCommentNotYours
	}

	if comment.DeletedAt != nil {
		return nil
	}

	now := s.now()
	comment.Body = ""
	comment.DeletedAt = &now

	err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		return s.conversation.UpdateComment(tx, comment)
	})
	if err == nil {
		s.requestToEngine(number, KindLastAction)
	}
	return err
}

// commentOfTicket finds the comment and checks that it belongs to that ticket: a loose identifier cannot
// be used to touch another ticket's conversation.
func (s *Service) commentOfTicket(commentID int64, destination repositories.Destination) (repositories.Comment, error) {
	comment, err := s.conversation.CommentByID(commentID)
	if err != nil {
		if err == repositories.ErrCommentNotFound {
			return repositories.Comment{}, ErrCommentNotFound
		}

		return repositories.Comment{}, err
	}

	isOfEseTicket := (destination.TicketID != nil && comment.TicketID != nil && *comment.TicketID == *destination.TicketID) ||
		(destination.InternalTicketID != nil && comment.InternalTicketID != nil && *comment.InternalTicketID == *destination.InternalTicketID)
	if !isOfEseTicket {
		return repositories.Comment{}, ErrCommentNotFound
	}

	return comment, nil
}

// destinationOf leaves the ticket's destination and its read version, checking that it can be seen.
func (s *Service) destinationOf(main repositories.Ticket, isInternal bool, actor auth.Identity) (repositories.Destination, Ticket, error) {
	if isInternal {
		internal, _, err := s.tickets.InternalByTicket(main.ID)
		if err != nil {
			return repositories.Destination{}, Ticket{}, err
		}

		return s.destinationOfInternal(main, internal, actor)
	}

	byID, err := s.accounts.ByIDs([]int64{main.RequesterID, main.CreatedByID})
	if err != nil {
		return repositories.Destination{}, Ticket{}, err
	}

	convertido := s.toTicket(main, byID, nil, nil, nil)

	if !canView(actor, convertido) {
		return repositories.Destination{}, Ticket{}, ErrTicketNotFound
	}

	return repositories.DestinationOfMain(main.ID), convertido, nil
}

// destinationOfInternal builds the internal destination and permission view from an internal
// ticket already loaded by the caller. It keeps the same permission checks as destinationOf.
func (s *Service) destinationOfInternal(main repositories.Ticket, internal repositories.InternalTicket, actor auth.Identity) (repositories.Destination, Ticket, error) {
	if actor.Role == auth.RoleUser {
		return repositories.Destination{}, Ticket{}, ErrTicketNotFound
	}

	byID, err := s.accounts.ByIDs([]int64{main.RequesterID, main.CreatedByID, internal.CreatedByID})
	if err != nil {
		return repositories.Destination{}, Ticket{}, err
	}

	// The category and tags are not needed to decide a permission: here only who
	// it is and whose ticket it is are checked (`canView` and `canComment`), so they are not read.
	return repositories.DestinationOfInternal(internal.ID), s.toTicketInternal(internal, main, byID, nil, nil, nil), nil
}

// destinationByTicket builds the destination from the main ticket and whether it is its internal one.
func (s *Service) destinationByTicket(ticketID int64, isInternal bool) (repositories.Destination, error) {
	if !isInternal {
		return repositories.DestinationOfMain(ticketID), nil
	}

	internal, there_is, err := s.tickets.InternalByTicket(ticketID)
	if err != nil {
		return repositories.Destination{}, err
	}
	if !there_is {
		return repositories.Destination{}, ErrTicketNotFound
	}

	return repositories.DestinationOfInternal(internal.ID), nil
}
