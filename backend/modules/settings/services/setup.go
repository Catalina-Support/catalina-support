package services

import (
	"errors"
	"net/mail"
	"strings"
	"sync"
	"time"

	"github.com/juanky-estevez/go-logs"

	"catalina-support/backend/shared/auth"
)

// ErrAlreadyInstalada: the installation already has its seal, so **the wizard cannot be run
// again** from the screen or from the API. It is what prevents someone from rewriting the configuration
// of a running installation (docs/first-start.md, section 2).
var ErrAlreadyInstalled = errors.New("setup.alreadyInstalled")

// ErrPasoIncompleto: the step is missing something of its own. Each step checks **only its own part**, because the
// rest of the configuration is not set yet: the wizard goes from empty to complete.
var ErrPasoIncompleto = errors.New("setup.step.incomplete")

// ErrEmailIncompleto: the outgoing mail data is not complete or is not valid.
var ErrEmailIncompleto = errors.New("setup.mail.incomplete")

// ErrEmailInalcanzable: the mail server did not answer, or did not accept authentication.
// The detail stays in the log; the screen is told that configuration is not usable.
var ErrEmailInalcanzable = errors.New("setup.mail.unreachable")
var ErrEmailDestinationInvalid = errors.New("setup.mail.recipientInvalid")
var ErrEmailLimit = errors.New("setup.mail.rateLimited")

// ProberOfIA is what this module needs to be able to say whether the AI engine responds, and to
// test it from Settings. It is declared by the consumer and implemented by the `ai` module, which is the one
// that knows how to talk to the engine.
type ProberOfIA interface {
	Available() bool
	// Probar checks that the engine at that address answers. The address is passed on purpose:
	// the test is of **what is on the screen**, not of what is saved.
	Probar(url string) error
	ProbarSettings(url, model, provider, authType, authHeader, credential, language string) error
	ProbarGreeting(url, model, language, current string) (string, error)
}

// ProberOfEmail is what this module needs to **test outgoing mail without sending any
// email**: it opens the connection and validates authentication —host, port, TLS, user and password— and
// delivers no message. It is declared by the consumer and implemented by the `mail` module, which is the one that knows
// how to talk to a mail server (docs/first-start.md, section 3).
type ProberOfEmail interface {
	ProbarEmail(email EmailSaliente, recipient, language, installation string) error
}

// EmailSaliente is outgoing mail **with its secrets**, for testing: what is sent to the
// mail module is what is on the screen, not what is saved. Declared here and translated in
// the wiring, like everything that crosses from one module to another.
type EmailSaliente struct {
	Host             string
	Port             string
	SecurityMode     string
	InsecureAccepted bool
	User             string
	Password         string
	FromName         string
	FromEmail        string
}

// StateOfInstallation is what the installation view needs to start: whether it is already installed
// —and then it is not shown— and what is set, so it can **continue where it left off**.
//
// **Without secrets**: neither the directory password nor the Keycloak one nor the outgoing mail one leave here;
// it only says **whether** one is set, which is what the screen needs so as not to ask for it again.
type StateOfInstallation struct {
	Installed    bool
	AIRequired   bool
	Name         string
	Language     string
	PrimaryColor string
	EntryMethod  string
	TimeZone     string
	PublicAppURL string

	Directory DirectoryView
	Keycloak  KeycloakView

	// Mail says whether outgoing mail is already set, and with which sender.
	MailSet              bool
	MailHost             string
	MailPort             string
	MailSecurityMode     string
	MailInsecureAccepted bool
	MailUser             string
	MailFromName         string
	MailFromEmail        string

	// AiAvailable is the current state of the engine. A later outage does not undo the valid saved
	// activation or prevent sealing the installation (docs/first-start.md, section 11).
	AiAvailable bool
	AI          AIConfigurationView
}

// PasoOfInstallation is what **one step** of the wizard brings. Each step uses its own part and leaves the rest
// as it is.
type PasoOfInstallation struct {
	// Step 1: the installation.
	Name         string
	Language     string
	PrimaryColor string
	// Step 2: how one signs in.
	EntryMethod string
	Directory   DirectoryInput
	Keycloak    KeycloakInput
	// Step 3: where it is.
	TimeZone     string
	PublicAppURL string
	// Step 4: outgoing mail.
	Mail MailInput
	// Step 5: the AI engine. It is tested and activated as a single operation.
	AI AIConfigurationInput
}

// MailInput is outgoing mail as it arrives from the screen. An empty `Password` means
// **"do not change it"**, as in the directory: the saved password never leaves through the API.
type MailInput struct {
	Host             string
	Port             string
	SecurityMode     string
	InsecureAccepted bool
	User             string
	Password         string
	FromName         string
	FromEmail        string
	TestRecipient    string
}

type intentoEmail struct {
	from time.Time
	usos int
}

var limitsEmail = struct {
	sync.Mutex
	byKey map[string]intentoEmail
}{byKey: make(map[string]intentoEmail)}

// IsInstalled says whether the wizard has already been completed.
func (s *Service) IsInstalled() (bool, error) {
	installation, err := s.repo.Installation()
	if err != nil {
		return false, translate(err)
	}

	return installation.InstalledAt != nil, nil
}

// StateOfInstallation reads what is there so the wizard can continue where it left off.
func (s *Service) StateOfInstallation() (StateOfInstallation, error) {
	installation, err := s.repo.Installation()
	if err != nil {
		return StateOfInstallation{}, translate(err)
	}
	directorio, err := s.repo.Directory()
	if err != nil {
		return StateOfInstallation{}, translate(err)
	}
	keycloak, err := s.repo.Keycloak()
	if err != nil {
		return StateOfInstallation{}, translate(err)
	}

	state := StateOfInstallation{
		Installed:            installation.InstalledAt != nil,
		Name:                 nameOfTheInstallation(installation.InstallationName),
		Language:             installation.Language,
		PrimaryColor:         colorOfInstallation(installation.PrimaryColor),
		EntryMethod:          installation.EntryMethod,
		TimeZone:             timeZoneOf(installation.TimeZone),
		PublicAppURL:         addressPublicOf(installation.PublicAppURL),
		Directory:            viewOfDirectorio(directorio),
		Keycloak:             viewOfKeycloak(keycloak),
		MailHost:             installation.SMTPHost,
		MailPort:             installation.SMTPPort,
		MailSecurityMode:     installation.SMTPSecurityMode,
		MailInsecureAccepted: installation.SMTPInsecureAck,
		MailUser:             installation.SMTPUser,
		MailFromName:         installation.SMTPFromName,
		MailFromEmail:        installation.SMTPFromEmail,
		MailSet:              strings.TrimSpace(installation.SMTPHost) != "",
	}
	if !state.Installed && !state.MailSet && strings.TrimSpace(s.emailInicial.Host) != "" {
		state.MailHost = s.emailInicial.Host
		state.MailPort = s.emailInicial.Port
		state.MailSecurityMode = s.emailInicial.SecurityMode
		state.MailInsecureAccepted = s.emailInicial.InsecureAccepted
		state.MailUser = s.emailInicial.User
		state.MailFromName = s.emailInicial.FromName
		state.MailFromEmail = s.emailInicial.FromEmail
	}
	if s.ia != nil {
		state.AiAvailable = s.ia.Available()
	}
	if _, ok := s.repo.(aiRepository); ok {
		state.AI, err = s.AIConfiguration()
		if err != nil {
			return StateOfInstallation{}, err
		}
		if state.Installed {
			state.AIRequired, err = s.AIConfigurationRequired()
			if err != nil {
				return StateOfInstallation{}, err
			}
		}
	}

	return state, nil
}

func colorOfInstallation(color string) string {
	color = strings.ToLower(strings.TrimSpace(color))
	if !colorPattern.MatchString(color) {
		return colorInstitucionalOfFabrica
	}
	return color
}

// SetProberOfIA sets who says whether the AI engine responds. It is called by the wiring.
func (s *Service) SetProberOfIA(ia ProberOfIA) { s.ia = ia }

// SetProberOfEmail sets who tests outgoing mail. It is called by the wiring.
func (s *Service) SetProberOfEmail(email ProberOfEmail) { s.email = email }

// ProbarPasoOfTheInput tests **the directory or Keycloak with the data that arrives**, according to the chosen
// method, **without saving anything**: it is what the "Test connection" button in step 2 of the
// wizard does. With the local method there is nothing to test and nothing is contacted.
//
// The data is validated **the same as when saving** —same method, same configurations and same
// keys—, and then **the same test that Settings uses** is called: the `auth` module is the
// only one that knows how to talk to a directory and to a realm, and nothing is duplicated here.
func (s *Service) ProbarPasoOfTheInput(input PasoOfInstallation) error {
	if installed, err := s.IsInstalled(); err != nil {
		return err
	} else if installed {
		return ErrAlreadyInstalled
	}

	method := strings.TrimSpace(input.EntryMethod)
	if !methodValid(method) {
		return ErrMethodUnknown
	}

	// An empty password uses the saved one, as in Settings: the secret never leaves through the API,
	// so the screen cannot send it back.
	directorio, err := s.directoryOfInput(input.Directory, true)
	if err != nil {
		return err
	}
	keycloak, err := s.keycloakOfInput(input.Keycloak, true)
	if err != nil {
		return err
	}
	if err := s.methodConfigured(method, directorio, keycloak); err != nil {
		return err
	}

	// The local method has nothing to connect to: there is nothing to test.
	if method == auth.MethodLocal {
		return nil
	}
	if s.prober == nil {
		return errors.New("no hay quien pruebe la entrada")
	}

	switch method {
	case auth.MethodAD:
		if err := s.prober.ProbeDirectory(directorio); err != nil {
			logs.LogWarning("la prueba del directorio del asistente ha fallado: " + err.Error())
			return ErrDirectoryUnreachable
		}
	case auth.MethodKeycloak:
		if err := s.prober.ProbeKeycloak(keycloak); err != nil {
			logs.LogWarning("la prueba de Keycloak del asistente ha fallado: " + err.Error())
			return ErrKeycloakUnreachable
		}
	}

	return nil
}

// ProbarEmailOfInstallation sends the technical message with the data and the ephemeral recipient that
// arrive, without saving anything.
//
// The data is validated **the same as when saving**: without a server, without a port or without a sender with an at sign
// the same key that saving would return is returned.
func (s *Service) ProbarEmailOfInstallation(input MailInput, ip string) (string, error) {
	if installed, err := s.IsInstalled(); err != nil {
		return "", err
	} else if installed {
		return "", ErrAlreadyInstalled
	}
	email, err := s.emailOfInput(input, true)
	if err != nil {
		return "", err
	}
	recipient, err := validateRecipient(input.TestRecipient)
	if err != nil {
		return "", err
	}
	if !s.admitirTestEmail(ip, recipient) {
		return "", ErrEmailLimit
	}
	if s.email == nil {
		return "", errors.New("no hay quien pruebe el correo")
	}
	installation, err := s.repo.Installation()
	if err != nil {
		return "", translate(err)
	}
	if err := s.email.ProbarEmail(email, recipient, installation.Language, nameOfTheInstallation(installation.InstallationName)); err != nil {
		// The reason —no answer, or it does not accept the credentials— goes to the log, which is where the
		// administrator sees it. The screen receives a key, never a secret.
		logs.LogWarning("prueba SMTP fallida servidor=" + email.Host + " ip=" + strings.TrimSpace(ip) + " destino=" + ocultarEmail(recipient) + ": " + err.Error())
		return "", ErrEmailInalcanzable
	}
	logs.LogSuccess("prueba SMTP aceptada servidor=" + email.Host + " ip=" + strings.TrimSpace(ip) + " destino=" + ocultarEmail(recipient))
	return recipient, nil
}

// ProbarEmailOfSettings runs the same real test from the administrative route, without the
// public endpoint limit and without saving the written values.
func (s *Service) ProbarEmailOfSettings(input MailInput, ip string) (string, error) {
	recipient, err := validateRecipient(input.TestRecipient)
	if err != nil {
		return "", err
	}
	email, err := s.emailOfInput(input, true)
	if err != nil {
		return "", err
	}
	installation, err := s.repo.Installation()
	if err != nil {
		return "", translate(err)
	}
	if s.email == nil {
		return "", errors.New("no hay quien pruebe el correo")
	}
	if err := s.email.ProbarEmail(email, recipient, installation.Language, nameOfTheInstallation(installation.InstallationName)); err != nil {
		logs.LogWarning("prueba SMTP administrativa fallida servidor=" + email.Host + " ip=" + strings.TrimSpace(ip) + " destino=" + ocultarEmail(recipient) + ": " + err.Error())
		return "", ErrEmailInalcanzable
	}
	logs.LogSuccess("prueba SMTP administrativa aceptada servidor=" + email.Host + " ip=" + strings.TrimSpace(ip) + " destino=" + ocultarEmail(recipient))
	return recipient, nil
}

func validateRecipient(value string) (string, error) {
	value = strings.TrimSpace(value)
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value {
		return "", ErrEmailDestinationInvalid
	}
	return address.Address, nil
}

func (s *Service) admitirTestEmail(ip, recipient string) bool {
	now := s.now()
	key := strings.TrimSpace(ip) + "\x00" + strings.ToLower(recipient)
	limitsEmail.Lock()
	defer limitsEmail.Unlock()
	for guardada, intento := range limitsEmail.byKey {
		if now.Sub(intento.from) >= 15*time.Minute {
			delete(limitsEmail.byKey, guardada)
		}
	}
	intento := limitsEmail.byKey[key]
	if intento.from.IsZero() || now.Sub(intento.from) >= 15*time.Minute {
		limitsEmail.byKey[key] = intentoEmail{from: now, usos: 1}
		return true
	}
	if intento.usos >= 5 {
		return false
	}
	intento.usos++
	limitsEmail.byKey[key] = intento
	return true
}

func ocultarEmail(value string) string {
	partes := strings.SplitN(value, "@", 2)
	if len(partes) != 2 || partes[0] == "" {
		return "***"
	}
	return string([]rune(partes[0])[0]) + "***@" + partes[1]
}

// emailOfInput builds outgoing mail from what arrives from the screen.
//
// With `usarTheGuardada`, an empty password is filled with the one in the database: that is what allows
// testing a configuration without writing the secret again. When saving, on the other hand, empty means
// "do not change it" and is resolved in the step itself.
func (s *Service) emailOfInput(input MailInput, usarTheGuardada bool) (EmailSaliente, error) {
	email := EmailSaliente{
		Host:             strings.TrimSpace(input.Host),
		Port:             strings.TrimSpace(input.Port),
		SecurityMode:     strings.TrimSpace(input.SecurityMode),
		InsecureAccepted: input.InsecureAccepted,
		User:             strings.TrimSpace(input.User),
		Password:         strings.TrimSpace(input.Password),
		FromName:         strings.TrimSpace(input.FromName),
		FromEmail:        strings.TrimSpace(input.FromEmail),
	}
	if email.SecurityMode == "" {
		email.SecurityMode = "starttls"
	}

	if usarTheGuardada && email.Password == "" {
		guardada, err := s.repo.Installation()
		if err != nil {
			return EmailSaliente{}, translate(err)
		}
		email.Password = guardada.SMTPPassword
	}

	// Without a server, without a port and without a sender with an at sign there is nothing to test: it is the same
	// condition that saving requires.
	if email.Host == "" || email.Port == "" || !strings.Contains(email.FromEmail, "@") {
		return EmailSaliente{}, ErrEmailIncompleto
	}
	if email.SecurityMode != "starttls" && email.SecurityMode != "tls_direct" && email.SecurityMode != "plain" {
		return EmailSaliente{}, ErrEmailIncompleto
	}
	if email.SecurityMode == "plain" && !email.InsecureAccepted {
		return EmailSaliente{}, ErrEmailIncompleto
	}

	return email, nil
}

// SavePasoOfInstallation saves **one step** of the wizard. It refuses if the installation is already
// sealed, and each step checks **only its own part**: the rest is not set yet.
func (s *Service) SavePasoOfInstallation(paso int, input PasoOfInstallation) (StateOfInstallation, error) {
	if installed, err := s.IsInstalled(); err != nil {
		return StateOfInstallation{}, err
	} else if installed {
		return StateOfInstallation{}, ErrAlreadyInstalled
	}

	var err error
	switch paso {
	case 1:
		err = s.savePasoOfTheInstallation(input)
	case 2:
		err = s.savePasoOfTheInput(input)
	case 3:
		err = s.savePasoOfWhereThis(input)
	case 4:
		err = s.savePasoOfEmail(input)
	case 5:
		_, err = s.TestAndActivateAI(input.AI, nil, true)
	default:
		err = ErrPasoIncompleto
	}
	if err != nil {
		return StateOfInstallation{}, err
	}

	return s.StateOfInstallation()
}

// FinishInstallation seals the installation: **it is the step that makes the wizard never
// appear again**. It checks the essentials before sealing, so as not to leave an installation without a door.
func (s *Service) FinishInstallation() (StateOfInstallation, error) {
	if installed, err := s.IsInstalled(); err != nil {
		return StateOfInstallation{}, err
	} else if installed {
		return StateOfInstallation{}, ErrAlreadyInstalled
	}

	installation, err := s.repo.Installation()
	if err != nil {
		return StateOfInstallation{}, translate(err)
	}
	directorio, err := s.repo.Directory()
	if err != nil {
		return StateOfInstallation{}, translate(err)
	}
	keycloak, err := s.repo.Keycloak()
	if err != nil {
		return StateOfInstallation{}, translate(err)
	}

	if err := s.methodConfigured(installation.EntryMethod, directorioOf(directorio), keycloakOf(keycloak)); err != nil {
		return StateOfInstallation{}, err
	}
	if strings.TrimSpace(installation.InstallationName) == "" || !contains(languages, installation.Language) {
		return StateOfInstallation{}, ErrPasoIncompleto
	}
	if strings.TrimSpace(installation.TimeZone) == "" {
		return StateOfInstallation{}, ErrPasoIncompleto
	}
	if _, err := time.LoadLocation(installation.TimeZone); err != nil {
		return StateOfInstallation{}, ErrTimeZoneUnknown
	}
	if strings.TrimSpace(installation.PublicAppURL) == "" {
		return StateOfInstallation{}, ErrPasoIncompleto
	}
	if err := validateAddressPublic(installation.PublicAppURL); err != nil {
		return StateOfInstallation{}, err
	}
	if strings.TrimSpace(installation.SMTPHost) == "" || strings.TrimSpace(installation.SMTPPort) == "" || !strings.Contains(installation.SMTPFromEmail, "@") {
		return StateOfInstallation{}, ErrEmailIncompleto
	}
	ai, err := s.AIConfiguration()
	if err != nil {
		return StateOfInstallation{}, err
	}
	if !ai.Tested || ai.Mode == "" {
		return StateOfInstallation{}, ErrPasoIncompleto
	}

	if s.retainMailLanguage != nil {
		if err := s.retainMailLanguage(installation.Language); err != nil {
			return StateOfInstallation{}, err
		}
	}
	if err := s.repo.UpdateInstallation(map[string]any{"installed_at": time.Now()}, nil); err != nil {
		return StateOfInstallation{}, translate(err)
	}

	return s.StateOfInstallation()
}

// --- the steps -------------------------------------------------------------------------------

func (s *Service) savePasoOfTheInstallation(input PasoOfInstallation) error {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = NameOfFabrica
	}
	if len([]rune(name)) > MaxNameLength {
		return ErrNameTooLong
	}
	if !contains(languages, input.Language) {
		return ErrLanguageUnknown
	}
	color := strings.ToLower(strings.TrimSpace(input.PrimaryColor))
	if !colorPattern.MatchString(color) {
		return ErrPrimaryColorInvalid
	}

	return translate(s.repo.UpdateInstallation(map[string]any{
		"installation_name": name,
		"language":          input.Language,
		"primary_color":     color,
	}, nil))
}

func (s *Service) savePasoOfTheInput(input PasoOfInstallation) error {
	method := strings.TrimSpace(input.EntryMethod)
	if !methodValid(method) {
		return ErrMethodUnknown
	}

	directorio, err := s.directoryOfInput(input.Directory, false)
	if err != nil {
		return err
	}
	keycloak, err := s.keycloakOfInput(input.Keycloak, false)
	if err != nil {
		return err
	}
	if err := s.methodConfigured(method, directorio, keycloak); err != nil {
		return err
	}

	if err := s.repo.UpdateInstallation(map[string]any{"entry_method": method}, nil); err != nil {
		return translate(err)
	}
	if err := s.repo.UpdateDirectory(s.cambiosOfDirectorio(directorio), nil); err != nil {
		return translate(err)
	}

	return translate(s.repo.UpdateKeycloak(s.cambiosOfKeycloak(keycloak), nil))
}

func (s *Service) savePasoOfWhereThis(input PasoOfInstallation) error {
	zone := strings.TrimSpace(input.TimeZone)
	if zone == "" {
		return ErrTimeZoneUnknown
	}
	if _, err := time.LoadLocation(zone); err != nil {
		return ErrTimeZoneUnknown
	}

	address := addressPublicOf(input.PublicAppURL)
	if address != "" {
		if err := validateAddressPublic(address); err != nil {
			return err
		}
	}

	return translate(s.repo.UpdateInstallation(map[string]any{
		"time_zone":      zone,
		"public_app_url": address,
	}, nil))
}

func (s *Service) savePasoOfEmail(input PasoOfInstallation) error {
	email := input.Mail
	anfitrion := strings.TrimSpace(email.Host)
	puesto := strings.TrimSpace(email.FromEmail)

	if anfitrion == "" {
		return ErrEmailIncompleto
	}
	if !strings.Contains(puesto, "@") || strings.TrimSpace(email.Port) == "" {
		return ErrEmailIncompleto
	}

	cambios := map[string]any{
		"smtp_host":          anfitrion,
		"smtp_port":          strings.TrimSpace(email.Port),
		"smtp_security_mode": email.SecurityMode,
		"smtp_insecure_ack":  email.SecurityMode == "plain" && email.InsecureAccepted,
		"smtp_user":          strings.TrimSpace(email.User),
		"smtp_from_name":     strings.TrimSpace(email.FromName),
		"smtp_from_email":    puesto,
	}
	// **Empty means "do not change it"**, as in the directory: the saved password does not leave through the API.
	if password := strings.TrimSpace(email.Password); password != "" {
		cambios["smtp_password"] = password
	}

	return translate(s.repo.UpdateInstallation(cambios, nil))
}

// SMTP is outgoing mail already resolved, for the mail module: the configuration and, if there is
// none, **the environment fallback**. Declared here and consumed by whoever needs it
// (docs/first-start.md, section 5).
func (s *Service) SMTP() (SMTPResolved, error) {
	installation, err := s.repo.Installation()
	if err != nil {
		return SMTPResolved{}, translate(err)
	}
	if strings.TrimSpace(installation.SMTPHost) != "" {
		return SMTPResolved{
			Host:             installation.SMTPHost,
			Port:             installation.SMTPPort,
			SecurityMode:     installation.SMTPSecurityMode,
			InsecureAccepted: installation.SMTPInsecureAck,
			User:             installation.SMTPUser,
			Password:         installation.SMTPPassword,
			FromName:         installation.SMTPFromName,
			FromEmail:        installation.SMTPFromEmail,
			Set:              true,
		}, nil
	}

	return SMTPResolved{}, nil
}

// SMTPResolved is the outgoing mail given to the mail module. `Set` false means
// "nothing is configured": the module then uses the environment one.
type SMTPResolved struct {
	Host             string
	Port             string
	SecurityMode     string
	InsecureAccepted bool
	User             string
	Password         string
	FromName         string
	FromEmail        string
	Set              bool
}

// The seal is set by the wizard, and **with no one's identity**: there is no session yet. The
// actor is marked empty on purpose, and it is stated here so it does not surprise anyone: it is the only write in the
// application that does not have an account behind it (docs/first-start.md, section 6).
var _ = auth.Identity{}
