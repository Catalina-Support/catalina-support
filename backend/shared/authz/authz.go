// Package authz decides whether the caller can do what they ask for.
//
// Authorization lives here and not in each module: controllers do not decide permissions on their own,
// they are applied as middleware on the routes, and the same check serves inside services
// for what cannot be expressed as a route
// (docs/users-and-permissions.md, section 10).
package authz

import (
	"net/http"

	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/httpx"
)

// KeyForbidden is the single key for 403. Every module uses it: the frontend translates it once
// (docs/modules/auth.md, section 10).
const KeyForbidden = "auth.forbidden"

// RequireRole lets only the given roles through. It goes **behind** `middleware.Auth`, which is
// what leaves the identity in the context.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			identity, ok := auth.FromContext(r.Context())
			if !ok {
				// Without an identity nothing can be decided. It only happens if the route was wired wrong
				// (without `middleware.Auth` in front), and responding 403 is the prudent choice: do not let it through.
				httpx.WriteError(w, http.StatusForbidden, KeyForbidden)
				return
			}

			if !identity.Can(roles...) {
				httpx.WriteError(w, http.StatusForbidden, KeyForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, ok := auth.FromContext(r.Context())
		if !ok || !identity.IsAdministrator() {
			httpx.WriteError(w, http.StatusForbidden, KeyForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireTagManager lets the Administrator and Development manage the tag catalogue.
// The service still checks the data-dependent rule: only the Administrator may retire a tag
// that is already used by tickets.
func RequireTagManager(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, ok := auth.FromContext(r.Context())
		if !ok || !(identity.IsAdministrator() || identity.Role == auth.RoleDevelopment) {
			httpx.WriteError(w, http.StatusForbidden, KeyForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func RequireStaff(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, ok := auth.FromContext(r.Context())
		if !ok || (!identity.IsAdministrator() && identity.Role != auth.RoleSupport) {
			httpx.WriteError(w, http.StatusForbidden, KeyForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Allowed reports whether that identity can, for checks inside a service —the ones that depend
// on the data and not only on the route, such as "Support can only create users".
func Allowed(identity auth.Identity, roles ...string) bool {
	return identity.Can(roles...)
}
