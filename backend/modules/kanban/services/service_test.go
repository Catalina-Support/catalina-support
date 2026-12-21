package services

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"catalina-support/backend/shared/auth"
)

type listCall struct {
	filters ListFilters
	actor   auth.Identity
}

type sourceStub struct {
	calls             []listCall
	closedCalls       []listCall
	pages             map[string]Page
	closedPage        Page
	moveCard          Card
	moveErr           error
	reopenCard        Card
	reopenErr         error
	assignCard        Card
	assignErr         error
	people            []Person
	actions           QuickActions
	priorityCard      Card
	priorityWarning   string
	priorityErr       error
	tagsCard          Card
	tagsErr           error
	addObserverErr    error
	removeObserverErr error
}

func (s *sourceStub) List(filters ListFilters, actor auth.Identity) (Page, error) {
	s.calls = append(s.calls, listCall{filters: filters, actor: actor})
	key := filters.State + "/" + filters.RequestType
	return s.pages[key], nil
}

func (s *sourceStub) Closed(filters ListFilters, actor auth.Identity) (Page, error) {
	s.closedCalls = append(s.closedCalls, listCall{filters: filters, actor: actor})
	return s.closedPage, nil
}

func (s *sourceStub) Assignees(auth.Identity) ([]Person, error) { return s.people, nil }
func (s *sourceStub) Move(string, MoveInput, auth.Identity) (Card, error) {
	return s.moveCard, s.moveErr
}
func (s *sourceStub) Reopen(string, auth.Identity) (Card, error) { return s.reopenCard, s.reopenErr }
func (s *sourceStub) Assign(string, int64, auth.Identity) (Card, error) {
	return s.assignCard, s.assignErr
}
func (s *sourceStub) Actions(string, auth.Identity) (QuickActions, error) {
	return s.actions, nil
}
func (s *sourceStub) Priority(string, string, auth.Identity) (Card, string, error) {
	return s.priorityCard, s.priorityWarning, s.priorityErr
}
func (s *sourceStub) Tags(string, []string, auth.Identity) (Card, error) {
	return s.tagsCard, s.tagsErr
}
func (s *sourceStub) AddObserver(string, int64, auth.Identity) error {
	return s.addObserverErr
}
func (s *sourceStub) RemoveObserver(string, int64, auth.Identity) error {
	return s.removeObserverErr
}

func TestBoardRejectsSupportWithoutAdmin(t *testing.T) {
	service := NewService(&sourceStub{})
	if _, err := service.Board(Query{}, auth.Identity{Role: auth.RoleSupport}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("error = %v, want ErrForbidden", err)
	}
}

func TestBoardScopeIncludesDevelopmentAndInternalIncidentOnly(t *testing.T) {
	source := &sourceStub{pages: map[string]Page{}}
	service := NewService(source)

	// A Support account with the Admin capability must still get both families, not the whole table.
	board, err := service.Board(Query{}, auth.Identity{ID: 7, Role: auth.RoleSupport, IsAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(board.Columns) != 5 {
		t.Fatalf("columns = %d, want the four active columns and Closed", len(board.Columns))
	}
	for _, call := range source.calls {
		if call.filters.RequestType != "development" && call.filters.RequestType != "incident" {
			t.Fatalf("unscoped board query: %+v", call.filters)
		}
	}
}

func TestBoardColumnsMergePendingAndKeepTotals(t *testing.T) {
	source := &sourceStub{pages: map[string]Page{
		"new/development":      {Total: 2, Cards: []Card{{Number: "DEV-1", State: StateNew, Priority: "medium"}}},
		"assigned/development": {Total: 1, Cards: []Card{{Number: "DEV-2", State: StateAssigned, Priority: "high"}}},
		"new/incident":         {Total: 1, Cards: []Card{{Number: "INT-1", Internal: true, State: StateNew, Priority: "critical"}}},
	}}
	service := NewService(source)

	board, err := service.Board(Query{}, auth.Identity{Role: auth.RoleDevelopment})
	if err != nil {
		t.Fatal(err)
	}
	pending := board.Columns[0]
	if pending.Key != ColumnPending {
		t.Fatalf("first column = %q", pending.Key)
	}
	if pending.Total != 4 {
		t.Fatalf("pending total = %d, want 4", pending.Total)
	}
	if len(pending.Cards) != 3 {
		t.Fatalf("pending cards = %d, want 3", len(pending.Cards))
	}
	if pending.Cards[0].Number != "INT-1" || pending.Cards[1].Number != "DEV-2" || pending.Cards[2].Number != "DEV-1" {
		t.Fatalf("pending order = %+v", pending.Cards)
	}
}

func TestBoardLimitsEachColumnAndUsesBoardOrder(t *testing.T) {
	cards := make([]Card, 0, 30)
	for index := 0; index < 30; index++ {
		cards = append(cards, Card{Number: fmt.Sprintf("DEV-%02d", index), State: StateInProgress, Priority: "low", UpdatedAt: time.Unix(int64(index), 0)})
	}
	source := &sourceStub{pages: map[string]Page{
		"in_progress/development": {Total: 30, Cards: cards},
	}}
	service := NewService(source)

	board, err := service.Board(Query{}, auth.Identity{Role: auth.RoleDevelopment})
	if err != nil {
		t.Fatal(err)
	}
	progress := board.Columns[1]
	if progress.Total != 30 {
		t.Fatalf("total = %d, want 30", progress.Total)
	}
	if len(progress.Cards) != CardLimit {
		t.Fatalf("cards = %d, want %d", len(progress.Cards), CardLimit)
	}
	if progress.Cards[0].Number != "DEV-29" {
		t.Fatalf("board order must be priority and most recently updated first: %+v", progress.Cards[0])
	}
}

func TestBoardAlwaysIncludesClosedAndForwardsFilters(t *testing.T) {
	source := &sourceStub{closedPage: Page{Total: 12, Cards: []Card{{Number: "DEV-9", State: StateClosed, Priority: "high"}}}}
	service := NewService(source)

	board, err := service.Board(Query{Mine: true, Priority: "high", Search: "red"}, auth.Identity{ID: 9, Role: auth.RoleDevelopment})
	if err != nil {
		t.Fatal(err)
	}
	if board.Columns[len(board.Columns)-1].Key != ColumnClosed {
		t.Fatalf("last column = %q, want closed", board.Columns[len(board.Columns)-1].Key)
	}
	if len(source.closedCalls) != 1 {
		t.Fatalf("closed calls = %d, want 1", len(source.closedCalls))
	}
	call := source.closedCalls[0]
	if call.filters.AssigneeID == nil || *call.filters.AssigneeID != 9 {
		t.Fatalf("mine must be an assignee filter: %+v", call.filters)
	}
	if call.filters.Priority != "high" || call.filters.Search != "red" || call.filters.Limit != CardLimit {
		t.Fatalf("filters not forwarded: %+v", call.filters)
	}
	closed := board.Columns[len(board.Columns)-1]
	if closed.Total != 12 || len(closed.Cards) != 1 {
		t.Fatalf("closed column = %+v", closed)
	}
}

func TestClosedPaginatesAndKeepsTheTotal(t *testing.T) {
	cards := make([]Card, 30)
	for index := range cards {
		cards[index] = Card{Number: fmt.Sprintf("DEV-%02d", index), State: StateClosed, Priority: "low", UpdatedAt: time.Unix(int64(index), 0)}
	}
	source := &sourceStub{closedPage: Page{Total: 40, Cards: cards}}
	service := NewService(source)

	page, err := service.Closed(Query{}, 25, 20, auth.Identity{Role: auth.RoleDevelopment})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 40 || page.Offset != 25 || page.Limit != 20 || !page.HasMore {
		t.Fatalf("page metadata = %+v", page)
	}
	if len(page.Cards) != 5 {
		t.Fatalf("cards = %d, want the remaining 5", len(page.Cards))
	}
	if page.Cards[0].Number != "DEV-04" {
		t.Fatalf("page order = %+v", page.Cards[0])
	}
	if source.closedCalls[0].filters.Limit != 45 {
		t.Fatalf("fetch limit = %d, want offset + limit", source.closedCalls[0].filters.Limit)
	}
}

func TestBoardValidatesFilters(t *testing.T) {
	service := NewService(&sourceStub{})
	actor := auth.Identity{Role: auth.RoleDevelopment}

	if _, err := service.Board(Query{Scope: "all"}, actor); !errors.Is(err, ErrInvalidScope) {
		t.Fatalf("scope error = %v", err)
	}
	if _, err := service.Board(Query{Priority: "urgent"}, actor); !errors.Is(err, ErrInvalidPriority) {
		t.Fatalf("priority error = %v", err)
	}
	if _, err := service.Board(Query{Search: strings.Repeat("x", 201)}, actor); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("search error = %v", err)
	}
}

func TestMoveDelegatesAndValidatesBoardRules(t *testing.T) {
	source := &sourceStub{moveCard: Card{Number: "DEV-1", State: StateWaiting}}
	service := NewService(source)
	actor := auth.Identity{Role: auth.RoleDevelopment}

	if _, err := service.Move("DEV-1", MoveInput{To: StateClosed}, actor); !errors.Is(err, ErrClosingComment) {
		t.Fatalf("close without comment = %v", err)
	}
	if _, err := service.Move("DEV-1", MoveInput{To: StateResolved}, actor); !errors.Is(err, ErrComment) {
		t.Fatalf("resolve without comment = %v", err)
	}
	if _, err := service.Move("DEV-1", MoveInput{To: StateWaiting, Reopen: true}, actor); !errors.Is(err, ErrTransition) {
		t.Fatalf("reopen to waiting = %v", err)
	}
	if _, err := service.Move("DEV-1", MoveInput{To: "escalated"}, actor); !errors.Is(err, ErrState) {
		t.Fatalf("unknown target = %v", err)
	}

	card, err := service.Move("DEV-1", MoveInput{To: StateWaiting}, actor)
	if err != nil {
		t.Fatal(err)
	}
	if card.State != StateWaiting {
		t.Fatalf("card = %+v", card)
	}
}

func TestAssignAndReopenDelegateAndValidate(t *testing.T) {
	source := &sourceStub{
		assignCard: Card{Number: "DEV-1", State: StateAssigned},
		reopenCard: Card{Number: "DEV-1", State: StateInProgress},
	}
	service := NewService(source)
	actor := auth.Identity{Role: auth.RoleDevelopment}

	if _, err := service.Assign("DEV-1", 0, actor); !errors.Is(err, ErrAssignee) {
		t.Fatalf("assign without id = %v", err)
	}
	card, err := service.Assign("DEV-1", 4, actor)
	if err != nil || card.State != StateAssigned {
		t.Fatalf("assign = %+v, %v", card, err)
	}
	card, err = service.Reopen("DEV-1", actor)
	if err != nil || card.State != StateInProgress {
		t.Fatalf("reopen = %+v, %v", card, err)
	}
}

func TestActionsDelegatesAndValidatesRole(t *testing.T) {
	source := &sourceStub{actions: QuickActions{Card: Card{Number: "DEV-1"}}}
	service := NewService(source)

	if _, err := service.Actions("DEV-1", auth.Identity{Role: auth.RoleSupport}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("support without admin should be forbidden: %v", err)
	}
	if _, err := service.Actions("", auth.Identity{Role: auth.RoleDevelopment}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("empty number should be invalid: %v", err)
	}
	actions, err := service.Actions("DEV-1", auth.Identity{Role: auth.RoleDevelopment})
	if err != nil || actions.Card.Number != "DEV-1" {
		t.Fatalf("actions = %+v, %v", actions, err)
	}
}

func TestPriorityValidatesAndDelegates(t *testing.T) {
	source := &sourceStub{priorityCard: Card{Number: "DEV-1", Priority: "high"}, priorityWarning: "warn"}
	service := NewService(source)
	actor := auth.Identity{Role: auth.RoleDevelopment}

	if _, _, err := service.Priority("DEV-1", "urgent", actor); !errors.Is(err, ErrPriority) {
		t.Fatalf("invalid priority = %v", err)
	}
	card, warning, err := service.Priority("DEV-1", " HIGH ", actor)
	if err != nil || card.Priority != "high" || warning != "warn" {
		t.Fatalf("priority = %+v, %q, %v", card, warning, err)
	}
}

func TestTagsAndObserversDelegateAndValidate(t *testing.T) {
	source := &sourceStub{tagsCard: Card{Number: "DEV-1"}}
	service := NewService(source)
	actor := auth.Identity{Role: auth.RoleDevelopment}

	if _, err := service.Tags("DEV-1", []string{"reports"}, actor); err != nil {
		t.Fatalf("tags failed: %v", err)
	}
	if err := service.AddObserver("DEV-1", 0, actor); !errors.Is(err, ErrMentionNotAllowed) {
		t.Fatalf("invalid observer id = %v", err)
	}
	if err := service.RemoveObserver("DEV-1", 0, actor); !errors.Is(err, ErrObserverNotFound) {
		t.Fatalf("invalid remove observer id = %v", err)
	}
	if err := service.AddObserver("DEV-1", 4, actor); err != nil {
		t.Fatalf("add observer failed: %v", err)
	}
	if err := service.RemoveObserver("DEV-1", 4, actor); err != nil {
		t.Fatalf("remove observer failed: %v", err)
	}
}
