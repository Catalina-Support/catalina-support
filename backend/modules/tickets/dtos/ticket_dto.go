// Package dtos defines what enters and what leaves through the tickets module API.
package dtos

import (
	"time"

	"catalina-support/backend/modules/tickets/services"
	"catalina-support/backend/shared/auth"
)

// CreateTicketRequest is what arrives to create a ticket.
//
// `requesterId` is only used by Support: it is the way to create a ticket on behalf of whoever calls by
// phone (docs/incident-flow.md, section 3.2).
type CreateTicketRequest struct {
	RequestType string `json:"requestType"`
	Subject     string `json:"subject"`
	Description string `json:"description"`
	Priority    string `json:"priority"`
	// **Every ticket is born with a category** (docs/modules/tickets.md, decision 65): `categoryId` is
	// mandatory. `tags` is the list of tags as they are written: the backend normalizes them.
	CategoryID *int64 `json:"categoryId"`
	// SubcategoryID is optional: mandatory only when the category has active subcategories.
	SubcategoryID *int64   `json:"subcategoryId"`
	Tags          []string `json:"tags"`
	// RequesterID and RequesterEmail are Support's: creating a ticket on behalf of another person. The
	// email is what they have at hand when someone calls.
	RequesterID    *int64 `json:"requesterId"`
	RequesterEmail string `json:"requesterEmail"`
	// RequesterOrigin chooses local, ad or keycloak when the requester does not exist.
	RequesterOrigin string `json:"requesterOrigin"`
	// Name and last names are used when the requester's account does not exist and must be created
	// without a directory (docs/modules/tickets.md, section 35).
	RequesterName     string `json:"requesterName"`
	RequesterLastName string `json:"requesterLastName"`
}

// UpdateTicketRequest changes the subject, the description, the category, or the tags. All four use
// pointers to distinguish “do not touch it” from “leave it as it is”: it is a `PATCH`.
type UpdateTicketRequest struct {
	Subject     *string `json:"subject"`
	Description *string `json:"description"`
	CategoryID  *int64  `json:"categoryId"`
	// A nil SubcategoryID is “do not touch the classification”; when the category changes, it is revalidated.
	SubcategoryID *int64    `json:"subcategoryId"`
	Tags          *[]string `json:"tags"`
}

// AssignRequest sets the assignee.
type AssignRequest struct {
	AssigneeID int64 `json:"assigneeId"`
}

// StateRequest moves the state.
//
// The state arrives in `state`, which is what the screen sends, and **`to` is also accepted**, which is the
// name the document's endpoint table sets (docs/modules/tickets.md, section 5): thus both work
// and neither breaks. `comment` is the movement's comment: **mandatory when closing**
// (decision 81) and optional in the other states, and it stays as a conversation comment.
type ReclassifyRequest struct {
	RequestType   string `json:"requestType"`
	Reason        string `json:"reason"`
	CategoryID    *int64 `json:"categoryId"`
	SubcategoryID *int64 `json:"subcategoryId"`
}

type TicketLinkResponse struct {
	ID     int64  `json:"id"`
	Number string `json:"number"`
}

type TicketTypeResponse struct {
	Code      string `json:"code"`
	Prefix    string `json:"prefix"`
	Active    bool   `json:"active"`
	IsDefault bool   `json:"isDefault"`
}

type TicketTypeRequest struct {
	Code      string `json:"code"`
	Prefix    string `json:"prefix"`
	Active    bool   `json:"active"`
	IsDefault bool   `json:"isDefault"`
}

type TicketTypesRequest struct {
	Types []TicketTypeRequest `json:"types"`
}

type TicketTypesResponse struct {
	Types []TicketTypeResponse `json:"types"`
}

type StateRequest struct {
	State   string `json:"state"`
	To      string `json:"to"`
	Comment string `json:"comment"`
	// ResolutionKind is only accepted when resolving an internal ticket: work or returned.
	ResolutionKind string `json:"resolutionKind"`
}

type PriorityRequest struct {
	Priority string `json:"priority"`
}

// EscalateRequest escalates the ticket: the reason is mandatory.
type EscalateRequest struct {
	EscalationReason string `json:"escalationReason"`
}

// CommentRequest writes a comment.
type CommentRequest struct {
	Body       string `json:"body"`
	Visibility string `json:"visibility,omitempty"`
}

type ImproveWritingRequest struct {
	Editor             string `json:"editor"`
	Draft              string `json:"draft"`
	PreviousSuggestion string `json:"previousSuggestion,omitempty"`
}

type ImproveWritingResponse struct {
	Text string `json:"text"`
}

// AssigneesResponse are the people who can be responsible, by ticket type.
type AssigneesResponse struct {
	Main     []PersonResponse `json:"main"`
	Internal []PersonResponse `json:"internal"`
}

// NewAssigneesResponse translates the two lists.
func NewAssigneesResponse(byKind map[string][]auth.Account) AssigneesResponse {
	convert := func(accounts []auth.Account) []PersonResponse {
		people := make([]PersonResponse, 0, len(accounts))
		for i := range accounts {
			people = append(people, *NewPersonResponse(&accounts[i]))
		}

		return people
	}

	return AssigneesResponse{
		Main:     convert(byKind["principal"]),
		Internal: convert(byKind["interno"]),
	}
}

// RequesterCandidateResponse is a person who can be chosen as requester. It may come from the
// local database or from a read-only AD/Keycloak lookup, so it has no account identifier or role.
type RequesterCandidateResponse struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	LastName string `json:"lastName"`
	Origin   string `json:"origin"`
	Username string `json:"username,omitempty"`
}

// RequestersResponse is the operational requester search result.
type RequestersResponse struct {
	Requesters []RequesterCandidateResponse `json:"requesters"`
}

// NewRequestersResponse translates account search results.
func NewRequestersResponse(people []auth.RequesterCandidate) RequestersResponse {
	candidates := make([]RequesterCandidateResponse, 0, len(people))
	for i := range people {
		person := people[i]
		candidates = append(candidates, RequesterCandidateResponse{
			Email: person.Email, Name: person.Name, LastName: person.LastName,
			Origin: person.Origin, Username: person.Username,
		})
	}
	return RequestersResponse{Requesters: candidates}
}

// PersonResponse is an account reduced to what is shown inside a ticket.
//
// It carries no one's email except the requester's and the assignee's: whoever writes in a ticket has no
// reason to hand out their address (docs/architecture.md, logging and data rule).
type PersonResponse struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	LastName string `json:"lastName"`
	Email    string `json:"email,omitempty"`
	Role     string `json:"role"`
}

// TicketResponse is a ticket as the frontend sees it.
type TicketResponse struct {
	// Number is what is said aloud and what goes in the emails. The internal `id` does not leave the
	// database (docs/modules/tickets.md, section 5).
	Number   string `json:"number"`
	Internal bool   `json:"internal"`

	RequestType string       `json:"requestType"`
	SLA         *SLAResponse `json:"sla,omitempty"`
	// PreviousTicket and ReclassifiedTo link a reclassification.
	PreviousTicket *TicketLinkResponse `json:"previousTicket,omitempty"`
	ReclassifiedTo *TicketLinkResponse `json:"reclassifiedTo,omitempty"`
	Subject        string              `json:"subject"`
	Description    string              `json:"description"`
	State          string              `json:"state"`
	Priority       string              `json:"priority"`

	// EscalationReason is the escalation reason, on internal tickets. Parent is the main ticket's number, and Child the
	// internal ticket's: it is what allows jumping from one to the other in the double view.
	EscalationReason string `json:"escalationReason,omitempty"`
	Parent           string `json:"parent,omitempty"`
	Child            string `json:"child,omitempty"`

	// **The category and tags travel in the ticket** (docs/modules/tickets.md, decision 67): in
	// the lists and in the view, and on an internal ticket they are its main ticket's, which is what it inherits.
	Category *CategoryResponse `json:"category,omitempty"`
	// Subcategory is the second level of the classification; nil when the category has none.
	Subcategory *SubcategoryResponse `json:"subcategory,omitempty"`
	Tags        []string             `json:"tags"`

	Requester *PersonResponse `json:"requester,omitempty"`
	CreatedBy *PersonResponse `json:"createdBy,omitempty"`
	Assignee  *PersonResponse `json:"assignee,omitempty"`

	SubjectEditedAt     string `json:"subjectEditedAt,omitempty"`
	DescriptionEditedAt string `json:"descriptionEditedAt,omitempty"`
	ResolvedAt          string `json:"resolvedAt,omitempty"`
	ClosedAt            string `json:"closedAt,omitempty"`
	// ResolutionKind is the internal resolution's result: work, returned, or
	// main_closure. On the main ticket it is empty.
	ResolutionKind string `json:"resolutionKind,omitempty"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`

	// Insights are the two fields written by the AI engine: the reason and the last action, with their
	// two languages and their state (docs/modules/ai.md). They always travel, even empty: the screen needs
	// to know whether they are “pending”, whether the engine is not there, or whether they failed, and that is not distinguishable from a field
	// that does not come.
	Insights InsightsResponse `json:"insights"`
}

// CommentResponse is a conversation comment.
type CommentResponse struct {
	ID         int64           `json:"id"`
	Author     *PersonResponse `json:"author,omitempty"`
	Body       string          `json:"body"`
	Visibility string          `json:"visibility"`
	Edited     bool            `json:"edited"`
	Deleted    bool            `json:"deleted"`
	CreatedAt  string          `json:"createdAt"`
}

// AttachmentResponse is an attachment: what is needed to show it and to download it.
type AttachmentResponse struct {
	ID          int64           `json:"id"`
	Filename    string          `json:"filename"`
	ContentType string          `json:"contentType"`
	Size        int64           `json:"size"`
	CommentID   *int64          `json:"commentId,omitempty"`
	UploadedBy  *PersonResponse `json:"uploadedBy,omitempty"`
	CreatedAt   string          `json:"createdAt"`
}

// HistoryResponse is what the system did, for the timeline.
type HistoryResponse struct {
	ID        int64  `json:"id"`
	Event     string `json:"event"`
	FromState string `json:"fromState,omitempty"`
	ToState   string `json:"toState,omitempty"`
	Detail    string `json:"detail,omitempty"`
	// A nil Actor is “the system did it”.
	Actor     *PersonResponse `json:"actor,omitempty"`
	CreatedAt string          `json:"createdAt"`
}

// ObserverResponse is a ticket observer: who follows it and who added them.
//
// **The `id` is the account's**, not the `ticket_observers` row's: whoever is removed from the ticket is
// a person, and the route `DELETE /api/tickets/{number}/observers/{id}` talks about that same person. The
// row is an internal matter and does not leave the database.
type ObserverResponse struct {
	ID        int64           `json:"id"`
	Account   *PersonResponse `json:"account,omitempty"`
	AddedBy   *PersonResponse `json:"addedBy,omitempty"`
	CreatedAt string          `json:"createdAt"`
}

// AddObserverRequest is what arrives to **add an observer by hand**: the account that starts following
// the ticket (docs/modules/tickets.md, section 2.3.1 and decision 74). It goes by identifier and not by
// email, which is what the view sends, and the account must be an active technician or developer:
// the same rule as tagging (decision 59).
type AddObserverRequest struct {
	AccountID int64 `json:"accountId"`
}

// ObserverEnvelope is the response of **adding an observer by hand**: the updated ticket with its
// observer list, which is what the screen renders again without asking for anything else
// (docs/modules/tickets.md, section 5 and decision 74).
type ObserverEnvelope struct {
	Ticket ObserverTicketResponse `json:"ticket"`
}

// ObserverTicketResponse is the ticket with its observers: **the same fields as in the view** plus
// the list. The field is not added to `TicketResponse` so as not to pollute the paginated lists, which do not
// carry observers (docs/modules/tickets.md, section 5).
type ObserverTicketResponse struct {
	TicketResponse
	Observers []ObserverResponse `json:"observers"`
}

// TicketEnvelope is the response of a ticket and of the actions on it.
type TicketEnvelope struct {
	Ticket  TicketResponse `json:"ticket"`
	Warning string         `json:"warning,omitempty"`
	// RequesterCreated and RequesterNotified are only filled by creation: they say whether the requester's account was created
	// and whether they were notified by email (docs/modules/tickets.md, section 35).
	RequesterCreated  bool   `json:"requesterCreated,omitempty"`
	RequesterNotified bool   `json:"requesterNotified,omitempty"`
	RequesterOrigin   string `json:"requesterOrigin,omitempty"`
}

// TicketDetailResponse is a ticket with everything hanging from it.
type TicketDetailResponse struct {
	Ticket      TicketResponse       `json:"ticket"`
	Comments    []CommentResponse    `json:"comments"`
	Attachments []AttachmentResponse `json:"attachments"`
	History     []HistoryResponse    `json:"history"`
	// Observers only travels in the view, not in the paginated lists (docs/modules/tickets.md,
	// section 5).
	Observers    []ObserverResponse   `json:"observers"`
	Capabilities CapabilitiesResponse `json:"capabilities"`
}

type CapabilitiesResponse struct {
	AIWriting         bool `json:"aiWriting"`
	CanComment        bool `json:"canComment"`
	CanEdit           bool `json:"canEdit"`
	CanAssign         bool `json:"canAssign"`
	CanChangeState    bool `json:"canChangeState"`
	CanChangePriority bool `json:"canChangePriority"`
	CanManageTags     bool `json:"canManageTags"`
}

// TicketsResponse is the inbox, with what pagination needs.
type TicketsResponse struct {
	Tickets []TicketResponse `json:"tickets"`
	Total   int64            `json:"total"`
	Page    int              `json:"page"`
	PerPage int              `json:"perPage"`
}

// CategoryRequest is the body for creating and renaming a category.
type CategoryRequest struct {
	Name            string `json:"name"`
	DevelopmentOnly bool   `json:"developmentOnly"`
}

// CategoryStateRequest retires or restores a category: `active` to `false` retires it.
type CategoryStateRequest struct {
	Active bool `json:"active"`
}

// CategoryResponse is a category as it travels inside a ticket.
type CategoryResponse struct {
	ID              int64  `json:"id"`
	DevelopmentOnly bool   `json:"developmentOnly"`
	Name            string `json:"name"`
	Active          bool   `json:"active"`
}

// CategoryCatalogResponse is a catalog category, with how many tickets use it: it is the count
// that shows that retiring a category does not empty the tickets that have it (decision 66).
type CategoryCatalogResponse struct {
	CategoryResponse
	Tickets int64 `json:"tickets"`
	// Subcategories is the second level. An empty array means the category has no
	// subcategories, which is a valid state.
	Subcategories []SubcategoryCatalogResponse `json:"subcategories"`
}

// SubcategoryResponse is a subcategory as it travels inside a ticket.
type SubcategoryResponse struct {
	ID         int64  `json:"id"`
	CategoryID int64  `json:"categoryId"`
	Name       string `json:"name"`
	Active     bool   `json:"active"`
}

// SubcategoryCatalogResponse is a catalog subcategory, with how many tickets use it.
type SubcategoryCatalogResponse struct {
	SubcategoryResponse
	Tickets int64 `json:"tickets"`
}

// SubcategoryRequest is the body for creating and renaming a subcategory.
type SubcategoryRequest struct {
	Name string `json:"name"`
}

// SubcategoryStateRequest retires or restores a subcategory.
type SubcategoryStateRequest struct {
	Active bool `json:"active"`
}

// SubcategoryEnvelope is the response of creating, renaming, or retiring a subcategory.
type SubcategoryEnvelope struct {
	Subcategory SubcategoryCatalogResponse `json:"subcategory"`
}

// CategoriesResponse is the entire catalog.
type CategoriesResponse struct {
	Categories []CategoryCatalogResponse `json:"categories"`
}

// CategoryEnvelope is the response of creating, renaming, or retiring a category.
type CategoryEnvelope struct {
	Category CategoryCatalogResponse `json:"category"`
}

// TagResponse is a tag with how many tickets carry it: what is suggested when typing and what
// the catalog returns when creating or renaming it. **Zero is a valid number**: a tag can
// exist without any ticket carrying it (docs/modules/tickets.md, decision 72).
type TagResponse struct {
	ID         int64  `json:"id"`
	Tag        string `json:"tag"`
	Tickets    int64  `json:"tickets"`
	CategoryID *int64 `json:"categoryId,omitempty"`
}

// TagRequest is the body for creating and renaming a tag.
type TagRequest struct {
	Tag        string `json:"tag"`
	CategoryID *int64 `json:"categoryId,omitempty"`
}

// TagsResponse are the catalog tags.
type TagsResponse struct {
	Tags []TagResponse `json:"tags"`
}

// TagEnvelope is the response of creating or renaming a tag.
type TagEnvelope struct {
	Tag TagResponse `json:"tag"`
}

// CommentEnvelope is the response of writing or editing a comment.
type CommentEnvelope struct {
	Comment CommentResponse `json:"comment"`
}

// AttachmentEnvelope is the response of uploading an attachment.
type AttachmentEnvelope struct {
	Attachment AttachmentResponse `json:"attachment"`
}

// NewPersonResponse translates an account into what is shown.
func NewPersonResponse(account *auth.Account) *PersonResponse {
	if account == nil {
		return nil
	}

	return &PersonResponse{
		ID:       account.ID,
		Name:     account.Name,
		LastName: account.LastName,
		Email:    account.Email,
		Role:     account.Role,
	}
}

// NewTicketResponse translates a ticket.
// InsightsResponse are the engine's two summaries, with what is needed to render them.
type InsightsResponse struct {
	Summary    SummaryResponse `json:"summary"`
	LastAction SummaryResponse `json:"lastAction"`
}

// SummaryResponse is an engine text in the global language and the error key.
type SummaryResponse struct {
	State    string `json:"state"`
	Text     string `json:"text,omitempty"`
	Language string `json:"language,omitempty"`
	ErrorKey string `json:"errorKey,omitempty"`
}

// NewInsightsResponse translates a ticket's two fields.
func NewInsightsResponse(summary services.Summaries) InsightsResponse {
	return InsightsResponse{
		Summary:    NewSummaryResponse(summary.Summary),
		LastAction: NewSummaryResponse(summary.LastAction),
	}
}

// NewSummaryResponse translates a summary.
func NewSummaryResponse(summary services.Summary) SummaryResponse {
	return SummaryResponse{
		State:    summary.State,
		Text:     summary.Text,
		Language: summary.Language,
		ErrorKey: summary.ErrorKey,
	}
}

func NewTicketResponse(ticket services.Ticket) TicketResponse {
	return TicketResponse{
		Number:              ticket.Number,
		Internal:            ticket.Internal,
		RequestType:         ticket.RequestType,
		SLA:                 NewSLAResponse(ticket.SLA),
		PreviousTicket:      newTicketLink(ticket.PreviousTicket),
		ReclassifiedTo:      newTicketLink(ticket.ReclassifiedTo),
		Subject:             ticket.Subject,
		Description:         ticket.Description,
		State:               ticket.State,
		Priority:            ticket.Priority,
		EscalationReason:    ticket.EscalationReason,
		Parent:              ticket.Parent,
		Child:               ticket.Child,
		Category:            NewCategoryResponse(ticket.Category),
		Subcategory:         NewSubcategoryResponse(ticket.Subcategory),
		Tags:                tags(ticket.Tags),
		Requester:           NewPersonResponse(ticket.Requester),
		CreatedBy:           NewPersonResponse(ticket.CreatedBy),
		Assignee:            NewPersonResponse(ticket.Assignee),
		SubjectEditedAt:     date(ticket.SubjectEditedAt),
		DescriptionEditedAt: date(ticket.DescriptionEditedAt),
		ResolvedAt:          date(ticket.ResolvedAt),
		ClosedAt:            date(ticket.ClosedAt),
		ResolutionKind:      ticket.ResolutionKind,
		CreatedAt:           ticket.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:           ticket.UpdatedAt.UTC().Format(time.RFC3339),
		Insights:            NewInsightsResponse(ticket.Summary),
	}
}

// NewCommentResponse translates a comment.
func NewCommentResponse(comment services.Comment) CommentResponse {
	return CommentResponse{
		ID:         comment.ID,
		Author:     NewPersonResponse(comment.Author),
		Body:       comment.Body,
		Visibility: comment.Visibility,
		Edited:     comment.Edited,
		Deleted:    comment.Deleted,
		CreatedAt:  comment.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// NewAttachmentResponse translates an attachment.
func NewAttachmentResponse(attachment services.Attachment) AttachmentResponse {
	return AttachmentResponse{
		ID:          attachment.ID,
		Filename:    attachment.Filename,
		ContentType: attachment.ContentType,
		Size:        attachment.Size,
		CommentID:   attachment.CommentID,
		UploadedBy:  NewPersonResponse(attachment.UploadedBy),
		CreatedAt:   attachment.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// NewHistoryResponse translates a history entry.
func NewHistoryResponse(input services.HistoryEntry) HistoryResponse {
	return HistoryResponse{
		ID:        input.ID,
		Event:     input.Event,
		FromState: input.FromState,
		ToState:   input.ToState,
		Detail:    input.Detail,
		Actor:     NewPersonResponse(input.Actor),
		CreatedAt: input.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// NewTicketDetailResponse translates a ticket with everything hanging from it.
func NewTicketDetailResponse(detail services.Detail) TicketDetailResponse {
	response := TicketDetailResponse{
		Ticket:      NewTicketResponse(detail.Ticket),
		Comments:    make([]CommentResponse, 0, len(detail.Comments)),
		Attachments: make([]AttachmentResponse, 0, len(detail.Attachments)),
		History:     make([]HistoryResponse, 0, len(detail.History)),
		Observers:   make([]ObserverResponse, 0, len(detail.Observers)),
		Capabilities: CapabilitiesResponse{
			AIWriting:         detail.Capabilities.AIWriting,
			CanComment:        detail.Capabilities.CanComment,
			CanEdit:           detail.Capabilities.CanEdit,
			CanAssign:         detail.Capabilities.CanAssign,
			CanChangeState:    detail.Capabilities.CanChangeState,
			CanChangePriority: detail.Capabilities.CanChangePriority,
			CanManageTags:     detail.Capabilities.CanManageTags,
		},
	}

	for _, comment := range detail.Comments {
		response.Comments = append(response.Comments, NewCommentResponse(comment))
	}
	for _, attachment := range detail.Attachments {
		response.Attachments = append(response.Attachments, NewAttachmentResponse(attachment))
	}
	for _, input := range detail.History {
		response.History = append(response.History, NewHistoryResponse(input))
	}
	for _, observer := range detail.Observers {
		response.Observers = append(response.Observers, NewObserverResponse(observer))
	}

	return response
}

// NewObserverTicketResponse translates the ticket of the add-observer response: the ticket as
// in the view and, with it, the observer list already in place (docs/modules/tickets.md, section 5).
func NewObserverTicketResponse(ticket services.Ticket, observers []services.Observer) ObserverTicketResponse {
	response := ObserverTicketResponse{
		TicketResponse: NewTicketResponse(ticket),
		Observers:      make([]ObserverResponse, 0, len(observers)),
	}

	for _, observer := range observers {
		response.Observers = append(response.Observers, NewObserverResponse(observer))
	}

	return response
}

// NewObserverResponse translates an observer. The `id` that comes out is the **account's**, which is what
// is used to remove them (docs/modules/tickets.md, section 5).
func NewObserverResponse(observer services.Observer) ObserverResponse {
	response := ObserverResponse{
		AddedBy:   newObserverPersonResponse(observer.AddedBy),
		CreatedAt: observer.CreatedAt.UTC().Format(time.RFC3339),
	}

	if observer.Account != nil {
		response.ID = observer.Account.ID
		response.Account = newObserverPersonResponse(observer.Account)
	}

	return response
}

// newObserverPersonResponse is an account without email: whoever writes in a ticket has no reason to
// hand out their address, and an observer's view only needs the name and the role.
func newObserverPersonResponse(account *auth.Account) *PersonResponse {
	if account == nil {
		return nil
	}

	return &PersonResponse{
		ID:       account.ID,
		Name:     account.Name,
		LastName: account.LastName,
		Role:     account.Role,
	}
}

// NewTicketsResponse translates an inbox page.
func NewTicketsResponse(page services.Page) TicketsResponse {
	tickets := make([]TicketResponse, 0, len(page.Tickets))
	for _, ticket := range page.Tickets {
		tickets = append(tickets, NewTicketResponse(ticket))
	}

	return TicketsResponse{
		Tickets: tickets,
		Total:   page.Total,
		Page:    page.Page,
		PerPage: page.PerPage,
	}
}

// date writes a date in ISO, or nothing if there is none.
func date(momento *time.Time) string {
	if momento == nil {
		return ""
	}

	return momento.UTC().Format(time.RFC3339)
}

// NewCategoryResponse translates a category for inside a ticket.
func NewCategoryResponse(category *services.Category) *CategoryResponse {
	if category == nil {
		return nil
	}

	return &CategoryResponse{ID: category.ID, DevelopmentOnly: category.DevelopmentOnly, Name: category.Name, Active: category.Active}
}

// NewCategoryCatalogResponse translates a catalog category with its ticket count.
func NewCategoryCatalogResponse(category services.CategoryWithCount) CategoryCatalogResponse {
	subcategories := make([]SubcategoryCatalogResponse, 0, len(category.Subcategories))
	for _, subcategory := range category.Subcategories {
		subcategories = append(subcategories, NewSubcategoryCatalogResponse(subcategory))
	}

	return CategoryCatalogResponse{
		CategoryResponse: CategoryResponse{
			ID:              category.ID,
			DevelopmentOnly: category.DevelopmentOnly,
			Name:            category.Name,
			Active:          category.Active,
		},
		Tickets:       category.Tickets,
		Subcategories: subcategories,
	}
}

// NewSubcategoryResponse translates a subcategory for inside a ticket.
func NewSubcategoryResponse(subcategory *services.Subcategory) *SubcategoryResponse {
	if subcategory == nil {
		return nil
	}

	return &SubcategoryResponse{
		ID:         subcategory.ID,
		CategoryID: subcategory.CategoryID,
		Name:       subcategory.Name,
		Active:     subcategory.Active,
	}
}

// NewSubcategoryCatalogResponse translates a catalog subcategory with its ticket count.
func NewSubcategoryCatalogResponse(subcategory services.SubcategoryWithCount) SubcategoryCatalogResponse {
	return SubcategoryCatalogResponse{
		SubcategoryResponse: SubcategoryResponse{
			ID:         subcategory.ID,
			CategoryID: subcategory.CategoryID,
			Name:       subcategory.Name,
			Active:     subcategory.Active,
		},
		Tickets: subcategory.Tickets,
	}
}

// NewCategoriesResponse translates the entire catalog.
func NewCategoriesResponse(categories []services.CategoryWithCount) CategoriesResponse {
	response := CategoriesResponse{Categories: make([]CategoryCatalogResponse, 0, len(categories))}
	for _, category := range categories {
		response.Categories = append(response.Categories, NewCategoryCatalogResponse(category))
	}

	return response
}

// NewTagsResponse translates the catalog tags.
func NewTagsResponse(tags []services.TagCount) TagsResponse {
	response := TagsResponse{Tags: make([]TagResponse, 0, len(tags))}
	for _, tag := range tags {
		response.Tags = append(response.Tags, NewTagResponse(tag))
	}

	return response
}

// NewTagResponse translates a catalog tag, with its ticket count.
func NewTagResponse(tag services.TagCount) TagResponse {
	return TagResponse{
		ID:         tag.ID,
		Tag:        tag.Tag,
		Tickets:    tag.Tickets,
		CategoryID: tag.CategoryID,
	}
}

// tags leaves the list as a JSON array: empty is `[]` and not `null`, so that the screen does not
// have to distinguish “there is none” from “it has not arrived”.
func tags(tags []string) []string {
	if tags == nil {
		return []string{}
	}

	return tags
}

func newTicketLink(link *services.TicketLink) *TicketLinkResponse {
	if link == nil {
		return nil
	}
	return &TicketLinkResponse{ID: link.ID, Number: link.Number}
}

func NewTicketTypeResponse(t services.TicketTypeInfo) TicketTypeResponse {
	return TicketTypeResponse{Code: t.Code, Prefix: t.Prefix, Active: t.Active, IsDefault: t.IsDefault}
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
	PausedReason     string `json:"pausedReason,omitempty"`
}

func NewSLAResponse(s *services.SLAStatus) *SLAResponse {
	if s == nil {
		return nil
	}
	return &SLAResponse{
		TotalSeconds: s.TotalSeconds, RemainingSeconds: s.RemainingSeconds,
		Notice1Seconds: s.Notice1Seconds, Notice2Seconds: s.Notice2Seconds,
		Notice1Sent: s.Notice1Sent, Notice2Sent: s.Notice2Sent, Paused: s.Paused,
		Finalized: s.Finalized, PausedReason: s.PausedReason,
	}
}
