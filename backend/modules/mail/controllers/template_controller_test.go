package controllers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"catalina-support/backend/modules/mail/repositories"
	"catalina-support/backend/modules/mail/services"
	"catalina-support/backend/shared/auth"
)

// Translating an error into a key is the contract with the frontend: if a key comes out wrong, the screen
// shows a key instead of a message (docs/modules/mail.md, section 8).
func TestKeyOf(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		expected string
	}{
		{"plantilla que no está", repositories.ErrTemplateNotFound, "mail.template.notFound"},
		{"clave inventada", fmt.Errorf("mail.template.unknownKey: ticket.inventado"), "mail.template.unknownKey"},
		{"idioma inventado", fmt.Errorf("mail.language.unknown: fr"), "mail.language.unknown"},
		{"asunto vacío", fmt.Errorf("mail.subject.required"), "mail.subject.required"},
		{"cuerpo vacío", fmt.Errorf("mail.body.required"), "mail.body.required"},
		{"sin destinatarios", fmt.Errorf("mail.to.empty"), "mail.to.empty"},
		{"marcador inventado", services.ErrUnknownMarker{Key: "ticket.created", Marker: "inventado"}, "mail.marker.unknown"},
		{"falta un marcador", services.ErrMissingMarker{Key: "ticket.created", Marker: "number"}, "mail.marker.missing"},
		{"SMTP sin configurar", services.ErrNotConfigured, "mail.smtp.notConfigured"},
		{"SMTP que no responde", fmt.Errorf("mail.smtp.connect: %w", errors.New("dial tcp 127.0.0.1:587: connection refused")), "mail.smtp.connect"},
		{"fallo de base de datos", errors.New("ERROR: relation \"mail_templates\" does not exist"), "ERROR"},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			if obtenido := keyOf(caso.err); obtenido != caso.expected {
				t.Fatalf("keyOf() = %q y se esperaba %q", obtenido, caso.expected)
			}
		})
	}
}

// The SMTP technical detail cannot leave in the response: the key can, the server response
// cannot (docs/modules/mail.md, section 8).
func TestTheSMTPDetailIsNotLeakedInTheResponse(t *testing.T) {
	detail := "dial tcp 10.0.0.5:587: connection refused"
	err := fmt.Errorf("mail.smtp.connect: %s", detail)

	controlador := &TemplateController{}
	response := httptest.NewRecorder()
	peticion := httptest.NewRequest(http.MethodGet, "/api/mail/templates", nil)

	controlador.fail(response, peticion, err)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("el código es %d y se esperaba 503", response.Code)
	}

	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("la respuesta no es JSON: %v", err)
	}

	if body["error"] != "mail.smtp.connect" {
		t.Fatalf("la clave es %q y se esperaba \"mail.smtp.connect\"", body["error"])
	}
	if body["error"] == detail {
		t.Fatal("el detalle del servidor de correo no debe salir en la respuesta")
	}
}

// The marker that failed leaves in the response, so the editor can name it instead of a notice
// that only says something is missing (docs/modules/mail.md, section 8).
func TestTheMarkerThatFailedTravelsInTheResponse(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		marker string
	}{
		{"falta el valor", services.ErrMissingMarker{Key: "ticket.created", Marker: "number"}, "number"},
		{"no se admite", services.ErrUnknownMarker{Key: "ticket.created", Marker: "inventado"}, "inventado"},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			controlador := &TemplateController{}
			response := httptest.NewRecorder()
			peticion := httptest.NewRequest(http.MethodPost, "/api/mail/templates/ticket.created/es/preview", nil)

			controlador.fail(response, peticion, caso.err)

			var body map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("la respuesta no es JSON: %v", err)
			}
			if body["marker"] != caso.marker {
				t.Fatalf("el marcador es %q y se esperaba %q", body["marker"], caso.marker)
			}
			if body["error"] == "" {
				t.Fatal("la respuesta debe llevar también la clave")
			}
		})
	}
}

// The status codes of each key, one by one.
func TestCodesOfTheKeys(t *testing.T) {
	cases := map[string]int{
		"mail.template.notFound":   http.StatusNotFound,
		"mail.template.unknownKey": http.StatusNotFound,
		"mail.language.unknown":    http.StatusNotFound,
		"mail.subject.required":    http.StatusUnprocessableEntity,
		"mail.body.required":       http.StatusUnprocessableEntity,
		"mail.marker.unknown":      http.StatusUnprocessableEntity,
		"mail.marker.missing":      http.StatusUnprocessableEntity,
		"mail.to.empty":            http.StatusUnprocessableEntity,
		"mail.to.invalid":          http.StatusUnprocessableEntity,
		"mail.from.invalid":        http.StatusUnprocessableEntity,
		"mail.test.noEmail":        http.StatusUnprocessableEntity,
		"mail.smtp.notConfigured":  http.StatusServiceUnavailable,
	}

	for key, expected := range cases {
		if code, ok := statuses[key]; !ok {
			t.Fatalf("%s no tiene código asignado", key)
		} else if code != expected {
			t.Fatalf("%s es %d y se esperaba %d", key, code, expected)
		}
	}

	// The key the controller adds also has to be in the map, or it would answer 500.
	if _, ok := statuses[KeyTestNoEmail]; !ok {
		t.Fatalf("%s no está en el mapa de códigos", KeyTestNoEmail)
	}
}

// An unexpected failure tells nothing about the inside: to the log and 500.
func TestAnUnexpectedFailureReturnsInternalError(t *testing.T) {
	controlador := &TemplateController{}
	response := httptest.NewRecorder()
	peticion := httptest.NewRequest(http.MethodGet, "/api/mail/templates", nil)

	controlador.fail(response, peticion, errors.New("ERROR: relation does not exist"))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("el código es %d y se esperaba 500", response.Code)
	}

	var body map[string]string
	_ = json.Unmarshal(response.Body.Bytes(), &body)
	if body["error"] != KeyInternal {
		t.Fatalf("la clave es %q y se esperaba %q", body["error"], KeyInternal)
	}
}

// The test cannot go out to an account without email, and the factory account is the only one like that.
func TestWithoutEmailReturns422(t *testing.T) {
	// The service is built without a repository or sender on purpose: this route has to
	// respond **before** touching either of them.
	controlador := NewTemplateController(services.NewService(nil, nil, ""))

	peticion := httptest.NewRequest(http.MethodPost, "/api/mail/templates/ticket.created/es/test", nil)
	peticion.SetPathValue("key", "ticket.created")
	peticion.SetPathValue("language", "es")

	fabrica := auth.Identity{Factory: true, Subject: auth.FactorySubject, Role: auth.RoleAdministrator}
	peticion = peticion.WithContext(auth.WithIdentity(peticion.Context(), fabrica))

	response := httptest.NewRecorder()
	controlador.Test(response, peticion)

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("el código es %d y se esperaba 422", response.Code)
	}

	var body map[string]string
	_ = json.Unmarshal(response.Body.Bytes(), &body)
	if body["error"] != KeyTestNoEmail {
		t.Fatalf("la clave es %q y se esperaba %q", body["error"], KeyTestNoEmail)
	}
}

// Who edits comes from the session: the factory account leaves no identifier, because it is not in the
// accounts table.
func TestEditorID(t *testing.T) {
	peticionWith := func(identidad auth.Identity) *http.Request {
		peticion := httptest.NewRequest(http.MethodPut, "/api/mail/templates/ticket.created/es", nil)
		return peticion.WithContext(auth.WithIdentity(peticion.Context(), identidad))
	}

	if obtenido := editorID(peticionWith(auth.Identity{ID: 7, Role: auth.RoleAdministrator})); obtenido == nil || *obtenido != 7 {
		t.Fatalf("una cuenta normal debe dejar su identificador; llegó %v", obtenido)
	}

	if obtenido := editorID(peticionWith(auth.Identity{Factory: true, Role: auth.RoleAdministrator})); obtenido != nil {
		t.Fatalf("la cuenta de fábrica no debe dejar identificador; llegó %v", *obtenido)
	}
}
