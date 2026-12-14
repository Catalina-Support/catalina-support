package services

import (
	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// KanbanClosed returns closed tickets from the two board families in the board's order. It is used
// by the Kanban Closed column, which loads pages of every closed ticket instead of a fixed window.
//
// The caller decides the families through `Type`: empty means both, `principal` means Development
// main tickets, `interno` means internal Incident tickets. The state is always `closed`, and the
// order is the board order (priority, then most recently updated).
func (s *Service) KanbanClosed(filters repositories.Filters, actor auth.Identity) (Page, error) {
	fetch := filters.PerPage
	if fetch < 1 {
		fetch = 25
	}

	tickets := make([]Ticket, 0)
	var total int64

	if filters.Type != TypeInternal {
		mainFilters := filters
		mainFilters.Type = TypeMain
		mainFilters.RequestType = "development"
		mainFilters.State = repositories.StateClosed
		mainFilters.Order = "board"
		mainFilters.SkipSummaries = true
		mainFilters.SearchPrivate = actor.Role != auth.RoleUser
		mainFilters.Page = 1
		mainFilters.PerPage = fetch

		page, err := s.listOfMain(mainFilters, true)
		if err != nil {
			return Page{}, err
		}
		total += page.Total
		tickets = append(tickets, page.Tickets...)
	}

	if filters.Type != TypeMain {
		internalFilters := filters
		internalFilters.Type = TypeInternal
		internalFilters.RequestType = "incident"
		internalFilters.State = repositories.StateClosed
		internalFilters.Order = "board"
		internalFilters.SkipSummaries = true
		internalFilters.SearchPrivate = actor.Role != auth.RoleUser
		internalFilters.Page = 1
		internalFilters.PerPage = fetch

		page, err := s.listOfInternals(internalFilters)
		if err != nil {
			return Page{}, err
		}
		total += page.Total
		tickets = append(tickets, page.Tickets...)
	}

	return Page{Tickets: tickets, Total: total, Page: 1, PerPage: fetch}, nil
}
