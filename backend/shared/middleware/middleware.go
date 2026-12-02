// Package middleware gathers the server's cross-cutting HTTP middlewares.
package middleware

import (
	"fmt"
	"net/http"

	"github.com/juanky-estevez/go-logs"

	"catalina-support/backend/shared/httpx"
)

// Chain applies the middlewares in order, so the first in the list is the outermost
// (the first to see the request).
//
// net/http has no "Use()": the chain is assembled by hand here, in a single place, instead
// of wrapping loose handlers throughout the code (docs/architecture.md, section 5).
func Chain(handler http.Handler, middlewares ...func(http.Handler) http.Handler) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		handler = middlewares[i](handler)
	}
	return handler
}

// Recover prevents a panic in a controller from taking down the whole server: it logs the
// panic with go-logs and responds 500 to the client.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logs.LogError(fmt.Sprintf("pánico en %s %s: %v", r.Method, r.URL.Path, recovered))
				httpx.WriteError(w, http.StatusInternalServerError, "error interno")
			}
		}()

		next.ServeHTTP(w, r)
	})
}
