// Package dtos defines what enters and what leaves through the users module API.
package dtos

import (
	"time"

	"catalina-support/backend/modules/users/services"
	"catalina-support/backend/shared/auth"
)

// CreateUserRequest is what arrives to create an account.
type CreateUserRequest struct {
	Name     string `json:"name"`
	LastName string `json:"lastName"`
	Email    string `json:"email"`
	Role     string `json:"role"`
	IsAdmin  bool   `json:"isAdmin"`
	Origin   string `json:"origin"`
	// ExternalID only makes sense on directory accounts.
	ExternalID string `json:"externalId"`
}

type DirectoryCreateRequest struct {
	Username    string `json:"username"`
	Role        string `json:"role"`
	IsAdmin     bool   `json:"isAdmin"`
	ConfirmLink bool   `json:"confirmLink"`
}

type DirectoryPersonResponse struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	LastName string `json:"lastName"`
	Email    string `json:"email"`
}

type DirectorySearchResponse struct {
	Users []DirectoryPersonResponse `json:"users"`
}

// UserResponse is an account as the frontend sees it.
//
// It is **the same object** returned by `auth` at login and in `me`, plus the profile data that does
// matter here (docs/modules/auth.md, decision 20).
type UserResponse struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	LastName    string `json:"lastName"`
	Email       string `json:"email"`
	Role        string `json:"role"`
	IsAdmin     bool   `json:"isAdmin"`
	Origin      string `json:"origin"`
	IsActive    bool   `json:"isActive"`
	HasPassword bool   `json:"hasPassword"`
	ExternalID  string `json:"externalId,omitempty"`
	LastLoginAt string `json:"lastLoginAt,omitempty"`
}

// UserEnvelope is the response of the creation, of the link resend and of the actions on an account.
type UserEnvelope struct {
	User UserResponse `json:"user"`
	// Invited says whether the link email has been launched. It is useful information for whoever
	// creates the account: if it is `false` and the account is local, it has to be launched again.
	Invited bool `json:"invited,omitempty"`
	// Warnings are notices about something that **has been done**, but is worth knowing. They travel
	// as keys, like errors, and the frontend translates them.
	Warnings        []string             `json:"warnings,omitempty"`
	AdminEvents     []AdminEventResponse `json:"adminEvents,omitempty"`
	LastNormalAdmin bool                 `json:"lastNormalAdmin,omitempty"`
}

type AdminEventResponse struct {
	ID           int64  `json:"id"`
	Action       string `json:"action"`
	Actor        string `json:"actor"`
	CreatedAt    string `json:"createdAt"`
	Acknowledged bool   `json:"acknowledged"`
}

// UsersResponse is the list of accounts, with what pagination needs.
type UsersResponse struct {
	Users            []UserResponse `json:"users"`
	Total            int64          `json:"total"`
	Page             int            `json:"page"`
	PerPage          int            `json:"perPage"`
	DirectoryEnabled bool           `json:"directoryEnabled"`
}

// UpdateUserRequest is what arrives when changing an account.
//
// The fields are pointers because "do not touch it" has to be distinguished from "leave it empty": a
// `PATCH` that does not send the role is not saying the account should be left without a role.
type UpdateUserRequest struct {
	Name     *string `json:"name"`
	LastName *string `json:"lastName"`
	Email    *string `json:"email"`
	Role     *string `json:"role"`
	IsAdmin  *bool   `json:"isAdmin"`
	IsActive *bool   `json:"isActive"`
}

// UpdateProfileRequest is what anyone can change in their own profile: their name and their last
// names, and nothing else (docs/modules/users.md, section 8).
type UpdateProfileRequest struct {
	Name     *string `json:"name"`
	LastName *string `json:"lastName"`
}

// OriginRequest is the change of origin of an account.
type OriginRequest struct {
	Origin string `json:"origin"`
	// ExternalID is the identifier in the directory, when the new origin is a directory one.
	ExternalID string `json:"externalId"`
}

// NewUsersResponse builds the list that is shown.
func NewUsersResponse(page services.Page) UsersResponse {
	users := make([]UserResponse, 0, len(page.Accounts))
	for _, account := range page.Accounts {
		users = append(users, NewUserResponse(account))
	}

	return UsersResponse{
		Users:   users,
		Total:   page.Total,
		Page:    page.Page,
		PerPage: page.PerPage,
	}
}

// NewUserResponse builds the account that is shown.
func NewUserResponse(account auth.Account) UserResponse {
	response := UserResponse{
		ID:          account.ID,
		Name:        account.Name,
		LastName:    account.LastName,
		Email:       account.Email,
		Role:        account.Role,
		IsAdmin:     account.IsAdmin,
		Origin:      account.Origin,
		IsActive:    account.IsActive,
		HasPassword: account.HasPassword(),
		ExternalID:  account.ExternalID,
	}

	if account.LastLoginAt != nil {
		response.LastLoginAt = account.LastLoginAt.UTC().Format(time.RFC3339)
	}

	return response
}
