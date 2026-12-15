package controllers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"catalina-support/backend/modules/tickets/dtos"
	"catalina-support/backend/modules/tickets/services"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/httpx"
)

// Stories lists the stories of a Development ticket.
func (c *TicketController) Stories(w http.ResponseWriter, r *http.Request) {
	list, err := c.service.Stories(r.PathValue("number"), auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.NewStoriesResponse(list))
}

// CreateStory adds a story.
func (c *TicketController) CreateStory(w http.ResponseWriter, r *http.Request) {
	var input dtos.StoryRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	story, err := c.service.CreateStory(r.PathValue("number"), storyInputOf(input), auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, dtos.StoryEnvelope{Story: dtos.NewStoryResponse(story)})
}

// EditStory changes a story's content.
func (c *TicketController) EditStory(w http.ResponseWriter, r *http.Request) {
	id, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}

	var input dtos.StoryRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	story, err := c.service.EditStory(r.PathValue("number"), id, storyInputOf(input), auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.StoryEnvelope{Story: dtos.NewStoryResponse(story)})
}

// DeleteStory removes a story that never had signatures.
func (c *TicketController) DeleteStory(w http.ResponseWriter, r *http.Request) {
	id, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}

	if err := c.service.DeleteStory(r.PathValue("number"), id, auth.MustFromContext(r.Context())); err != nil {
		c.fail(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// StoryDone marks or unmarks a story as done.
func (c *TicketController) StoryDone(w http.ResponseWriter, r *http.Request) {
	id, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}

	var input dtos.StoryDoneRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	story, err := c.service.SetStoryDone(r.PathValue("number"), id, input.Done, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.StoryEnvelope{Story: dtos.NewStoryResponse(story)})
}

// StoryPDFPreview generates the unsigned PDF for the current story content.
func (c *TicketController) StoryPDFPreview(w http.ResponseWriter, r *http.Request) {
	id, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}

	file, err := c.service.StoryPDF(r.PathValue("number"), id, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	filename := fmt.Sprintf("historia-%d.pdf", id)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", nameSeguro(filename)))
	_, _ = w.Write(file)
}

// SignStory signs the story PDF with a PKCS#12 certificate and its password.
func (c *TicketController) SignStory(w http.ResponseWriter, r *http.Request) {
	id, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}

	// The whole multipart body stays in memory: the certificate is credential material and the
	// service refuses files above MaxStoryCertificateBytes. RemoveAll is kept as a last safety net.
	const maxCertificateBody = services.MaxStoryCertificateBytes + 1<<20
	r.Body = http.MaxBytesReader(w, r.Body, maxCertificateBody)
	if err := r.ParseMultipartForm(maxCertificateBody); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, "tickets.story.signature.tooBig")
			return
		}
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.story.signature.invalid")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.story.signature.invalid")
		return
	}
	defer file.Close()

	story, err := c.service.SignStory(
		r.PathValue("number"),
		id,
		file,
		header.Filename,
		r.FormValue("password"),
		auth.MustFromContext(r.Context()),
	)
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.StoryEnvelope{Story: dtos.NewStoryResponse(story)})
}

// RevokeStorySignatures revokes all current signatures with one administrator comment.
func (c *TicketController) RevokeStorySignatures(w http.ResponseWriter, r *http.Request) {
	id, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}

	var input dtos.StoryRevokeRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	story, err := c.service.RevokeStorySignatures(r.PathValue("number"), id, input.Comment, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.StoryEnvelope{Story: dtos.NewStoryResponse(story)})
}

// StorySignatureFile serves the cumulative signed PDF of one signature.
func (c *TicketController) StorySignatureFile(w http.ResponseWriter, r *http.Request) {
	id, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}
	signatureID, ok := idOfThePath(w, r, "signatureId")
	if !ok {
		return
	}

	file, err := c.service.StorySignatureFile(r.PathValue("number"), id, signatureID, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	filename := fmt.Sprintf("historia-%d-firma-%d.pdf", id, signatureID)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", nameSeguro(filename)))
	_, _ = w.Write(file)
}

func storyInputOf(input dtos.StoryRequest) services.StoryInput {
	return services.StoryInput{
		Title:              input.Title,
		Role:               input.Role,
		Want:               input.Want,
		Reason:             input.Reason,
		AcceptanceCriteria: input.AcceptanceCriteria,
	}
}
