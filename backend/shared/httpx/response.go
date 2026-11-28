// Package httpx centralizes how an HTTP response is written.
//
// It exists so that all API responses have the same shape: if each controller
// wrote its own, the frontend would have to guess on every endpoint.
package httpx

import (
	"encoding/json"
	"net/http"
)

// WriteJSON writes the body as JSON with the given status code.
func WriteJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	if body == nil {
		return
	}

	// If a serialization failure left the response half-written, the header would already have been
	// sent: there is no way to turn it into a 500, so only the panic is avoided.
	_ = json.NewEncoder(w).Encode(body)
}

// WriteError writes the error with the API's single shape: {"error": "..."}.
func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, map[string]string{"error": message})
}
