package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"catalina-support/backend/shared/auth"
)

const secretOfTests = "un-secreto-de-pruebas"

// The error response is read the way the frontend reads it: the key, not the text.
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

// handlerThatAnota returns a final handler that reports whether it ran and with which identity.
func handlerThatAnota(llamado *bool, identidad *auth.Identity) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*llamado = true
		if who, ok := auth.FromContext(r.Context()); ok {
			*identidad = who
		}
		w.WriteHeader(http.StatusOK)
	})
}

// fixed loader always returns the same identity, or the given error.
func cargador(identidad auth.Identity, err error) auth.IdentityLoader {
	return func(context.Context, string) (auth.Identity, error) {
		return identidad, err
	}
}

func TestAuthWithoutHeaderResponds401(t *testing.T) {
	manager, _ := auth.NewTokenManager(secretOfTests)
	llamado := false
	handler := Auth(manager, cargador(auth.Identity{}, nil))(handlerThatAnota(&llamado, &auth.Identity{}))

	peticion := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, peticion)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("el código es %d y se esperaba 401", response.Code)
	}
	if key := keyOf(t, response); key != KeySessionInvalid {
		t.Fatalf("la clave es %q y se esperaba %q", key, KeySessionInvalid)
	}
	if llamado {
		t.Fatal("el handler no debería haberse ejecutado")
	}
}

func TestAuthWithGarbageResponds401(t *testing.T) {
	manager, _ := auth.NewTokenManager(secretOfTests)
	handler := Auth(manager, cargador(auth.Identity{}, nil))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("el handler no debería haberse ejecutado")
	}))

	for _, cabecera := range []string{"", "Bearer", "Bearer ", "Basic algo", "Bearer no.es.un.token"} {
		peticion := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
		peticion.Header.Set("Authorization", cabecera)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, peticion)

		if response.Code != http.StatusUnauthorized {
			t.Fatalf("con %q el código es %d y se esperaba 401", cabecera, response.Code)
		}
		if key := keyOf(t, response); key != KeySessionInvalid {
			t.Fatalf("con %q la clave es %q y se esperaba %q", cabecera, key, KeySessionInvalid)
		}
	}
}

// An expired token is distinguished from an invalid one: the frontend can say "your session has expired".
func TestAuthWithExpiredTokenResponds401AndItsKey(t *testing.T) {
	manager, _ := auth.NewTokenManager(secretOfTests)
	handler := Auth(manager, cargador(auth.Identity{}, nil))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("el handler no debería haberse ejecutado")
	}))

	// It is signed in the past, beyond the ten-hour lifetime.
	token, err := manager.Sign("7", time.Now().Add(-auth.SessionDuration-time.Hour))
	if err != nil {
		t.Fatalf("no se pudo firmar: %v", err)
	}

	peticion := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	peticion.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, peticion)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("el código es %d y se esperaba 401", response.Code)
	}
	if key := keyOf(t, response); key != KeySessionExpired {
		t.Fatalf("la clave es %q y se esperaba %q", key, KeySessionExpired)
	}
}

func TestAuthWithTokenFromOtherSecretResponds401(t *testing.T) {
	ajeno, _ := auth.NewTokenManager("el-secreto-de-otro")
	nuestro, _ := auth.NewTokenManager(secretOfTests)
	handler := Auth(nuestro, cargador(auth.Identity{}, nil))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("el handler no debería haberse ejecutado")
	}))

	token, _ := ajeno.Sign("7", time.Now())
	peticion := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	peticion.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, peticion)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("el código es %d y se esperaba 401", response.Code)
	}
	if key := keyOf(t, response); key != KeySessionInvalid {
		t.Fatalf("la clave es %q y se esperaba %q", key, KeySessionInvalid)
	}
}

// The account was deactivated after the token was issued: the next request is no longer valid.
func TestAuthWithDeactivatedAccountResponds401(t *testing.T) {
	manager, _ := auth.NewTokenManager(secretOfTests)
	handler := Auth(manager, cargador(auth.Identity{}, auth.ErrIdentityNotFound))(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Fatal("el handler no debería haberse ejecutado")
		}))

	token, _ := manager.Sign("7", time.Now())
	peticion := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	peticion.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, peticion)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("el código es %d y se esperaba 401", response.Code)
	}
	if key := keyOf(t, response); key != KeySessionInvalid {
		t.Fatalf("la clave es %q y se esperaba %q", key, KeySessionInvalid)
	}
}

// If the database does not respond, nobody is thrown out: it is a 503 from the server.
func TestAuthWithDownDatabaseResponds503(t *testing.T) {
	manager, _ := auth.NewTokenManager(secretOfTests)
	handler := Auth(manager, cargador(auth.Identity{}, errors.New("la base no responde")))(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Fatal("el handler no debería haberse ejecutado")
		}))

	token, _ := manager.Sign("7", time.Now())
	peticion := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	peticion.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, peticion)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("el código es %d y se esperaba 503", response.Code)
	}
	if key := keyOf(t, response); key != "error interno" {
		t.Fatalf("la clave es %q y se esperaba \"error interno\"", key)
	}
}

// The happy path: the identity stays in the context for the controllers.
func TestAuthLeavesIdentityInContext(t *testing.T) {
	manager, _ := auth.NewTokenManager(secretOfTests)
	expectedValue := auth.Identity{ID: 7, Name: "Ana", LastName: "Pérez", Role: auth.RoleSupport, IsActive: true}

	llamado := false
	var received auth.Identity
	handler := Auth(manager, cargador(expectedValue, nil))(handlerThatAnota(&llamado, &received))

	token, _ := manager.Sign("7", time.Now())
	peticion := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	peticion.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, peticion)

	if response.Code != http.StatusOK {
		t.Fatalf("el código es %d y se esperaba 200", response.Code)
	}
	if !llamado {
		t.Fatal("el handler debería haberse ejecutado")
	}
	if received != expectedValue {
		t.Fatalf("la identidad que llegó es %+v y se esperaba %+v", received, expectedValue)
	}
}

// The `sub` passed to the loader is the token's, not another one.
func TestAuthPassesTokenSubjectToLoader(t *testing.T) {
	manager, _ := auth.NewTokenManager(secretOfTests)

	var recibido string
	cargadorEspia := func(_ context.Context, subject string) (auth.Identity, error) {
		recibido = subject
		return auth.Identity{ID: 99}, nil
	}

	handler := Auth(manager, cargadorEspia)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	token, _ := manager.Sign("99", time.Now())
	peticion := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	peticion.Header.Set("Authorization", "Bearer "+token)
	handler.ServeHTTP(httptest.NewRecorder(), peticion)

	if recibido != "99" {
		t.Fatalf("el cargador recibió %q y se esperaba \"99\"", recibido)
	}
}
