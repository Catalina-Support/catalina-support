// Package services contains the rules of the users module: what a valid creation is, who can create
// what, how the role is changed and how an account is deactivated.
package services

import (
	"errors"
	"net/mail"
	"strings"
	"time"

	"catalina-support/backend/modules/users/repositories"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/config"
)

// The error keys of the module, as they travel to the frontend (docs/modules/users.md, section 9).
var (
	ErrNameRequired      = errors.New("users.name.required")
	ErrAccountInactive   = errors.New("users.accountInactive")
	ErrEmailInvalid      = errors.New("users.email.invalid")
	ErrEmailDuplicated   = errors.New("users.email.duplicated")
	ErrRoleNotAllowed    = errors.New("users.role.notAllowed")
	ErrOriginUnknown     = errors.New("users.origin.unknown")
	ErrDirectoryNotFound = errors.New("users.directory.notFound")
	// ErrPasswordNotLocal: a change has been requested for the password of an account that **is not
	// local**. With Active Directory or Keycloak the password is checked by the directory, so a link
	// of ours would be of no use (decision of the person in charge, 2026-09-29).
	ErrPasswordNotLocal = errors.New("users.password.notLocal")
	// ErrOriginByDirectory: directory accounts are not created or changed by hand. It is not a
	// rejection for not being able to check it —that can already be done—, it is that **it is not
	// needed and must not be done**: whoever is in the directory signs in alone and their account is
	// created, linked or brought up to date on that first sign-in
	// (docs/modules/users.md, section 5, point 4).
	ErrOriginByDirectory = errors.New("users.origin.byDirectory")
	// ErrDirectoryActivatesItself: reactivating a Keycloak account by hand. Its path **reactivates
	// itself** on sign-in, and asking Keycloak whether that person is still there would require a
	// service account in the realm for a button that is not needed
	// (docs/modules/users.md, section 5, point 4).
	ErrDirectoryActivatesItself = errors.New("users.directory.activatesItself")
	// ErrDirectoryUnavailable: it cannot be checked with the directory right now, or this installation
	// has none connected. It is a 503: the failure is not the requester's.
	ErrDirectoryUnavailable      = errors.New("users.directory.unavailable")
	ErrDirectoryQueryShort       = errors.New("users.directory.queryShort")
	ErrDirectoryLinkConfirmation = errors.New("users.directory.linkConfirmation")
	ErrDirectoryAlreadyExists    = errors.New("users.directory.alreadyExists")
)

// PasswordLinks is what this module needs from `auth`: issuing the link and sending the email.
//
// `users` creates the account; the link and the email belong to `auth`, which is the one that knows
// about passwords and tokens, and `auth` asks `mail` for them, which has the text
// (docs/modules/users.md, section 5).
//
// It is declared **here, in the consumer**, and `auth` implements it without knowing this interface
// exists: that way neither of the two modules imports the other and there is no cycle that does not
// compile. What joins them is `main.go` (docs/architecture.md, section 4).
type PasswordLinks interface {
	// Invite issues the invitation link (24 hours) and sends the email.
	Invite(account auth.Account, requestedBy *int64) error
	// Recovery issues the recovery link (1 hour) and sends the email.
	Recovery(account auth.Account, requestedBy *int64) error
}

// AccountWelcome is what this module needs from `auth` when an Administrator creates a directory
// account: the welcome email with the help desk address. It is declared here, in the consumer, and
// `auth` implements it without knowing this interface exists.
type AccountWelcome interface {
	Welcome(account auth.Account)
}

// Directory is what this module needs from the organization directory, and **it is declared here**,
// in the consumer, like `PasswordLinks`: that way `users` does not import `auth` and it is `auth` that
// implements this interface without knowing it exists (docs/architecture.md, section 4).
type Directory interface {
	// Knows says whether the directory still knows someone with that email. It is what is needed to
	// reactivate an AD account without giving back access it could not use
	// (docs/modules/users.md, section 5, point 4).
	Knows(email string) (bool, error)
}

type DirectorySearch interface {
	SearchDirectory(query string, partial bool, limit int) ([]auth.DirectoryAccount, error)
	DirectoryEnabled() bool
}

// KeycloakSearch is what the accounts module needs to check an external Keycloak account without
// creating it. It is declared here in the consumer; `auth` implements it.
type KeycloakSearch interface {
	FindKeycloakUser(email string) (auth.DirectoryAccount, bool, error)
	SearchKeycloakUsers(query string, limit int) ([]auth.DirectoryAccount, error)
}

// Access is what this module needs from `settings`: the current sign-in method. It is declared here,
// in the consumer, and `settings` implements it without knowing this package.
type Access interface {
	Access() (config.Access, error)
}

func (s *Service) DirectoryEnabled() bool {
	buscador, ok := s.directory.(DirectorySearch)
	return ok && buscador.DirectoryEnabled()
}

// Service is the accounts.
type Service struct {
	repo      *repositories.UserRepository
	links     PasswordLinks
	welcome   AccountWelcome
	directory Directory
	keycloak  KeycloakSearch
	access    Access
}

// NewService builds the service.
//
// The links are connected later with `SetPasswordLinks`, because `auth` in turn needs the accounts to
// sign in: the two modules need each other and someone has to break the cycle. It is broken here, in
// the only place where there is no other option (docs/architecture.md, section 4).
func NewService(repo *repositories.UserRepository) *Service {
	return &Service{repo: repo}
}

// SetPasswordLinks connects the password module. It is called once, at startup.
func (s *Service) SetPasswordLinks(links PasswordLinks) { s.links = links }

// SetWelcome connects the account emails of `auth`. It is called once, at startup.
func (s *Service) SetWelcome(welcome AccountWelcome) { s.welcome = welcome }

// SetDirectory connects the organization directory, which is what is needed to check that an AD
// account is still there before reactivating it. Without it, that path does not exist and the
// reactivation of an AD account is rejected saying it cannot be checked.
func (s *Service) SetDirectory(directory Directory) { s.directory = directory }

// SetKeycloak connects the external Keycloak lookup used by ticket requester creation.
func (s *Service) SetKeycloak(keycloak KeycloakSearch) { s.keycloak = keycloak }

// SetAccess connects the sign-in settings: the creation of a requester from a ticket needs to know
// whether the installation signs in with local accounts, with AD or with Keycloak.
func (s *Service) SetAccess(access Access) { s.access = access }

func (s *Service) SearchDirectory(query string) ([]auth.DirectoryAccount, error) {
	query = strings.TrimSpace(query)
	if len([]rune(query)) < 3 {
		return nil, ErrDirectoryQueryShort
	}
	buscador, ok := s.directory.(DirectorySearch)
	if !ok {
		return nil, ErrDirectoryUnavailable
	}
	people, err := buscador.SearchDirectory(query, true, 20)
	if err != nil {
		return nil, ErrDirectoryUnavailable
	}
	return people, nil
}

// CreateFromDirectory queries the selection again and never trusts the personal data from the browser.
// The account is left active and without a local password.
func (s *Service) CreateFromDirectory(username, role string, isAdmin, confirmLink bool, actor auth.Identity) (auth.Account, error) {
	username, role = strings.TrimSpace(username), strings.TrimSpace(role)
	if !auth.RoleIsValid(role) || !CanAssignRole(actor, role) ||
		(isAdmin && (!actor.IsAdministrator() || (role != auth.RoleSupport && role != auth.RoleDevelopment))) {
		return auth.Account{}, ErrRoleNotAllowed
	}
	buscador, ok := s.directory.(DirectorySearch)
	if !ok {
		return auth.Account{}, ErrDirectoryUnavailable
	}
	people, err := buscador.SearchDirectory(username, false, 20)
	if err != nil {
		return auth.Account{}, ErrDirectoryUnavailable
	}
	var data auth.DirectoryAccount
	for _, person := range people {
		if strings.EqualFold(person.Username, username) {
			data = person
			break
		}
	}
	if data.ExternalID == "" {
		return auth.Account{}, ErrDirectoryNotFound
	}
	if _, err := s.repo.FindByExternalID(auth.OriginAD, data.ExternalID); err == nil {
		return auth.Account{}, ErrDirectoryAlreadyExists
	} else if !errors.Is(err, repositories.ErrUserNotFound) {
		return auth.Account{}, err
	}
	existing, err := s.repo.FindByEmail(data.Email)
	enlace := false
	if err == nil {
		if existing.Origin != auth.OriginLocal {
			return auth.Account{}, ErrEmailDuplicated
		}
		if !confirmLink {
			return auth.Account{}, ErrDirectoryLinkConfirmation
		}
		enlace = true
	} else if !errors.Is(err, repositories.ErrUserNotFound) {
		return auth.Account{}, err
	}
	account, err := s.UpsertFromDirectory(data)
	if err != nil {
		return auth.Account{}, err
	}
	if account.Role != role || account.IsAdmin != isAdmin {
		if err := s.repo.UpdateFields(account.ID, map[string]any{"role": role, "is_admin": isAdmin}); err != nil {
			return auth.Account{}, err
		}
		account, err = s.ByID(account.ID)
		if err != nil {
			return auth.Account{}, err
		}
	}
	action := "created"
	if enlace {
		action = "linked"
	}
	if err := s.repo.RecordDirectoryEvent(account.ID, actorID(actor), actor.FullName(), action); err != nil {
		return auth.Account{}, err
	}

	// **The welcome goes only to a new account**: a linked local account already knows the help
	// desk, and the account created on first sign-in is already in. It is best-effort: the account
	// exists even if the mailer cannot send.
	if !enlace && s.welcome != nil {
		s.welcome.Welcome(account)
	}

	return account, nil
}

// CreateInput is what arrives to create an account.
type CreateInput struct {
	Name     string
	LastName string
	Email    string
	Role     string
	IsAdmin  bool
	Origin   string
	// ExternalID is only used on directory accounts, and it is resolved by whoever creates them.
	ExternalID string
}

// Create creates an account and, if it is local, sends it the link to set the password.
//
// The creation rules are in `docs/modules/users.md`, section 5.
func (s *Service) Create(input CreateInput, actor auth.Identity) (auth.Account, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.LastName = strings.TrimSpace(input.LastName)
	input.Email = strings.TrimSpace(input.Email)
	input.Role = strings.TrimSpace(input.Role)
	input.Origin = strings.TrimSpace(input.Origin)

	if input.Name == "" || input.LastName == "" {
		return auth.Account{}, ErrNameRequired
	}
	if !EmailIsValid(input.Email) {
		return auth.Account{}, ErrEmailInvalid
	}
	// The role has to exist **and** be among those that role can hand out.
	if !auth.RoleIsValid(input.Role) || !CanAssignRole(actor, input.Role) ||
		(input.IsAdmin && (!actor.IsAdministrator() || (input.Role != auth.RoleSupport && input.Role != auth.RoleDevelopment))) {
		return auth.Account{}, ErrRoleNotAllowed
	}
	if !auth.OriginIsValid(input.Origin) {
		return auth.Account{}, ErrOriginUnknown
	}
	// And now that the origin is known to exist: **directory accounts are not created by hand**.
	// Whoever is in the directory signs in alone and their account is born on that first sign-in, with
	// what the directory says; creating it here ahead of time would be an account with another
	// place's password and data that ages (docs/modules/users.md, section 5, point 4). The person in
	// charge decided it on 2026-09-25: nobody creates anyone who is in the directory.
	if input.Origin != auth.OriginLocal {
		return auth.Account{}, ErrOriginByDirectory
	}
	// The language is global. The personal value from older clients is ignored and is kept in this
	// column only while migration 1.0 finishes removing it.
	repetido, err := s.repo.EmailExists(input.Email, 0)
	if err != nil {
		return auth.Account{}, err
	}
	if repetido {
		return auth.Account{}, ErrEmailDuplicated
	}

	user := &repositories.User{
		Name:     input.Name,
		LastName: input.LastName,
		Email:    input.Email,
		Role:     input.Role,
		IsAdmin:  input.IsAdmin,
		Origin:   input.Origin,
		IsActive: true,
	}
	if input.ExternalID != "" {
		user.ExternalID = &input.ExternalID
	}

	if err := s.repo.Create(user); err != nil {
		return auth.Account{}, err
	}

	account := user.Account()

	// A directory account receives no email: its password is the domain one. A local one cannot sign
	// in until it sets its own, so the link is part of the creation
	// (docs/modules/users.md, section 5).
	if account.Origin == auth.OriginLocal {
		if s.links == nil {
			// Without anyone to issue the link, the account is left unable to sign in and nobody
			// finds out. It fails in plain sight instead of leaving a mute account.
			return account, errors.New("no hay módulo de contraseñas conectado: no se puede mandar el enlace de alta")
		}
		if err := s.links.Invite(account, actorID(actor)); err != nil {
			// The account already exists: the email can be launched again from the list
			// (docs/modules/users.md, section 5, point 6).
			return account, err
		}
	}

	return account, nil
}

// SendInviteAgain launches the account link again: the creation and the recovery are the same link,
// and it is the way out for whoever did not receive the first email.
func (s *Service) SendInviteAgain(id int64, actor auth.Identity) (auth.Account, error) {
	account, err := s.ByID(id)
	if err != nil {
		return auth.Account{}, err
	}

	if !account.IsActive {
		// A link for someone who cannot sign in is a false promise: they would set the password and
		// still be outside, without understanding why (docs/modules/users.md, section 5, point 5).
		return auth.Account{}, ErrAccountInactive
	}

	if account.Origin != auth.OriginLocal {
		// **The password is only ours on local accounts** (decision of the person in charge,
		// 2026-09-29): with the directory or Keycloak someone else checks it, and changing it from here
		// would be a false promise. The screen no longer offers the button; this guarantees it through
		// the API as well.
		return auth.Account{}, ErrPasswordNotLocal
	}

	if s.links == nil {
		return auth.Account{}, errors.New("no hay módulo de contraseñas conectado: no se puede mandar el enlace")
	}

	// If they have never signed in, the link is the invitation one, which lasts 24 hours; if they
	// already have a password, it is the recovery one, which lasts 1 hour. `auth` decides that; here it
	// is only requested.
	if account.HasPassword() {
		err = s.links.Recovery(account, actorID(actor))
	} else {
		err = s.links.Invite(account, actorID(actor))
	}
	if err != nil {
		return auth.Account{}, err
	}

	return account, nil
}

// ByID returns an account by its identifier.
func (s *Service) ByID(id int64) (auth.Account, error) {
	user, err := s.repo.FindByID(id)
	if errors.Is(err, repositories.ErrUserNotFound) {
		return auth.Account{}, auth.ErrAccountNotFound
	}
	if err != nil {
		return auth.Account{}, err
	}

	return user.Account(), nil
}

// ByIDs returns several accounts at once, each with its identifier.
//
// It is what avoids asking one by one when a screen shows twenty-five tickets with their requester and
// their assignee: one query instead of fifty.
func (s *Service) ByIDs(ids []int64) (map[int64]auth.Account, error) {
	if len(ids) == 0 {
		return map[int64]auth.Account{}, nil
	}

	// Repeated identifiers are requested only once: in a ticket list the same technician appears in
	// many rows.
	unicos := make([]int64, 0, len(ids))
	vistos := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id == 0 || vistos[id] {
			continue
		}
		vistos[id] = true
		unicos = append(unicos, id)
	}

	users, err := s.repo.FindByIDs(unicos)
	if err != nil {
		return nil, err
	}

	accounts := make(map[int64]auth.Account, len(users))
	for _, user := range users {
		accounts[user.ID] = user.Account()
	}

	return accounts, nil
}

// ActiveByRole is the active accounts with that role.
//
// Two things that are not from this module use it: the `tickets` shift assignment, which needs to know
// who is on duty, and its list of possible assignees.
func (s *Service) ActiveByRole(role string) ([]auth.Account, error) {
	if !auth.RoleIsValid(role) {
		return nil, ErrRoleNotAllowed
	}

	users, err := s.repo.FindActiveByRole(role)
	if err != nil {
		return nil, err
	}

	accounts := make([]auth.Account, 0, len(users))
	for _, user := range users {
		accounts = append(accounts, user.Account())
	}

	return accounts, nil
}

// ByEmail returns an account by its email, without distinguishing case.
func (s *Service) ByEmail(email string) (auth.Account, error) {
	user, err := s.repo.FindByEmail(email)
	if errors.Is(err, repositories.ErrUserNotFound) {
		return auth.Account{}, auth.ErrAccountNotFound
	}
	if err != nil {
		return auth.Account{}, err
	}

	return user.Account(), nil
}

// SetPasswordHash leaves the account with that already hashed password.
func (s *Service) SetPasswordHash(id int64, hash string) error {
	err := s.repo.UpdatePasswordHash(id, hash)
	if errors.Is(err, repositories.ErrUserNotFound) {
		return auth.ErrAccountNotFound
	}
	return err
}

// TouchLastLogin records the last sign-in.
func (s *Service) TouchLastLogin(id int64) error {
	err := s.repo.TouchLastLogin(id, time.Now())
	if errors.Is(err, repositories.ErrUserNotFound) {
		return auth.ErrAccountNotFound
	}
	return err
}

func (s *Service) AdminEvents(userID int64, pendingOnly bool) ([]repositories.AdminEvent, error) {
	return s.repo.AdminEvents(userID, pendingOnly)
}

func (s *Service) IsLastActiveAdmin(account auth.Account) (bool, error) {
	if !account.IsAdmin || !account.IsActive {
		return false, nil
	}
	total, err := s.repo.CountActiveAdmins()
	return total == 1, err
}

func (s *Service) AcknowledgeAdminEvent(eventID int64, actor auth.Identity) error {
	if actor.Factory {
		return auth.ErrAccountNotFound
	}
	err := s.repo.AcknowledgeAdminEvent(actor.ID, eventID)
	if errors.Is(err, repositories.ErrUserNotFound) {
		return auth.ErrAccountNotFound
	}
	return err
}

// CanAssignRole says whether whoever creates the account can hand out that role: Support only creates
// users, and handing out support, development or administrator is an Administrator's job
// (docs/users-and-permissions.md, section 3).
func CanAssignRole(actor auth.Identity, role string) bool {
	if actor.IsAdministrator() {
		return true
	}
	return actor.Can(auth.RoleSupport) && role == auth.RoleUser
}

// EmailIsValid checks the shape of the email, nothing more: an address that really exists is only
// known by sending something to it, and that is exactly what the creation does.
//
// **It judges, it does not clean**: if it arrives with spaces or line breaks around it, it says no.
// Whoever trims is the creation, before calling here, so pasting an email with a space behind still
// works; what cannot happen is a line break ending up stored in the table.
func EmailIsValid(email string) bool {
	if email == "" || email != strings.TrimSpace(email) {
		return false
	}
	if strings.ContainsAny(email, " \t\n\r") {
		return false
	}

	address, err := mail.ParseAddress(email)
	if err != nil {
		return false
	}

	// `ParseAddress` accepts `Name <a@b>`, and here only the bare address is valid.
	if address.Address != email {
		return false
	}

	arroba := strings.LastIndex(email, "@")
	if arroba <= 0 || arroba == len(email)-1 {
		return false
	}

	// With a dot in the domain: `ana@localhost` is not an email that can be written to.
	return strings.Contains(email[arroba+1:], ".")
}

// actorID is who causes the action, or nothing if it is the factory account, which is not in the table.
func actorID(actor auth.Identity) *int64 {
	if actor.Factory || actor.ID == 0 {
		return nil
	}
	return &actor.ID
}
