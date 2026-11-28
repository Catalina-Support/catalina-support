package authz

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"catalina-support/backend/shared/auth"
)

func keyOf(t *testing.T, body *httptest.ResponseRecorder) string {
	t.Helper()

	var response struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body.Body.Bytes(), &response); err != nil {
		t.Fatalf("la respuesta no es JSON: %v (%s)", err, body.Body.String())
	}
	return response.Error
}

// withIdentidad builds the request as the authentication middleware would leave it.
func withIdentidad(identidad auth.Identity) *http.Request {
	peticion := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	return peticion.WithContext(auth.WithIdentity(peticion.Context(), identidad))
}

func TestRequireRoleLetsCorrectRoleThrough(t *testing.T) {
	llamado := false
	handler := RequireRole(auth.RoleAdministrator)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		llamado = true
		w.WriteHeader(http.StatusOK)
	}))

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, withIdentidad(auth.Identity{Role: auth.RoleAdministrator}))

	if !llamado || response.Code != http.StatusOK {
		t.Fatalf("el administrador debería pasar; código %d", response.Code)
	}
}

func TestRequireRoleRejectsUnmatchedRole(t *testing.T) {
	handler := RequireRole(auth.RoleAdministrator)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("no debería haber pasado")
	}))

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, withIdentidad(auth.Identity{Role: auth.RoleUser}))

	if response.Code != http.StatusForbidden {
		t.Fatalf("el código es %d y se esperaba 403", response.Code)
	}
	if key := keyOf(t, response); key != KeyForbidden {
		t.Fatalf("la clave es %q y se esperaba %q", key, KeyForbidden)
	}
}

// Several roles: one is enough.
func TestRequireRoleAcceptsSeveralRoles(t *testing.T) {
	handler := RequireRole(auth.RoleAdministrator, auth.RoleSupport)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, withIdentidad(auth.Identity{Role: auth.RoleSupport}))

	if response.Code != http.StatusOK {
		t.Fatalf("soporte debería pasar; código %d", response.Code)
	}
}

// Without an identity in the context —the route was wired without the authentication middleware— it
// does not let the request through. It fails on the safe side.
func TestRequireRoleWithoutIdentityDoesNotPass(t *testing.T) {
	handler := RequireRole(auth.RoleUser)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("no debería haber pasado")
	}))

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/users", nil))

	if response.Code != http.StatusForbidden {
		t.Fatalf("el código es %d y se esperaba 403", response.Code)
	}
}

// The factory account is `administrator`, so it passes the administrator checks.
func TestFactoryAccountPassesAsAdministrator(t *testing.T) {
	fabrica := auth.Identity{Factory: true, Subject: auth.FactorySubject, Role: auth.RoleAdministrator}

	if !Allowed(fabrica, auth.RoleAdministrator) {
		t.Fatal("la cuenta de fábrica debería poder lo del administrador")
	}
	if Allowed(auth.Identity{Role: auth.RoleUser}, auth.RoleAdministrator) {
		t.Fatal("un usuario no debería poder lo del administrador")
	}
}
