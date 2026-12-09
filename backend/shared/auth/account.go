package auth

import (
	"errors"
	"time"
)

// The three account origins. They sit together with the roles because they are a closed value that
// travels to the database, the frontend and the three entry paths (docs/modules/users.md, section 2).
const (
	OriginLocal    = "local"
	OriginAD       = "ad"
	OriginKeycloak = "keycloak"
)

// Origins returns the three origins, to validate what comes from outside.
func Origins() []string { return []string{OriginLocal, OriginAD, OriginKeycloak} }

// OriginIsValid reports whether the origin is one of the three.
func OriginIsValid(origin string) bool {
	for _, known := range Origins() {
		if origin == known {
			return true
		}
	}
	return false
}

// Account is a complete account: what the `users` module stores and what `auth` needs to
// sign in, to change a password and to write an email.
//
// It lives in `shared` and not in either module for a structural reason: **both use it, and both
// declare interfaces that speak about it** (`Accounts` in `auth`, `PasswordLinks` in
// `users`). If it lived in one of them, the other would have to import it and the two modules would
// end up looking at each other in a circle, which does not compile in Go. `shared` is exactly the place for what belongs
// to no one (docs/architecture.md, section 4).
type Account struct {
	ID       int64
	Name     string
	LastName string
	Email    string
	// PasswordHash is empty when the account has no password: directory accounts never
	// have one, and local accounts do not have one until their owner sets it from the link.
	PasswordHash string
	Role         string
	IsAdmin      bool
	Origin       string
	// ExternalID is the identifier in the directory. Empty for local accounts.
	ExternalID  string
	IsActive    bool
	LastLoginAt *time.Time
}

// FullName builds the full name, which is how people are greeted in emails and shown on
// screens.
func (a Account) FullName() string {
	if a.Name == "" {
		return a.LastName
	}
	if a.LastName == "" {
		return a.Name
	}
	return a.Name + " " + a.LastName
}

// HasPassword reports whether the account has a password to sign in with. It is the difference between
// "you did not get it right" and "you have not set it yet", which is the same message for the person
// signing in (docs/modules/auth.md, section 5.1).
func (a Account) HasPassword() bool { return a.PasswordHash != "" }

// IsDirectory reports whether the account comes from a directory, and therefore its password belongs there.
func (a Account) IsDirectory() bool {
	return a.Origin == OriginAD || a.Origin == OriginKeycloak
}

// DirectoryAccount is a person as their directory reports them.
//
// It lives in `shared` for the same reason as `Account`: it is produced by the AD path in `auth` and
// consumed by `users` to create or update the account, and neither can import the other
// (docs/architecture.md, section 4). **The directory data wins**: name, last name and email
// are updated on every sign-in (docs/modules/auth.md, section 5.4).
type DirectoryAccount struct {
	// Origin is `ad` or `keycloak`, depending on where the person signed in.
	Origin string
	// ExternalID is the identifier there: the AD GUID or the Keycloak `sub`. It is what wins
	// when someone changes their email.
	ExternalID string
	Username   string
	Email      string
	Name       string
	LastName   string
	// Active is whether the external account is enabled. Nil means the source did not report it;
	// callers then treat the account as usable.
	Active *bool
}

// RequesterCandidate is a person who can be chosen as a ticket requester before the account exists.
// Local candidates come from the database; AD and Keycloak candidates come from a read-only lookup.
type RequesterCandidate struct {
	Email    string
	Name     string
	LastName string
	Origin   string
	Username string
}

// Identity is the account reduced to what is stored in the request context: without the password
// and without anything that is not needed to decide permissions and to respond.
func (a Account) Identity() Identity {
	return Identity{
		ID:       a.ID,
		Name:     a.Name,
		LastName: a.LastName,
		Email:    a.Email,
		Role:     a.Role,
		IsAdmin:  a.IsAdmin,
		Origin:   a.Origin,
		IsActive: a.IsActive,
	}
}

// FactoryIdentity is the identity of the factory account, which is not in the database.
func FactoryIdentity() Identity {
	return Identity{
		Factory:  true,
		Subject:  FactorySubject,
		Name:     "Administrador",
		Role:     RoleAdministrator,
		IsAdmin:  true,
		Origin:   OriginLocal,
		IsActive: true,
	}
}

// ErrAccountNotFound is returned by the accounts module when the account does not exist.
//
// It lives here, and not in `users`, because the one that asks is `auth`: this way the accounts
// module can return this error without `auth` having to know anyone else's errors.
var ErrAccountNotFound = errors.New("cuenta no encontrada")

// Errors for the requester created from a ticket. They live here because they are shared by
// `users`, which creates the account, and `tickets`, which decides what to tell Support.
var (
	ErrRequesterEmailInvalid   = errors.New("el correo del solicitante no es válido")
	ErrRequesterNameRequired   = errors.New("faltan el nombre o los apellidos del solicitante")
	ErrRequesterInactive       = errors.New("la cuenta del solicitante está desactivada")
	ErrRequesterNotInDirectory = errors.New("el solicitante no está en el directorio")
	ErrRequesterAccountExists  = errors.New("el solicitante necesita una cuenta que ya exista")
	ErrRequesterDirectoryDown  = errors.New("no se puede comprobar el directorio del solicitante")
	ErrRequesterNotInKeycloak  = errors.New("el solicitante no está en Keycloak")
	ErrRequesterKeycloakDown   = errors.New("no se puede comprobar Keycloak")
)
