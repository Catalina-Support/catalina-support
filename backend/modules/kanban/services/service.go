// Package services contains the Kanban board rules. It does not own ticket tables: it reads and
// moves through the tickets module, which remains the authority for transitions and permissions.
package services

import (
	"errors"
	"sort"
	"strings"
	"time"

	"catalina-support/backend/shared/auth"
)

// The board's columns and their target states. Pending has no target: it is a source column.
const (
	ColumnPending  = "pending"
	ColumnProgress = "progress"
	ColumnWaiting  = "waiting"
	ColumnResolved = "resolved"
	ColumnClosed   = "closed"

	StateNew        = "new"
	StateAssigned   = "assigned"
	StateInProgress = "in_progress"
	StateWaiting    = "waiting"
	StateResolved   = "resolved"
	StateClosed     = "closed"

	ResolutionWork     = "work"
	ResolutionReturned = "returned"

	// CardLimit is what each column shows. The total still travels in the column header; the rest
	// of the tickets are consulted in the Tickets list.
	CardLimit = 25
)

// Errors travel as keys, like the rest of the API. The adapter translates the tickets module's
// errors to these sentinels so the controller does not depend on that module.
var (
	ErrForbidden         = errors.New("auth.forbidden")
	ErrInvalidScope      = errors.New("kanban.filter.type")
	ErrInvalidPriority   = errors.New("kanban.filter.priority")
	ErrInvalidRequest    = errors.New("kanban.request.invalid")
	ErrNotFound          = errors.New("tickets.notFound")
	ErrTransition        = errors.New("tickets.transition.notAllowed")
	ErrState             = errors.New("tickets.state.unknown")
	ErrClosed            = errors.New("tickets.closed")
	ErrClosingComment    = errors.New("tickets.cierre.sinComentario")
	ErrComment           = errors.New("tickets.comment.required")
	ErrReturnComment     = errors.New("tickets.devolution.commentRequired")
	ErrResolution        = errors.New("tickets.resolution.unknown")
	ErrAssignee          = errors.New("tickets.assignee.unknown")
	ErrPriority          = errors.New("tickets.priority.unknown")
	ErrTagRequired       = errors.New("tickets.tag.required")
	ErrTagTooLong        = errors.New("tickets.tag.tooLong")
	ErrTagUnknown        = errors.New("tickets.etiqueta.desconocida")
	ErrTagForbidden      = errors.New("tickets.tag.forbidden")
	ErrTagCategory       = errors.New("tickets.tag.category")
	ErrMentionNotAllowed = errors.New("tickets.mention.notAllowed")
	ErrObserverNotFound  = errors.New("tickets.observer.notFound")
	ErrUnavailable       = errors.New("kanban.unavailable")
)

// Query is what the board screen asks for.
type Query struct {
	Scope    string
	Mine     bool
	Priority string
	Search   string
}

// ListFilters is one column-state-family query. It is translated by the adapter to the tickets
// module's filters.
type ListFilters struct {
	Scope       string
	Internal    bool
	RequestType string
	State       string
	AssigneeID  *int64
	Priority    string
	Search      string
	Limit       int
}

// Person is an assignee or a possible assignee.
type Person struct {
	ID       int64
	Name     string
	LastName string
}

// Watcher is an observer or an eligible observer candidate.
type Watcher struct {
	ID       int64
	Name     string
	LastName string
	Email    string
	Role     string
}

// Tag is one option from the ticket category's tag catalog.
type Tag struct {
	Tag     string
	Tickets int64
}

// QuickCapabilities says which quick actions the backend authorizes for the current ticket.
type QuickCapabilities struct {
	Assign    bool
	Priority  bool
	Tags      bool
	Observers bool
}

// QuickActions is the fresh context loaded by the quick-actions modal.
type QuickActions struct {
	Card         Card
	Capabilities QuickCapabilities
	Assignees    []Person
	Observers    []Watcher
	People       []Watcher
	Tags         []Tag
}

// Move is a movement the screen may offer for one card.
type Move struct {
	To              string
	RequiresComment bool
	Resolutions     []string
	Reopen          bool
}

// SLA is the inherited clock shown on internal cards.
type SLA struct {
	TotalSeconds     int64
	RemainingSeconds int64
	Notice1Seconds   int64
	Notice2Seconds   int64
	Notice1Sent      bool
	Notice2Sent      bool
	Paused           bool
	Finalized        bool
	PausedReason     string
}

// Card is one ticket on the board.
// StoryProgress is the done/total count of a Development ticket's user stories.
type StoryProgress struct {
	Done  int
	Total int
}

type Card struct {
	Number        string
	Internal      bool
	RequestType   string
	Subject       string
	State         string
	Priority      string
	Assignee      *Person
	Tags          []string
	Parent        string
	SLA           *SLA
	UpdatedAt     time.Time
	Moves         []Move
	StoryProgress *StoryProgress
}

// Page is one family-state query result.
type Page struct {
	Cards []Card
	Total int64
}

// ClosedPage is one incremental page of the Closed column.
type ClosedPage struct {
	Cards   []Card
	Total   int64
	Offset  int
	Limit   int
	HasMore bool
}

// Column is one board column.
type Column struct {
	Key    string
	States []string
	Total  int64
	Cards  []Card
}

// Board is the whole board.
type Board struct {
	Columns     []Column
	Limit       int
	GeneratedAt time.Time
}

// MoveInput is the body of a board movement.
type MoveInput struct {
	To         string
	Comment    string
	Resolution string
	Reopen     bool
}

// Source is what the Kanban service needs from tickets. It is implemented in main.go, where the
// two modules are wired together; this package does not import the tickets module.
type Source interface {
	List(filters ListFilters, actor auth.Identity) (Page, error)
	Closed(filters ListFilters, actor auth.Identity) (Page, error)
	Assignees(actor auth.Identity) ([]Person, error)
	Move(number string, input MoveInput, actor auth.Identity) (Card, error)
	Reopen(number string, actor auth.Identity) (Card, error)
	Assign(number string, assigneeID int64, actor auth.Identity) (Card, error)
	Actions(number string, actor auth.Identity) (QuickActions, error)
	Priority(number, priority string, actor auth.Identity) (Card, string, error)
	Tags(number string, tags []string, actor auth.Identity) (Card, error)
	AddObserver(number string, accountID int64, actor auth.Identity) error
	RemoveObserver(number string, accountID int64, actor auth.Identity) error
}

// Service is the board.
type Service struct {
	source Source
	now    func() time.Time
}

// NewService builds the board service.
func NewService(source Source) *Service {
	return &Service{source: source, now: time.Now}
}

// CanUse says whether that identity may open the board at all.
func CanUse(actor auth.Identity) bool {
	return actor.Role == auth.RoleDevelopment || actor.IsAdministrator()
}

// Board builds the five columns. The Closed column is always present; its first page is
// returned and the rest is loaded by the Closed endpoint.
func (s *Service) Board(query Query, actor auth.Identity) (Board, error) {
	scope, priority, search, assigneeID, err := normalizeBoardQuery(query, actor)
	if err != nil {
		return Board{}, err
	}

	definitions := []struct {
		key    string
		states []string
	}{
		{ColumnPending, []string{StateNew, StateAssigned}},
		{ColumnProgress, []string{StateInProgress}},
		{ColumnWaiting, []string{StateWaiting}},
		{ColumnResolved, []string{StateResolved}},
	}

	board := Board{Columns: make([]Column, 0, len(definitions)+1), Limit: CardLimit, GeneratedAt: s.now()}
	for _, definition := range definitions {
		column, err := s.column(definition.key, definition.states, scope, priority, search, assigneeID, actor)
		if err != nil {
			return Board{}, err
		}
		board.Columns = append(board.Columns, column)
	}

	closed, err := s.closedColumn(scope, priority, search, assigneeID, 0, CardLimit, actor)
	if err != nil {
		return Board{}, err
	}
	board.Columns = append(board.Columns, closed)

	return board, nil
}

// Closed returns one incremental page of the Closed column. The total is every closed ticket
// that matches the filters, not only the tickets already loaded.
func (s *Service) Closed(query Query, offset, limit int, actor auth.Identity) (ClosedPage, error) {
	scope, priority, search, assigneeID, err := normalizeBoardQuery(query, actor)
	if err != nil {
		return ClosedPage{}, err
	}
	if offset < 0 {
		return ClosedPage{}, ErrInvalidRequest
	}
	if limit <= 0 {
		limit = CardLimit
	}
	if limit > 100 {
		limit = 100
	}

	return s.closedPage(scope, priority, search, assigneeID, offset, limit, actor)
}

func normalizeBoardQuery(query Query, actor auth.Identity) (string, string, string, *int64, error) {
	if !CanUse(actor) {
		return "", "", "", nil, ErrForbidden
	}

	scope := strings.TrimSpace(query.Scope)
	if scope != "" && scope != "development" && scope != "internal" {
		return "", "", "", nil, ErrInvalidScope
	}
	priority := strings.ToLower(strings.TrimSpace(query.Priority))
	if priority != "" && !validPriority(priority) {
		return "", "", "", nil, ErrInvalidPriority
	}
	search := strings.TrimSpace(query.Search)
	if len([]rune(search)) > 200 {
		return "", "", "", nil, ErrInvalidRequest
	}

	// “Mine” is the assignment, not the Support inbox. Using AssigneeID avoids the inbox rule that
	// would force Incident-only for a Support account with the Admin capability.
	var assigneeID *int64
	if query.Mine {
		id := actor.ID
		assigneeID = &id
	}
	return scope, priority, search, assigneeID, nil
}

func (s *Service) column(key string, states []string, scope, priority, search string, assigneeID *int64, actor auth.Identity) (Column, error) {
	cards := make([]Card, 0)
	var total int64

	families := make([]ListFilters, 0, 2)
	if scope != "internal" {
		families = append(families, ListFilters{Internal: false, RequestType: "development"})
	}
	if scope != "development" {
		families = append(families, ListFilters{Internal: true, RequestType: "incident"})
	}

	for _, state := range states {
		for _, family := range families {
			filters := family
			filters.State = state
			filters.AssigneeID = assigneeID
			filters.Priority = priority
			filters.Search = search
			filters.Limit = CardLimit

			page, err := s.source.List(filters, actor)
			if err != nil {
				return Column{}, err
			}
			total += page.Total
			cards = append(cards, page.Cards...)
		}
	}

	sortCards(cards)
	if len(cards) > CardLimit {
		cards = cards[:CardLimit]
	}

	return Column{Key: key, States: append([]string{}, states...), Total: total, Cards: cards}, nil
}

func (s *Service) closedColumn(scope, priority, search string, assigneeID *int64, offset, limit int, actor auth.Identity) (Column, error) {
	page, err := s.closedPage(scope, priority, search, assigneeID, offset, limit, actor)
	if err != nil {
		return Column{}, err
	}
	return Column{Key: ColumnClosed, States: []string{StateClosed}, Total: page.Total, Cards: page.Cards}, nil
}

func (s *Service) closedPage(scope, priority, search string, assigneeID *int64, offset, limit int, actor auth.Identity) (ClosedPage, error) {
	fetch := offset + limit
	if fetch < 1 {
		fetch = limit
	}
	page, err := s.source.Closed(ListFilters{
		Scope:      scope,
		AssigneeID: assigneeID,
		Priority:   priority,
		Search:     search,
		Limit:      fetch,
	}, actor)
	if err != nil {
		return ClosedPage{}, err
	}

	sortCards(page.Cards)
	start := offset
	if start > len(page.Cards) {
		start = len(page.Cards)
	}
	end := start + limit
	if end > len(page.Cards) {
		end = len(page.Cards)
	}
	cards := page.Cards[start:end]
	return ClosedPage{
		Cards:   cards,
		Total:   page.Total,
		Offset:  offset,
		Limit:   limit,
		HasMore: int64(start+len(cards)) < page.Total,
	}, nil
}

func sortCards(cards []Card) {
	rank := map[string]int{"critical": 0, "high": 1, "medium": 2, "low": 3}
	sort.SliceStable(cards, func(i, j int) bool {
		left, right := cards[i], cards[j]
		if rank[left.Priority] != rank[right.Priority] {
			return rank[left.Priority] < rank[right.Priority]
		}
		if !left.UpdatedAt.Equal(right.UpdatedAt) {
			return left.UpdatedAt.After(right.UpdatedAt)
		}
		return left.Number < right.Number
	})
}

func validPriority(value string) bool {
	switch value {
	case "low", "medium", "high", "critical":
		return true
	default:
		return false
	}
}

// Assignees returns the active Development accounts for the assignment dialog.
func (s *Service) Assignees(actor auth.Identity) ([]Person, error) {
	if !CanUse(actor) {
		return nil, ErrForbidden
	}
	return s.source.Assignees(actor)
}

// Move applies one board movement.
func (s *Service) Move(number string, input MoveInput, actor auth.Identity) (Card, error) {
	if !CanUse(actor) {
		return Card{}, ErrForbidden
	}
	if strings.TrimSpace(number) == "" {
		return Card{}, ErrInvalidRequest
	}

	input.To = strings.TrimSpace(input.To)
	input.Comment = strings.TrimSpace(input.Comment)
	input.Resolution = strings.TrimSpace(input.Resolution)

	switch input.To {
	case StateInProgress, StateWaiting, StateResolved, StateClosed:
	default:
		return Card{}, ErrState
	}
	if input.Reopen && input.To != StateInProgress {
		return Card{}, ErrTransition
	}
	if input.To == StateClosed && input.Comment == "" {
		return Card{}, ErrClosingComment
	}
	if input.To == StateResolved && input.Comment == "" {
		return Card{}, ErrComment
	}
	if input.Reopen {
		return s.source.Reopen(number, actor)
	}
	return s.source.Move(number, input, actor)
}

// Reopen reopens a closed Development ticket.
func (s *Service) Reopen(number string, actor auth.Identity) (Card, error) {
	if !CanUse(actor) {
		return Card{}, ErrForbidden
	}
	if strings.TrimSpace(number) == "" {
		return Card{}, ErrInvalidRequest
	}
	return s.source.Reopen(number, actor)
}

// Assign assigns a Development ticket or an internal Incident ticket.
func (s *Service) Assign(number string, assigneeID int64, actor auth.Identity) (Card, error) {
	if !CanUse(actor) {
		return Card{}, ErrForbidden
	}
	if strings.TrimSpace(number) == "" || assigneeID <= 0 {
		return Card{}, ErrAssignee
	}
	return s.source.Assign(number, assigneeID, actor)
}

// Actions returns the fresh context for the quick-actions modal.
func (s *Service) Actions(number string, actor auth.Identity) (QuickActions, error) {
	if !CanUse(actor) {
		return QuickActions{}, ErrForbidden
	}
	if strings.TrimSpace(number) == "" {
		return QuickActions{}, ErrInvalidRequest
	}
	return s.source.Actions(number, actor)
}

// Priority changes the ticket priority through the tickets service.
func (s *Service) Priority(number, priority string, actor auth.Identity) (Card, string, error) {
	if !CanUse(actor) {
		return Card{}, "", ErrForbidden
	}
	if strings.TrimSpace(number) == "" {
		return Card{}, "", ErrInvalidRequest
	}
	priority = strings.ToLower(strings.TrimSpace(priority))
	if !validPriority(priority) {
		return Card{}, "", ErrPriority
	}
	return s.source.Priority(number, priority, actor)
}

// Tags replaces the ticket's tags with a list from its category catalog.
func (s *Service) Tags(number string, tags []string, actor auth.Identity) (Card, error) {
	if !CanUse(actor) {
		return Card{}, ErrForbidden
	}
	if strings.TrimSpace(number) == "" {
		return Card{}, ErrInvalidRequest
	}
	return s.source.Tags(number, tags, actor)
}

// AddObserver adds one eligible person to the selected thread's observers.
func (s *Service) AddObserver(number string, accountID int64, actor auth.Identity) error {
	if !CanUse(actor) {
		return ErrForbidden
	}
	if strings.TrimSpace(number) == "" {
		return ErrInvalidRequest
	}
	if accountID <= 0 {
		return ErrMentionNotAllowed
	}
	return s.source.AddObserver(number, accountID, actor)
}

// RemoveObserver removes one person from the selected thread's observers.
func (s *Service) RemoveObserver(number string, accountID int64, actor auth.Identity) error {
	if !CanUse(actor) {
		return ErrForbidden
	}
	if strings.TrimSpace(number) == "" {
		return ErrInvalidRequest
	}
	if accountID <= 0 {
		return ErrObserverNotFound
	}
	return s.source.RemoveObserver(number, accountID, actor)
}
