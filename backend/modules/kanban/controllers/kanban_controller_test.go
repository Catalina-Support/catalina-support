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
