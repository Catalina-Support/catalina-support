package services

import (
	"errors"
	"testing"

	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/config"
)

// cuentasDeMentira is the accounts module as seen from here, without a database: what is tested is
// **which path each person enters through**, not what the table stores
// (docs/modules/auth.md, sections 5.1 to 5.4).
type accountsOfMentira struct {
	// porCorreo is what is in the table: the key is the email in lowercase.
	byEmail map[string]auth.Account
	// vinculadas is the number of times the directory has brought an account up to date, with what
	// it carried.
	vinculadas []auth.DirectoryAccount
	// ultimaEntrada counts the times the sign-in date has been recorded.
	lastInput int
}

func (c *accountsOfMentira) ByID(id int64) (auth.Account, error) {
	for _, account := range c.byEmail {
		if account.ID == id {
			return account, nil
		}
	}
	return auth.Account{}, auth.ErrAccountNotFound
}

func (c *accountsOfMentira) ByEmail(email string) (auth.Account, error) {
	account, there_is := c.byEmail[email]
	if !there_is {
		return auth.Account{}, auth.ErrAccountNotFound
	}
	return account, nil
}

func (c *accountsOfMentira) SetPasswordHash(int64, string) error { return nil }

func (c *accountsOfMentira) TouchLastLogin(int64) error {
	c.lastInput++
	return nil
}

func (c *accountsOfMentira) UpsertFromDirectory(data auth.DirectoryAccount) (auth.Account, error) {
	c.vinculadas = append(c.vinculadas, data)

	// What `users` really does, reduced to what is checked here: the account is left with the email
	// and the directory identifier, without a local password.
	account, there_is := c.byEmail[data.Email]
	if !there_is {
		account = auth.Account{Email: data.Email, Role: auth.RoleUser}
	}
	account.Name = data.Name
	account.LastName = data.LastName
	account.Origin = data.Origin
	account.ExternalID = data.ExternalID
	account.PasswordHash = ""
	account.IsActive = true
	if account.ID == 0 {
		account.ID = int64(len(c.byEmail) + 1)
	}
	c.byEmail[data.Email] = account

	return account, nil
}

// directorioDeMentira is the directory: it says who it knows and what it answers.
type directorioOfMentira struct {
	// personas is what is in the directory, by email.
	people map[string]struct {
		password string
		data     auth.DirectoryAccount
	}
	// err, if not nil, is what the directory returns: the directory is down.
	err error
	// llamadas counts the times the directory has been asked.
	llamadas int
}

func (d *directorioOfMentira) Login(email, password string) (auth.DirectoryAccount, error) {
	d.llamadas++
	if d.err != nil {
		return auth.DirectoryAccount{}, d.err
	}

	person, there_is := d.people[email]
	if !there_is || person.password != password {
		return auth.DirectoryAccount{}, ErrDirectoryRejected
	}
	return person.data, nil
}

// Knows says whether the directory knows someone with that email: it is what `users` asks when
// reactivating an AD account.
func (d *directorioOfMentira) Knows(email string) (bool, error) {
	if d.err != nil {
		return false, d.err
	}

	_, there_is := d.people[email]

	return there_is, nil
}

func (d *directorioOfMentira) Configured() bool { return true }

// accesoDeMentira is the installation settings as seen from here: it says **how signing in works** —
// the method and its two configurations— without a database in between. What is tested is which path
// each person enters through, not what the table stores (docs/modules/settings.md, section 5.8).
type accesoOfMentira struct {
	method     string
	directorio config.Directory
	keycloak   config.OIDC
	// err, if not nil, is what settings returns: the database is not responding.
	err error
}

func (a accesoOfMentira) Access() (config.Access, error) {
	if a.err != nil {
		return config.Access{}, a.err
	}

	return config.Access{Method: a.method, Directory: a.directorio, OIDC: a.keycloak}, nil
}

// servicioDePrueba builds the module with the accounts, the method that is set and, if passed, a fake
// directory.
func servicioOfTest(t *testing.T, accounts *accountsOfMentira, directorio Directorio, method string) *Service {
	t.Helper()

	firmante, err := auth.NewTokenManager("un-secreto-de-prueba-largo")
	if err != nil {
		t.Fatalf("no se pudo construir el firmante: %v", err)
	}

	servicio := NewService(accounts, nil, nil, firmante, Config{AdminPassword: "la-de-fabrica-larga"})
	servicio.SetAccess(accesoOfMentira{
		method:     method,
		directorio: config.Directory{Host: "ldap", Port: "389", SearchBase: "dc=ejemplo,dc=com", UserFilter: "(mail=%s)"},
	})
	if directorio != nil {
		servicio.SetDirectory(directorio)
	}

	return servicio
}

// Automatic creation: someone without an account whom the directory knows signs in with the `user`
// role.
func TestDirectorySignInCreatesAccount(t *testing.T) {
	directorio := &directorioOfMentira{people: map[string]struct {
		password string
		data     auth.DirectoryAccount
	}{
		"ana.directorio@ejemplo.com": {"una-contraseña-larga", auth.DirectoryAccount{
			Origin: auth.OriginAD, ExternalID: "ana.directorio",
			Email: "ana.directorio@ejemplo.com", Name: "Ana", LastName: "Pérez",
		}},
	}}

	servicio := servicioOfTest(t, &accountsOfMentira{byEmail: map[string]auth.Account{}}, directorio, auth.MethodAD)

	session, err := servicio.Login("ana.directorio@ejemplo.com", "una-contraseña-larga")
	if err != nil {
		t.Fatalf("debería haber entrado: %v", err)
	}
	if session.Token == "" {
		t.Fatal("la sesión tiene que llevar token")
	}
	if session.Account.Role != auth.RoleUser {
		t.Fatalf("el alta automática es con papel `usuario` y llegó %q", session.Account.Role)
	}
	if session.Account.Origin != auth.OriginAD {
		t.Fatalf("la cuenta debería quedar como del directorio y quedó %q", session.Account.Origin)
	}
}

// **The link**: a local account with that email and the directory knows that person. They sign in
// with the directory password, the account becomes a directory one and its local password stops
// working (docs/modules/auth.md, section 5.4).
func TestDirectorySignInLinksLocalAccount(t *testing.T) {
	accounts := &accountsOfMentira{byEmail: map[string]auth.Account{
		"marta.directorio@ejemplo.com": {
			ID: 7, Name: "Marta", LastName: "Local", Email: "marta.directorio@ejemplo.com",
			PasswordHash: "$2a$12$loquesea", Role: auth.RoleSupport, Origin: auth.OriginLocal,
			IsActive: true,
		},
	}}
	directorio := &directorioOfMentira{people: map[string]struct {
		password string
		data     auth.DirectoryAccount
	}{
		"marta.directorio@ejemplo.com": {"la-del-directorio", auth.DirectoryAccount{
			Origin: auth.OriginAD, ExternalID: "marta.directorio",
			Email: "marta.directorio@ejemplo.com", Name: "Marta", LastName: "Ruiz",
		}},
	}}

	servicio := servicioOfTest(t, accounts, directorio, auth.MethodAD)

	// The local password of that account is not the one that arrives, so the directory is asked.
	session, err := servicio.Login("marta.directorio@ejemplo.com", "la-del-directorio")
	if err != nil {
		t.Fatalf("debería haber entrado y vinculado la cuenta: %v", err)
	}

	if len(accounts.vinculadas) != 1 {
		t.Fatalf("se esperaba un vínculo y hubo %d", len(accounts.vinculadas))
	}
	if session.Account.Origin != auth.OriginAD {
		t.Fatalf("la cuenta debería quedar como del directorio y quedó %q", session.Account.Origin)
	}
	if session.Account.PasswordHash != "" {
		t.Fatal("al vincular, la contraseña local no puede seguir guardada")
	}
	// The role is not touched: the person is the same and what changes is where their password comes
	// from.
	if session.Account.Role != auth.RoleSupport {
		t.Fatalf("el papel debería seguir siendo `soporte` y quedó %q", session.Account.Role)
	}
	// And the directory data rules.
	if session.Account.LastName != "Ruiz" {
		t.Fatalf("los apellidos deberían venir del directorio y quedaron %q", session.Account.LastName)
	}
}

// A local account with its correct password signs in **without asking the directory**: asking would
// send to the network, on every sign-in, something already known here.
func TestLocalAccountDoesNotAskDirectory(t *testing.T) {
	hash, err := HashPassword("la-local-larga")
	if err != nil {
		t.Fatalf("no se pudo cifrar: %v", err)
	}

	accounts := &accountsOfMentira{byEmail: map[string]auth.Account{
		"ana@ejemplo.com": {
			ID: 1, Name: "Ana", Email: "ana@ejemplo.com", PasswordHash: hash,
			Role: auth.RoleUser, Origin: auth.OriginLocal, IsActive: true,
		},
	}}
	directorio := &directorioOfMentira{people: map[string]struct {
		password string
		data     auth.DirectoryAccount
	}{}}

	servicio := servicioOfTest(t, accounts, directorio, auth.MethodLocal)

	if _, err := servicio.Login("ana@ejemplo.com", "la-local-larga"); err != nil {
		t.Fatalf("debería haber entrado: %v", err)
	}
	if directorio.llamadas != 0 {
		t.Fatalf("no se debería haber preguntado al directorio y se preguntó %d veces", directorio.llamadas)
	}
}

// And with the wrong password, with no directory to ask, it is the usual wrong password.
func TestWithoutDirectoryWrongPasswordDoesNotSignIn(t *testing.T) {
	accounts := &accountsOfMentira{byEmail: map[string]auth.Account{
		"ana@ejemplo.com": {
			ID: 1, Name: "Ana", Email: "ana@ejemplo.com", PasswordHash: "$2a$12$loquesea",
			Role: auth.RoleUser, Origin: auth.OriginLocal, IsActive: true,
		},
	}}

	servicio := servicioOfTest(t, accounts, nil, auth.MethodLocal)

	if _, err := servicio.Login("ana@ejemplo.com", "la-que-no-es"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("se esperaba ErrInvalidCredentials y llegó %v", err)
	}
	if _, err := servicio.Login("quien.sea@ejemplo.com", "lo-que-sea"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("se esperaba ErrInvalidCredentials y llegó %v", err)
	}
}

// **An AD account with the directory down says so plainly**: it is known where that person is from,
// so the message is "the directory does not respond", not "the password is wrong". Confusing them
// sends someone to look for a password they have not lost (docs/modules/auth.md, section 5.2).
func TestADAccountWithDirectoryDown(t *testing.T) {
	accounts := &accountsOfMentira{byEmail: map[string]auth.Account{
		"ana.directorio@ejemplo.com": {
			ID: 2, Name: "Ana", Email: "ana.directorio@ejemplo.com",
			Role: auth.RoleUser, Origin: auth.OriginAD, ExternalID: "ana.directorio",
			IsActive: true,
		},
	}}
	directorio := &directorioOfMentira{err: ErrDirectoryUnavailable}

	servicio := servicioOfTest(t, accounts, directorio, auth.MethodAD)

	if _, err := servicio.Login("ana.directorio@ejemplo.com", "una-contraseña-larga"); !errors.Is(err, ErrDirectoryUnavailable) {
		t.Fatalf("se esperaba ErrDirectoryUnavailable y llegó %v", err)
	}
}

// **And with an email that belongs to nobody, the directory being down is not told**: it is not known
// whether that person is from the directory, and saying so would tell a stranger how the house network
// is doing.
func TestUnknownEmailWithDirectoryDown(t *testing.T) {
	directorio := &directorioOfMentira{err: ErrDirectoryUnavailable}
	servicio := servicioOfTest(t, &accountsOfMentira{byEmail: map[string]auth.Account{}}, directorio, auth.MethodAD)

	if _, err := servicio.Login("quien.sea@ejemplo.com", "lo-que-sea"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("se esperaba ErrInvalidCredentials y llegó %v", err)
	}
}

// The same for a **local** account whose password is not valid and which is also in the directory: if
// the directory does not respond, the local sign-in still says the usual thing.
func TestLocalAccountWithDirectoryDownKeepsMessage(t *testing.T) {
	accounts := &accountsOfMentira{byEmail: map[string]auth.Account{
		"ana@ejemplo.com": {
			ID: 1, Name: "Ana", Email: "ana@ejemplo.com", PasswordHash: "$2a$12$loquesea",
			Role: auth.RoleUser, Origin: auth.OriginLocal, IsActive: true,
		},
	}}
	directorio := &directorioOfMentira{err: ErrDirectoryUnavailable}
	servicio := servicioOfTest(t, accounts, directorio, auth.MethodAD)

	if _, err := servicio.Login("ana@ejemplo.com", "la-que-no-es"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("se esperaba ErrInvalidCredentials y llegó %v", err)
	}
}

// **With the local method, a directory account has no door**: its password is not here, and there is
// no one to ask. It is the other side of "one method at a time".
func TestLocalMethodDirectoryAccountCannotSignIn(t *testing.T) {
	accounts := &accountsOfMentira{byEmail: map[string]auth.Account{
		"ana.directorio@ejemplo.com": {
			ID: 2, Name: "Ana", Email: "ana.directorio@ejemplo.com",
			Role: auth.RoleUser, Origin: auth.OriginAD, IsActive: true,
		},
	}}
	servicio := servicioOfTest(t, accounts, nil, auth.MethodLocal)

	if _, err := servicio.Login("ana.directorio@ejemplo.com", "una-contraseña-larga"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("se esperaba ErrInvalidCredentials y llegó %v", err)
	}
}

// A Keycloak account does not sign in through the email and password screen: its path is the round
// trip through the browser (docs/modules/auth.md, section 5.3).
func TestKeycloakAccountDoesNotSignInThroughForm(t *testing.T) {
	accounts := &accountsOfMentira{byEmail: map[string]auth.Account{
		"ana.directorio@ejemplo.com": {
			ID: 3, Name: "Ana", Email: "ana.directorio@ejemplo.com",
			Role: auth.RoleUser, Origin: auth.OriginKeycloak, IsActive: true,
		},
	}}
	servicio := servicioOfTest(t, accounts, &directorioOfMentira{}, auth.MethodAD)

	if _, err := servicio.Login("ana.directorio@ejemplo.com", "una-contraseña-larga"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("se esperaba ErrInvalidCredentials y llegó %v", err)
	}
}

// A deactivated account that **knows its password** gets its own message: it cannot fix it alone and
// has to call Support. It is information for someone who has already proved who they are.
func TestInactiveAccountIsReported(t *testing.T) {
	hash, err := HashPassword("la-local-larga")
	if err != nil {
		t.Fatalf("no se pudo cifrar: %v", err)
	}

	accounts := &accountsOfMentira{byEmail: map[string]auth.Account{
		"ana@ejemplo.com": {
			ID: 1, Name: "Ana", Email: "ana@ejemplo.com", PasswordHash: hash,
			Role: auth.RoleUser, Origin: auth.OriginLocal, IsActive: false,
		},
	}}
	servicio := servicioOfTest(t, accounts, &directorioOfMentira{}, auth.MethodLocal)

	if _, err := servicio.Login("ana@ejemplo.com", "la-local-larga"); !errors.Is(err, ErrAccountInactive) {
		t.Fatalf("se esperaba ErrAccountInactive y llegó %v", err)
	}
}

// **The factory account always signs in, and first**: it is not in the table, its password lives in
// the settings and it is the only door that cannot be closed. It is tested with the Keycloak method,
// which is the case where nobody else signs in through this screen: if the administrator chooses the
// wrong method, there is still a way to change it back (docs/users-and-permissions.md, section 8).
func TestFactoryAccountSignsInWithSettings(t *testing.T) {
	accounts := &accountsOfMentira{byEmail: map[string]auth.Account{}}
	servicio := servicioOfTest(t, accounts, nil, auth.MethodKeycloak)

	session, err := servicio.Login("admin", "la-de-fabrica-larga")
	if err != nil {
		t.Fatalf("la cuenta de fábrica debería entrar: %v", err)
	}
	if !session.Factory {
		t.Fatal("la sesión debería ser la de la cuenta de fábrica")
	}
	if session.Account.Role != auth.RoleAdministrator {
		t.Fatalf("el papel debería ser `administrador` y llegó %q", session.Account.Role)
	}

	if _, err := servicio.Login("admin", "la-que-no-es"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("se esperaba ErrInvalidCredentials y llegó %v", err)
	}
}

// **With the AD method you do not sign in with the local password**, not even having it valid: the
// installation path is the directory, and a local account —Support, Development— stays out until the
// method is local again. It is the consequence of "one method at a time", and the factory account is
// the exception (docs/modules/settings.md, section 5.8).
func TestADMethodRejectsLocalPassword(t *testing.T) {
	hash, err := HashPassword("la-local-larga")
	if err != nil {
		t.Fatalf("no se pudo cifrar: %v", err)
	}

	accounts := &accountsOfMentira{byEmail: map[string]auth.Account{
		"marta@ejemplo.com": {
			ID: 4, Name: "Marta", Email: "marta@ejemplo.com", PasswordHash: hash,
			Role: auth.RoleSupport, Origin: auth.OriginLocal, IsActive: true,
		},
	}}
	// The directory does not know that person: it is a local account, and with this method there is
	// no door.
	servicio := servicioOfTest(t, accounts, &directorioOfMentira{}, auth.MethodAD)

	if _, err := servicio.Login("marta@ejemplo.com", "la-local-larga"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("se esperaba ErrInvalidCredentials y llegó %v", err)
	}
}

// **And with the Keycloak method neither**: that path is a round trip through the browser and not this
// endpoint, so here there is no password to compare (docs/modules/auth.md, section 5.3).
func TestKeycloakMethodRejectsLocalPassword(t *testing.T) {
	hash, err := HashPassword("la-local-larga")
	if err != nil {
		t.Fatalf("no se pudo cifrar: %v", err)
	}

	accounts := &accountsOfMentira{byEmail: map[string]auth.Account{
		"marta@ejemplo.com": {
			ID: 4, Name: "Marta", Email: "marta@ejemplo.com", PasswordHash: hash,
			Role: auth.RoleSupport, Origin: auth.OriginLocal, IsActive: true,
		},
	}}
	servicio := servicioOfTest(t, accounts, nil, auth.MethodKeycloak)

	if _, err := servicio.Login("marta@ejemplo.com", "la-local-larga"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("se esperaba ErrInvalidCredentials y llegó %v", err)
	}
}

// What the login screen asks: the method that is set and which of the three paths is open. **Only
// one**, and with the AD method there is still a form —it is the same one, what changes is who answers
// it— (docs/modules/auth.md, decision 27).
func TestMethods(t *testing.T) {
	cases := []struct {
		method   string
		local    bool
		ad       bool
		keycloak bool
	}{
		{auth.MethodLocal, true, false, false},
		{auth.MethodAD, false, true, false},
		{auth.MethodKeycloak, false, false, true},
	}

	for _, caso := range cases {
		t.Run(caso.method, func(t *testing.T) {
			servicio := servicioOfTest(t, &accountsOfMentira{}, &directorioOfMentira{}, caso.method)

			caminos, err := servicio.Methods()
			if err != nil {
				t.Fatalf("no se pudieron leer los caminos: %v", err)
			}
			if caminos.Method != caso.method {
				t.Fatalf("el método debería ser %q y llegó %q", caso.method, caminos.Method)
			}
			if caminos.Local != caso.local || caminos.AD != caso.ad || caminos.Keycloak != caso.keycloak {
				t.Fatalf("con el método en %s los caminos no cuadran: %+v", caso.method, caminos)
			}
		})
	}
}

// Without installation settings —a freshly installed installation, which does not yet have its row—
// only the local path exists: that is what keeps it from being left with no door.
func TestWithoutSettingsOnlyLocalPath(t *testing.T) {
	firmante, err := auth.NewTokenManager("un-secreto-de-prueba-largo")
	if err != nil {
		t.Fatalf("no se pudo construir el firmante: %v", err)
	}

	servicio := NewService(&accountsOfMentira{}, nil, nil, firmante, Config{AdminPassword: "la-de-fabrica-larga"})

	caminos, err := servicio.Methods()
	if err != nil {
		t.Fatalf("no se pudieron leer los caminos: %v", err)
	}
	if caminos.Method != auth.MethodLocal || !caminos.Local || caminos.AD || caminos.Keycloak {
		t.Fatalf("sin configuración sólo debería haber camino local y llegó %+v", caminos)
	}
}

// `Knows` is what `users` asks before reactivating an AD account: it is answered with the saved
// settings, and without a configured directory there is no one to ask.
func TestKnows(t *testing.T) {
	servicio := servicioOfTest(t, &accountsOfMentira{}, &directorioOfMentira{people: map[string]struct {
		password string
		data     auth.DirectoryAccount
	}{
		"ana.directorio@ejemplo.com": {"la-del-directorio", auth.DirectoryAccount{}},
	}}, auth.MethodAD)

	if itConoce, err := servicio.Knows("ana.directorio@ejemplo.com"); err != nil || !itConoce {
		t.Fatalf("el directorio debería conocerla y llegó %v, %v", itConoce, err)
	}
	if itConoce, err := servicio.Knows("quien.sea@ejemplo.com"); err != nil || itConoce {
		t.Fatalf("el directorio no la conoce y llegó %v, %v", itConoce, err)
	}

	// And without a configured directory, the answer is that it cannot be checked.
	withoutDirectorio := NewService(&accountsOfMentira{}, nil, nil, servicio.session, Config{})
	withoutDirectorio.SetAccess(accesoOfMentira{method: auth.MethodLocal})
	if _, err := withoutDirectorio.Knows("ana.directorio@ejemplo.com"); !errors.Is(err, ErrDirectoryUnavailable) {
		t.Fatalf("se esperaba ErrDirectoryUnavailable y llegó %v", err)
	}
}
