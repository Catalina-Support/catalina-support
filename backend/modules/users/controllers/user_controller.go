// Package controllers is the HTTP layer of the users module. Permissions are set by the middleware on
// the route, and the creation rules live in the service (docs/modules/users.md, section 5).
package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/juanky-estevez/go-logs"

	"catalina-support/backend/modules/users/dtos"
	"catalina-support/backend/modules/users/repositories"
	"catalina-support/backend/modules/users/services"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/httpx"
)

// KeyInternal is what is returned when the failure is ours.
const KeyInternal = "error interno"

// UserController handles the account endpoints.
type UserController struct {
	service *services.Service
}

// NewUserController builds the controller.
func NewUserController(service *services.Service) *UserController {
	return &UserController{service: service}
}

// Create creates an account.
//
// If it is local, the invitation link goes out in the background: **the account is already created**
// even if the email fails, and another one can be launched from `POST /api/users/{id}/reset-password`
// (docs/modules/users.md, section 5).
func (c *UserController) Create(w http.ResponseWriter, r *http.Request) {
	var input dtos.CreateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	actor := auth.MustFromContext(r.Context())

	account, err := c.service.Create(services.CreateInput{
		Name:       input.Name,
		LastName:   input.LastName,
		Email:      input.Email,
		Role:       input.Role,
		IsAdmin:    input.IsAdmin,
		Origin:     input.Origin,
		ExternalID: input.ExternalID,
	}, actor)

	invitado := err == nil && account.Origin == auth.OriginLocal

	if err != nil {
		// If the failure was only sending the link, the account exists: it is said, instead of
		// leaving whoever creates it believing nothing was created and trying again.
		if account.ID != 0 && account.Origin == auth.OriginLocal {
			logs.LogWarning("la cuenta se creó pero el enlace de alta no salió: " + err.Error())
			httpx.WriteJSON(w, http.StatusCreated, dtos.UserEnvelope{
				User:     dtos.NewUserResponse(account),
				Invited:  false,
				Warnings: []string{"users.invite.failed"},
			})
			return
		}

		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, dtos.UserEnvelope{
		User:    dtos.NewUserResponse(account),
		Invited: invitado,
	})
}

func (c *UserController) SearchDirectory(w http.ResponseWriter, r *http.Request) {
	people, err := c.service.SearchDirectory(r.URL.Query().Get("q"))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	response := make([]dtos.DirectoryPersonResponse, 0, len(people))
	for _, p := range people {
		response = append(response, dtos.DirectoryPersonResponse{Username: p.Username, Name: p.Name, LastName: p.LastName, Email: p.Email})
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.DirectorySearchResponse{Users: response})
}

func (c *UserController) CreateDirectory(w http.ResponseWriter, r *http.Request) {
	var input dtos.DirectoryCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	account, err := c.service.CreateFromDirectory(input.Username, input.Role, input.IsAdmin, input.ConfirmLink, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dtos.UserEnvelope{User: dtos.NewUserResponse(account)})
}

// ResetPassword launches the link again: it is the way out for whoever did not receive the first one,
// and there is no need to delete and create anything again.
func (c *UserController) ResetPassword(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "users.notFound")
		return
	}

	actor := auth.MustFromContext(r.Context())

	account, err := c.service.SendInviteAgain(id, actor)
	if err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.UserEnvelope{
		User:    dtos.NewUserResponse(account),
		Invited: true,
	})
}

// List returns the list of accounts, with its filters and its pagination.
func (c *UserController) List(w http.ResponseWriter, r *http.Request) {
	filters := services.Filters{
		Role:   r.URL.Query().Get("role"),
		Origin: r.URL.Query().Get("origin"),
		Query:  r.URL.Query().Get("q"),
	}

	// `active` is a three-state filter: without it, all; with it, active or deactivated.
	if active := r.URL.Query().Get("active"); active != "" {
		value := active == "true"
		filters.IsActive = &value
	}

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	byPage, _ := strconv.Atoi(r.URL.Query().Get("perPage"))

	result, err := c.service.List(filters, page, byPage)
	if err != nil {
		c.fail(w, r, err)
		return
	}

	response := dtos.NewUsersResponse(result)
	response.DirectoryEnabled = c.service.DirectoryEnabled()
	httpx.WriteJSON(w, http.StatusOK, response)
}

// Show returns the profile of an account. It is for administrators: Support needs the list to find
// whoever reports, not anyone's profile (docs/modules/users.md, section 4).
func (c *UserController) Show(w http.ResponseWriter, r *http.Request) {
	id, ok := c.idOfThePath(w, r)
	if !ok {
		return
	}

	account, err := c.service.ByID(id)
	if err != nil {
		c.fail(w, r, err)
		return
	}

	events, err := c.service.AdminEvents(id, false)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	lastAdmin, err := c.service.IsLastActiveAdmin(account)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.UserEnvelope{
		User: dtos.NewUserResponse(account), AdminEvents: adminEventResponses(events), LastNormalAdmin: lastAdmin,
	})
}

func (c *UserController) PendingAdminEvents(w http.ResponseWriter, r *http.Request) {
	actor := auth.MustFromContext(r.Context())
	if actor.Factory {
		httpx.WriteJSON(w, http.StatusOK, []dtos.AdminEventResponse{})
		return
	}
	events, err := c.service.AdminEvents(actor.ID, true)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, adminEventResponses(events))
}

func (c *UserController) AcknowledgeAdminEvent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "users.notFound")
		return
	}
	if err := c.service.AcknowledgeAdminEvent(id, auth.MustFromContext(r.Context())); err != nil {
		c.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func adminEventResponses(events []repositories.AdminEvent) []dtos.AdminEventResponse {
	result := make([]dtos.AdminEventResponse, 0, len(events))
	for _, event := range events {
		result = append(result, dtos.AdminEventResponse{
			ID: event.ID, Action: event.Action, Actor: event.ActorLabel,
			CreatedAt: event.CreatedAt.UTC().Format(time.RFC3339), Acknowledged: event.AcknowledgedAt != nil,
		})
	}
	return result
}

// Update changes an account. Support can only change the name and last names, and the service checks
// it, since it is the one that sees which fields arrive.
func (c *UserController) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := c.idOfThePath(w, r)
	if !ok {
		return
	}

	var input dtos.UpdateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	account, err := c.service.Patch(id, services.PatchInput{
		Name:     input.Name,
		LastName: input.LastName,
		Email:    input.Email,
		Role:     input.Role,
		IsAdmin:  input.IsAdmin,
		IsActive: input.IsActive,
	}, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.UserEnvelope{User: dtos.NewUserResponse(account)})
}

// UpdateProfile changes one's own profile: the name, the last names and the language.
func (c *UserController) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	var input dtos.UpdateProfileRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	account, err := c.service.PatchOwn(services.PatchInput{
		Name:     input.Name,
		LastName: input.LastName,
	}, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.UserEnvelope{User: dtos.NewUserResponse(account)})
}

// Deactivate deactivates an account. It returns the notices about what has been done but is worth
// knowing.
func (c *UserController) Deactivate(w http.ResponseWriter, r *http.Request) {
	id, ok := c.idOfThePath(w, r)
	if !ok {
		return
	}

	account, notices, err := c.service.Deactivate(id, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.UserEnvelope{
		User:     dtos.NewUserResponse(account),
		Warnings: notices,
	})
}

// Activate reactivates an account.
func (c *UserController) Activate(w http.ResponseWriter, r *http.Request) {
	id, ok := c.idOfThePath(w, r)
	if !ok {
		return
	}

	account, err := c.service.Activate(id, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.UserEnvelope{User: dtos.NewUserResponse(account)})
}

// ChangeOrigin changes the origin of an account. It is one of the two dangerous actions of the module.
func (c *UserController) ChangeOrigin(w http.ResponseWriter, r *http.Request) {
	id, ok := c.idOfThePath(w, r)
	if !ok {
		return
	}

	var input dtos.OriginRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	account, err := c.service.ChangeOrigin(
		id,
		strings.TrimSpace(input.Origin),
		strings.TrimSpace(input.ExternalID),
		auth.MustFromContext(r.Context()),
	)
	if err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.UserEnvelope{User: dtos.NewUserResponse(account)})
}

// It reads the identifier from the address. If it is not a number, the account does not exist.
func (c *UserController) idOfThePath(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "users.notFound")
		return 0, false
	}

	return id, true
}

// fail translates the service error into the key and the code that correspond to it
// (docs/modules/users.md, section 9).
func (c *UserController) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, services.ErrNameRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "users.name.required")
	case errors.Is(err, services.ErrEmailInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "users.email.invalid")
	case errors.Is(err, services.ErrEmailDuplicated):
		httpx.WriteError(w, http.StatusConflict, "users.email.duplicated")
	case errors.Is(err, services.ErrAccountInactive):
		httpx.WriteError(w, http.StatusConflict, "users.accountInactive")
	case errors.Is(err, services.ErrPasswordNotLocal):
		// **The password is not ours** (decision of the person in charge, 2026-09-29): it is data
		// that does not apply to that account, so 422 with its key.
		httpx.WriteError(w, http.StatusUnprocessableEntity, "users.password.notLocal")
	case errors.Is(err, services.ErrOriginUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "users.origin.unknown")
	case errors.Is(err, services.ErrDirectoryNotFound):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "users.directory.notFound")
	case errors.Is(err, services.ErrOriginByDirectory):
		// Directory accounts are not created or changed by hand: the directory sets them when that
		// person signs in (docs/modules/users.md, section 5, point 4).
		httpx.WriteError(w, http.StatusUnprocessableEntity, "users.origin.byDirectory")
	case errors.Is(err, services.ErrDirectoryActivatesItself):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "users.directory.activatesItself")
	case errors.Is(err, services.ErrDirectoryUnavailable):
		// It could not be checked with the directory: it is a server failure and not the requester's.
		httpx.WriteError(w, http.StatusServiceUnavailable, "users.directory.unavailable")
	case errors.Is(err, services.ErrDirectoryQueryShort):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "users.directory.queryShort")
	case errors.Is(err, services.ErrDirectoryLinkConfirmation):
		httpx.WriteError(w, http.StatusConflict, "users.directory.linkConfirmation")
	case errors.Is(err, services.ErrDirectoryAlreadyExists):
		httpx.WriteError(w, http.StatusConflict, "users.directory.alreadyExists")
	case errors.Is(err, services.ErrSelfDeactivation):
		// Deactivating oneself is being out instantly and unable to come back.
		httpx.WriteError(w, http.StatusForbidden, "users.selfDeactivation")
	case errors.Is(err, services.ErrStateHasItsOwnAction):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "users.stateHasItsOwnAction")
	case errors.Is(err, services.ErrOriginInUse):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "users.origin.inUse")
	case errors.Is(err, services.ErrRoleNotAllowed):
		// A permission and not a typo: whoever receives it has asked for something that is not theirs
		// to do.
		httpx.WriteError(w, http.StatusForbidden, "users.role.notAllowed")
	case errors.Is(err, auth.ErrAccountNotFound):
		httpx.WriteError(w, http.StatusNotFound, "users.notFound")
	default:
		logs.LogError("error inesperado en users: " + err.Error())
		httpx.WriteError(w, http.StatusInternalServerError, KeyInternal)
	}
}
