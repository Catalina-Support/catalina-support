package middleware

import (
	"errors"
	"net/http"
	"time"

	"github.com/juanky-estevez/go-logs"

	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/httpx"
)

// The keys with which a request without a valid session is rejected. They are here and not loose in
// the code because the frontend translates them (docs/modules/auth.md, section 10).
const (
	KeySessionInvalid = "auth.session.invalid"
	KeySessionExpired = "auth.session.expired"
)

// Auth requires a valid session and leaves in the context who the caller is.
//
// On every request: it validates the token signature and date, extracts the `sub`, **reads the account**
// and stores its identity. Reading the account every time is what makes deactivating someone or
// changing their role take effect instantly, without waiting for their token to expire
// (docs/users-and-permissions.md, section 6).
//
// The loader arrives as an argument and is not imported: the middleware lives in `shared` and `shared`
// cannot import from `modules`, so it is `main.go` that wires it to the `users` service
// (docs/modules/auth.md, section 3).
func Auth(tokens *auth.TokenManager, load auth.IdentityLoader) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := auth.BearerToken(r.Header.Get("Authorization"))
			if !ok {
				// No header, no `Bearer` or an empty token. It is the same case as a token that is
				// not valid: the reader does the same in all three.
				httpx.WriteError(w, http.StatusUnauthorized, KeySessionInvalid)
				return
			}

			subject, err := tokens.Verify(token, time.Now())
			if err != nil {
				if errors.Is(err, auth.ErrTokenExpired) {
					httpx.WriteError(w, http.StatusUnauthorized, KeySessionExpired)
					return
				}
				httpx.WriteError(w, http.StatusUnauthorized, KeySessionInvalid)
				return
			}

			identity, err := load(r.Context(), subject)
			if err != nil {
				if errors.Is(err, auth.ErrIdentityNotFound) {
					// The account was deleted or deactivated after the token was issued: the session is no longer valid.
					httpx.WriteError(w, http.StatusUnauthorized, KeySessionInvalid)
					return
				}

				// A server failure is not an invalid session: it is logged and 503 is returned, so as
				// not to send anyone back to the entry screen because of a database problem.
				// Account data is never logged: only the reason (AGENTS.md, rules for agents).
				logs.LogError("no se pudo leer la cuenta de la sesión: " + err.Error())
				httpx.WriteError(w, http.StatusServiceUnavailable, "error interno")
				return
			}

			next.ServeHTTP(w, r.WithContext(auth.WithIdentity(r.Context(), identity)))
		})
	}
}
