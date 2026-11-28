package services

import (
	"strings"

	"catalina-support/backend/shared/auth"
)

// ImproveDraft authorizes the editor, obtains the recipient from the database, and delegates only the
// minimum context. It persists neither the draft nor the result.
func (s *Service) ImproveDraft(number, editor, draft, previousSuggestion string, actor auth.Identity) (WritingSuggestion, error) {
	if !actor.Can(auth.RoleSupport, auth.RoleDevelopment) {
		return WritingSuggestion{}, ErrForbidden
	}
	draft = strings.TrimSpace(draft)
	if draft == "" {
		return WritingSuggestion{}, ErrWritingDraftRequired
	}
	if editor != "description" && editor != "comment" {
		return WritingSuggestion{}, ErrWritingEditorInvalid
	}
	if s.writing == nil || s.accounts == nil || s.language == nil {
		return WritingSuggestion{}, ErrWritingUnavailable
	}

	main, internal, _, err := s.byNumber(number)
	if err != nil {
		return WritingSuggestion{}, err
	}
	detail, err := s.ticketOf(number, actor)
	if err != nil {
		return WritingSuggestion{}, err
	}
	if editor == "description" {
		if internal || !canEdit(actor, detail) {
			return WritingSuggestion{}, ErrForbidden
		}
	} else if !canComment(actor, detail) {
		return WritingSuggestion{}, ErrForbidden
	}

	recipientID := main.RequesterID
	kind := "main"
	if internal {
		internalDB, err := s.tickets.InternalByNumber(strings.TrimSpace(number))
		if err != nil {
			return WritingSuggestion{}, translateTicket(err)
		}
		recipientID = internalDB.CreatedByID
		kind = "internal"
	}
	recipient, err := s.accounts.ByID(recipientID)
	if err != nil {
		return WritingSuggestion{}, err
	}
	language, err := s.language.Language()
	if err != nil {
		return WritingSuggestion{}, err
	}

	return s.writing.ImproveDraft(
		draft, strings.TrimSpace(previousSuggestion), recipient.FullName(), kind, language,
	)
}
