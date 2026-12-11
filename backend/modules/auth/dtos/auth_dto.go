// Package dtos defines what enters and what leaves through the auth module API.
package dtos

import (
	"time"

	"catalina-support/backend/shared/auth"
)

// UserResponse is the account as the frontend sees it.
//
// **It is the same object at login and in `me`**: having two ways to describe someone is the sure
// way for them to say different things one day (docs/modules/auth.md, decision 20).
type UserResponse struct {
	ID               int64  `json:"id"`
	Name             string `json:"name"`
	LastName         string `json:"lastName"`
	Email            string `json:"email"`
	Role             string `json:"role"`
	IsAdmin          bool   `json:"isAdmin"`
	CanCreateTickets bool   `json:"canCreateTickets"`
	Origin           string `json:"origin"`
	// Factory distinguishes the factory account, which is not in the database and cannot be touched.
	Factory     bool                 `json:"factory"`
	AdminEvents []AdminEventResponse `json:"adminEvents,omitempty"`
}

type AdminEventResponse struct {
	ID        int64  `json:"id"`
	Action    string `json:"action"`
	Actor     string `json:"actor"`
	CreatedAt string `json:"createdAt"`
}

// NewUserResponse builds the account that is shown.
func NewUserResponse(identity auth.Identity) UserResponse {
	response := UserResponse{
		ID:               identity.ID,
		Name:             identity.Name,
		LastName:         identity.LastName,
		Email:            identity.Email,
		Role:             identity.Role,
		IsAdmin:          identity.IsAdministrator(),
		CanCreateTickets: identity.Can(auth.RoleUser, auth.RoleSupport, auth.RoleDevelopment, auth.RoleAdministrator),
		Origin:           identity.Origin,
		Factory:          identity.Factory,
	}
	if event := identity.AdminEvent; event != nil {
		response.AdminEvents = []AdminEventResponse{{
			ID: event.ID, Action: event.Action, Actor: event.Actor, CreatedAt: event.CreatedAt,
		}}
	}
	return response
}

// MethodsResponse says how the installation is entered.
//
// It carries the method name —`local`, `ad` or `keycloak`— and also which of the three paths is open,
// because the screen does not need to know the names: with the AD method you still enter through the
// same email and password form, and with the Keycloak one there is no form.
type MethodsResponse struct {
	Method   string `json:"method"`
	Local    bool   `json:"local"`
	AD       bool   `json:"ad"`
	Keycloak bool   `json:"keycloak"`
}

// LoginRequest is what arrives when signing in. **A single field**, which also accepts `admin` for
// the factory account (docs/modules/auth.md, decision 19).
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginResponse is the token, when it expires and who the person is.
type LoginResponse struct {
	Token     string       `json:"token"`
	ExpiresAt string       `json:"expiresAt"`
	User      UserResponse `json:"user"`
}

// MeResponse is the session that is still alive.
type MeResponse struct {
	User UserResponse `json:"user"`
}

// StatusResponse is the response for what returns nothing else.
type StatusResponse struct {
	Status string `json:"status"`
}

// Ok is the "everything went well".
func Ok() StatusResponse { return StatusResponse{Status: "ok"} }

// ForgotRequest asks for the recovery link.
type ForgotRequest struct {
	Email string `json:"email"`
}

// ResetRequest sets the password with the link token.
type ResetRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// ChangeRequest changes one's own password, with the current one.
type ChangeRequest struct {
	CurrentPassword string `json:"currentPassword"`
	Password        string `json:"password"`
}

// NewLoginResponse builds the login response.
func NewLoginResponse(token string, expiresAt time.Time, identity auth.Identity) LoginResponse {
	return LoginResponse{
		Token:     token,
		ExpiresAt: expiresAt.UTC().Format(time.RFC3339),
		User:      NewUserResponse(identity),
	}
}
