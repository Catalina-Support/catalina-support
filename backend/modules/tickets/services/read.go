package services

import (
	"sort"
	"strings"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// The ticket types, as the inbox filter understands them.
const (
	TypeMain     = "principal"
	TypeInternal = "interno"
)

// List returns the inbox: what whoever requests it is allowed to see.
//
// The type filter comes from the screen —the Administrator has their chip, and Support and Development see
// theirs— and **for a user there is no choice**: they see their main tickets and nothing more
// (docs/users-and-permissions.md, rule 1 of section 3).
//
// `View` is the “My tickets” chip (docs/modules/tickets.md, decision 62): `assigned`, `watching`, or
// empty. **It only qualifies “mine”**, so without `Mine` it does nothing: “Main tickets” and “Internal
// tickets” are the full list and are requested without it.
func (s *Service) filtersForActor(filters repositories.Filters, actor auth.Identity) repositories.Filters {
	filters = NormalizeFilters(filters)
	filters.SearchPrivate = actor.Role != auth.RoleUser

	// **The filter tag is normalized the same way as when storing** (decision 68): the chip
	// sends what was written, and `Red Wifi` must find `red-wifi`. If nothing remains —only
	// signs—, there is no tag to look for and the filter does not restrict.
	if tag := strings.TrimSpace(filters.Tag); tag != "" {
		if normalizada, err := NormalizeTag(tag); err == nil {
			filters.Tag = normalizada
		} else {
			filters.Tag = ""
		}
	}

	if actor.Role == auth.RoleSupport && filters.Mine != nil {
		// Support's personal inbox remains Incident-only and contains what is assigned to them.
		filters.RequestType = "incident"
		filters.View = repositories.ViewAssigned
	}
	if actor.Role == auth.RoleDevelopment && filters.Mine != nil {
		if filters.Type == TypeMain {
			filters.RequestType = "development"
		} else if filters.Type == TypeInternal {
			filters.RequestType = "incident"
		}
		filters.View = repositories.ViewAssigned
	}
	if actor.Role == auth.RoleUser {
		filters.Type = TypeMain
		yo := actor.ID
		filters.RequesterID = &yo
		// For a user, “mine” is exactly what they requested: the assigned chip changes nothing
		// and they observe nothing —they do not tag—, so the view has no way to qualify it. What does rule
		// is the `RequesterID` above, which lets them see only their own.
		filters.Mine = nil
		filters.View = ""
	}

	return filters
}

func (s *Service) withSLAConfig(filters repositories.Filters) (repositories.Filters, error) {
	if filters.SLAAttention == "" {
		return filters, nil
	}
	if s.config == nil {
		return filters, nil
	}
	config, err := s.config.TicketSettings()
	if err != nil {
		return filters, err
	}
	filters.SLAHours = make(map[string]int, len(config.SLA))
	filters.SLANotice1 = make(map[string]int, len(config.SLA))
	for priority, item := range config.SLA {
		if item.Hours > 0 {
			filters.SLAHours[priority] = item.Hours
			filters.SLANotice1[priority] = item.Notice1
		}
	}
	return filters, nil
}

func (s *Service) Count(filters repositories.Filters, actor auth.Identity) (int64, error) {
	filters = s.filtersForActor(filters, actor)
	filters, err := s.withSLAConfig(filters)
	if err != nil {
		return 0, err
	}
	switch filters.Type {
	case TypeMain:
		return s.tickets.Count(filters)
	case TypeInternal:
		return s.tickets.CountInternals(filters)
	default:
		main, err := s.tickets.Count(filters)
		if err != nil {
			return 0, err
		}
		internals, err := s.tickets.CountInternals(filters)
		if err != nil {
			return 0, err
		}
		return main + internals, nil
	}
}

func (s *Service) List(filters repositories.Filters, actor auth.Identity) (Page, error) {
	filters = s.filtersForActor(filters, actor)
	filters, err := s.withSLAConfig(filters)
	if err != nil {
		return Page{}, err
	}

	switch filters.Type {
	case TypeMain:
		return s.listOfMain(filters, actor.Role != auth.RoleUser)
	case TypeInternal:
		return s.listOfInternals(filters)
	default:
		return s.listOfTheTwo(filters, actor)
	}
}

// ByNumber returns a ticket's view by its number, with its conversation, attachments, and
// history.
//
// **The number rules**: a leading `INT-` means internal, and anything else means main. The internal ticket is
// read through this same endpoint because it is a ticket (docs/modules/tickets.md, section 5).
func (s *Service) ByNumber(number string, actor auth.Identity) (Detail, error) {
	number = strings.TrimSpace(number)
	var detail Detail
	var err error
	if strings.HasPrefix(number, "INT-") {
		detail, err = s.recordOfInternal(number, actor)
	} else {
		detail, err = s.recordOfMain(number, actor)
	}
	if err != nil {
		return Detail{}, err
	}
	detail.Capabilities = s.capabilitiesOf(actor, detail.Ticket)
	return detail, nil
}

// listOfMain builds a page of main tickets.
func (s *Service) listOfMain(filters repositories.Filters, summaryInternal bool) (Page, error) {
	tickets, total, err := s.tickets.List(filters)
	if err != nil {
		return Page{}, err
	}

	accounts := make([]Ticket, 0, len(tickets))
	ids := make([]int64, 0, len(tickets))

	internals, err := s.tickets.InternalsByTicket(idsOf(tickets))
	if err != nil {
		return Page{}, err
	}

	// **The category and tags travel in the row** (decision 68): they are read in bulk for the whole
	// page, not one query per row.
	categories, err := s.categoriesOf(idsOfCategories(tickets))
	if err != nil {
		return Page{}, err
	}

	subcategories, err := s.subcategoriesOf(idsOfSubcategories(tickets))
	if err != nil {
		return Page{}, err
	}

	tags, err := s.categories.TagsByTickets(idsOf(tickets))
	if err != nil {
		return Page{}, err
	}

	for _, ticket := range tickets {
		ids = append(ids, ticket.RequesterID, ticket.CreatedByID)
		if ticket.AssigneeID != nil {
			ids = append(ids, *ticket.AssigneeID)
		}
	}

	byID, err := s.accounts.ByIDs(ids)
	if err != nil {
		return Page{}, err
	}

	for _, ticket := range tickets {
		convertido := s.toTicket(ticket, byID, categoryOfMapa(categories, ticket.CategoryID), subcategoryOf(subcategories, ticket.SubcategoryID), tags[ticket.ID])
		if !convertido.Internal {
			sla, err := s.SLAStatusFor(ticket, s.now())
			if err != nil {
				return Page{}, err
			}
			convertido.SLA = sla
		}
		if internal, there_is := internals[ticket.ID]; there_is {
			convertido.Child = internal.Number
		}
		accounts = append(accounts, convertido)
	}

	// The two AI engine fields are attached here, **once for the whole page**: one query
	// for the entire list, not one per row (docs/modules/ai.md, decision 9). The Kanban board
	// does not show them and asks to skip the lookup.
	if !filters.SkipSummaries {
		s.attachSummaries(accounts, summaryInternal)
	}

	return Page{Tickets: accounts, Total: total, Page: filters.Page, PerPage: filters.PerPage}, nil
}

// listOfInternals builds a page of internal tickets, each with its main ticket's reference.
func (s *Service) listOfInternals(filters repositories.Filters) (Page, error) {
	internals, total, err := s.tickets.ListInternals(filters)
	if err != nil {
		return Page{}, err
	}

	main, err := s.mainOf(internals)
	if err != nil {
		return Page{}, err
	}

	// **The internal ticket inherits its main ticket's category and tags** (decision 67), so the
	// main ticket's are read and attached just like the subject.
	categories, err := s.categoriesOf(idsOfCategoriesOfMain(internals, main))
	if err != nil {
		return Page{}, err
	}

	subcategories, err := s.subcategoriesOf(idsOfSubcategoriesOfMain(internals, main))
	if err != nil {
		return Page{}, err
	}

	tags, err := s.categories.TagsByTickets(idsOfMain(internals))
	if err != nil {
		return Page{}, err
	}

	ids := make([]int64, 0, len(internals))
	for _, internal := range internals {
		ids = append(ids, internal.CreatedByID)
		if internal.AssigneeID != nil {
			ids = append(ids, *internal.AssigneeID)
		}
	}

	byID, err := s.accounts.ByIDs(ids)
	if err != nil {
		return Page{}, err
	}

	tickets := make([]Ticket, 0, len(internals))
	for _, internal := range internals {
		main := main[internal.TicketID]
		convertido := s.toTicketInternal(
			internal,
			main,
			byID,
			categoryOfMapa(categories, main.CategoryID),
			subcategoryOf(subcategories, main.SubcategoryID),
			tags[main.ID],
		)
		if main.RequestType == "incident" {
			sla, err := s.SLAStatusFor(main, s.now())
			if err != nil {
				return Page{}, err
			}
			convertido.SLA = sla
		}
		tickets = append(tickets, convertido)
	}

	// **Internal tickets also carry their two fields**: the “Summary” is written from the escalation
	// reason and the “Last action” from the most recent movement, both with the internal ticket's own number.
	// Without this line, both columns came out empty in the internal list. The Kanban board skips them.
	if !filters.SkipSummaries {
		s.attachSummaries(tickets, true)
	}

	return Page{Tickets: tickets, Total: total, Page: filters.Page, PerPage: filters.PerPage}, nil
}

// listOfTheTwo merges the two lists and paginates the result.
//
// To serve page N it is enough to request N pages from each side: whatever appears in the merge is, at
// most, in those N pages of its own list. Thus “All” is correct without bringing both tables
// whole.
func (s *Service) listOfTheTwo(filters repositories.Filters, actor auth.Identity) (Page, error) {
	to := filters.Page * filters.PerPage

	ofMain := filters
	ofMain.Type = TypeMain
	ofInternals := filters
	ofInternals.Type = TypeInternal
	if actor.Role == auth.RoleDevelopment && filters.RequestType == "" {
		ofMain.RequestType = "development"
		ofInternals.RequestType = "incident"
	}
	ofMain.Page = 1
	ofMain.PerPage = to

	ofInternals.Page = 1
	ofInternals.PerPage = to

	main, err := s.listOfMain(ofMain, true)
	if err != nil {
		return Page{}, err
	}

	internals, err := s.listOfInternals(ofInternals)
	if err != nil {
		return Page{}, err
	}

	all := append(append([]Ticket{}, main.Tickets...), internals.Tickets...)

	// The same stable order that each query applies before mixing the two types.
	sort.SliceStable(all, func(i, j int) bool {
		if filters.Order == "updated" {
			return all[i].UpdatedAt.After(all[j].UpdatedAt)
		}
		rango := map[string]int{repositories.PriorityCritical: 0, repositories.PriorityHigh: 1, repositories.PriorityMedium: 2, repositories.PriorityLow: 3}
		if rango[all[i].Priority] != rango[all[j].Priority] {
			return rango[all[i].Priority] < rango[all[j].Priority]
		}
		if !all[i].CreatedAt.Equal(all[j].CreatedAt) {
			return all[i].CreatedAt.Before(all[j].CreatedAt)
		}
		return all[i].Number < all[j].Number
	})

	from := (filters.Page - 1) * filters.PerPage
	siTo := from + filters.PerPage
	if from > len(all) {
		from = len(all)
	}
	if siTo > len(all) {
		siTo = len(all)
	}

	return Page{
		Tickets: all[from:siTo],
		Total:   main.Total + internals.Total,
		Page:    filters.Page,
		PerPage: filters.PerPage,
	}, nil
}

// recordOfMain builds a main ticket's view, with its internal ticket's reference if it has one.
func (s *Service) recordOfMain(number string, actor auth.Identity) (Detail, error) {
	ticket, err := s.tickets.ByNumber(number)
	if err != nil {
		return Detail{}, translateTicket(err)
	}

	detail, err := s.detailOfMain(ticket, actor)
	if err != nil {
		return Detail{}, err
	}

	return detail, nil
}

// recordOfInternal builds an internal ticket's view, with its main ticket's reference.
func (s *Service) recordOfInternal(number string, actor auth.Identity) (Detail, error) {
	internal, err := s.tickets.InternalByNumber(number)
	if err != nil {
		return Detail{}, translateTicket(err)
	}

	// **The user never sees the internal ticket**: for them, that ticket does not exist
	// (docs/users-and-permissions.md, rule 1 of section 3).
	if actor.Role == auth.RoleUser {
		return Detail{}, ErrTicketNotFound
	}

	main, err := s.tickets.ByID(internal.TicketID)
	if err != nil {
		return Detail{}, translateTicket(err)
	}

	detail, err := s.detailOfInternal(internal, main, actor)
	if err != nil {
		return Detail{}, err
	}

	return detail, nil
}

// detailOfMain builds a main ticket with everything hanging from it.
func (s *Service) detailOfMain(ticket repositories.Ticket, actor auth.Identity) (Detail, error) {
	destination := repositories.DestinationOfMain(ticket.ID)

	comments, attachments, history, err := s.conversacionOf(destination)
	if err != nil {
		return Detail{}, err
	}

	// **The observer list travels in the view**, not in the paginated lists: there it would be one
	// query per page for a datum that is not used (docs/modules/tickets.md, section 5).
	observers, err := s.conversation.Observers(s.tickets.DB(), destination)
	if err != nil {
		return Detail{}, err
	}

	ids := []int64{ticket.RequesterID, ticket.CreatedByID}
	if ticket.AssigneeID != nil {
		ids = append(ids, *ticket.AssigneeID)
	}
	ids = append(ids, idsOfComments(comments)...)
	ids = append(ids, idsOfAttachments(attachments)...)
	ids = append(ids, idsOfHistory(history)...)
	ids = append(ids, idsOfObservers(observers)...)

	byID, err := s.accounts.ByIDs(ids)
	if err != nil {
		return Detail{}, err
	}

	categories, err := s.categoriesOf(categoryIDs(ticket.CategoryID))
	if err != nil {
		return Detail{}, err
	}

	var subcategories map[int64]*Subcategory
	if ticket.SubcategoryID != nil {
		subcategories, err = s.subcategoriesOf([]int64{*ticket.SubcategoryID})
		if err != nil {
			return Detail{}, err
		}
	}

	tags, err := s.categories.TagsByTicket(ticket.ID)
	if err != nil {
		return Detail{}, err
	}

	convertido := s.toTicket(ticket, byID, categoryOfMapa(categories, ticket.CategoryID), subcategoryOf(subcategories, ticket.SubcategoryID), tags)
	if !convertido.Internal {
		sla, err := s.SLAStatusFor(ticket, s.now())
		if err != nil {
			return Detail{}, err
		}
		convertido.SLA = sla
	}
	s.enlazarReclasificacion(&convertido, ticket)

	// Only what that person can see is shown: for a user, the main ticket is everything there is.
	if !canView(actor, convertido) {
		return Detail{}, ErrTicketNotFound
	}

	// The User receives a materially different public conversation: there is no marker or gap
	// that allows inferring a private note, and its attachments disappear with it.
	if actor.Role == auth.RoleUser {
		privates := make(map[int64]struct{})
		publics := comments[:0]
		for _, comment := range comments {
			if comment.Visibility == VisibilityPrivate {
				privates[comment.ID] = struct{}{}
				continue
			}
			publics = append(publics, comment)
		}
		comments = publics

		attachmentsPublics := attachments[:0]
		for _, attachment := range attachments {
			if attachment.CommentID != nil {
				if _, private := privates[*attachment.CommentID]; private {
					continue
				}
			}
			attachmentsPublics = append(attachmentsPublics, attachment)
		}
		attachments = attachmentsPublics

		historyPublic := history[:0]
		for _, input := range history {
			if input.Event == "comment_visibility_changed" {
				continue
			}
			historyPublic = append(historyPublic, input)
		}
		history = historyPublic
	}

	detail := Detail{
		Ticket:      convertido,
		Comments:    s.toComments(comments, byID),
		Attachments: s.toAttachments(attachments, byID),
		History:     s.toHistory(history, byID),
		Observers:   s.toObservers(observers, byID),
	}

	if internal, there_is, err := s.tickets.InternalByTicket(ticket.ID); err != nil {
		return Detail{}, err
	} else if there_is && actor.Role != auth.RoleUser {
		detail.Ticket.Child = internal.Number
	}

	// The two AI engine fields, for the view: the same bulk query the lists use,
	// with a single number.
	temporal := []Ticket{detail.Ticket}
	s.attachSummaries(temporal, actor.Role != auth.RoleUser)
	detail.Ticket.Summary = temporal[0].Summary

	return detail, nil
}

// detailOfInternal builds an internal ticket with its conversation and its main ticket's reference.
func (s *Service) detailOfInternal(internal repositories.InternalTicket, main repositories.Ticket, actor auth.Identity) (Detail, error) {
	destination := repositories.DestinationOfInternal(internal.ID)

	comments, attachments, history, err := s.conversacionOf(destination)
	if err != nil {
		return Detail{}, err
	}

	observers, err := s.conversation.Observers(s.tickets.DB(), destination)
	if err != nil {
		return Detail{}, err
	}

	ids := []int64{main.RequesterID, main.CreatedByID, internal.CreatedByID}
	if internal.AssigneeID != nil {
		ids = append(ids, *internal.AssigneeID)
	}
	ids = append(ids, idsOfComments(comments)...)
	ids = append(ids, idsOfAttachments(attachments)...)
	ids = append(ids, idsOfHistory(history)...)
	ids = append(ids, idsOfObservers(observers)...)

	byID, err := s.accounts.ByIDs(ids)
	if err != nil {
		return Detail{}, err
	}

	// **The internal ticket's category and tags are the main ticket's** (decision 67): classifying the
	// same case twice would be asking for extra work.
	categories, err := s.categoriesOf(categoryIDs(main.CategoryID))
	if err != nil {
		return Detail{}, err
	}

	var subcategories map[int64]*Subcategory
	if main.SubcategoryID != nil {
		subcategories, err = s.subcategoriesOf([]int64{*main.SubcategoryID})
		if err != nil {
			return Detail{}, err
		}
	}

	tags, err := s.categories.TagsByTicket(main.ID)
	if err != nil {
		return Detail{}, err
	}

	convertido := s.toTicketInternal(internal, main, byID, categoryOfMapa(categories, main.CategoryID), subcategoryOf(subcategories, main.SubcategoryID), tags)
	if main.RequestType == "incident" {
		sla, err := s.SLAStatusFor(main, s.now())
		if err != nil {
			return Detail{}, err
		}
		convertido.SLA = sla
	}

	// And the internal ticket's view, the same: the last action goes with it (decision 5).
	temporal := []Ticket{convertido}
	s.attachSummaries(temporal, true)
	convertido = temporal[0]

	return Detail{
		Ticket:      convertido,
		Comments:    s.toComments(comments, byID),
		Attachments: s.toAttachments(attachments, byID),
		History:     s.toHistory(history, byID),
		Observers:   s.toObservers(observers, byID),
	}, nil
}

// conversacionOf reads the three things hanging from a ticket at once.
func (s *Service) conversacionOf(destination repositories.Destination) ([]repositories.Comment, []repositories.Attachment, []repositories.HistoryEntry, error) {
	comments, err := s.conversation.Comments(destination)
	if err != nil {
		return nil, nil, nil, err
	}

	attachments, err := s.conversation.Attachments(destination)
	if err != nil {
		return nil, nil, nil, err
	}

	history, err := s.conversation.History(destination)
	if err != nil {
		return nil, nil, nil, err
	}

	return comments, attachments, history, nil
}

// mainOf brings the main tickets of several internal ones, so as not to ask one by one.
func (s *Service) mainOf(internals []repositories.InternalTicket) (map[int64]repositories.Ticket, error) {
	if len(internals) == 0 {
		return map[int64]repositories.Ticket{}, nil
	}

	ids := make([]int64, 0, len(internals))
	for _, internal := range internals {
		ids = append(ids, internal.TicketID)
	}

	var tickets []repositories.Ticket
	if err := s.tickets.DB().Where("id IN ?", ids).Find(&tickets).Error; err != nil {
		return nil, err
	}

	byID := make(map[int64]repositories.Ticket, len(tickets))
	for _, ticket := range tickets {
		byID[ticket.ID] = ticket
	}

	return byID, nil
}

// enlazarReclasificacion puts the previous ticket and the replacement in the view.
func (s *Service) enlazarReclasificacion(convertido *Ticket, ticket repositories.Ticket) {
	if ticket.PreviousTicketID != nil {
		if previous, err := s.tickets.ByID(*ticket.PreviousTicketID); err == nil {
			convertido.PreviousTicket = &TicketLink{ID: previous.ID, Number: previous.Number}
		}
	}
	if next, there_is, err := s.tickets.ByPreviousTicketID(s.tickets.DB(), ticket.ID); err == nil && there_is {
		convertido.ReclassifiedTo = &TicketLink{ID: next.ID, Number: next.Number}
	}
}

// toTicket translates a row into what the rest of the system sees.
func (s *Service) toTicket(ticket repositories.Ticket, byID map[int64]auth.Account, category *Category, subcategory *Subcategory, tags []string) Ticket {
	convertido := Ticket{
		ID:                  ticket.ID,
		Number:              ticket.Number,
		RequestType:         ticket.RequestType,
		Subject:             ticket.Subject,
		Description:         ticket.Description,
		State:               ticket.State,
		Priority:            ticket.Priority,
		Category:            category,
		Subcategory:         subcategory,
		Tags:                tags,
		Parent:              "",
		Requester:           accountOfID(byID, ticket.RequesterID),
		CreatedBy:           accountOfID(byID, ticket.CreatedByID),
		Assignee:            accountOfIDOpcional(byID, ticket.AssigneeID),
		SubjectEditedAt:     ticket.SubjectEditedAt,
		DescriptionEditedAt: ticket.DescriptionEditedAt,
		ResolvedAt:          ticket.ResolvedAt,
		ClosedAt:            ticket.ClosedAt,
		CreatedAt:           ticket.CreatedAt,
		UpdatedAt:           ticket.UpdatedAt,
	}

	return convertido
}

// toTicketInternal translates an internal ticket, which **inherits from the main ticket** the subject, description,
// category, and tags (decision 67).
func (s *Service) toTicketInternal(internal repositories.InternalTicket, main repositories.Ticket, byID map[int64]auth.Account, category *Category, subcategory *Subcategory, tags []string) Ticket {
	state := internal.State
	if internal.ClosedAt != nil {
		state = repositories.StateClosed
	}
	resolutionKind := ""
	if internal.ResolutionKind != nil {
		resolutionKind = *internal.ResolutionKind
	}

	return Ticket{
		ID:               internal.ID,
		Number:           internal.Number,
		Internal:         true,
		RequestType:      main.RequestType,
		Subject:          main.Subject,
		Description:      main.Description,
		State:            state,
		ResolutionKind:   resolutionKind,
		Priority:         main.Priority,
		EscalationReason: internal.EscalationReason,
		Parent:           main.Number,
		Category:         category,
		Subcategory:      subcategory,
		Tags:             tags,
		Requester:        accountOfID(byID, main.RequesterID),
		CreatedBy:        accountOfID(byID, internal.CreatedByID),
		Assignee:         accountOfIDOpcional(byID, internal.AssigneeID),
		ResolvedAt:       internal.ResolvedAt,
		ClosedAt:         internal.ClosedAt,
		CreatedAt:        internal.CreatedAt,
		UpdatedAt:        internal.UpdatedAt,
	}
}

func (s *Service) toComments(comments []repositories.Comment, byID map[int64]auth.Account) []Comment {
	convertidos := make([]Comment, 0, len(comments))

	for _, comment := range comments {
		convertidos = append(convertidos, Comment{
			ID:         comment.ID,
			Author:     accountOfID(byID, comment.AuthorID),
			Body:       comment.Body,
			Visibility: comment.Visibility,
			Edited:     comment.EditedAt != nil,
			Deleted:    comment.DeletedAt != nil,
			CreatedAt:  comment.CreatedAt,
		})
	}

	return convertidos
}

func (s *Service) toAttachments(attachments []repositories.Attachment, byID map[int64]auth.Account) []Attachment {
	convertidos := make([]Attachment, 0, len(attachments))

	for _, attachment := range attachments {
		convertidos = append(convertidos, Attachment{
			ID:          attachment.ID,
			Filename:    attachment.Filename,
			ContentType: attachment.ContentType,
			Size:        attachment.SizeBytes,
			CommentID:   attachment.CommentID,
			UploadedBy:  accountOfID(byID, attachment.UploadedByID),
			CreatedAt:   attachment.CreatedAt,
		})
	}

	return convertidos
}

func (s *Service) toHistory(history []repositories.HistoryEntry, byID map[int64]auth.Account) []HistoryEntry {
	convertidos := make([]HistoryEntry, 0, len(history))

	for _, input := range history {
		convertidos = append(convertidos, HistoryEntry{
			ID:        input.ID,
			Event:     input.Event,
			FromState: textOf(input.FromState),
			ToState:   textOf(input.ToState),
			Detail:    textOf(input.Detail),
			Actor:     accountOfIDOpcional(byID, input.ActorID),
			CreatedAt: input.CreatedAt,
		})
	}

	return convertidos
}

// accountOfID gets the account from the map. If it is not there —a deleted account, for example— it invents
// nothing: the gap stays empty and the screen shows what is there.
func accountOfID(byID map[int64]auth.Account, id int64) *auth.Account {
	account, there_is := byID[id]
	if !there_is {
		return nil
	}

	return &account
}

// accountOfIDOpcional is the same for a column that can be empty: without an identifier, there is no
// account to show.
func accountOfIDOpcional(byID map[int64]auth.Account, id *int64) *auth.Account {
	if id == nil {
		return nil
	}

	return accountOfID(byID, *id)
}

func textOf(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

func idsOf(tickets []repositories.Ticket) []int64 {
	ids := make([]int64, 0, len(tickets))
	for _, ticket := range tickets {
		ids = append(ids, ticket.ID)
	}

	return ids
}

func categoryIDs(id *int64) []int64 {
	if id == nil {
		return nil
	}
	return []int64{*id}
}

func categoryOfMapa(byID map[int64]*Category, id *int64) *Category {
	if id == nil {
		return nil
	}
	return byID[*id]
}

// idsOfCategories gathers the categories of a ticket list, **without repetition and without zeros**: it is what
// is read once to render the page.
func idsOfCategories(tickets []repositories.Ticket) []int64 {
	ids := make([]int64, 0, len(tickets))
	views := map[int64]bool{}

	for _, ticket := range tickets {
		if ticket.CategoryID == nil || *ticket.CategoryID == 0 || views[*ticket.CategoryID] {
			continue
		}

		views[*ticket.CategoryID] = true
		ids = append(ids, *ticket.CategoryID)
	}

	return ids
}

// idsOfSubcategories gathers the subcategories of a ticket list, **without repetition and without zeros**.
func idsOfSubcategories(tickets []repositories.Ticket) []int64 {
	ids := make([]int64, 0, len(tickets))
	views := map[int64]bool{}

	for _, ticket := range tickets {
		if ticket.SubcategoryID == nil || *ticket.SubcategoryID == 0 || views[*ticket.SubcategoryID] {
			continue
		}

		views[*ticket.SubcategoryID] = true
		ids = append(ids, *ticket.SubcategoryID)
	}

	return ids
}

// subcategoryOf gets the subcategory from the map by its foreign key, or nil if the ticket does not have one.
func subcategoryOf(byID map[int64]*Subcategory, id *int64) *Subcategory {
	if id == nil {
		return nil
	}

	return byID[*id]
}

// idsOfMain gathers the identifiers of the main tickets of an internal list, which is where
// the internal ticket inherits its category and tags from.
func idsOfMain(internals []repositories.InternalTicket) []int64 {
	ids := make([]int64, 0, len(internals))
	views := map[int64]bool{}

	for _, internal := range internals {
		if views[internal.TicketID] {
			continue
		}

		views[internal.TicketID] = true
		ids = append(ids, internal.TicketID)
	}

	return ids
}

// idsOfCategoriesOfMain gathers the categories of the main tickets read for an
// internal list.
func idsOfCategoriesOfMain(internals []repositories.InternalTicket, main map[int64]repositories.Ticket) []int64 {
	ids := make([]int64, 0, len(internals))
	views := map[int64]bool{}

	for _, internal := range internals {
		main, there_is := main[internal.TicketID]
		if !there_is || main.CategoryID == nil || *main.CategoryID == 0 || views[*main.CategoryID] {
			continue
		}

		views[*main.CategoryID] = true
		ids = append(ids, *main.CategoryID)
	}

	return ids
}

// idsOfSubcategoriesOfMain gathers the subcategories of the main tickets read for
// an internal list.
func idsOfSubcategoriesOfMain(internals []repositories.InternalTicket, main map[int64]repositories.Ticket) []int64 {
	ids := make([]int64, 0, len(internals))
	views := map[int64]bool{}

	for _, internal := range internals {
		main, there_is := main[internal.TicketID]
		if !there_is || main.SubcategoryID == nil || *main.SubcategoryID == 0 || views[*main.SubcategoryID] {
			continue
		}

		views[*main.SubcategoryID] = true
		ids = append(ids, *main.SubcategoryID)
	}

	return ids
}

func idsOfComments(comments []repositories.Comment) []int64 {
	ids := make([]int64, 0, len(comments))
	for _, comment := range comments {
		ids = append(ids, comment.AuthorID)
	}

	return ids
}

func idsOfAttachments(attachments []repositories.Attachment) []int64 {
	ids := make([]int64, 0, len(attachments))
	for _, attachment := range attachments {
		ids = append(ids, attachment.UploadedByID)
	}

	return ids
}

func idsOfHistory(history []repositories.HistoryEntry) []int64 {
	ids := make([]int64, 0, len(history))
	for _, input := range history {
		if input.ActorID != nil {
			ids = append(ids, *input.ActorID)
		}
	}

	return ids
}

// idsOfObservers gathers the identifiers that must be read to render the list: who observes and
// who added them.
func idsOfObservers(observers []repositories.TicketObserver) []int64 {
	ids := make([]int64, 0, len(observers)*2)
	for _, observer := range observers {
		ids = append(ids, observer.AccountID, observer.AddedByID)
	}

	return ids
}

// toObservers translates a thread's observers into what the view sees.
func (s *Service) toObservers(observers []repositories.TicketObserver, byID map[int64]auth.Account) []Observer {
	convertidos := make([]Observer, 0, len(observers))

	for _, observer := range observers {
		convertidos = append(convertidos, Observer{
			ID:        observer.ID,
			Account:   accountOfID(byID, observer.AccountID),
			AddedBy:   accountOfID(byID, observer.AddedByID),
			CreatedAt: observer.CreatedAt,
		})
	}

	return convertidos
}

// translateTicket turns the repository error into the service error, which is the one that travels to the API.
func translateTicket(err error) error {
	if err == repositories.ErrTicketNotFound {
		return ErrTicketNotFound
	}

	return err
}
