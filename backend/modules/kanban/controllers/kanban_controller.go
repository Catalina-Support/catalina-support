// Package controllers is the Kanban module's HTTP layer.
package controllers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"catalina-support/backend/modules/kanban/dtos"
	"catalina-support/backend/modules/kanban/services"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/httpx"
)

// KanbanController serves the board endpoints.
type KanbanController struct {
	service *services.Service
}

// NewKanbanController builds the controller.
func NewKanbanController(service *services.Service) *KanbanController {
	return &KanbanController{service: service}
}

// Board returns the four active columns and the first page of the always-visible Closed column.
func (c *KanbanController) Board(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	board, err := c.service.Board(services.Query{
		Scope:    query.Get("type"),
		Mine:     query.Get("mine") == "1",
		Priority: query.Get("priority"),
		Search:   query.Get("q"),
	}, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.NewBoardResponse(board))
}

// Closed returns one page of the always-visible Closed column.
func (c *KanbanController) Closed(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	offset, _ := strconv.Atoi(query.Get("offset"))
	limit, _ := strconv.Atoi(query.Get("limit"))
	page, err := c.service.Closed(services.Query{
		Scope:    query.Get("type"),
		Mine:     query.Get("mine") == "1",
		Priority: query.Get("priority"),
		Search:   query.Get("q"),
	}, offset, limit, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.NewClosedPageResponse(page))
}

// Assignees returns the active Development accounts for the assignment dialog.
func (c *KanbanController) Assignees(w http.ResponseWriter, r *http.Request) {
	people, err := c.service.Assignees(auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.NewAssigneesResponse(people))
}

// Move applies one state movement from the board.
func (c *KanbanController) Move(w http.ResponseWriter, r *http.Request) {
	var input dtos.MoveRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "kanban.request.invalid")
		return
	}
	card, err := c.service.Move(r.PathValue("number"), services.MoveInput{
		To:         input.To,
		Comment:    input.Comment,
		Resolution: input.Resolution,
		Reopen:     input.Reopen,
	}, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.CardEnvelope{Card: dtos.NewCardResponse(card)})
}

// Assign assigns a board ticket.
func (c *KanbanController) Assign(w http.ResponseWriter, r *http.Request) {
	var input dtos.AssignRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "kanban.request.invalid")
		return
	}
	card, err := c.service.Assign(r.PathValue("number"), input.AssigneeID, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.CardEnvelope{Card: dtos.NewCardResponse(card)})
}

// Reopen reopens a closed Development ticket.
func (c *KanbanController) Reopen(w http.ResponseWriter, r *http.Request) {
	card, err := c.service.Reopen(r.PathValue("number"), auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.CardEnvelope{Card: dtos.NewCardResponse(card)})
}

// Actions returns the context for the quick-actions modal.
func (c *KanbanController) Actions(w http.ResponseWriter, r *http.Request) {
	actions, err := c.service.Actions(r.PathValue("number"), auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.NewQuickActionsResponse(actions))
}

// Priority changes the priority from the quick-actions modal.
func (c *KanbanController) Priority(w http.ResponseWriter, r *http.Request) {
	var input dtos.PriorityRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "kanban.request.invalid")
		return
	}
	card, warning, err := c.service.Priority(r.PathValue("number"), input.Priority, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.CardEnvelope{Card: dtos.NewCardResponse(card), Warning: warning})
}

// Tags replaces the ticket's tags from the quick-actions modal.
func (c *KanbanController) Tags(w http.ResponseWriter, r *http.Request) {
	var input dtos.TagsRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "kanban.request.invalid")
		return
	}
	card, err := c.service.Tags(r.PathValue("number"), input.Tags, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.CardEnvelope{Card: dtos.NewCardResponse(card)})
}

// AddObserver adds one eligible person to the selected thread's observers.
func (c *KanbanController) AddObserver(w http.ResponseWriter, r *http.Request) {
	var input dtos.ObserverRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "kanban.request.invalid")
		return
	}
	if err := c.service.AddObserver(r.PathValue("number"), input.AccountID, auth.MustFromContext(r.Context())); err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// RemoveObserver removes one person from the selected thread's observers.
func (c *KanbanController) RemoveObserver(w http.ResponseWriter, r *http.Request) {
	accountID, err := strconv.ParseInt(r.PathValue("accountId"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "kanban.request.invalid")
		return
	}
	if err := c.service.RemoveObserver(r.PathValue("number"), accountID, auth.MustFromContext(r.Context())); err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (c *KanbanController) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, services.ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "auth.forbidden")
	case errors.Is(err, services.ErrInvalidScope):
		httpx.WriteError(w, http.StatusBadRequest, "kanban.filter.type")
	case errors.Is(err, services.ErrInvalidPriority):
		httpx.WriteError(w, http.StatusBadRequest, "kanban.filter.priority")
	case errors.Is(err, services.ErrInvalidRequest):
		httpx.WriteError(w, http.StatusBadRequest, "kanban.request.invalid")
	case errors.Is(err, services.ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "tickets.notFound")
	case errors.Is(err, services.ErrTransition):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.transition.notAllowed")
	case errors.Is(err, services.ErrState):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.state.unknown")
	case errors.Is(err, services.ErrClosed):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.closed")
	case errors.Is(err, services.ErrClosingComment):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.cierre.sinComentario")
	case errors.Is(err, services.ErrComment):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.comment.required")
	case errors.Is(err, services.ErrReturnComment):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.devolution.commentRequired")
	case errors.Is(err, services.ErrResolution):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.resolution.unknown")
	case errors.Is(err, services.ErrAssignee):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.assignee.unknown")
	case errors.Is(err, services.ErrPriority):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.priority.unknown")
	case errors.Is(err, services.ErrTagRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.tag.required")
	case errors.Is(err, services.ErrTagTooLong):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.tag.tooLong")
	case errors.Is(err, services.ErrTagUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.etiqueta.desconocida")
	case errors.Is(err, services.ErrTagForbidden):
		httpx.WriteError(w, http.StatusForbidden, "tickets.tag.forbidden")
	case errors.Is(err, services.ErrTagCategory):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.tag.category")
	case errors.Is(err, services.ErrMentionNotAllowed):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.mention.notAllowed")
	case errors.Is(err, services.ErrObserverNotFound):
		httpx.WriteError(w, http.StatusNotFound, "tickets.observer.notFound")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "kanban.unavailable")
	}
}
