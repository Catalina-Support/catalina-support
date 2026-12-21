// Package dtos is the JSON contract of the Kanban module. The service types stay internal so the
// screen contract can change without touching the rules.
package dtos

import (
	"time"

	"catalina-support/backend/modules/kanban/services"
)

type PersonResponse struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	LastName string `json:"lastName"`
}

// WatcherResponse is an observer or an eligible observer candidate. Its email and role accompany
// the display and search data without changing the compact assignee shape.
type WatcherResponse struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	LastName string `json:"lastName"`
	Email    string `json:"email"`
	Role     string `json:"role"`
}

type TagResponse struct {
	Tag     string `json:"tag"`
	Tickets int64  `json:"tickets"`
}

type QuickCapabilitiesResponse struct {
	Assign    bool `json:"assign"`
	Priority  bool `json:"priority"`
	Tags      bool `json:"tags"`
	Observers bool `json:"observers"`
}

type QuickActionsResponse struct {
	Card         CardResponse              `json:"card"`
	Capabilities QuickCapabilitiesResponse `json:"capabilities"`
	Assignees    []PersonResponse          `json:"assignees"`
	Observers    []WatcherResponse         `json:"observers"`
	People       []WatcherResponse         `json:"people"`
	Tags         []TagResponse             `json:"tags"`
}

type SLAResponse struct {
	TotalSeconds     int64  `json:"totalSeconds"`
	RemainingSeconds int64  `json:"remainingSeconds"`
	Notice1Seconds   int64  `json:"notice1Seconds"`
	Notice2Seconds   int64  `json:"notice2Seconds"`
	Notice1Sent      bool   `json:"notice1Sent"`
	Notice2Sent      bool   `json:"notice2Sent"`
	Paused           bool   `json:"paused"`
	Finalized        bool   `json:"finalized"`
	PausedReason     string `json:"pausedReason"`
}

type MoveResponse struct {
	To              string   `json:"to"`
	RequiresComment bool     `json:"requiresComment"`
	Resolutions     []string `json:"resolutions"`
	Reopen          bool     `json:"reopen"`
}

type StoryProgressResponse struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

type CardResponse struct {
	Number        string                 `json:"number"`
	Internal      bool                   `json:"internal"`
	RequestType   string                 `json:"requestType"`
	Subject       string                 `json:"subject"`
	State         string                 `json:"state"`
	Priority      string                 `json:"priority"`
	Assignee      *PersonResponse        `json:"assignee,omitempty"`
	Tags          []string               `json:"tags"`
	Parent        string                 `json:"parent,omitempty"`
	SLA           *SLAResponse           `json:"sla,omitempty"`
	UpdatedAt     time.Time              `json:"updatedAt"`
	Moves         []MoveResponse         `json:"moves"`
	StoryProgress *StoryProgressResponse `json:"storyProgress,omitempty"`
}

type ColumnResponse struct {
	Key    string         `json:"key"`
	States []string       `json:"states"`
	Total  int64          `json:"total"`
	Cards  []CardResponse `json:"cards"`
}

type BoardResponse struct {
	Columns     []ColumnResponse `json:"columns"`
	Limit       int              `json:"limit"`
	GeneratedAt time.Time        `json:"generatedAt"`
}

type CardEnvelope struct {
	Card    CardResponse `json:"card"`
	Warning string       `json:"warning,omitempty"`
}

type ClosedPageResponse struct {
	Cards   []CardResponse `json:"cards"`
	Total   int64          `json:"total"`
	Offset  int            `json:"offset"`
	Limit   int            `json:"limit"`
	HasMore bool           `json:"hasMore"`
}

type AssigneesResponse struct {
	Assignees []PersonResponse `json:"assignees"`
}

// MoveRequest is the body of POST /api/kanban/{number}/move.
type MoveRequest struct {
	To         string `json:"to"`
	Comment    string `json:"comment"`
	Resolution string `json:"resolution"`
	Reopen     bool   `json:"reopen"`
}

// AssignRequest is the body of POST /api/kanban/{number}/assign.
type AssignRequest struct {
	AssigneeID int64 `json:"assigneeId"`
}

type PriorityRequest struct {
	Priority string `json:"priority"`
}

type TagsRequest struct {
	Tags []string `json:"tags"`
}

type ObserverRequest struct {
	AccountID int64 `json:"accountId"`
}

func NewBoardResponse(board services.Board) BoardResponse {
	columns := make([]ColumnResponse, 0, len(board.Columns))
	for _, column := range board.Columns {
		columns = append(columns, newColumnResponse(column))
	}
	return BoardResponse{Columns: columns, Limit: board.Limit, GeneratedAt: board.GeneratedAt}
}

func newColumnResponse(column services.Column) ColumnResponse {
	cards := make([]CardResponse, 0, len(column.Cards))
	for _, card := range column.Cards {
		cards = append(cards, NewCardResponse(card))
	}
	states := append([]string{}, column.States...)
	return ColumnResponse{Key: column.Key, States: states, Total: column.Total, Cards: cards}
}

func NewCardResponse(card services.Card) CardResponse {
	tags := append([]string{}, card.Tags...)
	moves := make([]MoveResponse, 0, len(card.Moves))
	for _, move := range card.Moves {
		resolutions := append([]string{}, move.Resolutions...)
		moves = append(moves, MoveResponse{
			To:              move.To,
			RequiresComment: move.RequiresComment,
			Resolutions:     resolutions,
			Reopen:          move.Reopen,
		})
	}

	response := CardResponse{
		Number:      card.Number,
		Internal:    card.Internal,
		RequestType: card.RequestType,
		Subject:     card.Subject,
		State:       card.State,
		Priority:    card.Priority,
		Tags:        tags,
		Parent:      card.Parent,
		UpdatedAt:   card.UpdatedAt,
		Moves:       moves,
	}
	if card.Assignee != nil {
		response.Assignee = &PersonResponse{ID: card.Assignee.ID, Name: card.Assignee.Name, LastName: card.Assignee.LastName}
	}
	if card.StoryProgress != nil {
		response.StoryProgress = &StoryProgressResponse{
			Done:  card.StoryProgress.Done,
			Total: card.StoryProgress.Total,
		}
	}
	if card.SLA != nil {
		response.SLA = &SLAResponse{
			TotalSeconds:     card.SLA.TotalSeconds,
			RemainingSeconds: card.SLA.RemainingSeconds,
			Notice1Seconds:   card.SLA.Notice1Seconds,
			Notice2Seconds:   card.SLA.Notice2Seconds,
			Notice1Sent:      card.SLA.Notice1Sent,
			Notice2Sent:      card.SLA.Notice2Sent,
			Paused:           card.SLA.Paused,
			Finalized:        card.SLA.Finalized,
			PausedReason:     card.SLA.PausedReason,
		}
	}
	return response
}

func NewAssigneesResponse(people []services.Person) AssigneesResponse {
	assignees := make([]PersonResponse, 0, len(people))
	for _, person := range people {
		assignees = append(assignees, PersonResponse{ID: person.ID, Name: person.Name, LastName: person.LastName})
	}
	return AssigneesResponse{Assignees: assignees}
}

func NewClosedPageResponse(page services.ClosedPage) ClosedPageResponse {
	cards := make([]CardResponse, 0, len(page.Cards))
	for _, card := range page.Cards {
		cards = append(cards, NewCardResponse(card))
	}
	return ClosedPageResponse{
		Cards:   cards,
		Total:   page.Total,
		Offset:  page.Offset,
		Limit:   page.Limit,
		HasMore: page.HasMore,
	}
}

func NewQuickActionsResponse(actions services.QuickActions) QuickActionsResponse {
	assignees := make([]PersonResponse, 0, len(actions.Assignees))
	for _, person := range actions.Assignees {
		assignees = append(assignees, PersonResponse{ID: person.ID, Name: person.Name, LastName: person.LastName})
	}
	watchers := func(people []services.Watcher) []WatcherResponse {
		response := make([]WatcherResponse, 0, len(people))
		for _, person := range people {
			response = append(response, WatcherResponse{
				ID:       person.ID,
				Name:     person.Name,
				LastName: person.LastName,
				Email:    person.Email,
				Role:     person.Role,
			})
		}
		return response
	}
	tags := make([]TagResponse, 0, len(actions.Tags))
	for _, tag := range actions.Tags {
		tags = append(tags, TagResponse{Tag: tag.Tag, Tickets: tag.Tickets})
	}
	return QuickActionsResponse{
		Card: NewCardResponse(actions.Card),
		Capabilities: QuickCapabilitiesResponse{
			Assign:    actions.Capabilities.Assign,
			Priority:  actions.Capabilities.Priority,
			Tags:      actions.Capabilities.Tags,
			Observers: actions.Capabilities.Observers,
		},
		Assignees: assignees,
		Observers: watchers(actions.Observers),
		People:    watchers(actions.People),
		Tags:      tags,
	}
}
