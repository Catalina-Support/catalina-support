// Package controllers is the tickets module's HTTP layer. Coarse permissions are set by the middleware
// on the route, and fine-grained ones —those that depend on whose each ticket is— are checked by the service, which
// is who sees the ticket and who requests it (docs/modules/tickets.md, section 5).
package controllers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/juanky-estevez/go-logs"

	"catalina-support/backend/modules/tickets/dtos"
	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/modules/tickets/services"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/httpx"
)

// KeyInternal is what is returned when the failure is ours.
const KeyInternal = "error interno"

// TicketController serves the ticket endpoints.
type TicketController struct {
	service *services.Service
}

// NewTicketController builds the controller.
func NewTicketController(service *services.Service) *TicketController {
	return &TicketController{service: service}
}

// List returns the ticket list —the inbox or one of the two whole lists—, with its filters and
// its pagination.
func filtersFromRequest(r *http.Request) repositories.Filters {
	consulta := r.URL.Query()

	filters := repositories.Filters{
		Type:  strings.TrimSpace(consulta.Get("type")),
		State: strings.TrimSpace(consulta.Get("state")),
		Query: consulta.Get("q"),
		// `view` is the “My tickets” chip: `assigned`, `watching`, or empty (everything of mine). It only
		// qualifies “mine”, so it also requests it on its own (docs/modules/tickets.md, decision 62).
		View: strings.TrimSpace(consulta.Get("view")),
		// `category` is the category identifier and `tag` a tag: the two filter chips
		// (decision 68). The tag is normalized in the service, which is the one that knows the rule.
		Tag:            strings.TrimSpace(consulta.Get("tag")),
		Priorities:     consulta["priority"],
		Order:          strings.TrimSpace(consulta.Get("order")),
		Unassigned:     consulta.Get("unassigned") == "1",
		HasAttachments: consulta.Get("hasAttachments") == "1",
		SLAAttention:   strings.TrimSpace(consulta.Get("sla")),
	}

	// `category` is filtered by identifier, which is what the chip sends. A value that is not a
	// number does not filter: there is no category to look for, and the list remains the usual one.
	if value := strings.TrimSpace(consulta.Get("category")); value != "" {
		if id, err := strconv.ParseInt(value, 10, 64); err == nil {
			filters.CategoryID = &id
		}
	}

	// `subcategory` is the subcategory identifier, the second chip of the classification.
	if value := strings.TrimSpace(consulta.Get("subcategory")); value != "" {
		if id, err := strconv.ParseInt(value, 10, 64); err == nil {
			filters.SubcategoryID = &id
		}
	}

	page, _ := strconv.Atoi(consulta.Get("page"))
	byPage, _ := strconv.Atoi(consulta.Get("perPage"))
	filters.Page = page
	filters.PerPage = byPage

	// `mine=1` is **“mine”**: what is assigned to whoever is looking or where they currently appear as an observer
	// (docs/modules/tickets.md, section 29); `view` requests it on its own because it qualifies it.
	if consulta.Get("mine") == "1" || filters.View != "" {
		yo := auth.MustFromContext(r.Context()).ID
		filters.Mine = &yo
	}

	return filters
}

func (c *TicketController) Count(w http.ResponseWriter, r *http.Request) {
	total, err := c.service.Count(filtersFromRequest(r), auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]int64{"total": total})
}

func (c *TicketController) List(w http.ResponseWriter, r *http.Request) {
	filters := filtersFromRequest(r)

	result, err := c.service.List(filters, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.NewTicketsResponse(result))
}

// ImproveWriting improves a draft without saving it. The service validates role, ticket, and editor before
// delivering the minimum context to the engine.
func (c *TicketController) ImproveWriting(w http.ResponseWriter, r *http.Request) {
	// This is the only synchronous operation that waits for the engine. Its client allows 240 seconds; the
	// margin allows returning even the timeout error without widening the rest of the server.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(270 * time.Second))
	var input dtos.ImproveWritingRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	proposal, err := c.service.ImproveDraft(
		r.PathValue("number"), input.Editor, input.Draft, input.PreviousSuggestion,
		auth.MustFromContext(r.Context()),
	)
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.ImproveWritingResponse{Text: proposal.Text})
}

// Create creates a main ticket.
func (c *TicketController) Create(w http.ResponseWriter, r *http.Request) {
	var input dtos.CreateTicketRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	categoryID := int64(0)
	if input.CategoryID != nil {
		categoryID = *input.CategoryID
	}
	result, err := c.service.Create(services.CreateInput{
		RequestType:       input.RequestType,
		SystemID:          input.SystemID,
		CategoryID:        categoryID,
		Subject:           input.Subject,
		Description:       input.Description,
		SubcategoryID:     input.SubcategoryID,
		Tags:              input.Tags,
		RequesterID:       input.RequesterID,
		RequesterEmail:    input.RequesterEmail,
		RequesterName:     input.RequesterName,
		RequesterLastName: input.RequesterLastName,
		Priority:          input.Priority,
	}, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, dtos.TicketEnvelope{
		Ticket:            dtos.NewTicketResponse(result.Ticket),
		Warning:           result.Warning,
		RequesterCreated:  result.RequesterCreated,
		RequesterNotified: result.RequesterNotified,
		RequesterOrigin:   result.RequesterOrigin,
	})
}

// Priority changes the priority shared by the main ticket and its internal ticket.
func (c *TicketController) Priority(w http.ResponseWriter, r *http.Request) {
	var input dtos.PriorityRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	ticket, notice, err := c.service.ChangePriority(r.PathValue("number"), input.Priority, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.TicketEnvelope{Ticket: dtos.NewTicketResponse(ticket), Warning: notice})
}

// Assignees returns who can be responsible for each ticket type.
//
// It is for the assign screen: a frontend module only talks to its own API, so the
// list of people is provided by this module and not by `users`.
func (c *TicketController) Assignees(w http.ResponseWriter, r *http.Request) {
	byKind, err := c.service.Assignees(auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.NewAssigneesResponse(byKind))
}

// ListCategories returns the category catalog with how many tickets use them.
//
// **Anyone who has logged in sees it** —creating a ticket needs the categories—, and retired ones
// are only seen by those who maintain it, which is a service filter and not a route one.
func (c *TicketController) ListCategories(w http.ResponseWriter, r *http.Request) {
	categories, err := c.service.Categories(auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.NewCategoriesResponse(categories))
}

// CreateCategory creates a category: Support and the Administrator.
func (c *TicketController) CreateCategory(w http.ResponseWriter, r *http.Request) {
	var input dtos.CategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	category, err := c.service.CreateCategory(input.Name, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, dtos.CategoryEnvelope{
		Category: dtos.NewCategoryCatalogResponse(category),
	})
}

// RenameCategory changes a category's name: Support and the Administrator.
func (c *TicketController) RenameCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}

	var input dtos.CategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	category, err := c.service.RenameCategory(id, input.Name, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.CategoryEnvelope{
		Category: dtos.NewCategoryCatalogResponse(category),
	})
}

// CategoryState retires or restores a category: **Administrator-only**, and **retiring means
// deactivating** (docs/modules/tickets.md, decisions 64 and 66).
func (c *TicketController) CategoryState(w http.ResponseWriter, r *http.Request) {
	id, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}

	var input dtos.CategoryStateRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	category, err := c.service.CategoryState(id, input.Active, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.CategoryEnvelope{
		Category: dtos.NewCategoryCatalogResponse(category),
	})
}

// CreateSubcategory creates a subcategory within a category. It is Administrator-only,
// like the rest of the catalog.
func (c *TicketController) CreateSubcategory(w http.ResponseWriter, r *http.Request) {
	categoryID, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}

	var input dtos.SubcategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	subcategory, err := c.service.CreateSubcategory(categoryID, input.Name, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, dtos.SubcategoryEnvelope{
		Subcategory: dtos.NewSubcategoryCatalogResponse(subcategory),
	})
}

// RenameSubcategory changes a subcategory's name. It is Administrator-only.
func (c *TicketController) RenameSubcategory(w http.ResponseWriter, r *http.Request) {
	id, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}

	var input dtos.SubcategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	subcategory, err := c.service.RenameSubcategory(id, input.Name, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.SubcategoryEnvelope{
		Subcategory: dtos.NewSubcategoryCatalogResponse(subcategory),
	})
}

// SubcategoryState retires or restores a subcategory. Retiring means deactivating it; the tickets that
// have it keep it.
func (c *TicketController) SubcategoryState(w http.ResponseWriter, r *http.Request) {
	id, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}

	var input dtos.SubcategoryStateRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	subcategory, err := c.service.SubcategoryState(id, input.Active, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.SubcategoryEnvelope{
		Subcategory: dtos.NewSubcategoryCatalogResponse(subcategory),
	})
}

// Tags returns the catalog tags. Without `q`, the most used; with `q`, those that start with what
// is typed; and with **`all=1`, the entire catalog by name**, which is what the maintenance
// screen needs to also see those that no ticket carries. **It includes those that nobody carries**,
// with `tickets: 0` (docs/modules/tickets.md, decision 72).
func (c *TicketController) Tags(w http.ResponseWriter, r *http.Request) {
	catalogCompleto := r.URL.Query().Get("all") == "1"

	tags, err := c.service.Tags(r.URL.Query().Get("q"), catalogCompleto)
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.NewTagsResponse(tags))
}

// CreateTag creates a tag in the catalog: Support and the Administrator.
//
// **It is not needed to use it** —writing it in a ticket creates it—, but it is what allows leaving it
// set and correcting it later (docs/modules/tickets.md, decision 72).
func (c *TicketController) CreateTag(w http.ResponseWriter, r *http.Request) {
	var input dtos.TagRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	tag, err := c.service.CreateTag(input.Tag, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, dtos.TagEnvelope{Tag: dtos.NewTagResponse(tag)})
}

// RenameTag changes a tag's name **in all the tickets that carry it**: Support and the
// Administrator (docs/modules/tickets.md, decisions 72 and 73).
func (c *TicketController) RenameTag(w http.ResponseWriter, r *http.Request) {
	var input dtos.TagRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	tag, err := c.service.RenameTag(
		r.PathValue("tag"),
		input.Tag,
		auth.MustFromContext(r.Context()),
	)
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.TagEnvelope{Tag: dtos.NewTagResponse(tag)})
}

// DeleteTag retires a tag **and removes it from all its tickets**: **Administrator-only**
// (docs/modules/tickets.md, decisions 72 and 73).
func (c *TicketController) DeleteTag(w http.ResponseWriter, r *http.Request) {
	err := c.service.DeleteTag(r.PathValue("tag"), auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Show returns a ticket's view, with its conversation, attachments, and history.
func (c *TicketController) Show(w http.ResponseWriter, r *http.Request) {
	detail, err := c.service.ByNumber(r.PathValue("number"), auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.NewTicketDetailResponse(detail))
}

// Update changes the subject or the description.
func (c *TicketController) Update(w http.ResponseWriter, r *http.Request) {
	var input dtos.UpdateTicketRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	actor := auth.MustFromContext(r.Context())
	number := r.PathValue("number")

	// **A tags-only `PATCH`** has its own path (decision 85): it is the only thing Development
	// can change in a ticket, and from an internal ticket's number it goes to the main ticket, which is where
	// tags live. A `PATCH` that brings subject, description, or category still belongs to the requester
	// and Support, and Development is rejected as usual.
	if isPATCHOfOnlyTags(input) {
		ticket, err := c.service.UpdateTags(number, *input.Tags, actor)
		if err != nil {
			c.fail(w, err)
			return
		}

		httpx.WriteJSON(w, http.StatusOK, dtos.TicketEnvelope{Ticket: dtos.NewTicketResponse(ticket)})
		return
	}

	// The `PATCH` changes whatever comes: what does not arrive is not touched, and that is why the ticket is read first.
	current, err := c.service.ByNumber(number, actor)
	if err != nil {
		c.fail(w, err)
		return
	}

	subject := current.Ticket.Subject
	if input.Subject != nil {
		subject = *input.Subject
	}

	description := current.Ticket.Description
	if input.Description != nil {
		description = *input.Description
	}

	ticket, err := c.service.Update(number, services.UpdateInput{
		Subject:       subject,
		Description:   description,
		CategoryID:    input.CategoryID,
		SubcategoryID: input.SubcategoryID,
		Tags:          input.Tags,
	}, actor)
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.TicketEnvelope{Ticket: dtos.NewTicketResponse(ticket)})
}

// isPATCHOfOnlyTags says whether the arriving body brings **only tags**. It is the door that
// decision 85 opens to Development from the internal ticket: tags go to the main ticket and drag nothing
// from the text. A `PATCH` with subject, description, or category —or with tags **and** something else— still
// belongs to the requester and Support, and that is why it goes through the usual path.
func isPATCHOfOnlyTags(input dtos.UpdateTicketRequest) bool {
	return input.Tags != nil && input.Subject == nil && input.Description == nil &&
		input.CategoryID == nil && input.SubcategoryID == nil
}

// Assign sets the assignee.
func (c *TicketController) Assign(w http.ResponseWriter, r *http.Request) {
	var input dtos.AssignRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	ticket, err := c.service.Assign(r.PathValue("number"), input.AssigneeID, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.TicketEnvelope{Ticket: dtos.NewTicketResponse(ticket)})
}

// TicketTypes returns the types that whoever creates can use and, for the Administrator, all.
func (c *TicketController) TicketTypes(w http.ResponseWriter, r *http.Request) {
	kinds, err := c.service.TicketTypes(auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	response := dtos.TicketTypesResponse{Types: make([]dtos.TicketTypeResponse, 0, len(kinds))}
	for _, t := range kinds {
		response.Types = append(response.Types, dtos.NewTicketTypeResponse(t))
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

// UpdateTicketTypes configures the types. Administrator-only.
func (c *TicketController) UpdateTicketTypes(w http.ResponseWriter, r *http.Request) {
	var input dtos.TicketTypesRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	items := make([]services.TicketTypeInput, 0, len(input.Types))
	for _, t := range input.Types {
		items = append(items, services.TicketTypeInput{Code: t.Code, Prefix: t.Prefix, Active: t.Active, IsDefault: t.IsDefault})
	}
	kinds, err := c.service.UpdateTicketTypes(items, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	response := dtos.TicketTypesResponse{Types: make([]dtos.TicketTypeResponse, 0, len(kinds))}
	for _, t := range kinds {
		response.Types = append(response.Types, dtos.NewTicketTypeResponse(t))
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

// Reclassify closes the current ticket and creates the ticket of the target type.
func (c *TicketController) Reclassify(w http.ResponseWriter, r *http.Request) {
	var input dtos.ReclassifyRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	ticket, err := c.service.Reclassify(r.PathValue("number"), services.ReclassifyInput{
		RequestType: input.RequestType, Reason: input.Reason,
		SystemID: input.SystemID, CategoryID: input.CategoryID, SubcategoryID: input.SubcategoryID,
	}, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dtos.TicketEnvelope{Ticket: dtos.NewTicketResponse(ticket)})
}

// State moves the ticket's state, with the comment that accompanies it.
func (c *TicketController) State(w http.ResponseWriter, r *http.Request) {
	var input dtos.StateRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	ticket, err := c.service.MoveWithResolution(
		r.PathValue("number"),
		stateSolicitado(input),
		input.Comment,
		input.ResolutionKind,
		auth.MustFromContext(r.Context()),
	)
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.TicketEnvelope{Ticket: dtos.NewTicketResponse(ticket)})
}

// stateSolicitado reads the body's state accepting the two names: `state`, which is what the
// screen sends, and `to`, which is what the document's endpoint table sets (docs/modules/tickets.md,
// section 5). If both arrive, `state` rules, which is the one the frontend knows.
func stateSolicitado(input dtos.StateRequest) string {
	if state := strings.TrimSpace(input.State); state != "" {
		return state
	}

	return strings.TrimSpace(input.To)
}

// Escalate escalates the ticket to Development: it creates the internal ticket or reopens it.
func (c *TicketController) Escalate(w http.ResponseWriter, r *http.Request) {
	var input dtos.EscalateRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	ticket, err := c.service.Escalate(r.PathValue("number"), input.EscalationReason, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.TicketEnvelope{Ticket: dtos.NewTicketResponse(ticket)})
}

// Reopen reopens a closed ticket.
func (c *TicketController) Reopen(w http.ResponseWriter, r *http.Request) {
	ticket, err := c.service.Reopen(r.PathValue("number"), auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.TicketEnvelope{Ticket: dtos.NewTicketResponse(ticket)})
}

// Comment writes a comment in the conversation.
func (c *TicketController) Comment(w http.ResponseWriter, r *http.Request) {
	var input dtos.CommentRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	comment, err := c.service.CommentWithVisibility(r.PathValue("number"), input.Body, input.Visibility, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, dtos.CommentEnvelope{Comment: dtos.NewCommentResponse(comment)})
}

// EditComment changes a comment's text: only its author.
func (c *TicketController) EditComment(w http.ResponseWriter, r *http.Request) {
	id, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}

	var input dtos.CommentRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	comment, err := c.service.EditCommentWithVisibility(
		r.PathValue("number"),
		id,
		input.Body,
		input.Visibility,
		auth.MustFromContext(r.Context()),
	)
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.CommentEnvelope{Comment: dtos.NewCommentResponse(comment)})
}

// DeleteComment deletes a comment: empties the text and leaves the mark.
func (c *TicketController) DeleteComment(w http.ResponseWriter, r *http.Request) {
	id, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}

	err := c.service.DeleteComment(r.PathValue("number"), id, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// AddObserver adds **by hand** a person as an observer of a ticket.
//
// The account arrives in the body (`accountId`) and must be an active technician or developer,
// as for tagging (docs/modules/tickets.md, decision 59), and **any technician or
// developer** can do it, like removing them (decision 63). It answers `201` with **the updated ticket in the
// same shape as the view, with its observer list**; it is idempotent, so adding someone who already
// observes answers the same and the list stays as it was (decision 74).
func (c *TicketController) AddObserver(w http.ResponseWriter, r *http.Request) {
	var input dtos.AddObserverRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	detail, err := c.service.AddObserver(
		r.PathValue("number"),
		input.AccountID,
		auth.MustFromContext(r.Context()),
	)
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, dtos.ObserverEnvelope{
		Ticket: dtos.NewObserverTicketResponse(detail.Ticket, detail.Observers),
	})
}

// RemoveObserver removes a person from a ticket's observers.
//
// **Any technician or developer** can do it, not only whoever tagged them, and it stays in the
// history (docs/modules/tickets.md, decision 63). The route's `{id}` is the **account's**, not the
// `ticket_observers` row's: whoever is removed from the ticket is a person.
func (c *TicketController) RemoveObserver(w http.ResponseWriter, r *http.Request) {
	id, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}

	err := c.service.RemoveObserver(r.PathValue("number"), id, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Upload stores an attachment.
//
// The file arrives through `multipart`, and nginx allows up to 30 MB so that the 25 MB limit fits.
func (c *TicketController) Upload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(services.MaxAttachmentBytes); err != nil {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "tickets.attachment.tooBig")
		return
	}

	file, cabecera, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.attachment.invalid")
		return
	}
	defer file.Close()

	// The comment is optional: an attachment can go in the initial description.
	var commentID *int64
	if value := strings.TrimSpace(r.FormValue("commentId")); value != "" {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.attachment.invalid")
			return
		}
		commentID = &id
	}

	attachment, err := c.service.Attach(
		r.PathValue("number"),
		file,
		cabecera,
		commentID,
		auth.MustFromContext(r.Context()),
	)
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, dtos.AttachmentEnvelope{Attachment: dtos.NewAttachmentResponse(attachment)})
}

// Download serves an attachment, **with the permission check in front**.
//
// What can be viewed inline goes inline; everything else is downloaded, with its original name and as
// a byte stream. Never through a static path: an internal ticket's attachment cannot be reachable
// by the requester (docs/modules/tickets.md, section 4).
func (c *TicketController) Download(w http.ResponseWriter, r *http.Request) {
	id, ok := idOfThePath(w, r, "id")
	if !ok {
		return
	}

	file, err := c.service.Attachment(r.PathValue("number"), id, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	defer file.Reader.Close()

	kind, disposicion := services.ServirWith(file.Filename, file.Inline)

	w.Header().Set("Content-Type", kind)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", disposicion+`; filename="`+nameSeguro(file.Filename)+`"`)
	w.Header().Set("Content-Length", strconv.FormatInt(file.Size, 10))

	if _, err := io.Copy(w, file.Reader); err != nil {
		// The header has already gone out: all that is left is to record it in the log.
		logs.LogWarning("se ha cortado la descarga del adjunto " + strconv.FormatInt(id, 10))
	}
}

// idOfThePath reads an identifier from the address. If it is not a number, it does not exist.
func idOfThePath(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "tickets.notFound")
		return 0, false
	}

	return id, true
}

// nameSeguro removes from a name what would break the header: quotes, line breaks, and paths.
func nameSeguro(name string) string {
	limpio := strings.ReplaceAll(name, `"`, "")
	limpio = strings.ReplaceAll(limpio, "\n", "")
	limpio = strings.ReplaceAll(limpio, "\r", "")

	return strings.ReplaceAll(limpio, "\\", "")
}

// fail translates the service error into the key and the code it gets.
func (c *TicketController) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, repositories.ErrSystemNotFound):
		httpx.WriteError(w, http.StatusNotFound, "systems.notFound")
	case errors.Is(err, services.ErrSystemForbidden):
		httpx.WriteError(w, http.StatusForbidden, "systems.forbidden")
	case errors.Is(err, services.ErrSystemDuplicate):
		httpx.WriteError(w, http.StatusConflict, "systems.duplicate")
	case errors.Is(err, services.ErrSystemNameRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "systems.name.required")
	case errors.Is(err, services.ErrTicketNotFound), errors.Is(err, repositories.ErrTicketNotFound):
		httpx.WriteError(w, http.StatusNotFound, "tickets.notFound")
	case errors.Is(err, services.ErrCommentNotFound):
		httpx.WriteError(w, http.StatusNotFound, "tickets.comment.notFound")
	case errors.Is(err, services.ErrAttachmentMissing):
		httpx.WriteError(w, http.StatusNotFound, "tickets.attachment.notFound")
	case errors.Is(err, services.ErrObserverNotFound), errors.Is(err, repositories.ErrObserverNotFound):
		httpx.WriteError(w, http.StatusNotFound, "tickets.observer.notFound")
	case errors.Is(err, services.ErrCategoryNotFound), errors.Is(err, repositories.ErrCategoryNotFound):
		httpx.WriteError(w, http.StatusNotFound, "tickets.category.notFound")
	case errors.Is(err, services.ErrTagDesconocida):
		// **A tag that is not in the catalog** and whoever sets it is not the Administrator (decision
		// 84): it is invalid data, so 422, like the rest of what the catalog rejects.
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())

	case errors.Is(err, services.ErrTagNotFound), errors.Is(err, repositories.ErrTagNotFound):
		// The route's tag is not in the catalog: it is a “does not exist”, not a typo by whoever
		// writes.
		httpx.WriteError(w, http.StatusNotFound, "tickets.tag.notFound")
	case errors.Is(err, services.ErrSubjectRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.subject.required")
	case errors.Is(err, services.ErrBodyRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.description.required")
	case errors.Is(err, services.ErrWritingDraftRequired), errors.Is(err, services.ErrWritingEditorInvalid),
		errors.Is(err, services.ErrWritingInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, services.ErrWritingUnavailable):
		httpx.WriteError(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, services.ErrBodyNotAllowed):
		// The text brings HTML that is not in the allowlist: what the problem is is said and nothing is stored,
		// instead of cleaning it on its own (docs/modules/tickets.md, section 2.3).
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.body.notAllowed")
	case errors.Is(err, services.ErrEscalationReasonRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.escalationReason.required")
	case errors.Is(err, services.ErrMentionNotAllowed):
		// Tagging is Support's and Development's job, and only to active technicians and developers: an
		// invalid mention rejects the entire body, like the sanitizer (decision 59).
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.mention.notAllowed")
	case errors.Is(err, services.ErrCommentRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.comment.required")
	case errors.Is(err, services.ErrStateUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.state.unknown")
	case errors.Is(err, services.ErrPriorityUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.priority.unknown")
	case errors.Is(err, services.ErrCierreWithoutComment):
		// **A ticket is not closed without saying why** (decision 81): the server requires it, not the
		// screen, and it is answered with the key the frontend already translates.
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.cierre.sinComentario")
	case errors.Is(err, services.ErrTransitionNotAllowed):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.transition.notAllowed")
	case errors.Is(err, services.ErrAssigneeUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.assignee.unknown")
	case errors.Is(err, services.ErrRequesterUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.requester.unknown")
	case errors.Is(err, services.ErrRequesterEmailInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.requester.emailInvalid")
	case errors.Is(err, services.ErrRequesterNameRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.requester.nameRequired")
	case errors.Is(err, services.ErrRequesterInactive):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.requester.inactive")
	case errors.Is(err, services.ErrRequesterNotInDirectory):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.requester.notInDirectory")
	case errors.Is(err, services.ErrRequesterAccountExists):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.requester.accountRequired")
	case errors.Is(err, services.ErrRequesterDirectoryDown):
		httpx.WriteError(w, http.StatusServiceUnavailable, "tickets.requester.directoryUnavailable")
	case errors.Is(err, services.ErrAttachmentFormat):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.attachment.extension")
	case errors.Is(err, services.ErrAttachmentTooBig):
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "tickets.attachment.tooBig")
	case errors.Is(err, services.ErrAttachmentInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.attachment.invalid")
	case errors.Is(err, services.ErrAttachmentUnsafe):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.attachment.unsafe")
	case errors.Is(err, services.ErrAttachmentScanUnavailable):
		httpx.WriteError(w, http.StatusServiceUnavailable, "tickets.attachment.scanUnavailable")
	case errors.Is(err, services.ErrSystemRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.system.required")
	case errors.Is(err, services.ErrSystemInactive):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.system.inactive")
	case errors.Is(err, services.ErrCategoryRequired):
		// A ticket without a category is not accepted: the category is mandatory.
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.category.required")
	case errors.Is(err, services.ErrCategoryInactive):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.category.inactive")
	case errors.Is(err, services.ErrCategoryNameRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.category.name.required")
	case errors.Is(err, services.ErrTagRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.tag.required")
	case errors.Is(err, services.ErrTagTooLong):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.tag.tooLong")
	case errors.Is(err, services.ErrCategoryDuplicate):
		// Renaming (or creating) to a name that already exists is a collision, not a typo.
		httpx.WriteError(w, http.StatusConflict, "tickets.category.duplicate")
	case errors.Is(err, services.ErrCategoryLinkedToSystem):
		httpx.WriteError(w, http.StatusConflict, "tickets.category.linkedToSystem")
	case errors.Is(err, services.ErrTagDuplicate), errors.Is(err, repositories.ErrTagDuplicate):
		// The same in tags: the collision is compared by normalized name, so `Red-Wifi`
		// collides with `red-wifi`.
		httpx.WriteError(w, http.StatusConflict, "tickets.tag.duplicate")
	case errors.Is(err, services.ErrCategoryLastActive):
		// The catalog cannot be left without any active category: creation would have nothing to offer.
		httpx.WriteError(w, http.StatusConflict, "tickets.category.lastActive")
	case errors.Is(err, services.ErrCategoryForbidden):
		httpx.WriteError(w, http.StatusForbidden, "tickets.category.forbidden")
	case errors.Is(err, services.ErrSubcategoryRequired):
		// The category has active subcategories: one must be chosen. The server requires it, not only
		// the screen.
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.subcategory.required")
	case errors.Is(err, services.ErrSubcategoryNotFound), errors.Is(err, repositories.ErrSubcategoryNotFound):
		httpx.WriteError(w, http.StatusNotFound, "tickets.subcategory.notFound")
	case errors.Is(err, services.ErrSubcategoryInactive):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.subcategory.inactive")
	case errors.Is(err, services.ErrSubcategoryMismatch):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.subcategory.mismatch")
	case errors.Is(err, services.ErrSubcategoryNotAvailable):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.subcategory.notAvailable")
	case errors.Is(err, services.ErrSubcategoryNameRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.subcategory.name.required")
	case errors.Is(err, services.ErrSubcategoryDuplicate), errors.Is(err, repositories.ErrSubcategoryDuplicate):
		httpx.WriteError(w, http.StatusConflict, "tickets.subcategory.duplicate")
	case errors.Is(err, services.ErrSubcategoryForbidden):
		httpx.WriteError(w, http.StatusForbidden, "tickets.subcategory.forbidden")
	case errors.Is(err, services.ErrTagForbidden):
		// Creating and renaming a tag is Support's and the Administrator's, and **retiring it is**
		// **Administrator-only**, because it touches all the tickets that carry it (decision 73).
		httpx.WriteError(w, http.StatusForbidden, "tickets.tag.forbidden")
	case errors.Is(err, services.ErrTicketTypeInactive):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.type.inactive")
	case errors.Is(err, services.ErrTicketTypeInvalid), errors.Is(err, services.ErrTicketTypeNotFound):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.type.invalid")
	case errors.Is(err, services.ErrTicketTypeConflict):
		httpx.WriteError(w, http.StatusConflict, "tickets.type.conflict")
	case errors.Is(err, services.ErrReclassifyForbidden):
		httpx.WriteError(w, http.StatusForbidden, "tickets.reclassify.forbidden")
	case errors.Is(err, services.ErrReclassifySameType):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.reclassify.sameType")
	case errors.Is(err, services.ErrReclassifyClosed):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.reclassify.closed")
	case errors.Is(err, services.ErrReclassifyReason):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.reclassify.reasonRequired")
	case errors.Is(err, services.ErrTicketTypesEmpty):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.ticketTypes.atLeastOne")
	case errors.Is(err, services.ErrTicketTypeDefault):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.ticketTypes.defaultRequired")
	case errors.Is(err, services.ErrTicketPrefixDup):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.ticketTypes.prefixDuplicate")
	case errors.Is(err, services.ErrClosed):
		// The ticket is closed: to write, it is first reopened.
		httpx.WriteError(w, http.StatusConflict, "tickets.closed")
	case errors.Is(err, services.ErrCierreWithInternalPending):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.close.internalPending")
	case errors.Is(err, services.ErrDevolucionWithoutComment):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.devolution.commentRequired")
	case errors.Is(err, services.ErrResolutionUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "tickets.resolution.unknown")
	case errors.Is(err, services.ErrCommentNotYours), errors.Is(err, services.ErrRequesterNotYours),
		errors.Is(err, services.ErrForbidden):
		// They are permissions and not typos: whoever receives them asked for something that is not theirs.
		key := "tickets.forbidden"
		if errors.Is(err, services.ErrCommentNotYours) {
			key = "tickets.comment.notYours"
		}
		if errors.Is(err, services.ErrRequesterNotYours) {
			key = "tickets.requester.notAllowed"
		}

		httpx.WriteError(w, http.StatusForbidden, key)
	default:
		logs.LogError("error inesperado en tickets: " + err.Error())
		httpx.WriteError(w, http.StatusInternalServerError, KeyInternal)
	}
}

func (c *TicketController) Systems(w http.ResponseWriter, r *http.Request) {
	systems, err := c.service.Systems(auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	response := dtos.SystemListResponse{Systems: make([]dtos.SystemResponse, 0, len(systems))}
	for _, s := range systems {
		response.Systems = append(response.Systems, dtos.SystemResponse{ID: s.ID, Name: s.Name})
	}
	// Include active/tickets/tags in a parallel map so as not to bloat the shared ticket DTO.
	type item struct {
		ID           int64  `json:"id"`
		Name         string `json:"name"`
		Active       bool   `json:"active"`
		CategoryID   *int64 `json:"categoryId,omitempty"`
		CategoryName string `json:"categoryName,omitempty"`
		Tickets      int64  `json:"tickets"`
		Tags         int64  `json:"tags"`
	}
	items := make([]item, 0, len(systems))
	for _, s := range systems {
		items = append(items, item{s.ID, s.Name, s.Active, s.CategoryID, s.CategoryName, s.Tickets, s.Tags})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"systems": items})
}

func (c *TicketController) CreateSystem(w http.ResponseWriter, r *http.Request) {
	var input dtos.SystemRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	s, err := c.service.CreateSystem(input.Name, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dtos.SystemResponse{ID: s.ID, Name: s.Name, CategoryID: s.CategoryID, CategoryName: s.CategoryName})
}

func (c *TicketController) UpdateSystem(w http.ResponseWriter, r *http.Request) {
	var input dtos.SystemRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	s, err := c.service.UpdateSystem(id, input.Name, input.Active, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.SystemResponse{ID: s.ID, Name: s.Name, CategoryID: s.CategoryID, CategoryName: s.CategoryName})
}

func (c *TicketController) SystemTags(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	tags, err := c.service.SystemTags(id, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	response := dtos.SystemTagsResponse{Tags: make([]dtos.SystemTagResponse, 0, len(tags))}
	for _, t := range tags {
		response.Tags = append(response.Tags, dtos.SystemTagResponse{ID: t.ID, Name: t.Name, Tickets: t.Tickets})
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (c *TicketController) CreateSystemTag(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	var input dtos.SystemRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	t, err := c.service.CreateSystemTag(id, input.Name, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dtos.SystemTagResponse{ID: t.ID, Name: t.Name})
}

func (c *TicketController) RenameSystemTag(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	var input dtos.SystemRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	if err := c.service.RenameSystemTag(id, input.Name, auth.MustFromContext(r.Context())); err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (c *TicketController) DeleteSystemTag(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	if err := c.service.DeleteSystemTag(id, auth.MustFromContext(r.Context())); err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (c *TicketController) GlobalDevelopmentTags(w http.ResponseWriter, r *http.Request) {
	tags, err := c.service.GlobalDevelopmentTags(auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	response := dtos.SystemTagsResponse{Tags: make([]dtos.SystemTagResponse, 0, len(tags))}
	for _, t := range tags {
		response.Tags = append(response.Tags, dtos.SystemTagResponse{ID: t.ID, Name: t.Name, Tickets: t.Tickets})
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (c *TicketController) CreateGlobalDevelopmentTag(w http.ResponseWriter, r *http.Request) {
	var input dtos.SystemRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	t, err := c.service.CreateGlobalDevelopmentTag(input.Name, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dtos.SystemTagResponse{ID: t.ID, Name: t.Name})
}

func (c *TicketController) RenameGlobalDevelopmentTag(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	var input dtos.SystemRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	if err := c.service.RenameGlobalDevelopmentTag(id, input.Name, auth.MustFromContext(r.Context())); err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (c *TicketController) DeleteGlobalDevelopmentTag(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	if err := c.service.DeleteGlobalDevelopmentTag(id, auth.MustFromContext(r.Context())); err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
