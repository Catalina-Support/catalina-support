package auth

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// The happy path: what is signed can be read, and the `sub` comes back intact.
func TestSignAndVerifyReturnTheSubject(t *testing.T) {
	manager, err := NewTokenManager("un-secreto-de-pruebas")
	if err != nil {
		t.Fatalf("no se pudo construir el firmante: %v", err)
	}

	now := time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC)
	token, err := manager.Sign("42", now)
	if err != nil {
		t.Fatalf("no se pudo firmar: %v", err)
	}

	subject, err := manager.Verify(token, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("no se pudo validar: %v", err)
	}
	if subject != "42" {
		t.Fatalf("el sujeto es %q y se esperaba %q", subject, "42")
	}
}

// The factory account token too: its `sub` is not a database identifier.
func TestSignAcceptsFactorySubject(t *testing.T) {
	manager, _ := NewTokenManager("un-secreto-de-pruebas")
	now := time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC)

	token, err := manager.Sign(FactorySubject, now)
	if err != nil {
		t.Fatalf("no se pudo firmar: %v", err)
	}

	subject, err := manager.Verify(token, now)
	if err != nil {
		t.Fatalf("no se pudo validar: %v", err)
	}
	if subject != FactorySubject {
		t.Fatalf("el sujeto es %q y se esperaba %q", subject, FactorySubject)
	}
}

// At exactly ten hours the token is no longer valid: it is the only door that closes by itself, because
// there is no session table to revoke it (docs/modules/auth.md, section 3).
func TestVerifyExpiresAfterTenHours(t *testing.T) {
	manager, _ := NewTokenManager("un-secreto-de-pruebas")
	now := time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC)

	token, err := manager.Sign("42", now)
	if err != nil {
		t.Fatalf("no se pudo firmar: %v", err)
	}

	if _, err := manager.Verify(token, now.Add(SessionDuration-time.Minute)); err != nil {
		t.Fatalf("todavía debería valer: %v", err)
	}

	if _, err := manager.Verify(token, now.Add(SessionDuration)); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("se esperaba ErrTokenExpired y llegó %v", err)
	}
}

// A token signed with another secret does not get in, even if its shape is perfect.
func TestVerifyRejectsOtherSecret(t *testing.T) {
	ajeno, _ := NewTokenManager("el-secreto-de-otro")
	nuestro, _ := NewTokenManager("un-secreto-de-pruebas")
	now := time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC)

	token, err := ajeno.Sign("42", now)
	if err != nil {
		t.Fatalf("no se pudo firmar: %v", err)
	}

	if _, err := nuestro.Verify(token, now); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("se esperaba ErrTokenInvalid y llegó %v", err)
	}
}

// The classic attack: change the algorithm to "none" and remove the signature. It must not get through.
func TestVerifyRejectsNoneAlgorithm(t *testing.T) {
	manager, _ := NewTokenManager("un-secreto-de-pruebas")
	now := time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC)

	// {"alg":"none","typ":"JWT"} . {"sub":"1","exp":9999999999} . no signature
	withoutSignature := "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJzdWIiOiIxIiwiZXhwIjo5OTk5OTk5OTk5fQ."

	if _, err := manager.Verify(withoutSignature, now); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("se esperaba ErrTokenInvalid y llegó %v", err)
	}
}

// A token without a `sub` identifies nobody: it is not valid, even if the signature is good.
func TestVerifyRejectsTokenWithoutSubject(t *testing.T) {
	manager, _ := NewTokenManager("un-secreto-de-pruebas")
	now := time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC)

	token, err := manager.Sign("", now)
	if err != nil {
		t.Fatalf("no se pudo firmar: %v", err)
	}

	if _, err := manager.Verify(token, now); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("se esperaba ErrTokenInvalid y llegó %v", err)
	}
}

// Without a secret nothing is signed: in production this is what prevents starting without `TOKEN_SECRET`.
func TestNewTokenManagerRequiresSecret(t *testing.T) {
	for _, empty := range []string{"", "   "} {
		if _, err := NewTokenManager(empty); !errors.Is(err, ErrNoSecret) {
			t.Fatalf("con %q se esperaba ErrNoSecret y llegó %v", empty, err)
		}
	}
}

func TestBearerToken(t *testing.T) {
	cases := []struct {
		name     string
		cabecera string
		expected string
		there_is bool
	}{
		{"normal", "Bearer abc.def.ghi", "abc.def.ghi", true},
		{"en minúsculas", "bearer abc.def.ghi", "abc.def.ghi", true},
		{"con espacios de más", "Bearer   abc.def.ghi  ", "abc.def.ghi", true},
		{"vacía", "", "", false},
		{"sin esquema", "abc.def.ghi", "", false},
		{"otro esquema", "Basic abc.def.ghi", "", false},
		{"sólo el esquema", "Bearer ", "", false},
		{"sólo espacios", "Bearer    ", "", false},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			token, ok := BearerToken(caso.cabecera)
			if ok != caso.there_is {
				t.Fatalf("se esperaba hay=%v y llegó %v", caso.there_is, ok)
			}
			if token != caso.expected {
				t.Fatalf("el token es %q y se esperaba %q", token, caso.expected)
			}
		})
	}
}

func TestSameSecret(t *testing.T) {
	if !SameSecret("C4t4l1n4", "C4t4l1n4") {
		t.Fatal("dos secretos iguales deben coincidir")
	}
	if SameSecret("C4t4l1n4", "C4t4l1n5") {
		t.Fatal("dos secretos distintos no deben coincidir")
	}
	if SameSecret("C4t4l1n4", "C4t4l1n4 ") {
		t.Fatal("un espacio de más cambia el secreto")
	}
	if SameSecret("", "") {
		t.Fatal("dos secretos vacíos no deben darse por buenos")
	}
}

func TestIdentityCan(t *testing.T) {
	support := Identity{Role: RoleSupport}

	if !support.Can(RoleSupport) {
		t.Fatal("soporte debe poder lo suyo")
	}
	if !support.Can(RoleAdministrator, RoleSupport) {
		t.Fatal("basta con que uno de los papeles coincida")
	}
	if support.Can(RoleAdministrator) {
		t.Fatal("soporte no debe poder lo del administrador")
	}

	supportAdmin := Identity{Role: RoleSupport, IsAdmin: true}
	if !supportAdmin.Can(RoleSupport) || !supportAdmin.Can(RoleAdministrator) {
		t.Fatal("soporte con administración debe acumular ambos permisos")
	}

	developmentAdmin := Identity{Role: RoleDevelopment, IsAdmin: true}
	if !developmentAdmin.Can(RoleDevelopment) || !developmentAdmin.Can(RoleAdministrator) {
		t.Fatal("desarrollo con administración debe acumular ambos permisos")
	}
	if developmentAdmin.Can(RoleSupport) {
		t.Fatal("administrar no debe convertir desarrollo en soporte")
	}

	userAdminInvalid := Identity{Role: RoleUser, IsAdmin: true}
	if userAdminInvalid.IsAdministrator() {
		t.Fatal("usuario no puede adquirir administración aunque llegue una combinación inválida")
	}
}

func TestFullName(t *testing.T) {
	cases := []struct {
		identity Identity
		expected string
	}{
		{Identity{Name: "Ana", LastName: "Pérez"}, "Ana Pérez"},
		{Identity{Name: "Ana"}, "Ana"},
		{Identity{LastName: "Pérez"}, "Pérez"},
		{Identity{}, ""},
	}

	for _, caso := range cases {
		if obtenido := caso.identity.FullName(); obtenido != caso.expected {
			t.Fatalf("FullName() = %q y se esperaba %q", obtenido, caso.expected)
		}
	}
}

func TestRoleCatalogIsClosed(t *testing.T) {
	for _, role := range Roles() {
		if !RoleIsValid(role) {
			t.Fatalf("%q debería ser un papel válido", role)
		}
	}

	for _, inventado := range []string{"", "admin", "Administrador", "superusuario"} {
		if RoleIsValid(inventado) {
			t.Fatalf("%q no es uno de los tres papeles operativos", inventado)
		}
	}

	if len(Roles()) != 3 {
		t.Fatalf("hay %d papeles operativos y deben ser tres", len(Roles()))
	}
}

// The identity travels in the context and is recovered whole.
func TestIdentityInTheContext(t *testing.T) {
	original := Identity{ID: 7, Name: "Ana", Role: RoleSupport}
	ctx := WithIdentity(t.Context(), original)

	recuperada, ok := FromContext(ctx)
	if !ok {
		t.Fatal("debería haber identidad en el contexto")
	}
	if recuperada != original {
		t.Fatalf("la identidad volvió distinta: %+v", recuperada)
	}

	if _, ok := FromContext(t.Context()); ok {
		t.Fatal("en un contexto limpio no debe haber identidad")
	}
}

// MustFromContext is for protected routes: without the middleware in front, it warns instead of
// continuing with an empty identity that would grant permissions to nobody.
func TestMustFromContextPanicsWithoutIdentity(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("debería haber avisado con un pánico")
		}
	}()

	_ = MustFromContext(t.Context())
}

// Role names are closed strings that also travel to the database and the frontend: if someone
// changes them here without changing them there, this test shows it.
func TestRoleNames(t *testing.T) {
	expectedValues := []string{"user", "support", "development", "administrator"}
	for i, rol := range Roles() {
		if rol != expectedValues[i] {
			t.Fatalf("el papel %d es %q y debería ser %q", i, rol, expectedValues[i])
		}
		if strings.TrimSpace(rol) != rol {
			t.Fatalf("el papel %q lleva espacios", rol)
		}
	}
}
