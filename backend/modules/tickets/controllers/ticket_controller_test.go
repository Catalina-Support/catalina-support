package controllers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"catalina-support/backend/modules/tickets/dtos"
	"catalina-support/backend/modules/tickets/services"
)

// TestFailureOfCloseWithoutComment: closing without saying why must return **422 with
// `tickets.cierre.sinComentario`**, which is the key the frontend already translates (decision 81). It is the
// contract with the screen, and that is why the translation is tested, not the service.
func TestFailureOfCloseWithoutComment(t *testing.T) {
	controlador := &TicketController{}
	response := httptest.NewRecorder()

	controlador.fail(response, services.ErrCierreWithoutComment)

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("el código es %d y se esperaba 422", response.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("la respuesta no es JSON: %v", err)
	}
	if body["error"] != "tickets.cierre.sinComentario" {
		t.Fatalf("la clave es %q y se esperaba \"tickets.cierre.sinComentario\"", body["error"])
	}
}

// TestRequestedState: the state arrives in `state` —the name the screen sends— and also in
// `to`, which is what the document's endpoint table sets (docs/modules/tickets.md, section 5).
// If both arrive, `state` wins.
func TestRequestedState(t *testing.T) {
	cases := []struct {
		name     string
		input    dtos.StateRequest
		expected string
	}{
		{"state solo", dtos.StateRequest{State: "resolved"}, "resolved"},
		{"to solo", dtos.StateRequest{To: "closed"}, "closed"},
		{"state con espacios", dtos.StateRequest{State: " waiting "}, "waiting"},
		{"los dos", dtos.StateRequest{State: "resolved", To: "closed"}, "resolved"},
		{"ninguno", dtos.StateRequest{Comment: "sólo comentario"}, ""},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			if obtenido := stateSolicitado(caso.input); obtenido != caso.expected {
				t.Fatalf("estadoSolicitado() = %q y se esperaba %q", obtenido, caso.expected)
			}
		})
	}
}

// TestIsPATCHOfOnlyTags: the `PATCH` that brings **only** the tags goes to the path Development
// can use from the internal ticket (decision 85); as soon as it brings subject, description, or category —or
// tags together with anything else— it returns to the usual path, which belongs to the requester and Support.
func TestIsPATCHOfOnlyTags(t *testing.T) {
	text := func(value string) *string { return &value }
	category := func(value int64) *int64 { return &value }
	subcategory := func(value int64) *int64 { return &value }
	list := func(value ...string) *[]string { return &value }

	cases := []struct {
		name     string
		input    dtos.UpdateTicketRequest
		expected bool
	}{
		{"sólo etiquetas", dtos.UpdateTicketRequest{Tags: list("red-wifi", "vpn")}, true},
		{"etiquetas vacías", dtos.UpdateTicketRequest{Tags: list()}, true},
		{"también el asunto", dtos.UpdateTicketRequest{Subject: text("otro"), Tags: list("vpn")}, false},
		{"también la descripción", dtos.UpdateTicketRequest{Description: text("<p>x</p>"), Tags: list("vpn")}, false},
		{"también la categoría", dtos.UpdateTicketRequest{CategoryID: category(2), Tags: list("vpn")}, false},
		{"también la subcategoría", dtos.UpdateTicketRequest{SubcategoryID: subcategory(3), Tags: list("vpn")}, false},
		{"sin etiquetas", dtos.UpdateTicketRequest{Subject: text("otro")}, false},
		{"cuerpo vacío", dtos.UpdateTicketRequest{}, false},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			if obtenido := isPATCHOfOnlyTags(caso.input); obtenido != caso.expected {
				t.Fatalf("esPATCHDeSoloEtiquetas() = %v y se esperaba %v", obtenido, caso.expected)
			}
		})
	}
}

// TestFailureOfSubcategories: each subcategory rule has its key and its code, which is the
// contract with the screen.
func TestFailureOfSubcategories(t *testing.T) {
	cases := []struct {
		name string
		err  error
		code int
		key  string
	}{
		{"obligatoria", services.ErrSubcategoryRequired, http.StatusUnprocessableEntity, "tickets.subcategory.required"},
		{"no existe", services.ErrSubcategoryNotFound, http.StatusNotFound, "tickets.subcategory.notFound"},
		{"retirada", services.ErrSubcategoryInactive, http.StatusUnprocessableEntity, "tickets.subcategory.inactive"},
		{"de otra categoría", services.ErrSubcategoryMismatch, http.StatusUnprocessableEntity, "tickets.subcategory.mismatch"},
		{"no disponible", services.ErrSubcategoryNotAvailable, http.StatusUnprocessableEntity, "tickets.subcategory.notAvailable"},
		{"sin nombre", services.ErrSubcategoryNameRequired, http.StatusUnprocessableEntity, "tickets.subcategory.name.required"},
		{"repetida", services.ErrSubcategoryDuplicate, http.StatusConflict, "tickets.subcategory.duplicate"},
		{"sin permiso", services.ErrSubcategoryForbidden, http.StatusForbidden, "tickets.subcategory.forbidden"},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			controlador := &TicketController{}
			response := httptest.NewRecorder()

			controlador.fail(response, caso.err)

			if response.Code != caso.code {
				t.Fatalf("el código es %d y se esperaba %d", response.Code, caso.code)
			}

			var body map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("la respuesta no es JSON: %v", err)
			}
			if body["error"] != caso.key {
				t.Fatalf("la clave es %q y se esperaba %q", body["error"], caso.key)
			}
		})
	}
}

// TestFailureOfStoryErrors: the story keys are part of the contract with the ticket screen.
func TestFailureOfStoryErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		code int
		key  string
	}{
		{"unavailable", services.ErrStoryUnavailable, http.StatusNotFound, "tickets.story.unavailable"},
		{"title required", services.ErrStoryTitleRequired, http.StatusUnprocessableEntity, "tickets.story.titleRequired"},
		{"locked", services.ErrStoryLocked, http.StatusUnprocessableEntity, "tickets.story.locked"},
		{"signature invalid", services.ErrStorySignatureInvalid, http.StatusUnprocessableEntity, "tickets.story.signature.invalid"},
		{"signature password", services.ErrStorySignaturePassword, http.StatusUnprocessableEntity, "tickets.story.signature.password"},
		{"signature expired", services.ErrStorySignatureExpired, http.StatusUnprocessableEntity, "tickets.story.signature.expired"},
		{"signature unsupported", services.ErrStorySignatureUnsupported, http.StatusUnprocessableEntity, "tickets.story.signature.unsupported"},
		{"signature too big", services.ErrStorySignatureTooBig, http.StatusRequestEntityTooLarge, "tickets.story.signature.tooBig"},
		{"signature already", services.ErrStorySignatureAlready, http.StatusUnprocessableEntity, "tickets.story.signature.alreadySigned"},
		{"signature none", services.ErrStorySignatureNone, http.StatusUnprocessableEntity, "tickets.story.signature.none"},
		{"revocation comment", services.ErrStoryRevocationComment, http.StatusUnprocessableEntity, "tickets.story.revocation.commentRequired"},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			controller := &TicketController{}
			response := httptest.NewRecorder()
			controller.fail(response, test.err)
			if response.Code != test.code {
				t.Fatalf("code = %d, want %d", response.Code, test.code)
			}
			var body map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("response is not JSON: %v", err)
			}
			if body["error"] != test.key {
				t.Fatalf("key = %q, want %q", body["error"], test.key)
			}
		})
	}
}
