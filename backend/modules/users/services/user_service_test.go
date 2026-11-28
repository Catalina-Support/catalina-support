package services

import (
	"errors"
	"testing"

	"catalina-support/backend/shared/auth"
)

func TestEmailIsValid(t *testing.T) {
	valids := []string{
		"ana@ejemplo.com",
		"ana.perez@ejemplo.com",
		"ana+avisos@ejemplo.co",
		"a@b.co",
	}

	for _, email := range valids {
		if !EmailIsValid(email) {
			t.Fatalf("%q debería ser un correo válido", email)
		}
	}

	invalids := []string{
		"",
		"   ",
		"ana",
		"ana@",
		"@ejemplo.com",
		"ana@ejemplo",
		"ana arroba ejemplo.com",
		"ana@ejemplo .com",
		"Ana Pérez <ana@ejemplo.com>",
		"ana@ejemplo.com\n",
	}

	for _, email := range invalids {
		if EmailIsValid(email) {
			t.Fatalf("%q no debería valer como correo", email)
		}
	}
}

// Support only hands out `user`; the Administrator hands out all four.
func TestCanAssignRole(t *testing.T) {
	administrator := auth.Identity{Role: auth.RoleAdministrator}
	support := auth.Identity{Role: auth.RoleSupport}
	user := auth.Identity{Role: auth.RoleUser}

	for _, role := range auth.Roles() {
		if !CanAssignRole(administrator, role) {
			t.Fatalf("el administrador debería poder repartir %q", role)
		}
	}

	if !CanAssignRole(support, auth.RoleUser) {
		t.Fatal("soporte debería poder crear usuarios")
	}
	for _, role := range []string{auth.RoleSupport, auth.RoleDevelopment, auth.RoleAdministrator} {
		if CanAssignRole(support, role) {
			t.Fatalf("soporte no debería poder repartir %q", role)
		}
	}

	if CanAssignRole(user, auth.RoleUser) {
		t.Fatal("un usuario no da de alta a nadie")
	}
}

// Who causes the action: the factory account leaves no identifier, because it is not in the table.
func TestActorID(t *testing.T) {
	if obtenido := actorID(auth.Identity{ID: 5}); obtenido == nil || *obtenido != 5 {
		t.Fatalf("una cuenta normal deja su identificador; llegó %v", obtenido)
	}
	if obtenido := actorID(auth.FactoryIdentity()); obtenido != nil {
		t.Fatalf("la cuenta de fábrica no deja identificador; llegó %v", *obtenido)
	}
}

// A creation without a name, with a role that is not allowed or with an invented origin does not reach
// the database: it stops before touching anything. The repository is nil on purpose: if the service
// tried to use it, the test would fall.
func TestCreateStopsBeforeDatabase(t *testing.T) {
	servicio := NewService(nil)
	administrator := auth.Identity{ID: 1, Role: auth.RoleAdministrator}

	cases := []struct {
		name  string
		input CreateInput
		key   error
	}{
		{
			"sin apellidos",
			CreateInput{Name: "Ana", Email: "ana@ejemplo.com", Role: auth.RoleUser, Origin: auth.OriginLocal},
			ErrNameRequired,
		},
		{
			"correo sin forma de correo",
			CreateInput{Name: "Ana", LastName: "Pérez", Email: "ana", Role: auth.RoleUser, Origin: auth.OriginLocal},
			ErrEmailInvalid,
		},
		{
			"papel inventado",
			CreateInput{Name: "Ana", LastName: "Pérez", Email: "ana@ejemplo.com", Role: "jefe", Origin: auth.OriginLocal},
			ErrRoleNotAllowed,
		},
		{
			"origen inventado",
			CreateInput{Name: "Ana", LastName: "Pérez", Email: "ana@ejemplo.com", Role: auth.RoleUser, Origin: "ldap"},
			ErrOriginUnknown,
		},
		{
			// Directory accounts **are not created by hand**: whoever is in the directory signs in
			// alone and their account is born on that first sign-in (docs/modules/users.md, section 5,
			// point 4).
			"alta de una cuenta de AD",
			CreateInput{Name: "Ana", LastName: "Pérez", Email: "ana@ejemplo.com", Role: auth.RoleUser, Origin: auth.OriginAD},
			ErrOriginByDirectory,
		},
		{
			"alta de una cuenta de Keycloak",
			CreateInput{Name: "Ana", LastName: "Pérez", Email: "ana@ejemplo.com", Role: auth.RoleUser, Origin: auth.OriginKeycloak},
			ErrOriginByDirectory,
		},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			_, err := servicio.Create(caso.input, administrator)
			if err != caso.key {
				t.Fatalf("se esperaba %v y llegó %v", caso.key, err)
			}
		})
	}
}

// Support cannot create another support: it stops before touching the database.
func TestSupportCannotAssignRoles(t *testing.T) {
	servicio := NewService(nil)
	support := auth.Identity{ID: 2, Role: auth.RoleSupport}

	_, err := servicio.Create(CreateInput{
		Name:     "Ana",
		LastName: "Pérez",
		Email:    "ana@ejemplo.com",
		Role:     auth.RoleSupport,
		Origin:   auth.OriginLocal,
	}, support)

	if err != ErrRoleNotAllowed {
		t.Fatalf("se esperaba ErrRoleNotAllowed y llegó %v", err)
	}
}

// ---------------------------------------------------------------------------------------------
// Actions on an account: what stops before touching the database.
// ---------------------------------------------------------------------------------------------

func TestNobodyDeactivatesThemselves(t *testing.T) {
	// The repository is nil on purpose: the check has to happen before.
	servicio := NewService(nil)

	_, _, err := servicio.Deactivate(7, auth.Identity{ID: 7, Role: auth.RoleSupport})
	if !errors.Is(err, ErrSelfDeactivation) {
		t.Fatalf("se esperaba ErrSelfDeactivation y llegó %v", err)
	}

	// Deactivating another person **does pass** that check. With the repository nil what comes next is
	// a panic, and that is exactly what proves it: if it had stopped before, it would not have got
	// that far.
	defer func() {
		if recover() == nil {
			t.Fatal("desactivar a otra cuenta debería seguir adelante, no cortarse como si fuera la propia")
		}
	}()

	_, _, _ = servicio.Deactivate(8, auth.Identity{ID: 7, Role: auth.RoleSupport})
}

func TestSupportPatchOnlyChangesName(t *testing.T) {
	servicio := NewService(nil)
	support := auth.Identity{ID: 2, Role: auth.RoleSupport}

	// What it can do: the name. It is known because it **passes the check** and moves on; with the
	// repository nil, that is a panic, so it is recovered.
	func() {
		defer func() { _ = recover() }()

		name := "Ana"
		if _, err := servicio.Patch(7, PatchInput{Name: &name}, support); errors.Is(err, ErrRoleNotAllowed) {
			t.Fatal("Soporte sí puede cambiar el nombre y los apellidos")
		}
	}()

	// What it cannot do: the email, the role or the state. The personal language no longer exists as a
	// preference: old clients may send it, but the service ignores it.
	email := "ana@ejemplo.com"
	role := auth.RoleAdministrator
	active := true

	for nameOfCase, input := range map[string]PatchInput{
		"el correo": {Email: &email},
		"el papel":  {Role: &role},
		"el estado": {IsActive: &active},
	} {
		if _, err := servicio.Patch(7, input, support); !errors.Is(err, ErrRoleNotAllowed) {
			t.Fatalf("Soporte no debería poder cambiar %s, y llegó %v", nameOfCase, err)
		}
	}
}

func TestOwnProfileCannotChangeOthersFields(t *testing.T) {
	servicio := NewService(nil)
	user := auth.Identity{ID: 9, Role: auth.RoleUser}

	email := "otro@ejemplo.com"
	if _, err := servicio.PatchOwn(PatchInput{Email: &email}, user); !errors.Is(err, ErrRoleNotAllowed) {
		t.Fatalf("nadie cambia su propio correo y llegó %v", err)
	}

	role := auth.RoleAdministrator
	if _, err := servicio.PatchOwn(PatchInput{Role: &role}, user); !errors.Is(err, ErrRoleNotAllowed) {
		t.Fatal("nadie se asciende a sí mismo")
	}

	desactivar := false
	if _, err := servicio.PatchOwn(PatchInput{IsActive: &desactivar}, user); !errors.Is(err, ErrStateHasItsOwnAction) {
		t.Fatal("el estado se cambia con su propia acción, tampoco desde el perfil")
	}
}

// The factory account is not in the table: its profile does not exist.
func TestFactoryAccountProfileDoesNotExist(t *testing.T) {
	servicio := NewService(nil)

	name := "Otro nombre"
	_, err := servicio.PatchOwn(PatchInput{Name: &name}, auth.FactoryIdentity())
	if !errors.Is(err, auth.ErrAccountNotFound) {
		t.Fatalf("se esperaba ErrAccountNotFound y llegó %v", err)
	}
}

// The state is not changed by the general `PATCH`: it has its own action, so that nobody is
// deactivated by accident while editing their name. And it is rejected **without reading the account**,
// which is what the nil repository proves.
func TestPatchDoesNotChangeState(t *testing.T) {
	servicio := NewService(nil)
	administrator := auth.Identity{ID: 1, Role: auth.RoleAdministrator}

	for name, activar := range map[string]bool{"activar": true, "desactivar": false} {
		value := activar
		if _, err := servicio.Patch(7, PatchInput{IsActive: &value}, administrator); !errors.Is(err, ErrStateHasItsOwnAction) {
			t.Fatalf("el PATCH no debería %s: se esperaba ErrStateHasItsOwnAction y llegó %v", name, err)
		}
	}
}

// ---------------------------------------------------------------------------------------------
// Sign-in through the directory (docs/modules/auth.md, section 5.4).
// ---------------------------------------------------------------------------------------------

// Directory data that is not valid stops **before touching the database**: the repository is nil on
// purpose, so if the service tried to use it, the test would fall.
func TestUpsertFromDirectoryStopsBeforeDatabase(t *testing.T) {
	servicio := NewService(nil)

	cases := []struct {
		name string
		data auth.DirectoryAccount
		key  error
	}{
		{
			"sin correo",
			auth.DirectoryAccount{Origin: auth.OriginAD, ExternalID: "ana", Name: "Ana"},
			ErrEmailInvalid,
		},
		{
			"correo sin forma de correo",
			auth.DirectoryAccount{Origin: auth.OriginAD, ExternalID: "ana", Email: "ana"},
			ErrEmailInvalid,
		},
		{
			// A directory account cannot remain local: its password is from there.
			"origen local",
			auth.DirectoryAccount{Origin: auth.OriginLocal, ExternalID: "ana", Email: "ana@ejemplo.com"},
			ErrOriginUnknown,
		},
		{
			"origen inventado",
			auth.DirectoryAccount{Origin: "ldap", ExternalID: "ana", Email: "ana@ejemplo.com"},
			ErrOriginUnknown,
		},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			if _, err := servicio.UpsertFromDirectory(caso.data); !errors.Is(err, caso.key) {
				t.Fatalf("se esperaba %v y llegó %v", caso.key, err)
			}
		})
	}
}

// ---------------------------------------------------------------------------------------------
// Reactivating a directory account, which is what the document asked to check (section 5, 4).
// ---------------------------------------------------------------------------------------------

// directorioDeMentira is the directory as seen from `users`: it answers whether it still knows someone.
type directorioOfMentira struct {
	itConoce bool
	falla    error
	// preguntas are the emails it has been asked about: it serves to check that **it is not asked**
	// when there is nothing to ask.
	questions []string
}

func (d *directorioOfMentira) Knows(email string) (bool, error) {
	d.questions = append(d.questions, email)
	if d.falla != nil {
		return false, d.falla
	}

	return d.itConoce, nil
}

func TestReactivateDirectoryAccount(t *testing.T) {
	cases := []struct {
		name       string
		account    auth.Account
		directorio Directory
		key        error
	}{
		{
			// Keycloak **is not asked**: doing so would require a service account in the realm, and
			// that account reactivates itself on sign-in through its path.
			"una cuenta de Keycloak se reactiva sola al entrar",
			auth.Account{ID: 3, Email: "ana@ejemplo.com", Origin: auth.OriginKeycloak},
			&directorioOfMentira{itConoce: true},
			ErrDirectoryActivatesItself,
		},
		{
			"una cuenta de AD sin directorio conectado",
			auth.Account{ID: 4, Email: "ana@ejemplo.com", Origin: auth.OriginAD},
			nil,
			ErrDirectoryUnavailable,
		},
		{
			"el directorio no responde",
			auth.Account{ID: 4, Email: "ana@ejemplo.com", Origin: auth.OriginAD},
			&directorioOfMentira{falla: errors.New("el directorio no responde")},
			ErrDirectoryUnavailable,
		},
		{
			// Giving access back to someone who is no longer there would be giving back access they
			// cannot use.
			"el directorio ya no la conoce",
			auth.Account{ID: 4, Email: "ana@ejemplo.com", Origin: auth.OriginAD},
			&directorioOfMentira{itConoce: false},
			ErrDirectoryNotFound,
		},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			servicio := NewService(nil)
			if caso.directorio != nil {
				servicio.SetDirectory(caso.directorio)
			}

			if _, err := servicio.reactivarOfDirectorio(caso.account); !errors.Is(err, caso.key) {
				t.Fatalf("se esperaba %v y llegó %v", caso.key, err)
			}
		})
	}

	// And a Keycloak account is not asked about the directory, because there is nothing to ask.
	servicio := NewService(nil)
	directorio := &directorioOfMentira{itConoce: true}
	servicio.SetDirectory(directorio)

	if _, err := servicio.reactivarOfDirectorio(auth.Account{ID: 3, Email: "ana@ejemplo.com", Origin: auth.OriginKeycloak}); !errors.Is(err, ErrDirectoryActivatesItself) {
		t.Fatalf("se esperaba ErrDirectoryActivatesItself y llegó %v", err)
	}
	if len(directorio.questions) != 0 {
		t.Fatalf("no se debería haber preguntado al directorio y se preguntó por %v", directorio.questions)
	}
}
