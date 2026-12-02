// Package auth gathers the session token mechanics and the identity of whoever makes the request.
//
// It lives in `shared` and not in the `auth` module because of the modularity rule: the middleware
// that protects the routes lives in `shared/middleware` and `shared` cannot import from `modules`
// (docs/architecture.md, section 4). The `auth` module uses this mechanics just as the
// middleware does (docs/modules/auth.md, section 3).
package auth

import (
	"context"
	"errors"
)

// The three operational roles. Administrator remains as the factory and legacy technical identity.
// New roles are neither created nor are permissions edited from the application, so they are constants and not a table.
const (
	RoleUser          = "user"
	RoleSupport       = "support"
	RoleDevelopment   = "development"
	RoleAdministrator = "administrator"
)

// Roles returns the three operational roles, to validate what comes from outside.
func Roles() []string {
	return []string{RoleUser, RoleSupport, RoleDevelopment}
}

// RoleIsValid reports whether the role is one of the three operational roles.
func RoleIsValid(role string) bool {
	for _, known := range Roles() {
		if role == known {
			return true
		}
	}
	return false
}

// FactorySubject is the `sub` carried by factory-account tokens. It is not a database
// identifier, because that account is not in the database (docs/users-and-permissions.md, section 8).
const FactorySubject = "admin"

// Identity is who makes the request: what the middleware leaves in the context and the
// controllers read.
//
// It carries the resolved role because it is read from the account **on every request**: this way,
// deactivating someone or changing their role takes effect on the next call, without waiting for
// their token to expire (docs/users-and-permissions.md, section 6).
type Identity struct {
	// ID is the account identifier. Zero for the factory account.
	ID int64
	// Factory distinguishes the factory account, which is not in the database and cannot be touched.
	Factory    bool
	Name       string
	LastName   string
	Email      string
	Role       string
	IsAdmin    bool
	Origin     string
	IsActive   bool
	Subject    string
	AdminEvent *AdminNotice
}

type AdminNotice struct {
	ID        int64
	Action    string
	Actor     string
	CreatedAt string
}

// FullName builds the full name, which is how it is shown on screens and in emails.
func (i Identity) FullName() string {
	if i.Name == "" {
		return i.LastName
	}
	if i.LastName == "" {
		return i.Name
	}
	return i.Name + " " + i.LastName
}

// Can handles the role. It is the permission check: it decides nothing on its own beyond
// "is their role among these?".
func (i Identity) Can(roles ...string) bool {
	for _, role := range roles {
		if role == RoleAdministrator && i.IsAdministrator() {
			return true
		}
		if i.Role == role {
			return true
		}
	}
	return false
}

func (i Identity) IsAdministrator() bool {
	return i.Factory || i.Role == RoleAdministrator ||
		(i.IsAdmin && (i.Role == RoleSupport || i.Role == RoleDevelopment))
}

// ErrIdentityNotFound is returned by the loader when the token's `sub` no longer corresponds to a
// usable account: it does not exist, or it exists and is deactivated. In both cases the middleware
// responds 401 with `auth.session.invalid`: for the person using it, it is the same.
var ErrIdentityNotFound = errors.New("la cuenta no existe o está desactivada")

// IdentityLoader resolves a token's `sub` into the account behind it.
//
// The middleware receives this function instead of talking to the database: `shared` cannot import
// from `modules`, so it is `main.go` that wires it to the `users` service
// (docs/modules/auth.md, section 3).
type IdentityLoader func(ctx context.Context, subject string) (Identity, error)

// Context entry. The type is private and unexported so nobody can overwrite the identity
// from outside this package with a key they happen to think of.
type contextKey struct{}

var identityKey contextKey

// WithIdentity leaves the identity in the request context.
func WithIdentity(ctx context.Context, identity Identity) context.Context {
	return context.WithValue(ctx, identityKey, identity)
}

// FromContext extracts the identity left by the middleware. The second value reports whether there was
// one: a public route has none, and that is not an error.
func FromContext(ctx context.Context) (Identity, bool) {
	identity, ok := ctx.Value(identityKey).(Identity)
	return identity, ok
}

// MustFromContext is for controllers behind the middleware: if there is no identity, it is
// a programming error (the route is wired wrong), not something the controller should handle.
func MustFromContext(ctx context.Context) Identity {
	identity, ok := FromContext(ctx)
	if !ok {
		panic("no hay identidad en el contexto: falta el middleware de autenticación en esta ruta")
	}
	return identity
}
