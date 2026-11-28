// Package dtos defines what goes in and out through the `mail` module API.
//
// They are their own types and not the repository ones: that way, changing a table column does not change what
// the frontend sees without saying it here (docs/arquitectura.md, section 5).
package dtos

import (
	"time"

	"catalina-support/backend/modules/mail/repositories"
	"catalina-support/backend/modules/mail/services"
)

// The field names are in English, like the columns and the frontend models.
const timeLayout = time.RFC3339

// MarkerResponse is a marker the template accepts.
type MarkerResponse struct {
	Name string `json:"name"`
	// Essential marks the ones that should not be missing (the link, the number). Missing is not an error: it is the
	// notice the editor shows (docs/modules/mail.md, section 4).
	Essential bool `json:"essential"`
}

// TemplateResponse is a template as the editor sees it: its text, whether it is edited, which
// markers it accepts and which ones it is missing.
type TemplateResponse struct {
	Key       string           `json:"key"`
	Language  string           `json:"language"`
	Subject   string           `json:"subject"`
	Body      string           `json:"body"`
	Edited    bool             `json:"edited"`
	UpdatedAt string           `json:"updatedAt"`
	Markers   []MarkerResponse `json:"markers"`
	// Missing are the essential markers that do not appear in today's text. It is calculated by the
	// backend: the rule lives in a single place (docs/modules/mail.md, section 8).
	Missing []string `json:"missing"`
}

// TemplatesResponse is the listing response.
type TemplatesResponse struct {
	Templates []TemplateResponse `json:"templates"`
}

// TemplateEnvelope is the save and restore response.
type TemplateEnvelope struct {
	Template TemplateResponse `json:"template"`
	// Missing also goes here, outside the template, so the save notice does not force
	// searching inside (docs/modules/mail.md, section 8).
	Missing []string `json:"missing"`
}

// UpdateTemplateRequest is what arrives on save. Only the text: the key and language come in the
// address and who edits comes from their session, not from the body.
type UpdateTemplateRequest struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// PreviewResponse is the email already rendered, with example data.
type PreviewResponse struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
	Text    string `json:"text"`
}

// TestResponse says to which email the test went out, which is always the requester's.
type TestResponse struct {
	SentTo string `json:"sentTo"`
}

// NewTemplateResponse builds what the editor sees from the saved template.
func NewTemplateResponse(template repositories.Template, missing []string) TemplateResponse {
	markers := make([]MarkerResponse, 0, 8)
	if declarados, ok := services.Markers(template.Key); ok {
		for _, marker := range declarados {
			markers = append(markers, MarkerResponse{Name: marker.Name, Essential: marker.Essential})
		}
	}

	// Never nil: `null` and `[]` render differently in the frontend, and an empty list is a list.
	if missing == nil {
		missing = []string{}
	}

	return TemplateResponse{
		Key:       template.Key,
		Language:  template.Language,
		Subject:   template.Subject,
		Body:      template.Body,
		Edited:    template.Edited(),
		UpdatedAt: template.UpdatedAt.UTC().Format(timeLayout),
		Markers:   markers,
		Missing:   missing,
	}
}
