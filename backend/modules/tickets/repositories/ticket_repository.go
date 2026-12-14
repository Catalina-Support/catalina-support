package repositories

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The states, which are a closed value and live here so that the database and the code say the same thing.
const (
	StateNew        = "new"
	StateAssigned   = "assigned"
	StateInProgreso = "in_progress"
	StateWaiting    = "waiting"
	StateEscalated  = "escalated"
	StateResolved   = "resolved"
	StateClosed     = "closed"
)

const (
	PriorityLow      = "low"
	PriorityMedium   = "medium"
	PriorityHigh     = "high"
	PriorityCritical = "critical"
)

// The states each ticket type accepts (docs/modules/tickets.md, section 2.4).
var (
	StatesOfMain     = []string{StateNew, StateAssigned, StateInProgreso, StateWaiting, StateEscalated, StateResolved, StateClosed}
	StatesOfInternal = []string{StateNew, StateAssigned, StateInProgreso, StateWaiting, StateResolved}
)

// Ticket list filters.
type Filters struct {
	// Type: `principal`, `internal`, or empty for both (only the Administrator sees both).
	Type string
	// An empty State is “all states”.
	State string
	// RequestType filters by request type; empty does not filter.
	RequestType string
	// Query searches by number and by text of the subject, the description, or the escalation reason.
	Query string
	// SearchPrivate enables private-note text only for internal staff.
	SearchPrivate bool
	// RequesterID limits to one person's tickets: it is what makes a user see “their own”.
	RequesterID *int64
	// Mine limits to **mine**: what I have assigned, what I opened, where I have commented, and
	// where I have been tagged.
	//
	// It is what makes Support's and Development's inbox **their** inbox and not the list of
	// everything (docs/modules/tickets.md, decision 51). The list of everything is the other two screens, which are
	// requested without this filter and with their type fixed.
	Mine *int64
	// View qualifies **mine** when the request asks for it (decision 62): `assigned` (assigned to me),
	// `watching` (what I observe), or empty (everything of mine). Without `Mine` it does nothing, because “Main
	// tickets” and “Internal tickets” are the list of everything and not an inbox view.
	View string
	// CategoryID limits to one catalog category, by its identifier: it is the category chip
	// (docs/modules/tickets.md, decision 68). On an internal ticket it filters by its main ticket's, which is
	// the one it inherits when read.
	CategoryID *int64
	// SubcategoryID limits to one catalog subcategory, by its identifier. On an internal ticket it
	// filters by its main ticket's, which is the one it inherits when read.
	SubcategoryID *int64
	// Tag limits to the tickets that carry that tag, already normalized. On an internal ticket too the
	// tag is the main ticket's (decision 67).
	Tag string
	// AssigneeID limits to the tickets assigned to one account. It is the board's “Mine”: unlike
	// `Mine`, it does not apply the Support inbox rule that forces Incident-only.
	AssigneeID *int64
	// Unassigned limits to tickets without an assignee.
	Unassigned bool
	// HasAttachments limits to tickets with at least one attachment.
	HasAttachments bool
	// SkipSummaries avoids the AI summary lookup on list queries that do not display it, such as
	// the Kanban board.
	SkipSummaries bool
	// SLAAttention limits by active SLA: risk or expired.
	SLAAttention string
	// SLAHours and SLANotice1 are the configured thresholds by priority.
	SLAHours   map[string]int
	SLANotice1 map[string]int
	Priorities []string
	Order      string
	// Page and PerPage are the pagination.
	Page    int
	PerPage int
}

// The views of the “My tickets” chip (docs/modules/tickets.md, decision 62).
const (
	ViewAssigned = "assigned"
	ViewWatching = "watching"
)

// CreateTicketInput is what is needed to insert a main ticket, already numbered.
type CreateTicketInput struct {
	Number           string
	RequestType      string
	PreviousTicketID *int64
	NumberYear       int
	NumberSeq        int
	Subject          string
	Description      string
	State            string
	Priority         string
	CategoryID       *int64
	// SubcategoryID is optional: nil when the category has no subcategories.
	SubcategoryID *int64
	RequesterID   int64
	CreatedByID   int64
	AssigneeID    *int64
}

// CreateInternalInput is what is needed to insert an internal ticket, already numbered.
type CreateInternalInput struct {
	TicketID         int64
	Number           string
	State            string
	EscalationReason string
	CreatedByID      int64
	AssigneeID       *int64
}

// NextNumber consumes the year's sequence **in the same transaction** that creates the ticket.
//
// It is a single atomic statement on purpose: with `MAX(number) + 1`, two tickets created at once
// would get the same number (docs/modules/tickets.md, section 2.2). It returns the sequence and the
// number already composed with the prefix.
func (r *TicketRepository) NextNumber(tx *gorm.DB, requestType string, year int, prefix string) (int, string, error) {
	var secuencia int

	err := tx.Raw(`
		INSERT INTO ticket_number_counters (ticket_type, year, last_number) VALUES (?, ?, 1)
		ON CONFLICT (ticket_type, year) DO UPDATE SET last_number = ticket_number_counters.last_number + 1
		RETURNING last_number`, requestType, year).Scan(&secuencia).Error
	if err != nil {
		return 0, "", err
	}

	return secuencia, ComponerNumber(prefix, year, secuencia), nil
}

// ComponerNumber builds a main ticket's number: `ACME-2026-0042`.
//
// It is padded to four digits but **is not truncated**: from 9999 on it grows to five and remains
// unique and sortable (decision 6 of the first review).
func ComponerNumber(prefix string, year, seq int) string {
	return fmt.Sprintf("%s-%d-%04d", prefix, year, seq)
}

// NumberOfInternal builds an internal ticket's number from its main ticket's: `INT-ACME-2026-0042`.
func NumberOfInternal(numberOfMain string) string { return "INT-" + numberOfMain }

// CreateTicket inserts a main ticket and leaves its first history entry. It goes in the transaction
// that whoever numbers opens, so that a ticket without a number cannot exist.
func (r *TicketRepository) CreateTicket(tx *gorm.DB, input CreateTicketInput) (Ticket, error) {
	if input.RequestType == "" {
		input.RequestType = "incident"
	}
	ticket := Ticket{
		Number:           input.Number,
		RequestType:      input.RequestType,
		PreviousTicketID: input.PreviousTicketID,
		NumberYear:       input.NumberYear,
		NumberSeq:        input.NumberSeq,
		Subject:          input.Subject,
		Description:      input.Description,
		State:            input.State,
		Priority:         input.Priority,
		CategoryID:       input.CategoryID,
		SubcategoryID:    input.SubcategoryID,
		RequesterID:      input.RequesterID,
		CreatedByID:      input.CreatedByID,
		AssigneeID:       input.AssigneeID,
	}

	if err := tx.Create(&ticket).Error; err != nil {
		return Ticket{}, err
	}

	return ticket, nil
}

// CreateInternal inserts a main ticket's internal ticket.
func (r *TicketRepository) CreateInternal(tx *gorm.DB, input CreateInternalInput) (InternalTicket, error) {
	internal := InternalTicket{
		TicketID:         input.TicketID,
		Number:           input.Number,
		State:            input.State,
		EscalationReason: input.EscalationReason,
		CreatedByID:      input.CreatedByID,
		AssigneeID:       input.AssigneeID,
	}

	if err := tx.Create(&internal).Error; err != nil {
		return InternalTicket{}, err
	}

	return internal, nil
}

// ByNumber looks for a main ticket by its number. `number` is what people say aloud.
func (r *TicketRepository) ByNumber(number string) (Ticket, error) {
	var ticket Ticket

	result := r.db.Where("number = ?", number).Limit(1).Find(&ticket)
	if result.Error != nil {
		return Ticket{}, result.Error
	}
	if result.RowsAffected == 0 {
		return Ticket{}, ErrTicketNotFound
	}

	return ticket, nil
}

// ByID looks for a main ticket by its internal identifier.
func (r *TicketRepository) ByID(id int64) (Ticket, error) {
	var ticket Ticket

	result := r.db.Where("id = ?", id).Limit(1).Find(&ticket)
	if result.Error != nil {
		return Ticket{}, result.Error
	}
	if result.RowsAffected == 0 {
		return Ticket{}, ErrTicketNotFound
	}

	return ticket, nil
}

// ByIDForUpdate re-reads and locks a main ticket inside a transaction. It is used when a
// decision depends on the state the row has at that exact moment: two simultaneous responses
// cannot produce two transitions or two history entries.
func (r *TicketRepository) ByIDForUpdate(tx *gorm.DB, id int64) (Ticket, error) {
	var ticket Ticket

	result := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Limit(1).Find(&ticket)
	if result.Error != nil {
		return Ticket{}, result.Error
	}
	if result.RowsAffected == 0 {
		return Ticket{}, ErrTicketNotFound
	}

	return ticket, nil
}

// InternalByNumber looks for an internal ticket by its number (`INT-ACME-2026-0042`).
func (r *TicketRepository) InternalByNumber(number string) (InternalTicket, error) {
	var internal InternalTicket

	result := r.db.Where("number = ?", number).Limit(1).Find(&internal)
	if result.Error != nil {
		return InternalTicket{}, result.Error
	}
	if result.RowsAffected == 0 {
		return InternalTicket{}, ErrTicketNotFound
	}

	return internal, nil
}

// InternalByTicket looks for a main ticket's internal ticket. Not existing **is not an error**: it is a main ticket
// that has not been escalated yet.
func (r *TicketRepository) InternalByTicket(ticketID int64) (InternalTicket, bool, error) {
	var internal InternalTicket

	result := r.db.Where("ticket_id = ?", ticketID).Limit(1).Find(&internal)
	if result.Error != nil {
		return InternalTicket{}, false, result.Error
	}
	if result.RowsAffected == 0 {
		return InternalTicket{}, false, nil
	}

	return internal, true, nil
}

// InternalsByTicket brings the internal tickets of several main tickets at once: it is what avoids asking
// one by one when rendering a list.
func (r *TicketRepository) InternalsByTicket(ticketIDs []int64) (map[int64]InternalTicket, error) {
	if len(ticketIDs) == 0 {
		return map[int64]InternalTicket{}, nil
	}

	var internals []InternalTicket
	if err := r.db.Where("ticket_id IN ?", ticketIDs).Find(&internals).Error; err != nil {
		return nil, err
	}

	byMain := make(map[int64]InternalTicket, len(internals))
	for _, internal := range internals {
		byMain[internal.TicketID] = internal
	}

	return byMain, nil
}

// UpdateTicket stores a main ticket's changes.
func (r *TicketRepository) UpdateTicket(tx *gorm.DB, ticket Ticket) error {
	ticket.UpdatedAt = time.Now()
	return tx.Save(&ticket).Error
}

// UpdateInternal stores an internal ticket's changes.
func (r *TicketRepository) UpdateInternal(tx *gorm.DB, internal InternalTicket) error {
	internal.UpdatedAt = time.Now()
	return tx.Save(&internal).Error
}

// List returns a page of main tickets and how many there are in total.
// CountInternals returns the number of internal tickets matching the filters.
func (r *TicketRepository) CountInternals(filters Filters) (int64, error) {
	var total int64
	if err := withFiltersOfInternal(r.db.Model(&InternalTicket{}), filters).Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

// Count returns the number of main tickets matching the filters, without loading a page.
func (r *TicketRepository) Count(filters Filters) (int64, error) {
	var total int64
	if err := withFiltersOfTicket(r.db.Model(&Ticket{}), filters).Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

func (r *TicketRepository) List(filters Filters) ([]Ticket, int64, error) {
	var total int64
	if err := withFiltersOfTicket(r.db.Model(&Ticket{}), filters).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// **What has been waiting the longest, first**, and closed ones at the end: a closed ticket does not
	// get in the way of what must be handled (docs/interface-and-experience.md, section 3.3).
	var tickets []Ticket
	consulta := withFiltersOfTicket(r.db.Model(&Ticket{}), filters).
		Order("CASE WHEN state = 'closed' THEN 1 ELSE 0 END ASC")
	switch filters.Order {
	case "updated":
		consulta = consulta.Order("updated_at DESC")
	case "board":
		consulta = consulta.
			Order("CASE priority WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END ASC").
			Order("updated_at DESC").
			Order("id ASC")
	default:
		consulta = consulta.Order("CASE priority WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END ASC").Order("created_at ASC").Order("id ASC")
	}
	err := consulta.
		Limit(filters.PerPage).
		Offset((filters.Page - 1) * filters.PerPage).
		Find(&tickets).Error
	if err != nil {
		return nil, 0, err
	}

	return tickets, total, nil
}

// ListInternals returns a page of internal tickets and their total.
func (r *TicketRepository) ListInternals(filters Filters) ([]InternalTicket, int64, error) {
	var total int64
	if err := withFiltersOfInternal(r.db.Model(&InternalTicket{}), filters).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var internals []InternalTicket
	consulta := withFiltersOfInternal(r.db.Model(&InternalTicket{}), filters).
		Select("internal_tickets.*").
		Order("CASE WHEN internal_tickets.closed_at IS NOT NULL THEN 1 ELSE 0 END ASC")
	switch filters.Order {
	case "updated":
		consulta = consulta.Order("internal_tickets.updated_at DESC")
	case "board":
		consulta = consulta.
			Order("CASE tickets.priority WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END ASC").
			Order("internal_tickets.updated_at DESC").
			Order("internal_tickets.id ASC")
	default:
		consulta = consulta.Order("CASE tickets.priority WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END ASC").Order("tickets.created_at ASC").Order("internal_tickets.id ASC")
	}
	err := consulta.
		Limit(filters.PerPage).
		Offset((filters.Page - 1) * filters.PerPage).
		Find(&internals).Error
	if err != nil {
		return nil, 0, err
	}

	return internals, total, nil
}

// LastAsignacion says, per technician, when they received their last ticket **of that type**.
//
// It is the shift: whoever has gone the longest without receiving one —or has received none, which does not appear in
// the map— goes first. Thus there is no shift pointer to store or to desynchronize
// (docs/modules/tickets.md, section 3.3).
func (r *TicketRepository) LastAsignacion(internals bool) (map[int64]time.Time, error) {
	tabla := "tickets"
	if internals {
		tabla = "internal_tickets"
	}

	type fila struct {
		AssigneeID int64
		Last       time.Time
	}

	var filas []fila
	err := r.db.Raw(`
		SELECT assignee_id, MAX(created_at) AS ultima
		FROM ` + tabla + `
		WHERE assignee_id IS NOT NULL
		GROUP BY assignee_id`).Scan(&filas).Error
	if err != nil {
		return nil, err
	}

	lasts := make(map[int64]time.Time, len(filas))
	for _, f := range filas {
		lasts[f.AssigneeID] = f.Last
	}

	return lasts, nil
}

// withSLAFilter applies the active-time threshold. It is the same active-time definition as
// activeSeconds, expressed as a correlated subquery so pagination stays correct.
func withSLAFilter(
	consulta *gorm.DB,
	filters Filters,
	ticketID, priority, requestType, state string,
) *gorm.DB {
	if filters.SLAAttention == "" {
		return consulta
	}
	if len(filters.SLAHours) == 0 {
		return consulta.Where("1 = 0")
	}

	priorities := make([]string, 0, len(filters.SLAHours))
	for p := range filters.SLAHours {
		priorities = append(priorities, p)
	}
	sort.Strings(priorities)

	hoursCase := "CASE " + priority
	noticeCase := "CASE " + priority
	hoursArgs := make([]any, 0, len(priorities)*2)
	noticeArgs := make([]any, 0, len(priorities)*2)
	for _, p := range priorities {
		hoursCase += " WHEN ? THEN ?"
		noticeCase += " WHEN ? THEN ?"
		hoursArgs = append(hoursArgs, p, filters.SLAHours[p])
		noticeArgs = append(noticeArgs, p, filters.SLANotice1[p])
	}
	hoursCase += " ELSE 0 END"
	noticeCase += " ELSE 0 END"

	active := `(
		WITH state_events AS (
			SELECT created_at AS event_at, 'new' AS state FROM tickets WHERE id = ` + ticketID + `
			UNION ALL
			SELECT created_at, to_state FROM ticket_history
			WHERE ticket_id = ` + ticketID + ` AND to_state IS NOT NULL AND event <> 'created'
		), spans AS (
			SELECT event_at, state, lead(event_at, 1, now()) OVER (ORDER BY event_at) AS next_at
			FROM state_events WHERE event_at <= now()
		)
		SELECT coalesce(sum(extract(epoch FROM (next_at - event_at)))
			FILTER (WHERE state NOT IN ('waiting','resolved','closed') AND next_at > event_at), 0)
		FROM spans
	)`

	threshold := `(` + hoursCase + `) * 3600`
	args := append([]any{}, hoursArgs...)
	if filters.SLAAttention == "risk" {
		threshold += ` - (` + noticeCase + `) * 3600`
		args = append(args, noticeArgs...)
	}

	return consulta.Where(
		`NOT (`+state+` IN ('resolved','closed')) AND `+requestType+` = 'incident' AND (`+active+`) >= `+threshold,
		args...,
	)
}

// withFiltersOfTicket applies what the main ticket list understands as filtering.// withFiltersOfTicket applies what the main ticket list understands as filtering.
func withFiltersOfTicket(consulta *gorm.DB, filters Filters) *gorm.DB {
	if len(filters.Priorities) > 0 {
		consulta = consulta.Where("priority IN ?", filters.Priorities)
	}
	if filters.State != "" {
		consulta = consulta.Where("state = ?", filters.State)
	}
	if filters.RequestType != "" {
		consulta = consulta.Where("request_type = ?", filters.RequestType)
	}
	if filters.AssigneeID != nil {
		consulta = consulta.Where("assignee_id = ?", *filters.AssigneeID)
	}
	if filters.Unassigned {
		consulta = consulta.Where("assignee_id IS NULL")
	}
	if filters.HasAttachments {
		consulta = consulta.Where(
			`EXISTS (SELECT 1 FROM ticket_attachments WHERE ticket_attachments.ticket_id = tickets.id)`,
		)
	}
	consulta = withSLAFilter(consulta, filters, "tickets.id", "tickets.priority", "tickets.request_type", "tickets.state")

	if filters.RequesterID != nil {
		consulta = consulta.Where("requester_id = ?", *filters.RequesterID)
	}

	// **The category is filtered with its chip** (docs/modules/tickets.md, decision 68), by identifier:
	// it is what the screen sends when it is pressed.
	if filters.CategoryID != nil {
		consulta = consulta.Where("category_id = ?", *filters.CategoryID)
	}

	// **The subcategory is filtered with its own**: it is the second chip of the classification.
	if filters.SubcategoryID != nil {
		consulta = consulta.Where("subcategory_id = ?", *filters.SubcategoryID)
	}

	// And tags with theirs. The comparison is exact on the catalog's normalized
	// name: `red` and `red` are the same, and `red-wifi` is not `red` (docs/modules/tickets.md,
	// decision 72: the name lives in `ticket_tag_names`).
	if tag := strings.TrimSpace(filters.Tag); tag != "" {
		consulta = consulta.Where(
			`EXISTS (SELECT 1 FROM ticket_tags
			          JOIN ticket_tag_names n ON n.id = ticket_tags.tag_id
			          WHERE ticket_tags.ticket_id = tickets.id
			            AND n.normalized = ?)`,
			tag,
		)
	}

	// **“Mine”** (docs/modules/tickets.md, section 29): assigned to me or where I currently appear
	// as an observer. Opening or commenting does not grant membership, and removing the observation removes it.
	//
	// `View` qualifies that “mine” without leaving it (decision 62): the “My tickets” chip can
	// request only what is assigned or only what I observe, and without a chip it is everything. **It is resolved in the query**,
	// which is where true pagination is possible: filtering in memory would give pages of different sizes.
	if filters.Mine != nil {
		yo := *filters.Mine

		switch filters.View {
		case ViewAssigned:
			consulta = consulta.Where("assignee_id = ?", yo)

		case ViewWatching:
			consulta = consulta.Where(
				`EXISTS (SELECT 1 FROM ticket_observers
				          WHERE ticket_observers.ticket_id = tickets.id
				            AND ticket_observers.account_id = ?)`,
				yo,
			)

		default:
			consulta = consulta.Where(
				`assignee_id = ?
				 OR EXISTS (SELECT 1 FROM ticket_observers
				            WHERE ticket_observers.ticket_id = tickets.id
				              AND ticket_observers.account_id = ?)`,
				yo, yo,
			)
		}
	}

	if text := strings.TrimSpace(filters.Query); text != "" {
		// The number is searched as is, the subject is searched as is —it is plain text— and **the description
		// after removing its tags first**: since 2026-09-26 the description is HTML, and searching for “p” or
		// “img” on raw HTML would find every ticket with an image
		// (docs/modules/tickets.md, section 2.3). They are removed with `regexp_replace` in the query itself,
		// which is where all rows can be looked at at once.
		//
		// **And the search also finds the category and tags** (decision 68): searching for “red”
		// returns the tickets of the “Red” category and those that carry the `red` tag. They are two `EXISTS`
		// over the catalog tables, which is how the query asks without duplicating rows.
		like := "%" + text + "%"
		consulta = consulta.Where(
			`number ILIKE ? OR subject ILIKE ?
			 OR regexp_replace(description, '<[^>]*>', ' ', 'g') ILIKE ?
			 OR EXISTS (SELECT 1 FROM ticket_comments tc
			            WHERE tc.ticket_id = tickets.id
			              AND (tc.visibility = 'public' OR ?)
			              AND tc.deleted_at IS NULL
			              AND regexp_replace(tc.body, '<[^>]*>', ' ', 'g') ILIKE ?)
			 OR EXISTS (SELECT 1 FROM ticket_categories c
			            WHERE c.id = tickets.category_id AND c.name ILIKE ?)
			 OR EXISTS (SELECT 1 FROM ticket_subcategories s
			            WHERE s.id = tickets.subcategory_id AND s.name ILIKE ?)
			 OR EXISTS (SELECT 1 FROM ticket_tags tt
			            JOIN ticket_tag_names n ON n.id = tt.tag_id
			            WHERE tt.ticket_id = tickets.id AND n.tag ILIKE ?)`,
			like, like, like, filters.SearchPrivate, like, like, like, like,
		)
	}

	return consulta
}

// withFiltersOfInternal applies the same to internal tickets, which have no subject or description of their own:
// their text is the escalation reason, and the rest is searched on their main ticket.
//
// **The main ticket is always in the query** because the category and tags are its and the
// internal ticket inherits them when read (docs/modules/tickets.md, decision 67): searching or filtering by them is
// asking about the main ticket's. The join is one-to-one —the foreign key guarantees it—, so it does not
// duplicate rows.
//
// **Here there is nothing to remove**: the escalation reason is plain text and remains plain text
// (docs/modules/tickets.md, section 2.3), and the main ticket's description is not looked at in this query.
func withFiltersOfInternal(consulta *gorm.DB, filters Filters) *gorm.DB {
	consulta = consulta.Joins("JOIN tickets ON tickets.id = internal_tickets.ticket_id")
	if len(filters.Priorities) > 0 {
		consulta = consulta.Where("tickets.priority IN ?", filters.Priorities)
	}

	if filters.RequestType != "" {
		consulta = consulta.Where("tickets.request_type = ?", filters.RequestType)
	}
	if filters.AssigneeID != nil {
		consulta = consulta.Where("internal_tickets.assignee_id = ?", *filters.AssigneeID)
	}
	consulta = withSLAFilter(consulta, filters, "internal_tickets.ticket_id", "tickets.priority", "tickets.request_type", "tickets.state")
	if filters.State != "" {
		switch filters.State {
		case StateClosed:
			consulta = consulta.Where("internal_tickets.closed_at IS NOT NULL")
		case StateResolved:
			consulta = consulta.Where("internal_tickets.state = ? AND internal_tickets.closed_at IS NULL", StateResolved)
		default:
			consulta = consulta.Where("internal_tickets.state = ? AND internal_tickets.closed_at IS NULL", filters.State)
		}
	}

	// **“Mine” on an internal ticket** (docs/modules/tickets.md, section 29): assigned to me or where I currently appear
	// as an observer. `View` qualifies it the same as on the main ticket.
	if filters.Mine != nil {
		yo := *filters.Mine

		switch filters.View {
		case ViewAssigned:
			consulta = consulta.Where("internal_tickets.assignee_id = ?", yo)

		case ViewWatching:
			consulta = consulta.Where(
				`EXISTS (SELECT 1 FROM ticket_observers
				          WHERE ticket_observers.internal_ticket_id = internal_tickets.id
				            AND ticket_observers.account_id = ?)`,
				yo,
			)

		default:
			consulta = consulta.Where(
				`internal_tickets.assignee_id = ?
				 OR EXISTS (SELECT 1 FROM ticket_observers
				            WHERE ticket_observers.internal_ticket_id = internal_tickets.id
				              AND ticket_observers.account_id = ?)`,
				yo, yo,
			)
		}
	}

	// The internal ticket's category and tag are **the main ticket's** (decision 67).
	if filters.CategoryID != nil {
		consulta = consulta.Where("tickets.category_id = ?", *filters.CategoryID)
	}

	if filters.SubcategoryID != nil {
		consulta = consulta.Where("tickets.subcategory_id = ?", *filters.SubcategoryID)
	}

	if tag := strings.TrimSpace(filters.Tag); tag != "" {
		consulta = consulta.Where(
			`EXISTS (SELECT 1 FROM ticket_tags
			          JOIN ticket_tag_names n ON n.id = ticket_tags.tag_id
			          WHERE ticket_tags.ticket_id = internal_tickets.ticket_id
			            AND n.normalized = ?)`,
			tag,
		)
	}

	if text := strings.TrimSpace(filters.Query); text != "" {
		// And the search also looks at the main ticket's category and tags, as in the main ticket
		// list (decision 68).
		like := "%" + text + "%"
		consulta = consulta.Where(
			`internal_tickets.number ILIKE ? OR internal_tickets.escalation_reason ILIKE ?
			 OR tickets.number ILIKE ? OR tickets.subject ILIKE ?
			 OR EXISTS (SELECT 1 FROM ticket_comments tc
			            WHERE tc.ticket_id = tickets.id
			              AND tc.deleted_at IS NULL
			              AND regexp_replace(tc.body, '<[^>]*>', ' ', 'g') ILIKE ?)
			 OR EXISTS (SELECT 1 FROM ticket_categories c
			            WHERE c.id = tickets.category_id AND c.name ILIKE ?)
			 OR EXISTS (SELECT 1 FROM ticket_subcategories s
			            WHERE s.id = tickets.subcategory_id AND s.name ILIKE ?)
			 OR EXISTS (SELECT 1 FROM ticket_tags tt
			            JOIN ticket_tag_names n ON n.id = tt.tag_id
			            WHERE tt.ticket_id = internal_tickets.ticket_id AND n.tag ILIKE ?)`,
			like, like, like, like, like, like, like, like,
		)
	}

	return consulta
}

// ByPreviousTicketID returns the ticket that replaced another one, if it exists.
func (r *TicketRepository) ByPreviousTicketID(tx *gorm.DB, id int64) (Ticket, bool, error) {
	var ticket Ticket
	err := tx.Where("previous_ticket_id = ?", id).First(&ticket).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Ticket{}, false, nil
	}
	return ticket, err == nil, err
}
