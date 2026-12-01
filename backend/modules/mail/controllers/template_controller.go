// Package controllers is the HTTP layer of the mail module: it reads the request, calls the service and
// responds. It decides neither rules nor permissions: permissions are set by the middleware on the route and the
// rules live in the service (docs/modules/mail.md, section 7).
package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/juanky-estevez/go-logs"

	"catalina-support/backend/modules/mail/dtos"
	"catalina-support/backend/modules/mail/repositories"
	"catalina-support/backend/modules/mail/services"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/httpx"
)

// The keys this module can add to the ones the service already returns.
const (
	KeyTestNoEmail = "mail.test.noEmail"
	KeyInternal    = "error interno"
)

// TemplateController handles the four template editor endpoints.
type TemplateController struct {
	service    *services.Service
	translator services.Translator
}

func (c *TemplateController) SetTranslator(translator services.Translator) { c.translator = translator }

// LanguageDrafts generates the eleven reviewable translations without saving any of them.
func (c *TemplateController) LanguageDrafts(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Language              string `json:"language"`
		ConfirmCommercialCost bool   `json:"confirmCommercialCost"`
		Manual                bool   `json:"manual"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	// Cost confirmation is required only for the provider mode; the settings workflow supplies that
	// fact before exposing this action. The boolean is still explicit in the request for auditability.
	var drafts []services.LanguageDraft
	var err error
	if input.Manual {
		drafts, err = c.service.ManualLanguageDrafts(input.Language)
	} else {
		drafts, err = c.service.LanguageDrafts(input.Language, c.translator, input.ConfirmCommercialCost)
	}
	if err != nil {
		if strings.Contains(err.Error(), "mail.translation.costConfirmationRequired") {
			httpx.WriteJSON(w, http.StatusConflict, map[string]any{"error": "mail.translation.costConfirmationRequired", "requests": 22, "estimatedInputTokens": 12000, "estimatedOutputTokens": 8000})
			return
		}
		c.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"drafts": drafts})
}

func (c *TemplateController) ApplyLanguage(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Language  string                    `json:"language"`
		Templates []services.LanguageChoice `json:"templates"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	if err := c.service.ApplyLanguage(input.Language, input.Templates, editorID(r)); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// NewTemplateController builds the controller.
func NewTemplateController(service *services.Service) *TemplateController {
	return &TemplateController{service: service}
}

// List returns the twenty templates with everything the editor needs to render.
func (c *TemplateController) List(w http.ResponseWriter, r *http.Request) {
	templates, err := c.service.Templates()
	if err != nil {
		c.fail(w, r, err)
		return
	}

	// The list is built empty and not null: `{"templates":[]}` renders differently from `{"templates":null}`.
	response := dtos.TemplatesResponse{Templates: make([]dtos.TemplateResponse, 0, len(templates))}
	for _, template := range templates {
		response.Templates = append(response.Templates, c.toResponse(template))
	}

	httpx.WriteJSON(w, http.StatusOK, response)
}

// Update saves a template's text and returns the notice of missing markers.
func (c *TemplateController) Update(w http.ResponseWriter, r *http.Request) {
	key, language := r.PathValue("key"), r.PathValue("language")

	var input dtos.UpdateTemplateRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "error interno")
		return
	}

	// Who edits comes from their session, not from the body: the factory account is not in the accounts
	// table, so its edit is saved without an identifier (docs/modules/mail.md, section 3).
	updatedByID := editorID(r)

	if err := c.service.Update(key, language, input.Subject, input.Body, updatedByID); err != nil {
		c.fail(w, r, err)
		return
	}

	template, err := c.service.Template(key, language)
	if err != nil {
		c.fail(w, r, err)
		return
	}

	c.writeTemplate(w, http.StatusOK, template)
}

// Reset returns a template to its factory text.
func (c *TemplateController) Reset(w http.ResponseWriter, r *http.Request) {
	key, language := r.PathValue("key"), r.PathValue("language")

	if err := c.service.Reset(key, language); err != nil {
		c.fail(w, r, err)
		return
	}

	// It is reread to return the factory text already in place, not what was there before.
	template, err := c.service.Template(key, language)
	if err != nil {
		c.fail(w, r, err)
		return
	}

	c.writeTemplate(w, http.StatusOK, template)
}

// Preview returns the email already rendered, with example data.
//
// It is what the editor paints before saving: **the same as what would go out**, because it is rendered by the same
// engine as the send (docs/modules/mail.md, decision 17).
func (c *TemplateController) Preview(w http.ResponseWriter, r *http.Request) {
	// The body is optional: without it, what is saved is previewed.
	var input dtos.UpdateTemplateRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&input)
	}

	view, err := c.service.Preview(r.PathValue("key"), r.PathValue("language"), input.Subject, input.Body)
	if err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.PreviewResponse{
		Subject: view.Subject,
		Body:    view.Body,
		Text:    view.Text,
	})
}

// Test sends a test of the template **to the email of whoever requests it**.
//
// Never to an address that comes in the request: if the destination could be chosen, the endpoint
// would serve to send emails with the institution's template to anyone
// (docs/modules/mail.md, section 7).
func (c *TemplateController) Test(w http.ResponseWriter, r *http.Request) {
	key, language := r.PathValue("key"), r.PathValue("language")
	identity := auth.MustFromContext(r.Context())

	if strings.TrimSpace(identity.Email) == "" {
		// The factory account `admin` is the only one without email: there is nowhere to send the test.
		httpx.WriteError(w, http.StatusUnprocessableEntity, KeyTestNoEmail)
		return
	}

	if err := c.service.SendTest(key, language, identity.Email); err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.TestResponse{SentTo: identity.Email})
}

// writeTemplate responds with the template and, separately, with the essential markers it
// is missing: it is the editor notice, which warns without preventing a save (docs/modules/mail.md, section 4).
func (c *TemplateController) writeTemplate(w http.ResponseWriter, status int, template repositories.Template) {
	response := c.toResponse(template)

	httpx.WriteJSON(w, status, dtos.TemplateEnvelope{
		Template: response,
		Missing:  response.Missing,
	})
}

func (c *TemplateController) toResponse(template repositories.Template) dtos.TemplateResponse {
	missing := c.service.MissingEssential(template.Key, template.Subject, template.Body)
	return dtos.NewTemplateResponse(template, missing)
}

// editorID is the identifier of whoever edits, or nil if it is the factory account.
func editorID(r *http.Request) *int64 {
	identity := auth.MustFromContext(r.Context())
	if identity.Factory || identity.ID == 0 {
		return nil
	}
	return &identity.ID
}

// fail translates the service error into the key and status code it belongs to.
//
// The contract is that service errors carry their key in front: `mail.subject.required` or
// `mail.smtp.connect: dial tcp …`. What comes after the colon is detail for the log and does not
// leave in the response (docs/modules/mail.md, section 8).
func (c *TemplateController) fail(w http.ResponseWriter, r *http.Request, err error) {
	key := keyOf(err)

	if code, ok := statuses[key]; ok {
		// The marker that failed travels with the key, so the editor can say which one it is
		// instead of a notice that only says something is missing.
		body := map[string]string{"error": key}
		var missing services.ErrMissingMarker
		var unknown services.ErrUnknownMarker
		if errors.As(err, &missing) {
			body["marker"] = missing.Marker
		} else if errors.As(err, &unknown) {
			body["marker"] = unknown.Marker
		}
		httpx.WriteJSON(w, code, body)
		return
	}

	// Everything that starts with `mail.smtp.` is the mail server, and it is always a 503: it is not something
	// whoever edits can fix by writing better.
	if strings.HasPrefix(key, "mail.smtp.") {
		logs.LogError("fallo al mandar correo: " + err.Error())
		httpx.WriteError(w, http.StatusServiceUnavailable, key)
		return
	}

	// What carries no key is a failure of ours —the database, for example—: to the log and 500.
	logs.LogError("error inesperado en mail: " + err.Error())
	httpx.WriteError(w, http.StatusInternalServerError, KeyInternal)
}

// statuses is the status code of each known key (docs/modules/mail.md, section 8).
var statuses = map[string]int{
	// Does not exist: the email key, the language or the row.
	"mail.template.notFound":   http.StatusNotFound,
	"mail.template.unknownKey": http.StatusNotFound,
	"mail.language.unknown":    http.StatusNotFound,

	// Exists, but what arrives is not valid.
	"mail.subject.required":             http.StatusUnprocessableEntity,
	"mail.body.required":                http.StatusUnprocessableEntity,
	"mail.marker.unknown":               http.StatusUnprocessableEntity,
	"mail.marker.missing":               http.StatusUnprocessableEntity,
	"mail.translation.incomplete":       http.StatusUnprocessableEntity,
	"mail.translation.protectedChanged": http.StatusUnprocessableEntity,
	"ai.invalid":                        http.StatusUnprocessableEntity,
	"ai.unavailable":                    http.StatusServiceUnavailable,
	"mail.test.noEmail":                 http.StatusUnprocessableEntity,
	"mail.to.empty":                     http.StatusUnprocessableEntity,
	"mail.to.invalid":                   http.StatusUnprocessableEntity,
	"mail.from.invalid":                 http.StatusUnprocessableEntity,

	// Mail server configuration.
	"mail.smtp.notConfigured": http.StatusServiceUnavailable,
}

// keyOf extracts the key from a service error: what comes before the colon.
//
// It relies on the error types for the two cases that matter and, for the rest, on the shape of the
// key, which is the same one the module already uses in all its errors.
func keyOf(err error) string {
	var unknown services.ErrUnknownMarker
	if errors.As(err, &unknown) {
		return "mail.marker.unknown"
	}

	var missing services.ErrMissingMarker
	if errors.As(err, &missing) {
		return "mail.marker.missing"
	}

	if errors.Is(err, repositories.ErrTemplateNotFound) {
		return "mail.template.notFound"
	}

	if errors.Is(err, services.ErrNotConfigured) {
		return "mail.smtp.notConfigured"
	}

	text := err.Error()
	if i := strings.Index(text, ":"); i > 0 {
		return strings.TrimSpace(text[:i])
	}
	return strings.TrimSpace(text)
}
