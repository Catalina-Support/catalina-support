package services

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"catalina-support/backend/modules/users/repositories"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/config"
	"catalina-support/backend/shared/database"
)

type accessOfTest string

func (a accessOfTest) Access() (config.Access, error) {
	return config.Access{Method: string(a)}, nil
}

type linksOfTest struct{ invited bool }

func (l *linksOfTest) Invite(auth.Account, *int64) error   { l.invited = true; return nil }
func (l *linksOfTest) Recovery(auth.Account, *int64) error { return nil }

type keycloakOfTest struct {
	person auth.DirectoryAccount
	active bool
	err    error
}

func (k keycloakOfTest) FindKeycloakUser(string) (auth.DirectoryAccount, bool, error) {
	return k.person, k.active, k.err
}

func (k keycloakOfTest) SearchKeycloakUsers(string, int) ([]auth.DirectoryAccount, error) {
	return []auth.DirectoryAccount{k.person}, k.err
}

type directorioOfTest struct {
	people []auth.DirectoryAccount
	active bool
}

func (d directorioOfTest) Knows(string) (bool, error) { return false, nil }

func (d directorioOfTest) SearchDirectory(string, bool, int) ([]auth.DirectoryAccount, error) {
	return d.people, nil
}

func (d directorioOfTest) DirectoryEnabled() bool { return d.active }

func servicioOfRequesters(t *testing.T) (*Service, func()) {
	t.Helper()

	cfg, err := config.Load()
	if err != nil {
		t.Skip("sin configuración de base de datos: " + err.Error())
	}
	db, err := database.Connect(cfg)
	if err != nil {
		t.Skip("la base de datos no responde: " + err.Error())
	}
	if !db.Migrator().HasTable(&repositories.User{}) {
		t.Skip("falta la tabla users: aplica las migraciones")
	}

	servicio := NewService(repositories.NewUserRepository(db))

	return servicio, func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
}

func TestEnsureRequesterCreatesLocalAccountWithInvitation(t *testing.T) {
	servicio, cerrar := servicioOfRequesters(t)
	defer cerrar()
	servicio.SetAccess(accessOfTest(auth.OriginLocal))
	links := &linksOfTest{}
	servicio.SetPasswordLinks(links)

	sufijo := strconv.FormatInt(time.Now().UnixNano(), 36)
	email := "solicitante-" + sufijo + "@example.invalid"

	account, created, err := servicio.EnsureRequester(email, "Ana", "Pérez", auth.OriginLocal, auth.Identity{ID: 1, Role: auth.RoleSupport})
	if err != nil {
		t.Fatalf("el alta local falló: %v", err)
	}
	if !created {
		t.Fatal("la cuenta tenía que marcarse como creada")
	}
	if account.Origin != auth.OriginLocal || account.Role != auth.RoleUser || !account.IsActive {
		t.Fatalf("la cuenta local no quedó como debía: %+v", account)
	}

	user, err := servicio.repo.FindByEmail(email)
	if err != nil {
		t.Fatalf("la cuenta creada no se puede leer: %v", err)
	}
	if user.PasswordHash != nil {
		t.Fatal("la cuenta de solicitante no puede tener contraseña")
	}
	if !links.invited {
		t.Fatal("la cuenta local tiene que recibir la invitación")
	}

	_, createdOtherVez, err := servicio.EnsureRequester(email, "", "", auth.OriginLocal, auth.Identity{ID: 1, Role: auth.RoleSupport})
	if err != nil || createdOtherVez {
		t.Fatalf("una cuenta existente se reutiliza sin crearla otra vez: creada=%v err=%v", createdOtherVez, err)
	}
}

func TestEnsureRequesterRequiresLocalAccountNames(t *testing.T) {
	servicio, cerrar := servicioOfRequesters(t)
	defer cerrar()
	servicio.SetAccess(accessOfTest(auth.OriginLocal))

	sufijo := strconv.FormatInt(time.Now().UnixNano(), 36)
	_, _, err := servicio.EnsureRequester(
		"sinnombre-"+sufijo+"@example.invalid",
		"",
		"",
		auth.OriginLocal,
		auth.Identity{ID: 1, Role: auth.RoleSupport},
	)
	if !errors.Is(err, auth.ErrRequesterNameRequired) {
		t.Fatalf("se esperaba ErrRequesterNameRequired y llegó %v", err)
	}
}

func TestEnsureRequesterCreatesKeycloakAccountFromExternalUser(t *testing.T) {
	servicio, cerrar := servicioOfRequesters(t)
	defer cerrar()
	servicio.SetAccess(accessOfTest(auth.OriginKeycloak))

	sufijo := strconv.FormatInt(time.Now().UnixNano(), 36)
	email := "keycloak-" + sufijo + "@example.invalid"
	servicio.SetKeycloak(keycloakOfTest{
		active: true,
		person: auth.DirectoryAccount{
			Origin:     auth.OriginKeycloak,
			ExternalID: "kc-" + sufijo,
			Username:   "keycloak-" + sufijo,
			Email:      email,
			Name:       "Ana",
			LastName:   "Pérez",
		},
	})

	account, created, err := servicio.EnsureRequester(email, "", "", auth.OriginKeycloak, auth.Identity{ID: 1, Role: auth.RoleSupport})
	if err != nil || !created {
		t.Fatalf("se esperaba una cuenta Keycloak creada desde el usuario externo: creada=%v err=%v", created, err)
	}
	if account.Origin != auth.OriginKeycloak || account.Role != auth.RoleUser || account.HasPassword() {
		t.Fatalf("la cuenta Keycloak no quedó como debía: %+v", account)
	}
	if account.Name != "Ana" || account.LastName != "Pérez" {
		t.Fatalf("los datos de Keycloak no mandaron: %+v", account)
	}
}

func TestEnsureRequesterRejectsInactiveKeycloakUser(t *testing.T) {
	servicio, cerrar := servicioOfRequesters(t)
	defer cerrar()
	servicio.SetAccess(accessOfTest(auth.OriginKeycloak))
	servicio.SetKeycloak(keycloakOfTest{active: false})

	sufijo := strconv.FormatInt(time.Now().UnixNano(), 36)
	_, _, err := servicio.EnsureRequester(
		"keycloak-inactive-"+sufijo+"@example.invalid",
		"Ana",
		"Pérez",
		auth.OriginKeycloak,
		auth.Identity{ID: 1, Role: auth.RoleSupport},
	)
	if !errors.Is(err, auth.ErrRequesterInactive) {
		t.Fatalf("se esperaba ErrRequesterInactive y llegó %v", err)
	}
}

func TestEnsureRequesterRejectsADNotInDirectory(t *testing.T) {
	servicio, cerrar := servicioOfRequesters(t)
	defer cerrar()
	servicio.SetAccess(accessOfTest(auth.OriginAD))
	servicio.SetDirectory(directorioOfTest{active: true})

	sufijo := strconv.FormatInt(time.Now().UnixNano(), 36)
	_, _, err := servicio.EnsureRequester(
		"ad-"+sufijo+"@example.invalid",
		"Ana",
		"Pérez",
		auth.OriginAD,
		auth.Identity{ID: 1, Role: auth.RoleSupport},
	)
	if !errors.Is(err, auth.ErrRequesterNotInDirectory) {
		t.Fatalf("se esperaba ErrRequesterNotInDirectory y llegó %v", err)
	}
}

func TestEnsureRequesterCreatesFromADWithDirectoryData(t *testing.T) {
	servicio, cerrar := servicioOfRequesters(t)
	defer cerrar()
	servicio.SetAccess(accessOfTest(auth.OriginAD))

	sufijo := strconv.FormatInt(time.Now().UnixNano(), 36)
	email := "ad-alta-" + sufijo + "@example.invalid"
	servicio.SetDirectory(directorioOfTest{
		active: true,
		people: []auth.DirectoryAccount{{
			Origin:     auth.OriginAD,
			ExternalID: "ext-" + sufijo,
			Username:   "ad-" + sufijo,
			Email:      email,
			Name:       "Ana",
			LastName:   "Pérez",
		}},
	})

	account, created, err := servicio.EnsureRequester(email, "", "", auth.OriginAD, auth.FactoryIdentity())
	if err != nil {
		t.Fatalf("el alta desde AD falló: %v", err)
	}
	if !created || account.Origin != auth.OriginAD || account.Role != auth.RoleUser || account.HasPassword() {
		t.Fatalf("la cuenta de AD no quedó como debía: creada=%v cuenta=%+v", created, account)
	}
	if account.Name != "Ana" || account.LastName != "Pérez" {
		t.Fatalf("los datos del directorio no mandaron: %+v", account)
	}
}
