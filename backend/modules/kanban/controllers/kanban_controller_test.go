package controllers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"catalina-support/backend/modules/kanban/services"
	"catalina-support/backend/shared/auth"
)

type sourceStub struct{}

func (sourceStub) List(services.ListFilters, auth.Identity) (services.Page, error) {
	return services.Page{}, nil
}
func (sourceStub) Closed(services.ListFilters, auth.Identity) (services.Page, error) {
	return services.Page{}, nil
}
func (sourceStub) Assignees(auth.Identity) ([]services.Person, error) { return nil, nil }
func (sourceStub) Move(string, services.MoveInput, auth.Identity) (services.Card, error) {
	return services.Card{}, nil
}
func (sourceStub) Reopen(string, auth.Identity) (services.Card, error) {
	return services.Card{}, nil
}
func (sourceStub) Assign(string, int64, auth.Identity) (services.Card, error) {
	return services.Card{}, nil
}
func (sourceStub) Actions(string, auth.Identity) (services.QuickActions, error) {
	return services.QuickActions{}, nil
}
func (sourceStub) Priority(string, string, auth.Identity) (services.Card, string, error) {
	return services.Card{}, "", nil
}
func (sourceStub) Tags(string, []string, auth.Identity) (services.Card, error) {
	return services.Card{}, nil
}
func (sourceStub) AddObserver(string, int64, auth.Identity) error    { return nil }
func (sourceStub) RemoveObserver(string, int64, auth.Identity) error { return nil }

func requestWith(method, target, body string, actor auth.Identity) *http.Request {
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, target, reader)
	request.SetPathValue("number", "DEV-1")
	return request.WithContext(auth.WithIdentity(request.Context(), actor))
}

func TestBoardRejectsSupportWithoutAdmin(t *testing.T) {
	controller := NewKanbanController(services.NewService(sourceStub{}))
	recorder := httptest.NewRecorder()
	controller.Board(recorder, requestWith(http.MethodGet, "/api/kanban/board", "", auth.Identity{Role: auth.RoleSupport}))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "auth.forbidden") {
		t.Fatalf("body = %s", recorder.Body.String())
	}
}

func TestBoardRejectsUnknownFilter(t *testing.T) {
	controller := NewKanbanController(services.NewService(sourceStub{}))
	recorder := httptest.NewRecorder()
	controller.Board(recorder, requestWith(http.MethodGet, "/api/kanban/board?type=all", "", auth.Identity{Role: auth.RoleDevelopment}))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "kanban.filter.type") {
		t.Fatalf("body = %s", recorder.Body.String())
	}
}

func TestMoveRejectsInvalidBodyAndClosingWithoutComment(t *testing.T) {
	controller := NewKanbanController(services.NewService(sourceStub{}))
	actor := auth.Identity{Role: auth.RoleDevelopment}

	recorder := httptest.NewRecorder()
	controller.Move(recorder, requestWith(http.MethodPost, "/api/kanban/DEV-1/move", "{", actor))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("invalid body status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	controller.Move(recorder, requestWith(http.MethodPost, "/api/kanban/DEV-1/move", `{"to":"closed"}`, actor))
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("close status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "tickets.cierre.sinComentario") {
		t.Fatalf("body = %s", recorder.Body.String())
	}
}

func TestAssignRejectsMissingAssignee(t *testing.T) {
	controller := NewKanbanController(services.NewService(sourceStub{}))
	recorder := httptest.NewRecorder()
	controller.Assign(recorder, requestWith(http.MethodPost, "/api/kanban/DEV-1/assign", `{"assigneeId":0}`, auth.Identity{Role: auth.RoleDevelopment}))
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "tickets.assignee.unknown") {
		t.Fatalf("body = %s", recorder.Body.String())
	}
}

func TestQuickActionBodiesRejectMalformedJSON(t *testing.T) {
	controller := NewKanbanController(services.NewService(sourceStub{}))
	actor := auth.Identity{Role: auth.RoleDevelopment}

	for name, target := range map[string]struct {
		method string
		call   func(http.ResponseWriter, *http.Request)
	}{
		"priority": {http.MethodPatch, controller.Priority},
		"tags":     {http.MethodPatch, controller.Tags},
		"observer": {http.MethodPost, controller.AddObserver},
	} {
		t.Run(name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			target.call(recorder, requestWith(target.method, "/api/kanban/DEV-1/actions", "{", actor))
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestRemoveObserverRejectsInvalidAccountID(t *testing.T) {
	controller := NewKanbanController(services.NewService(sourceStub{}))
	recorder := httptest.NewRecorder()
	request := requestWith(http.MethodDelete, "/api/kanban/DEV-1/observers/not-an-id", "", auth.Identity{Role: auth.RoleDevelopment})
	request.SetPathValue("accountId", "not-an-id")
	controller.RemoveObserver(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}
