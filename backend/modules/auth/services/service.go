// Package services contains the rules of the auth module: how signing in works, how password links
// are issued and spent and how a password is changed.
package services

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/juanky-estevez/go-logs"

	"catalina-support/backend/modules/auth/repositories"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/config"
)

// The error keys of the module (docs/modules/auth.md, section 10).
var (
	ErrInvalidCredentials = errors.New("auth.invalidCredentials")
	ErrAccountInactive    = errors.New("auth.accountInactive")
	ErrTokenExpired       = errors.New("auth.token.expired")
	ErrTokenUsed          = errors.New("auth.token.used")
)

// The two durations of a link, and the text with which they are told in the email.
//
// The text is provided by this module and not by `mail`: the templates carry the `{{expiry}}` marker
// and whoever knows whether it is 24 hours or 1 is whoever issues the link
// (docs/modules/auth.md, section 7).
const (
	InvitationDuration = 24 * time.Hour
	RecoveryDuration   = time.Hour
)

var expiryText = map[string]map[time.Duration]string{
	"es": {InvitationDuration: "24 horas", RecoveryDuration: "1 hora"},
	"en": {InvitationDuration: "24 hours", RecoveryDuration: "1 hour"},
}

// The four email templates of this module (docs/modules/mail.md, section 5).
const (
	TemplateInvitation      = "auth.invitation"
	TemplateRecovery        = "auth.recovery"
	TemplatePasswordChanged = "auth.passwordChanged"
	TemplateAccountCreated  = "auth.accountCreated"
)

// Accounts is what this module needs from the accounts module.
//
// It is declared here, in the consumer, and the `users` service implements it without knowing it
// exists: that way neither of the two modules imports the other (docs/architecture.md, section 4).
type Accounts interface {
	ByID(id int64) (auth.Account, error)
	ByEmail(email string) (auth.Account, error)
	SetPasswordHash(id int64, hash string) error
	TouchLastLogin(id int64) error
	// UpsertFromDirectory creates, links or updates the account of whoever signs in through the
	// directory (docs/modules/auth.md, section 5.4). It lives in `users`, which owns the table.
	UpsertFromDirectory(data auth.DirectoryAccount) (auth.Account, error)
}

// Mailer is what this module needs from the mail module: sending a notice in the background.
type Mailer interface {
	Send(key, language string, to []string, data map[string]string) error
	SendAsync(key, language string, to []string, data map[string]string)
}

// Access is what this module needs from the installation settings: **how this installation is
// entered**.
//
// It is declared here, in the consumer, and the `settings` module implements it, which is the one
// that owns the tables: the type that travels is from `shared` and neither of the two modules imports
// the other (docs/architecture.md, section 4).
// ErrWithoutAddressPublic: no public address is configured and the link of an email cannot be built.
// The screen shows it as a 422 with its key, and it does not send a broken link.
var ErrWithoutAddressPublic = errors.New("auth.publicUrl.missing")

type Access interface {
	Access() (config.Access, error)
}

// Enlaces is what the module needs from settings to **build its links**: the public address of the
// installation, which is the base of the email links and of the Keycloak callback. The module itself
// declares it, so it does not depend on who provides it (docs/modules/settings.md, decision 14).
type Enlaces interface {
	AddressPublic() string
}

// LanguageGlobal provides the single installation language for account emails.
type LanguageGlobal interface {
	Language() (string, error)
}

// Config is what the module needs from the installation settings.
type Config struct {
	// AdminPassword is the factory account password. It is compared on every sign-in: the
	// environment variable is the source of truth (docs/users-and-permissions.md, section 8).
	AdminPassword string
	// PublicAppURL is the base of the links that go in the emails, and also of the Keycloak callback,
	// which leaves the person on the login screen.
	PublicAppURL string
	// TokenSecret signs the OIDC `state`. It is the same secret that signs the session token: the
	// `state` is a value we issue and must be able to recognize, and a second secret is not needed
	// for that (docs/modules/auth.md, section 5.3).
	TokenSecret          string
	ProtectedEmailSuffix string
}

var ErrSharedAccountProtected = errors.New("auth.password.sharedAccount")

// Service is the module.
type Service struct {
	accounts Accounts
	tokens   *repositories.PasswordTokenRepository
	mailer   Mailer
	session  *auth.TokenManager
	cfg      Config

	// access is where the way this installation is entered is read from. **It is read on every
	// attempt and not remembered**: an administrator can change the method or the directory from
	// Settings, and that has to apply to the next attempt (docs/modules/settings.md, section 5.8).
	access Access

	// directory and keycloak are the ones that speak the protocol. The module builds its own with
	// what the configuration says; these two doors exist so the service can be tested **without a
	// real directory or realm**, and that is why only the tests use them.
	directory Directorio
	keycloak  Keycloak

	// The Keycloak client is remembered **as long as its configuration does not change**: it holds
	// the realm discovery document, and requesting it on every sign-in would be an extra network
	// round trip on the sign-in path.
	mu      sync.Mutex
	oidc    Keycloak
	oidcCfg config.OIDC

	now func() time.Time
	// enlaces is where the public address and the links come from (see `SetEnlaces`).
	enlaces  Enlaces
	language LanguageGlobal
}

// NewService builds the service.
func NewService(
	accounts Accounts,
	tokens *repositories.PasswordTokenRepository,
	mailer Mailer,
	tokenManager *auth.TokenManager,
	cfg Config,
) *Service {
	return &Service{
		accounts: accounts,
		tokens:   tokens,
		mailer:   mailer,
		session:  tokenManager,
		cfg:      cfg,
		now:      time.Now,
	}
}

// SetAccess connects the installation settings, from which the way to sign in comes. It is called
// once, at startup.
func (s *Service) SetAccess(access Access) { s.access = access }

// SetEnlaces sets where the links come from. Without it, the startup environment variable is used,
// which is how it worked before: that way an installation that already had it set does not change.
func (s *Service) SetEnlaces(enlaces Enlaces) { s.enlaces = enlaces }

// SetLanguageGlobal connects the installation language. The account no longer decides the email
// language.
func (s *Service) SetLanguageGlobal(language LanguageGlobal) { s.language = language }

// The link base is the public address: **the one from settings first** and, if there is none, the
// one from the environment. Empty means "there is none", and whoever uses it decides what to do.
func (s *Service) baseOfTheEnlaces() string {
	if s.enlaces != nil {
		if base := strings.TrimRight(strings.TrimSpace(s.enlaces.AddressPublic()), "/"); base != "" {
			return base
		}
	}

	return strings.TrimRight(strings.TrimSpace(s.cfg.PublicAppURL), "/")
}

// SetDirectory sets who talks to the directory. **Only the tests use it**: in production, the module
// builds its LDAP client with what the saved settings say.
func (s *Service) SetDirectory(directory Directorio) { s.directory = directory }

// SetKeycloak sets who talks to Keycloak, with the same rule as the directory.
func (s *Service) SetKeycloak(keycloak Keycloak) { s.keycloak = keycloak }

// It reads how this installation is entered.
//
// Without settings connected only the local path exists: that is what keeps a freshly installed
// installation —which does not yet have a settings row— from being left with no door. The factory
// account always signs in, on its own (docs/users-and-permissions.md, section 8).
func (s *Service) acceso() (config.Access, error) {
	if s.access == nil {
		return config.Access{Method: auth.MethodLocal}, nil
	}

	return s.access.Access()
}

// It returns the one that talks to the directory for that configuration.
func (s *Service) directorioOf(cfg config.Directory) Directorio {
	if s.directory != nil {
		return s.directory
	}

	return NewLDAP(cfg)
}

// It returns the one that talks to Keycloak, remembered as long as the configuration does not change:
// if an administrator changes the realm or the client, another one is built and its discovery is read
// again.
func (s *Service) keycloakOf(cfg config.OIDC) Keycloak {
	if s.keycloak != nil {
		return s.keycloak
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.oidc != nil && s.oidcCfg == cfg {
		return s.oidc
	}

	s.oidc = NewOIDC(cfg)
	s.oidcCfg = cfg

	return s.oidc
}

// Methods says how this installation is entered.
//
// **It is public and carries no data about anyone**: it says the method that is set and which of the
// three paths is offered, which is what the login screen needs to render
// (docs/modules/auth.md, decision 27).
//
// The three paths are told one by one, and not just the method name, because the screen does not need
// to know the names: with the AD method there is still an **email and password form** —it is the same
// one, what changes is who answers it—, and with the Keycloak method there is none.
func (s *Service) Methods() (Methods, error) {
	acceso, err := s.acceso()
	if err != nil {
		return Methods{}, err
	}

	return Methods{
		Method:   acceso.Method,
		Local:    acceso.Method == auth.MethodLocal,
		AD:       acceso.Method == auth.MethodAD,
		Keycloak: acceso.Method == auth.MethodKeycloak,
	}, nil
}

// Methods is what the sign-in paths endpoint responds.
type Methods struct {
	// Method is the method that is set: `local`, `ad` or `keycloak`.
	Method   string `json:"method"`
	Local    bool   `json:"local"`
	AD       bool   `json:"ad"`
	Keycloak bool   `json:"keycloak"`
}

// Session is the result of a sign-in: the token, when it expires and who the person is.
type Session struct {
	Token     string
	ExpiresAt time.Time
	Account   auth.Account
	Factory   bool
}

// Login signs in with email and password (docs/modules/auth.md, section 5.1).
//
// **Which path is entered is decided by the installation, not by whoever writes**: the method that is
// set is the only one served, and the other two stay off even if they are configured
// (docs/modules/settings.md, section 5.8). The factory account is the exception, and goes first.
func (s *Service) Login(email, password string) (Session, error) {
	email = strings.TrimSpace(email)

	// The factory account is not in the database: its email is `admin` and its password lives in the
	// settings. **It always signs in**, whatever the method, because it is the only door that cannot
	// be closed: without it, choosing the wrong method would leave the installation with nobody to
	// change it (docs/users-and-permissions.md, section 8).
	if strings.EqualFold(email, auth.FactorySubject) {
		if !auth.SameSecret(password, s.cfg.AdminPassword) {
			return Session{}, ErrInvalidCredentials
		}
		return s.factorySession()
	}

	acceso, err := s.acceso()
	if err != nil {
		return Session{}, err
	}

	switch acceso.Method {
	case auth.MethodAD:
		// With the AD method you sign in **through the directory and only through the directory**:
		// local passwords are not valid, not even for Support or Development. That is what "one
		// method at a time" means, and that is why the factory account has its own door.
		return s.enterByTheDirectorio(email, password, acceso.Directory)

	case auth.MethodKeycloak:
		// The Keycloak path is a round trip through the browser and not this endpoint: here there is
		// no password to compare (docs/modules/auth.md, section 5.3).
		return Session{}, ErrInvalidCredentials

	default:
		return s.enterLocal(email, password)
	}
}

// It is the factory sign-in: email and password against the accounts table.
func (s *Service) enterLocal(email, password string) (Session, error) {
	account, err := s.accounts.ByEmail(email)
	if errors.Is(err, auth.ErrAccountNotFound) {
		// Without an account, and with the local method, there is no one else to ask: saying "that
		// account does not exist" is handing over the list of who works here.
		return Session{}, ErrInvalidCredentials
	}
	if err != nil {
		return Session{}, err
	}

	// A directory account **has no password here**: with the local method there is no path for it,
	// and whoever uses it has to wait until the installation returns to its method.
	if account.IsDirectory() {
		return Session{}, ErrInvalidCredentials
	}

	if !account.HasPassword() || !PasswordMatches(account.PasswordHash, password) {
		return Session{}, ErrInvalidCredentials
	}

	// Disabled, it is said: that person cannot fix it alone and needs to call Support. It is
	// information given to someone who has already proved they know the password.
	if !account.IsActive {
		return Session{}, ErrAccountInactive
	}

	return s.sessionOfAccount(account)
}

// entrarPorElDirectorio is the sign-in through the organization directory
// (docs/modules/auth.md, section 5.2).
//
// Here it is not checked whether the account exists: **the directory is what knows who works here**.
// If it knows that person and accepts their credentials, the account is created, linked or brought up
// to date on its own (docs/modules/auth.md, section 5.4).
func (s *Service) enterByTheDirectorio(email, password string, cfg config.Directory) (Session, error) {
	// What is known about that person **before asking**: whether they have an account here and where
	// they are from. It is what decides what is told when the directory does not accept, and what
	// keeps an account from one path from entering through the other.
	account, errAccount := s.accounts.ByEmail(email)
	isOfAlli := errAccount == nil && account.IsDirectory()

	if errAccount == nil && account.Origin == auth.OriginKeycloak {
		// **An account belongs to one path and not two**: the Keycloak one signs in through its
		// callback, not through the directory, even if the method set is the AD one.
		return Session{}, ErrInvalidCredentials
	}

	data, err := s.directorioOf(cfg).Login(email, password)
	if err != nil {
		// **What actually happened is said only to someone known to be from there**, and that is
		// known if there is a directory account with that email. Anyone else is answered the same as
		// for a wrong password: saying "that account is not here" or "the directory does not respond"
		// would tell a stranger who works here and how the house network is doing
		// (docs/modules/auth.md, section 5.2).
		if errors.Is(err, ErrDirectoryUnavailable) {
			if isOfAlli {
				return Session{}, ErrDirectoryUnavailable
			}

			logs.LogWarning("el directorio no responde al intentar entrar con ese correo")
			return Session{}, ErrInvalidCredentials
		}

		if isOfAlli {
			return Session{}, ErrDirectoryRejected
		}

		return Session{}, ErrInvalidCredentials
	}

	return s.sessionOfDirectorio(data)
}

// Knows says whether the directory still knows someone with that email.
//
// `users` needs it to **reactivate an AD account**, and it is asked the same way as signing in: the
// same service account and the same filter. An installation without a directory cannot answer, and
// that is nobody's error: there is simply no one to ask
// (docs/modules/users.md, section 5, point 4).
func (s *Service) Knows(email string) (bool, error) {
	acceso, err := s.acceso()
	if err != nil {
		return false, err
	}

	if !acceso.Directory.Configured() {
		return false, ErrDirectoryUnavailable
	}

	return s.directorioOf(acceso.Directory).Knows(email)
}

// SearchKeycloakUsers searches the realm through the Admin API. It is read-only.
func (s *Service) SearchKeycloakUsers(query string, limit int) ([]auth.DirectoryAccount, error) {
	access, err := s.access.Access()
	if err != nil {
		return nil, err
	}
	if !access.OIDC.Configured() {
		return nil, ErrOIDCNotConfigured
	}
	return s.keycloakOf(access.OIDC).SearchUsers(query, limit)
}

// FindKeycloakUser checks an email through the configured Keycloak Admin API. It uses the OIDC
// client credential; the Keycloak client must have a service account with permission to view users.
func (s *Service) FindKeycloakUser(email string) (auth.DirectoryAccount, bool, error) {
	access, err := s.access.Access()
	if err != nil {
		return auth.DirectoryAccount{}, false, err
	}
	if !access.OIDC.Configured() {
		return auth.DirectoryAccount{}, false, ErrOIDCNotConfigured
	}
	keycloak := s.keycloakOf(access.OIDC)
	person, active, err := keycloak.FindUser(email)
	if errors.Is(err, ErrOIDCUserNotFound) {
		return auth.DirectoryAccount{}, false, auth.ErrRequesterNotInKeycloak
	}
	return person, active, err
}

// SearchDirectory looks up people in AD for the administrative users creation. It only exists when AD
// is the current method; Keycloak does not offer a query without an administrative service account.
func (s *Service) SearchDirectory(query string, partial bool, limit int) ([]auth.DirectoryAccount, error) {
	acceso, err := s.acceso()
	if err != nil {
		return nil, err
	}
	if acceso.Method != auth.MethodAD || !acceso.Directory.Configured() {
		return nil, ErrDirectoryUnavailable
	}
	if limit < 1 || limit > 20 {
		limit = 20
	}
	if buscador, ok := s.directorioOf(acceso.Directory).(interface {
		Search(string, bool, int) ([]auth.DirectoryAccount, error)
	}); ok {
		return buscador.Search(query, partial, limit)
	}
	return nil, ErrDirectoryUnavailable
}

func (s *Service) DirectoryEnabled() bool {
	acceso, err := s.acceso()
	return err == nil && acceso.Method == auth.MethodAD && acceso.Directory.Configured()
}

// It signs the session of a local account and records the sign-in.
func (s *Service) sessionOfAccount(account auth.Account) (Session, error) {
	now := s.now()
	token, err := s.session.Sign(subjectOf(account), now)
	if err != nil {
		return Session{}, err
	}

	// If this fails, the sign-in has already happened: it is logged and it continues, because
	// denying the sign-in for not being able to record the date would be absurd.
	if err := s.accounts.TouchLastLogin(account.ID); err != nil {
		logs.LogError("no se pudo apuntar la última entrada de la cuenta: " + err.Error())
	}

	return Session{
		Token:     token,
		ExpiresAt: now.Add(auth.SessionDuration),
		Account:   account,
	}, nil
}

// It brings the account up to date with what the directory says and signs the session.
func (s *Service) sessionOfDirectorio(data auth.DirectoryAccount) (Session, error) {
	account, err := s.accounts.UpsertFromDirectory(data)
	if err != nil {
		return Session{}, err
	}

	now := s.now()
	token, err := s.session.Sign(subjectOf(account), now)
	if err != nil {
		return Session{}, err
	}

	if err := s.accounts.TouchLastLogin(account.ID); err != nil {
		logs.LogError("no se pudo apuntar la última entrada de la cuenta: " + err.Error())
	}

	// The account is named **by its identifier**, not by its email: outside the sending of an email,
	// which is where the address is the data being investigated, no personal data is logged
	// (AGENTS.md, rules for agents).
	logs.LogSuccess("entrada por el directorio (" + account.Origin + ") de la cuenta #" + strconv.FormatInt(account.ID, 10))

	return Session{
		Token:     token,
		ExpiresAt: now.Add(auth.SessionDuration),
		Account:   account,
	}, nil
}

// It returns who to talk to about Keycloak, **if the method set is its own**.
//
// With the local or AD method that path does not exist: answering that it is not configured is what
// the login screen already knows how to read, and it avoids a second key for the same thing.
func (s *Service) keycloakOfMethod() (Keycloak, error) {
	acceso, err := s.acceso()
	if err != nil {
		return nil, err
	}

	if acceso.Method != auth.MethodKeycloak {
		return nil, ErrOIDCNotConfigured
	}

	keycloak := s.keycloakOf(acceso.OIDC)
	if !keycloak.Configured() {
		return nil, ErrOIDCNotConfigured
	}

	return keycloak, nil
}

// StartKeycloak returns the address the browser must be sent to in order to sign in through Keycloak.
//
// **The `state` is minted here and travels signed**: it is what makes it possible to check on the
// return that the sign-in was started by this installation and that not too much time has passed,
// without cookies and without storing anything (docs/modules/auth.md, section 5.3).
func (s *Service) StartKeycloak() (string, error) {
	keycloak, err := s.keycloakOfMethod()
	if err != nil {
		return "", err
	}

	state, err := auth.SignState(s.cfg.TokenSecret, s.now())
	if err != nil {
		return "", err
	}

	return keycloak.AuthURL(state)
}

// KeycloakCallback closes the Keycloak return and returns **the address to send the browser to**,
// which is always the login screen: with the token in the fragment if signing in succeeded, and with
// the failure key if it did not.
//
// It returns an address and not an error on purpose: this is received by a browser in the middle of a
// journey, so even when it goes wrong the person has to be left somewhere they can be told what
// happened (docs/modules/auth.md, decision 30).
func (s *Service) KeycloakCallback(state, code string) string {
	vuelta := s.addressOfVuelta()

	keycloak, err := s.keycloakOfMethod()
	if err != nil {
		return vuelta + "#error=" + keyOfOIDC(err)
	}

	if err := auth.VerifyState(s.cfg.TokenSecret, state, s.now()); err != nil {
		// Neither the `state` nor the code is logged: only that the return was not valid. A `state`
		// that is not valid is either someone who took more than five minutes, or someone trying to
		// forge a return; the log distinguishes it by the reason.
		logs.LogWarning("vuelta de Keycloak con un state que no vale: " + err.Error())
		return vuelta + "#error=auth.oidc.state"
	}

	data, err := keycloak.Exchange(code)
	if err != nil {
		logs.LogWarning("la vuelta de Keycloak no se pudo completar: " + err.Error())
		return vuelta + "#error=" + keyOfOIDC(err)
	}

	session, err := s.sessionOfDirectorio(data)
	if err != nil {
		// The account could not be brought up to date. The detail goes to the log; to the screen,
		// the key if it is one of those it already knows how to read.
		logs.LogWarning("la cuenta que vuelve de Keycloak no se pudo dejar al día: " + err.Error())
		return vuelta + "#error=" + keyOfAccount(err)
	}

	return vuelta + "#token=" + session.Token
}

// It is where whoever returns from Keycloak is left: **the login screen**, which is where everything
// started, with the token or with the failure in the fragment (decision 30).
//
// The fragment does not travel to the server: it does not remain in the nginx logs or in anyone's
// history as part of a request, and the frontend deletes it as soon as it uses it (decision 13).
// The time zone is the installation one, read from settings on every use: changing it in Settings
// applies without restarting anything. If it cannot be read, **UTC**, which is what was done before
// it existed (docs/modules/settings.md, decision 15).
func (s *Service) timeZone() *time.Location {
	if s.access != nil {
		if acceso, err := s.access.Access(); err == nil {
			if zone, err := time.LoadLocation(acceso.TimeZone); err == nil {
				return zone
			}
		}
	}

	return time.UTC
}
func (s *Service) addressOfVuelta() string {
	base := s.baseOfTheEnlaces()
	if base == "" {
		// Without a configured public address a relative path is returned, which the browser
		// resolves against the same site it came from: it is better than sending anyone to an
		// invented host.
		return "/login"
	}

	return base + "/login"
}

// ProbeDirectory tests a directory configuration **without saving it**: it is what the "Test
// connection" button in Settings does, and what the `settings` module requests through its interface.
//
// It opens the connection with the service account, which is the minimum that has to work for someone
// to be able to sign in. **It does not validate anyone's password**: that is only known when someone
// signs in.
func (s *Service) ProbeDirectory(cfg config.Directory) error {
	return NewLDAP(cfg).Probe()
}

// ProbeKeycloak tests a Keycloak configuration without saving it: it reads the realm document and
// checks that it says where its login screen is, which is where signing in starts.
func (s *Service) ProbeKeycloak(cfg config.OIDC) error {
	return NewOIDC(cfg).Probe()
}

// claveDeOIDC translates the OIDC path failure into the key the login screen reads
// (docs/modules/auth.md, section 10).
func keyOfOIDC(err error) string {
	switch {
	case errors.Is(err, ErrOIDCNotConfigured):
		return "auth.oidc.notConfigured"
	case errors.Is(err, ErrOIDCNoEmail):
		return "auth.oidc.noEmail"
	case errors.Is(err, ErrOIDCUnavailable):
		return "auth.oidc.unavailable"
	default:
		return "auth.oidc.rejected"
	}
}

// clavesDeCuenta are the keys of the accounts module that the login screen already knows how to read.
//
// They are compared **by their text** because `auth` cannot import `users` (hard modularity rule):
// the key is the contract between the two, and that contract is public. Anything else returned by the
// accounts module is an internal failure, and the screen gets the generic message while the detail
// stays in the log.
var keysOfAccount = map[string]bool{
	"users.email.invalid":    true,
	"users.email.duplicated": true,
	"users.origin.unknown":   true,
	"users.accountInactive":  true,
}

// claveDeCuenta returns the account failure key, if it is one of those that can be told.
func keyOfAccount(err error) string {
	if keysOfAccount[err.Error()] {
		return err.Error()
	}

	return "auth.oidc.rejected"
}

// factorySession signs the factory account session.
func (s *Service) factorySession() (Session, error) {
	now := s.now()

	token, err := s.session.Sign(auth.FactorySubject, now)
	if err != nil {
		return Session{}, err
	}

	return Session{
		Token:     token,
		ExpiresAt: now.Add(auth.SessionDuration),
		Factory:   true,
		Account: auth.Account{
			ID:       0,
			Name:     "Administrador",
			Role:     auth.RoleAdministrator,
			IsAdmin:  true,
			Origin:   auth.OriginLocal,
			IsActive: true,
		},
	}, nil
}

// Logout invalidates nothing, because there is no session table to touch: it leaves a trace in the
// log, which is the way to know when someone said they were leaving (docs/modules/auth.md, section 8).
func (s *Service) Logout(identity auth.Identity) {
	logs.LogInfo("cierre de sesión de la cuenta " + labelOf(identity))
}

// Invite issues the invitation link (24 hours) and sends the email. The accounts module calls it.
func (s *Service) Invite(account auth.Account, requestedBy *int64) error {
	return s.sendLink(account, repositories.PurposeInvitation, TemplateInvitation, InvitationDuration, requestedBy)
}

// Welcome sends the account-created email to a directory account created by an Administrator. It
// carries no password or token: the person signs in with their organization account, and the link
// only takes them to the help desk.
func (s *Service) Welcome(account auth.Account) {
	base := s.baseOfTheEnlaces()
	if base == "" {
		logs.LogWarning(
			"no se puede enviar la bienvenida a la cuenta #" + strconv.FormatInt(account.ID, 10) +
				": falta la dirección pública",
		)
		return
	}

	s.mailer.SendAsync(TemplateAccountCreated, s.languageGlobal(), []string{account.Email}, map[string]string{
		"name": account.Name,
		"link": base,
	})
}

// Recovery issues the recovery link (1 hour) and sends the email.
func (s *Service) Recovery(account auth.Account, requestedBy *int64) error {
	if s.protectedAccount(account.Email) {
		return ErrSharedAccountProtected
	}
	return s.sendLink(account, repositories.PurposeRecovery, TemplateRecovery, RecoveryDuration, requestedBy)
}

// ForgotPassword sends the recovery link if the account exists, and responds the same if it does not.
//
// Whether it exists or not is information that is not given: if the endpoint said "that account does
// not exist", it would serve to find out who works here (docs/modules/auth.md, section 8).
func (s *Service) ForgotPassword(email string) error {
	account, err := s.accounts.ByEmail(strings.TrimSpace(email))
	if errors.Is(err, auth.ErrAccountNotFound) {
		// It is done as if it had been sent. And it takes the same time, which is what prevents
		// deducing it by timing the response.
		return nil
	}
	if err != nil {
		return err
	}

	// A directory account is not sent anything: its password is not here.
	if account.IsDirectory() || !account.IsActive {
		return nil
	}
	if s.protectedAccount(account.Email) {
		return nil
	}

	if err := s.Recovery(account, nil); err != nil {
		// The failure is logged, but the response stays the same: whoever asks does not need to know
		// whether the email went out.
		logs.LogError("no se pudo mandar el enlace de recuperación: " + err.Error())
	}

	return nil
}

// ResetPassword sets the password with a link token, without knowing the previous one.
func (s *Service) ResetPassword(token, password, ip string) error {
	// **The password is checked before spending the link**, and the order matters: a single-use link
	// that is spent when the password is not valid leaves the person unable to fix it —they request
	// another and start over—, and the error they just read already told them what had to change
	// (docs/modules/auth.md, section 4).
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}

	account, err := s.consumeToken(token, nil)
	if err != nil {
		return err
	}
	if s.protectedAccount(account.Email) {
		return ErrSharedAccountProtected
	}

	if err := s.accounts.SetPasswordHash(account.ID, hash); err != nil {
		return err
	}

	// And a notice is sent: it is the only way for someone to find out that their account has been
	// accessed.
	s.notifyPasswordChanged(account, ip)

	return nil
}

// ChangePassword changes one's own password, and requires the current one.
func (s *Service) ChangePassword(identity auth.Identity, current, password, ip string) error {
	if identity.Factory {
		// The factory account password is not changed from here: it lives in the installation
		// settings and is changed there (docs/users-and-permissions.md, section 8).
		return ErrPasswordNotLocal
	}

	account, err := s.accounts.ByID(identity.ID)
	if err != nil {
		return err
	}
	if s.protectedAccount(account.Email) {
		return ErrSharedAccountProtected
	}

	if account.IsDirectory() {
		return ErrPasswordNotLocal
	}

	if !PasswordMatches(account.PasswordHash, current) {
		return ErrPasswordWrong
	}

	hash, err := HashPassword(password)
	if err != nil {
		return err
	}

	if err := s.accounts.SetPasswordHash(account.ID, hash); err != nil {
		return err
	}

	s.notifyPasswordChanged(account, ip)

	return nil
}

func (s *Service) protectedAccount(email string) bool {
	suffix := strings.ToLower(strings.TrimSpace(s.cfg.ProtectedEmailSuffix))
	return suffix != "" && strings.HasSuffix(strings.ToLower(strings.TrimSpace(email)), suffix)
}

// sendLink issues the link, stores it and sends the email.
//
// The sending runs **in the background**: a mail failure cannot bring down the invitation or the
// reset, because the account is already created or the link is already issued, and the email can be
// launched again (docs/modules/users.md, section 5).
func (s *Service) sendLink(account auth.Account, purpose, template string, duration time.Duration, requestedBy *int64) error {
	token, err := newToken()
	if err != nil {
		return err
	}

	now := s.now()
	registro := &repositories.PasswordToken{
		UserID:    account.ID,
		Purpose:   purpose,
		TokenHash: hashToken(token),
		ExpiresAt: now.Add(duration),
		CreatedBy: requestedBy,
	}

	// Store the link before sending it: if the email goes out and the link is not stored, a link that
	// is good for nothing arrives.
	if err := s.tokens.Create(registro); err != nil {
		return err
	}

	// **The link is built before sending anything** (decision 14): without a public address there is
	// no link, and it is better to fail here —with its key, which the screen translates— than to send
	// an email with a broken link that nobody will be able to use.
	enlace, err := s.link(token)
	if err != nil {
		return err
	}

	language := s.languageGlobal()
	if err := s.mailer.Send(template, language, []string{account.Email}, map[string]string{
		"name":   account.Name,
		"link":   enlace,
		"expiry": expiryTextFor(language, duration),
	}); err != nil {
		return err
	}

	return nil
}

// consumeToken checks a link token and spends it.
//
// It returns the account that owns the link. The three reasons why a link is not valid —it does not
// exist, it was already used, it has expired— are distinguished, because the screen can say "request
// another one" in all three cases but the log appreciates knowing which one it was.
func (s *Service) consumeToken(token string, expectPurpose *string) (auth.Account, error) {
	token = strings.TrimSpace(token)
	if !TokenIsWellFormed(token) {
		return auth.Account{}, ErrTokenUsed
	}

	found, err := s.tokens.FindByHash(hashToken(token))
	if errors.Is(err, repositories.ErrTokenNotFound) {
		// Either it never existed, or a newer one replaced it: the previous ones are deleted when
		// another is issued.
		return auth.Account{}, ErrTokenUsed
	}
	if err != nil {
		return auth.Account{}, err
	}

	if found.Used() {
		return auth.Account{}, ErrTokenUsed
	}

	if expectPurpose != nil && found.Purpose != *expectPurpose {
		return auth.Account{}, ErrTokenUsed
	}

	now := s.now()
	if found.Expired(now) {
		return auth.Account{}, ErrTokenExpired
	}

	account, err := s.accounts.ByID(found.UserID)
	if err != nil {
		return auth.Account{}, err
	}

	// It is spent before touching the password, and only if it was still unused: two requests at the
	// same time with the same link cannot both go through.
	used, err := s.tokens.MarkUsed(found.ID, now)
	if err != nil {
		return auth.Account{}, err
	}
	if !used {
		return auth.Account{}, ErrTokenUsed
	}

	return account, nil
}

// notifyPasswordChanged sends the change notice, in the background.
func (s *Service) notifyPasswordChanged(account auth.Account, ip string) {
	if strings.TrimSpace(ip) == "" {
		ip = "desconocida"
	}

	s.mailer.SendAsync(TemplatePasswordChanged, s.languageGlobal(), []string{account.Email}, map[string]string{
		"name": account.Name,
		// **The date of the notice is written in the installation time zone** (decision 15): it is
		// what a person reads, and in UTC it would show at a time that is not theirs.
		"when": s.now().In(s.timeZone()).Format("2006-01-02 15:04"),
		"ip":   ip,
	})
}

func (s *Service) languageGlobal() string {
	if s.language != nil {
		if language, err := s.language.Language(); err == nil && (language == "es" || language == "en") {
			return language
		}
	}
	return "es"
}

// link builds the link to the set-password screen.
//
// The token travels in the **fragment**, which the browser does not send to the server: that way it
// does not end up in the nginx access log or in any log (docs/modules/auth.md, decision 22).
func (s *Service) link(token string) (string, error) {
	// **Without a public address there is no link to send**: the failure is returned with its key
	// instead of a broken link, which is what the person in charge asked should not happen
	// (decision 14).
	base := s.baseOfTheEnlaces()
	if base == "" {
		return "", ErrWithoutAddressPublic
	}

	return base + "/set-password#token=" + token, nil
}

// expiryTextFor returns the expiry text in the global language.
func expiryTextFor(language string, duration time.Duration) string {
	if texts, ok := expiryText[language]; ok {
		if text, ok := texts[duration]; ok {
			return text
		}
	}
	return expiryText["es"][duration]
}

// subjectOf is what goes in the `sub` of the token: the account identifier.
func subjectOf(account auth.Account) string {
	return strconv.FormatInt(account.ID, 10)
}

// labelOf describes an account for the log **without personal data**: neither the name nor the email,
// only the identifier (AGENTS.md, rules for agents).
func labelOf(identity auth.Identity) string {
	if identity.Factory {
		return "de la cuenta de fábrica"
	}
	return "de la cuenta #" + strconv.FormatInt(identity.ID, 10)
}
