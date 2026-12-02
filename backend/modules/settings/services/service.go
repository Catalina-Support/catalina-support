// Package services contains the rules of the settings module: what is configurable, with what limits, and
// the installation brand (the logo and the institutional color).
package services

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/juanky-estevez/go-logs"

	"catalina-support/backend/modules/settings/repositories"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/config"
	"catalina-support/backend/shared/version"
)

// The logo variants and the themes that use them (docs/modules/settings.md, section 5.1).
const (
	VariantLight = "light"
	VariantDark  = "dark"
)

// The module's error keys (docs/modules/settings.md, section 7).
var (
	ErrLanguageUnknown        = errors.New("settings.language.unknown")
	ErrLanguageReviewRequired = errors.New("settings.language.reviewRequired")
	ErrLanguageLocked         = errors.New("settings.language.locked")
	ErrPrimaryColorInvalid    = errors.New("settings.primaryColor.invalid")
	// ErrTimeZoneUnknown: the time zone written is not a name that exists. The IANA
	// name is stored, not an offset, and it is checked against the system zone database
	// (docs/modules/settings.md, decision 15).
	ErrTimeZoneUnknown = errors.New("settings.timeZone.unknown")
	// ErrPublicURLInvalid: the public address is not an http or https address with a host.
	ErrPublicURLInvalid = errors.New("settings.publicUrl.invalid")
	// ErrAIURLInvalid: the AI engine address is not an http or https address with a host.
	// Empty is valid: it means "this installation has no engine" (docs/modules/ai.md).
	ErrAIURLInvalid = errors.New("settings.aiUrl.invalid")
	// ErrAIUnreachable: the AI engine did not answer the connection test, or answered
	// badly. The detail stays in the log; the screen is told that address is not usable.
	ErrAIUnreachable                = errors.New("settings.ai.unreachable")
	ErrNumberPrefixInvalid          = errors.New("settings.numberPrefix.invalid")
	ErrAssignmentUnknown            = errors.New("settings.assignment.unknown")
	ErrNotificationUnknown          = errors.New("settings.notification.unknown")
	ErrNotificationWithoutAssigment = errors.New("settings.notification.withoutAssignment")
	ErrLogoVariantUnknown           = errors.New("settings.logo.variantUnknown")
	// ErrNameTooLong: the installation name does not fit where it is shown, which is the sidebar and
	// the login card (docs/modules/settings.md).
	ErrNameTooLong = errors.New("settings.name.tooLong")
	// ErrMethodUnknown: the entry method is not `local`, `ad` or `keycloak`.
	ErrMethodUnknown = errors.New("settings.method.unknown")
	// ErrMethodNotConfigured: a method that is not configured is chosen, and that would leave the
	// installation with no door for everyone except the factory account.
	ErrMethodNotConfigured = errors.New("settings.method.notConfigured")
	// ErrDirectoryIncomplete: the minimum of the directory is missing —the server or the search base—.
	ErrDirectoryIncomplete = errors.New("settings.directory.incomplete")
	// ErrKeycloakIncomplete: the minimum of Keycloak is missing —the issuer, the client or the return—.
	ErrKeycloakIncomplete = errors.New("settings.keycloak.incomplete")
	// ErrDirectoryUnreachable: the connection test against the directory did not work —it does not
	// answer, or the service account is not valid—. The detail stays in the log; the screen is told
	// that configuration, as written, is not usable.
	ErrDirectoryUnreachable = errors.New("settings.directory.unreachable")
	// ErrKeycloakUnreachable: the same with the realm: it does not answer or does not say where its
	// login screen is.
	ErrKeycloakUnreachable = errors.New("settings.keycloak.unreachable")
	ErrLogoNotFound        = errors.New("settings.logo.notFound")
	ErrSettingsNotFound    = errors.New("settings.notFound")
)

// The accepted values, in the document's closed list.
var (
	languages     = []string{"es", "en"}
	assignments   = []string{"none", "round_robin"}
	notifications = []string{"nobody", "whole_team", "assignee"}
)

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var prefixPattern = regexp.MustCompile(`^[A-Z0-9]{2,8}$`)

// The brand folder inside the files folder, which already exists for attachments and is included
// in the backup (docs/environments.md).
const folderBrand = "brand"

// The three entry methods live in `shared/auth`, which is also where the entry path reads them:
// **they are a closed value that travels**, not a text of this module. Here they are only validated.

// NameOfFabrica is the name the application ships with, and the one it returns to if the field is
// left empty: that way an installation never ends up without a name, which the database does not allow either.
const NameOfFabrica = "Catalina Support"

// MaxNameLength is how long the name may be. It counts **characters and not bytes**, which is
// what the person writing it sees: "Ayuntamiento de Ávila" is 20, accents and all.
const MaxNameLength = 60

// Repositorio is what this module needs from the database. The user declares it here and
// `repositories.SettingsRepository` implements it: that way the module can be tested with a double, without a database.
type Repositorio interface {
	Installation() (repositories.InstallationSettings, error)
	Tickets() (repositories.TicketSettings, error)
	Directory() (repositories.DirectorySettings, error)
	Keycloak() (repositories.KeycloakSettings, error)
	UpdateInstallation(cambios map[string]any, updatedByID *int64) error
	UpdateDirectory(cambios map[string]any, updatedByID *int64) error
	UpdateKeycloak(cambios map[string]any, updatedByID *int64) error
	UpdateTickets(cambios map[string]any, updatedByID *int64) error
}

// Service is the module.
type Service struct {
	repo      Repositorio
	filesPath string
	prober    Prober
	now       func() time.Time
	// ia says whether the AI engine responds, so it can be reported in the installation.
	ia ProberOfIA
	// email tests outgoing mail through the technical message to the ephemeral recipient.
	email ProberOfEmail
	// emailInicial only fills an unsealed wizard with no saved mail. It does not take part in
	// sending: the mail module still reads the persisted configuration.
	emailInicial      MailInput
	aiCredentialKey   []byte
	aiManagerURL      string
	aiManagerToken    string
	publicEnvironment PublicEnvironment
	// retainMailLanguage is wired by main to the mail module; it keeps one template version.
	retainMailLanguage func(string) error
}

// PublicEnvironment contains only data that is safe to show before signing in.
type PublicEnvironment struct {
	Shared      bool
	Notice      string
	Reset       string
	Development bool
}

// NewService builds the service.
func NewService(repo Repositorio, filesPath string) *Service {
	return &Service{repo: repo, filesPath: filesPath, now: time.Now}
}

func (s *Service) SetPublicEnvironment(environment PublicEnvironment) {
	s.publicEnvironment = environment
}

// SetEmailInicial sets the editable suggestions for the mail step in an empty installation.
func (s *Service) SetEmailInicial(email MailInput) { s.emailInicial = email }

// SetMailLanguageFinalizer wires the mail cleanup without importing another module here.
func (s *Service) SetMailLanguageFinalizer(finalizer func(string) error) {
	s.retainMailLanguage = finalizer
}

// UpdateInput is what arrives to save the configuration. Everything is included: it is a `PUT`, and
// whoever saves sends the whole configuration, not a piece.
type UpdateInput struct {
	Name string
	// EntryMethod is the entry method chosen: `local`, `ad` or `keycloak`.
	EntryMethod string
	// Directory and Keycloak are the two directory-path configurations. They are **always** sent,
	// whichever method is set: that way what is not used yet can be left configured.
	Directory                  DirectoryInput
	Keycloak                   KeycloakInput
	Language                   string
	PrimaryColor               string
	NumberPrefix               string
	MainAssignment             string
	MainNotification           string
	InternalAssignment         string
	InternalNotification       string
	ReportOverdueCriticalHours int
	ReportOverdueHighHours     int
	ReportOverdueMediumHours   int
	ReportOverdueLowHours      int
	SLANotice1CriticalHours    int
	SLANotice1HighHours        int
	SLANotice1MediumHours      int
	SLANotice1LowHours         int
	SLANotice2CriticalHours    int
	SLANotice2HighHours        int
	SLANotice2MediumHours      int
	SLANotice2LowHours         int
	// TimeZone is the chosen time zone (IANA name) and PublicAppURL the public address.
	TimeZone     string
	PublicAppURL string
	// AIURL and AIModel are **the AI engine**: its address and the model it writes with. Empty
	// means "this installation has no engine", which is normal and not an error
	// (docs/modules/ai.md, decision 2).
	AIURL   string
	AIModel string
}

// DirectoryInput is the directory configuration as it arrives from the screen.
//
// An empty `BindPassword` means **"do not change it"**: the saved password is never returned,
// so the screen cannot send it back, and empty is the only thing it can send when it does not
// touch it.
type DirectoryInput struct {
	Host         string
	Port         string
	UseTLS       bool
	BindDN       string
	BindPassword string
	SearchBase   string
	UserFilter   string
	AttrUsername string
	AttrEmail    string
	AttrName     string
	AttrLastName string
	AttrID       string
}

// KeycloakInput is the Keycloak configuration as it arrives from the screen. An empty secret
// means "do not change it", just like the directory password.
type KeycloakInput struct {
	InternalIssuer string
	Issuer         string
	ClientID       string
	ClientSecret   string
	RedirectURI    string
}

// DirectoryView is the directory configuration **without its password**, which is the only thing
// that leaves through the API: instead it says whether one is set.
type DirectoryView struct {
	DirectoryInput
	// PasswordSet says whether there is a saved password. The password itself, never.
	PasswordSet bool
}

// KeycloakView is the Keycloak configuration **without its secret**.
type KeycloakView struct {
	KeycloakInput
	// SecretSet says whether there is a saved secret. The secret itself, never.
	SecretSet bool
}

// Config is the configuration as an Administrator sees it.
type Config struct {
	// Name is the installation name, already resolved: the saved one, or the factory one.
	Name string
	// EntryMethod is the entry method currently set.
	EntryMethod string
	// Directory and Keycloak are the two configurations, without their secrets.
	Directory                  DirectoryView
	Keycloak                   KeycloakView
	Mail                       MailView
	Language                   string
	PrimaryColor               string
	NumberPrefix               string
	MainAssignment             string
	MainNotification           string
	InternalAssignment         string
	InternalNotification       string
	ReportOverdueCriticalHours int
	ReportOverdueHighHours     int
	ReportOverdueMediumHours   int
	ReportOverdueLowHours      int
	SLANotice1CriticalHours    int
	SLANotice1HighHours        int
	SLANotice1MediumHours      int
	SLANotice1LowHours         int
	SLANotice2CriticalHours    int
	SLANotice2HighHours        int
	SLANotice2MediumHours      int
	SLANotice2LowHours         int
	UpdatedAt                  time.Time
	// TimeZone is the installation time zone, and PublicAppURL its public address.
	TimeZone     string
	PublicAppURL string
	// AIURL and AIModel are **the installation's AI engine**. An empty `AIURL` means "not integrated"
	// (docs/modules/ai.md).
	AIURL   string
	AIModel string
	AI      AIConfigurationView
	Brand   Brand
}

type MailView struct {
	Host, Port, SecurityMode, User, FromName, FromEmail string
	InsecureAccepted, PasswordSet                       bool
}

// Brand is the state of the brand.
type Brand struct {
	// Light and Dark say whether there is a custom logo in each slot, and with what data.
	Light    LogoInfo
	Dark     LogoInfo
	SiteIcon LogoInfo
}

// LogoInfo is a logo slot.
type LogoInfo struct {
	Filled    bool
	FileName  string
	Size      int64
	UpdatedAt time.Time
	Width     int
	Height    int
}

// Colors is the institutional color already resolved for the two factory themes.
//
// The administrator chooses **one** color; from it come the four values the application needs:
// the one for the light theme, the one for the dark theme —lightened if needed so it reads on a dark
// background—, and the text that goes on the button in each one.
type Colors struct {
	Light     string
	Dark      string
	OnLight   string
	OnDark    string
	IsDefault bool
}

// Access returns the entry method and both configurations, with their secrets, because they are for
// talking to the directory and not for showing them.
//
// **It is what the entry path reads on every attempt**, so it is read from the database and not remembered:
// changing the method or the directory has to take effect on the next attempt, without restarting anything.
//
// It returns the `shared` type and not one from this module on purpose: its consumer is `auth`, which cannot
// import `settings`, and that type is the contract between the two
// (docs/modules/settings.md, section 5.8).
func (s *Service) Access() (config.Access, error) {
	installation, err := s.repo.Installation()
	if err != nil {
		return config.Access{}, translate(err)
	}
	directorio, err := s.repo.Directory()
	if err != nil {
		return config.Access{}, translate(err)
	}
	keycloak, err := s.repo.Keycloak()
	if err != nil {
		return config.Access{}, translate(err)
	}

	return config.Access{
		Method:    installation.EntryMethod,
		Directory: directorioOf(directorio),
		OIDC:      keycloakOf(keycloak),
		TimeZone:  timeZoneOf(installation.TimeZone),
	}, nil
}

// Prober is what this module needs to **test** a configuration before saving it.
//
// It is declared here, in the consumer, and the `auth` module implements it, which is the one that knows how
// to talk to a directory and to Keycloak: testing a connection means speaking the protocol, and that is not duplicated
// (docs/architecture.md, section 4).
type Prober interface {
	// ProbeDirectory opens the connection and validates the service account.
	ProbeDirectory(config.Directory) error
	// ProbeKeycloak reads the realm discovery document.
	ProbeKeycloak(config.OIDC) error
}

// SetProber connects whoever knows how to test both configurations. It is called once, at startup.
func (s *Service) SetProber(prober Prober) { s.prober = prober }

// TestDirectory tests a directory configuration **without saving it**.
//
// An empty password means "use the saved one", which is what allows testing after
// changing the server without writing it again.
func (s *Service) TestDirectory(input DirectoryInput) error {
	if s.prober == nil {
		return errors.New("no hay quien pruebe el directorio")
	}

	cfg, err := s.directoryOfInput(input, true)
	if err != nil {
		return err
	}
	if !cfg.Configured() {
		return ErrDirectoryIncomplete
	}

	if err := s.prober.ProbeDirectory(cfg); err != nil {
		// The reason —no answer, the bind is not valid— goes to the log, which is where the administrator sees it. The
		// screen receives a key of its own and not the entry path's: the test belongs to this module and
		// whoever reads it is in Settings, not signing in.
		logs.LogWarning("la prueba del directorio ha fallado: " + err.Error())
		return ErrDirectoryUnreachable
	}

	return nil
}

// TestKeycloak tests a Keycloak configuration **without saving it**.
func (s *Service) TestKeycloak(input KeycloakInput) error {
	if s.prober == nil {
		return errors.New("no hay quien pruebe Keycloak")
	}

	cfg, err := s.keycloakOfInput(input, true)
	if err != nil {
		return err
	}
	if !cfg.Configured() {
		return ErrKeycloakIncomplete
	}

	if err := s.prober.ProbeKeycloak(cfg); err != nil {
		logs.LogWarning("la prueba de Keycloak ha fallado: " + err.Error())
		return ErrKeycloakUnreachable
	}

	return nil
}

// TestAI tests the AI engine **without saving it**.
//
// **The address that arrives** is tested —what is on the screen— and **never the saved one**: when the
// screen opens the field is filled with what is in the database, so emptying it is deleting it on
// purpose, and saying there is nothing to test is more useful than testing an address the person
// has just removed. It does not touch the database.
func (s *Service) TestAI(url string) error {
	address := addressPublicOf(url)

	// The same check as the public address, with this module's key. Empty is not valid here
	// either: there is nothing to test.
	if address == "" {
		return ErrAIURLInvalid
	}
	if err := validateAddressPublic(address); err != nil {
		return ErrAIURLInvalid
	}

	if s.ia == nil {
		return errors.New("no hay quien pruebe el motor de IA")
	}

	if err := s.ia.Probar(address); err != nil {
		// The reason —no answer, or a bad answer— goes to the log. The screen is told that address
		// is not usable, which is what whoever is configuring it has to act on.
		logs.LogWarning("la prueba del motor de IA ha fallado: " + err.Error())
		return ErrAIUnreachable
	}

	return nil
}

// Language is the installation language.
//
// Account creation reads it to know in which language to write emails to those for whom none
// has been chosen: it is the only installation setting that another module needs in its daily work.
func (s *Service) Language() (string, error) {
	installation, err := s.repo.Installation()
	if err != nil {
		return "", translate(err)
	}

	return installation.Language, nil
}

// Config reads the whole configuration, for the administration screen.
func (s *Service) Config() (Config, error) {
	installation, err := s.repo.Installation()
	if err != nil {
		return Config{}, translate(err)
	}
	tickets, err := s.repo.Tickets()
	if err != nil {
		return Config{}, translate(err)
	}

	directorio, err := s.repo.Directory()
	if err != nil {
		return Config{}, translate(err)
	}
	keycloak, err := s.repo.Keycloak()
	if err != nil {
		return Config{}, translate(err)
	}

	config := Config{
		Name:         nameOfTheInstallation(installation.InstallationName),
		EntryMethod:  installation.EntryMethod,
		TimeZone:     timeZoneOf(installation.TimeZone),
		PublicAppURL: addressPublicOf(installation.PublicAppURL),
		Directory:    viewOfDirectorio(directorio),
		Keycloak:     viewOfKeycloak(keycloak),
		Mail: MailView{Host: installation.SMTPHost, Port: installation.SMTPPort,
			SecurityMode: installation.SMTPSecurityMode, InsecureAccepted: installation.SMTPInsecureAck,
			User: installation.SMTPUser, FromName: installation.SMTPFromName,
			FromEmail: installation.SMTPFromEmail, PasswordSet: installation.SMTPPassword != ""},
		Language:                   installation.Language,
		PrimaryColor:               installation.PrimaryColor,
		NumberPrefix:               tickets.NumberPrefix,
		MainAssignment:             tickets.MainAssignment,
		MainNotification:           tickets.MainNotification,
		InternalAssignment:         tickets.InternalAssignment,
		InternalNotification:       tickets.InternalNotification,
		ReportOverdueCriticalHours: tickets.ReportOverdueCriticalHours,
		ReportOverdueHighHours:     tickets.ReportOverdueHighHours,
		ReportOverdueMediumHours:   tickets.ReportOverdueMediumHours,
		ReportOverdueLowHours:      tickets.ReportOverdueLowHours,
		SLANotice1CriticalHours:    tickets.SLANotice1CriticalHours,
		SLANotice1HighHours:        tickets.SLANotice1HighHours,
		SLANotice1MediumHours:      tickets.SLANotice1MediumHours,
		SLANotice1LowHours:         tickets.SLANotice1LowHours,
		SLANotice2CriticalHours:    tickets.SLANotice2CriticalHours,
		SLANotice2HighHours:        tickets.SLANotice2HighHours,
		SLANotice2MediumHours:      tickets.SLANotice2MediumHours,
		SLANotice2LowHours:         tickets.SLANotice2LowHours,
		UpdatedAt:                  installation.UpdatedAt,
		AIURL:                      addressPublicOf(installation.AIURL),
		AIModel:                    strings.TrimSpace(installation.AIModel),
		Brand: Brand{
			Light:    s.logoInfo(VariantLight, installation.LogoLight),
			Dark:     s.logoInfo(VariantDark, installation.LogoDark),
			SiteIcon: s.logoInfo("icon", installation.SiteIcon),
		},
	}
	if _, ok := s.repo.(aiRepository); ok {
		config.AI, err = s.AIConfiguration()
		if err != nil {
			return Config{}, err
		}
	}
	return config, nil
}

// Update validates and saves the configuration.
// TimeZone is the IANA name of the installation zone, and **never empty**: whoever uses it
// formats a date without having to wonder whether there is a zone. It is what the emails need
// to write `{{when}}` in the installation time (docs/modules/settings.md, 15).
func (s *Service) TimeZone() string {
	installation, err := s.repo.Installation()
	if err != nil {
		return "UTC"
	}

	return timeZoneOf(installation.TimeZone)
}

// AddressPublic is **the base of the links** of this installation: the one that appears in emails and
// the Keycloak return. The authentication module reads it through the interface it declares,
// so here it is not known who uses it (docs/modules/settings.md, decision 14).
//
// If the row does not have it set, it returns empty and **whoever uses it decides what to do**: the environment
// variable remains as a fallback in the wiring, not here.
func (s *Service) AddressPublic() string {
	installation, err := s.repo.Installation()
	if err != nil {
		return ""
	}

	return addressPublicOf(installation.PublicAppURL)
}

// AIData is the resolved AI engine: its address, its model and **whether any is set**.
type AIData struct {
	// URL is the engine address, without the trailing slash.
	URL string
	// Model is the model it writes with. It may be empty, and whoever uses it decides its factory
	// value.
	Modelo string
	// There_is false means "this installation has no engine": the AI module then uses the
	// environment fallback (docs/modules/ai.md, decision 2).
	There_is                                                   bool
	Mode, Provider, AuthType, AuthHeader, Credential, Language string
}

// AI returns **the AI engine already resolved**, for the AI module: the configuration and, if there is
// nothing, the environment fallback, which is set by the wiring. It has the same shape as `SMTP()`
// (docs/modules/ai.md).
//
// It is read from the database on every request, not remembered: changing the address or the model from
// Settings has to take effect without restarting anything.
func (s *Service) AI() (AIData, error) {
	installation, err := s.repo.Installation()
	if err != nil {
		return AIData{}, translate(err)
	}
	repo, ok := s.repo.(aiRepository)
	if !ok {
		return AIData{}, nil
	}
	row, err := repo.AI()
	if err != nil {
		return AIData{}, translate(err)
	}
	if row.TestedAt == nil || strings.TrimSpace(row.Mode) == "" {
		return AIData{Language: installation.Language}, nil
	}
	credential := ""
	if len(row.CredentialCiphertext) > 0 {
		credential, err = s.decryptAICredential(row)
		if err != nil {
			return AIData{}, ErrAICredentialInvalid
		}
	}
	return AIData{
		URL: row.BaseURL, Modelo: row.Model, There_is: true, Mode: row.Mode, Provider: row.Provider,
		AuthType: row.AuthType, AuthHeader: row.AuthHeader, Credential: credential,
		Language: installation.Language,
	}, nil
}
func (s *Service) Update(input UpdateInput, actor auth.Identity) (Config, error) {
	language := strings.TrimSpace(input.Language)
	if !contains(languages, language) {
		return Config{}, ErrLanguageUnknown
	}

	color := strings.ToLower(strings.TrimSpace(input.PrimaryColor))
	if !colorPattern.MatchString(color) {
		return Config{}, ErrPrimaryColorInvalid
	}

	prefix := strings.TrimSpace(input.NumberPrefix)
	if !prefixPattern.MatchString(prefix) {
		return Config{}, ErrNumberPrefixInvalid
	}

	if !contains(assignments, input.MainAssignment) || !contains(assignments, input.InternalAssignment) {
		return Config{}, ErrAssignmentUnknown
	}
	if !contains(notifications, input.MainNotification) || !contains(notifications, input.InternalNotification) {
		return Config{}, ErrNotificationUnknown
	}
	if input.ReportOverdueCriticalHours == 0 && input.ReportOverdueHighHours == 0 && input.ReportOverdueMediumHours == 0 && input.ReportOverdueLowHours == 0 {
		input.ReportOverdueCriticalHours, input.ReportOverdueHighHours, input.ReportOverdueMediumHours, input.ReportOverdueLowHours = 4, 24, 72, 168
	}
	if input.SLANotice1CriticalHours == 0 && input.SLANotice1HighHours == 0 && input.SLANotice1MediumHours == 0 && input.SLANotice1LowHours == 0 &&
		input.SLANotice2CriticalHours == 0 && input.SLANotice2HighHours == 0 && input.SLANotice2MediumHours == 0 && input.SLANotice2LowHours == 0 {
		input.SLANotice1CriticalHours, input.SLANotice1HighHours, input.SLANotice1MediumHours, input.SLANotice1LowHours = 2, 8, 36, 72
		input.SLANotice2CriticalHours, input.SLANotice2HighHours, input.SLANotice2MediumHours, input.SLANotice2LowHours = 1, 2, 18, 24
	}
	if input.ReportOverdueCriticalHours < 1 || input.ReportOverdueHighHours < 1 || input.ReportOverdueMediumHours < 1 || input.ReportOverdueLowHours < 1 {
		return Config{}, errors.New("settings.reporting.threshold.invalid")
	}
	if !slaValid(input.ReportOverdueCriticalHours, input.SLANotice1CriticalHours, input.SLANotice2CriticalHours) ||
		!slaValid(input.ReportOverdueHighHours, input.SLANotice1HighHours, input.SLANotice2HighHours) ||
		!slaValid(input.ReportOverdueMediumHours, input.SLANotice1MediumHours, input.SLANotice2MediumHours) ||
		!slaValid(input.ReportOverdueLowHours, input.SLANotice1LowHours, input.SLANotice2LowHours) {
		return Config{}, errors.New("settings.reporting.notice.invalid")
	}

	// Notifying "the assignee" without assigning makes no sense: there is no one to notify. The database
	// also checks it, but it is reported here so it can be said with its key.
	if onlyAvisaToAssignee(input.MainAssignment, input.MainNotification) ||
		onlyAvisaToAssignee(input.InternalAssignment, input.InternalNotification) {
		return Config{}, ErrNotificationWithoutAssigment
	}

	updatedByID := actorID(actor)

	// The name is trimmed and, if it is left empty, the factory one returns: **an installation without a name
	// cannot even be named**, and the database does not allow it either.
	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = NameOfFabrica
	}
	if len([]rune(name)) > MaxNameLength {
		return Config{}, ErrNameTooLong
	}

	// The entry method: one of the three, and **it has to be configured**. Choosing a method without
	// configuring it would leave the installation with no door for everyone except the factory account, and
	// that is reported here and not on the day someone cannot sign in.
	method := strings.TrimSpace(input.EntryMethod)
	if !methodValid(method) {
		return Config{}, ErrMethodUnknown
	}

	directorio, err := s.directoryOfInput(input.Directory, false)
	if err != nil {
		return Config{}, err
	}
	keycloak, err := s.keycloakOfInput(input.Keycloak, false)
	if err != nil {
		return Config{}, err
	}
	if err := s.methodConfigured(method, directorio, keycloak); err != nil {
		return Config{}, err
	}

	// **The time zone and the public address** (decisions 14 and 15): the zone must be a
	// name that exists —it is checked against the zone database, which is embedded in the binary— and the
	// address must be http or https with its host. Neither can be taken as
	// valid: the first decides what time everyone reads, and the second where the links
	// that appear in emails point.
	zone := strings.TrimSpace(input.TimeZone)
	if _, err := time.LoadLocation(zone); err != nil || zone == "" {
		return Config{}, ErrTimeZoneUnknown
	}

	address := addressPublicOf(input.PublicAppURL)
	if err := validateAddressPublic(address); err != nil {
		return Config{}, err
	}

	// **The AI engine** (docs/modules/ai.md): the address, empty or http/https with its host. Empty is
	// "not integrated" and is accepted; with something written, it must meet the same conditions as the public address
	// —its check is reused, which is the same rule— but with its own key, because whoever reads it
	// is in the engine card.
	engine := addressPublicOf(input.AIURL)
	if err := validateAddressPublic(engine); err != nil {
		return Config{}, ErrAIURLInvalid
	}
	current, err := s.repo.Installation()
	if err != nil {
		return Config{}, translate(err)
	}
	if language != current.Language {
		return Config{}, ErrLanguageLocked
	}

	cambiosInstallation := map[string]any{
		"installation_name": name,
		"entry_method":      method,
		"language":          language,
		"primary_color":     color,
		"time_zone":         zone,
		"public_app_url":    address,
		"ai_url":            engine,
		"ai_model":          strings.TrimSpace(input.AIModel),
	}
	if language != current.Language {
		cambiosInstallation["settings_version"] = current.SettingsVersion + 1
	}
	err = s.repo.UpdateInstallation(cambiosInstallation, updatedByID)
	if err != nil {
		return Config{}, translate(err)
	}

	if err := s.repo.UpdateDirectory(s.cambiosOfDirectorio(directorio), updatedByID); err != nil {
		return Config{}, translate(err)
	}
	if err := s.repo.UpdateKeycloak(s.cambiosOfKeycloak(keycloak), updatedByID); err != nil {
		return Config{}, translate(err)
	}

	err = s.repo.UpdateTickets(map[string]any{
		"number_prefix":                 prefix,
		"main_assignment":               input.MainAssignment,
		"main_notification":             input.MainNotification,
		"internal_assignment":           input.InternalAssignment,
		"internal_notification":         input.InternalNotification,
		"report_overdue_critical_hours": input.ReportOverdueCriticalHours,
		"report_overdue_high_hours":     input.ReportOverdueHighHours,
		"report_overdue_medium_hours":   input.ReportOverdueMediumHours,
		"report_overdue_low_hours":      input.ReportOverdueLowHours,
		"sla_notice1_critical_hours":    input.SLANotice1CriticalHours,
		"sla_notice1_high_hours":        input.SLANotice1HighHours,
		"sla_notice1_medium_hours":      input.SLANotice1MediumHours,
		"sla_notice1_low_hours":         input.SLANotice1LowHours,
		"sla_notice2_critical_hours":    input.SLANotice2CriticalHours,
		"sla_notice2_high_hours":        input.SLANotice2HighHours,
		"sla_notice2_medium_hours":      input.SLANotice2MediumHours,
		"sla_notice2_low_hours":         input.SLANotice2LowHours,
	}, updatedByID)
	if err != nil {
		return Config{}, translate(err)
	}

	return s.Config()
}

// Public is what the application needs **before anyone has signed in**: the institutional
// color and whether there is a custom logo, with its version so the old one is not shown.
type Public struct {
	// Name is the installation name: the login screen and the sidebar show it **before
	// anyone has signed in**, so it travels with the brand.
	Name string
	// Version is the software version, **without the `v`**: the interface adds it when showing it. It is not
	// installation configuration —it is software data— and that is why it is a code constant
	// and not a column (docs/modules/settings.md, section 5.9).
	Version     string
	License     string
	SourceURL   string
	Development bool
	// EnvironmentDevelopment says whether this process runs outside production.
	// It is separate from Development, which marks an open software version.
	EnvironmentDevelopment bool
	Language               string
	SettingsVersion        int64
	Colors                 Colors
	// LogoVersion changes every time a logo is replaced; empty if there is no custom one.
	LogoVersion string
	// HasLight and HasDark say which slots are filled, so the frontend knows whether to request the logo.
	HasLight       bool
	HasDark        bool
	HasSiteIcon    bool
	SiteIconRaster bool
	// **TimeZone is the installation time zone** (IANA name): all interface
	// dates are read with it. It travels in the brand because the login screen is painted before signing in and because
	// any screen needs to format a date (docs/modules/settings.md, decision 15).
	TimeZone          string
	SharedEnvironment bool
	SharedNotice      string
	SharedReset       string
}

// ResolveColors resolves a color **without saving it**, for the screen preview.
//
// It is done here and not in the frontend on purpose: the rule of what reads and what does not is a single one, and having
// a copy in the browser is the safe way for them to one day say different things.
func (s *Service) ResolveColors(color string) Colors {
	return colorsFrom(color)
}

// PublicBrand reads the brand for the application startup.
func (s *Service) PublicBrand() (Public, error) {
	installation, err := s.repo.Installation()
	if err != nil {
		return Public{}, translate(err)
	}

	public := Public{
		Name:                   nameOfTheInstallation(installation.InstallationName),
		Version:                version.Version,
		License:                version.License,
		SourceURL:              version.SourceURL,
		Development:            version.Development,
		EnvironmentDevelopment: s.publicEnvironment.Development,
		Language:               installation.Language,
		SettingsVersion:        installation.SettingsVersion,
		Colors:                 colorsFrom(installation.PrimaryColor),
		HasLight:               installation.LogoLight != nil,
		HasDark:                installation.LogoDark != nil,
		HasSiteIcon:            installation.SiteIcon != nil,
		LogoVersion:            s.versionOf(installation),
		SharedEnvironment:      s.publicEnvironment.Shared,
		SharedNotice:           s.publicEnvironment.Notice,
		SharedReset:            s.publicEnvironment.Reset,
		TimeZone:               timeZoneOf(installation.TimeZone),
	}

	return public, nil
}

// SaveLogo saves the logo of a variant.
//
// **The new one is written before deleting the old one** (docs/modules/settings.md, section 5.3): if something
// fails halfway, the previous logo remains and not an installation without a logo.
func (s *Service) SaveLogo(variant string, input io.Reader, actor auth.Identity) (LogoInfo, error) {
	if variant != VariantLight && variant != VariantDark {
		return LogoInfo{}, ErrLogoVariantUnknown
	}

	logo, err := InspectLogo(input)
	if err != nil {
		return LogoInfo{}, err
	}

	if err := os.MkdirAll(s.folder(), 0o755); err != nil {
		return LogoInfo{}, fmt.Errorf("no se pudo preparar la carpeta de la marca: %w", err)
	}

	name := NameOfLogo(variant, s.now().Format("20060102T150405"), logo.Extension)
	if err := os.WriteFile(filepath.Join(s.folder(), name), logo.Bytes, 0o644); err != nil {
		return LogoInfo{}, fmt.Errorf("no se pudo guardar el logo: %w", err)
	}

	previous, err := s.repo.Installation()
	if err != nil {
		s.deleteFile(&name)
		return LogoInfo{}, translate(err)
	}

	columna := "logo_light"
	if variant == VariantDark {
		columna = "logo_dark"
	}

	if err := s.repo.UpdateInstallation(map[string]any{columna: name}, actorID(actor)); err != nil {
		// The database did not accept the change: the file that had just been written is removed so as not to leave
		// garbage, and the logo that was there remains.
		s.deleteFile(&name)
		return LogoInfo{}, translate(err)
	}

	// The new one is already saved: now the old one is deleted.
	s.deleteFile(apuntado(previous.LogoLight, previous.LogoDark, variant))

	logs.LogSuccess("logo de la instalación reemplazado (" + variant + ")")

	return s.logoInfo(variant, &name), nil
}

// RemoveLogo removes the custom logo of a variant and returns that slot to the factory one.
func (s *Service) RemoveLogo(variant string, actor auth.Identity) error {
	if variant != VariantLight && variant != VariantDark {
		return ErrLogoVariantUnknown
	}

	current, err := s.repo.Installation()
	if err != nil {
		return translate(err)
	}

	columna := "logo_light"
	if variant == VariantDark {
		columna = "logo_dark"
	}

	if err := s.repo.UpdateInstallation(map[string]any{columna: nil}, actorID(actor)); err != nil {
		return translate(err)
	}

	s.deleteFile(apuntado(current.LogoLight, current.LogoDark, variant))

	return nil
}

// SaveSiteIcon saves the custom favicon without mixing it with the two logo variants.
func (s *Service) SaveSiteIcon(input io.Reader, actor auth.Identity) (LogoInfo, error) {
	icon, err := InspectSiteIcon(input)
	if err != nil {
		return LogoInfo{}, err
	}
	if err := os.MkdirAll(s.folder(), 0o755); err != nil {
		return LogoInfo{}, fmt.Errorf("no se pudo preparar la carpeta de la marca: %w", err)
	}
	name := NameOfLogo("icon", s.now().Format("20060102T150405"), icon.Extension)
	if err := os.WriteFile(filepath.Join(s.folder(), name), icon.Bytes, 0o644); err != nil {
		return LogoInfo{}, fmt.Errorf("no se pudo guardar el icono: %w", err)
	}
	previous, err := s.repo.Installation()
	if err != nil {
		s.deleteFile(&name)
		return LogoInfo{}, translate(err)
	}
	if err := s.repo.UpdateInstallation(map[string]any{"site_icon": name}, actorID(actor)); err != nil {
		s.deleteFile(&name)
		return LogoInfo{}, translate(err)
	}
	s.deleteFile(previous.SiteIcon)
	return s.logoInfo("icon", &name), nil
}

// RemoveSiteIcon restores the cascade to the custom light logo or the factory one.
func (s *Service) RemoveSiteIcon(actor auth.Identity) error {
	current, err := s.repo.Installation()
	if err != nil {
		return translate(err)
	}
	if err := s.repo.UpdateInstallation(map[string]any{"site_icon": nil}, actorID(actor)); err != nil {
		return translate(err)
	}
	s.deleteFile(current.SiteIcon)
	return nil
}

// rasterIcon says whether the first configured logo is a bitmap. SVG logos can be
// shown in the interface, but install icons need PNG derivatives.
func (s *Service) rasterIcon(names ...*string) bool {
	for _, name := range names {
		if name != nil && *name != "" {
			return KindOfLogo(*name) != "image/svg+xml"
		}
	}
	return false
}

// SiteIconFor returns the custom icon or, if missing, the custom light logo.
func (s *Service) SiteIconFor() (LogoFile, error) {
	installation, err := s.repo.Installation()
	if err != nil {
		return LogoFile{}, translate(err)
	}
	for _, name := range []*string{installation.SiteIcon, installation.LogoLight, installation.LogoDark} {
		if name == nil || *name == "" {
			continue
		}
		path := filepath.Join(s.folder(), *name)
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() {
			return LogoFile{Path: path, ContentType: KindOfLogo(*name), Version: s.versionOf(installation)}, nil
		}
	}
	return LogoFile{}, ErrLogoNotFound
}

// LogoFile is the file to serve for a theme.
type LogoFile struct {
	Path        string
	ContentType string
	Version     string
}

// LogoFor returns the logo for that theme, with the fallback to the other slot and, if there is none, the
// notice that there is no custom logo (docs/modules/settings.md, section 5.1).
func (s *Service) LogoFor(theme string) (LogoFile, error) {
	if theme != VariantLight && theme != VariantDark {
		theme = VariantLight
	}

	installation, err := s.repo.Installation()
	if err != nil {
		return LogoFile{}, translate(err)
	}

	// The one for the theme in question; if empty, the one for the other slot; if neither, there is no custom logo.
	candidates := []*string{apuntado(installation.LogoLight, installation.LogoDark, theme)}
	if theme == VariantLight {
		candidates = append(candidates, installation.LogoDark)
	} else {
		candidates = append(candidates, installation.LogoLight)
	}

	for _, name := range candidates {
		if name == nil || *name == "" {
			continue
		}

		path := filepath.Join(s.folder(), *name)
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			// The file is no longer there —someone deleted it by hand—: it behaves as if the slot were
			// empty. Branding is not a critical function.
			continue
		}

		return LogoFile{
			Path:        path,
			ContentType: KindOfLogo(*name),
			Version:     info.ModTime().UTC().Format("20060102T150405"),
		}, nil
	}

	return LogoFile{}, ErrLogoNotFound
}

// colorsFrom resolves the institutional color for the two factory themes.
//
// The administrator chooses one; here it is decided which one reads well in each and what color the
// text on top is. It is the only way the house color does not break contrast when changed.
func colorsFrom(elegido string) Colors {
	color := strings.ToLower(strings.TrimSpace(elegido))
	if !colorPattern.MatchString(color) {
		return colorsFrom(colorInstitucionalOfFabrica)
	}

	// It has to read on the light background; if not, it is darkened until it does.
	claro := ajustarTo(color, "#ffffff", 4.5, false)
	// And on the dark background: if not, it is lightened.
	oscuro := ajustarTo(color, "#14181d", 4.5, true)

	return Colors{
		Light:     claro,
		Dark:      oscuro,
		OnLight:   textEncima(claro),
		OnDark:    textEncima(oscuro),
		IsDefault: color == colorInstitucionalOfFabrica,
	}
}

// colorInstitucionalOfFabrica is the blue the application ships with, and the same one in the
// migration: the source of truth is the database, and this is only the net in case something strange arrives.
const colorInstitucionalOfFabrica = "#1d4ed8"

// textEncima chooses the color of the text on top of that color: white or almost black, whichever gives more
// contrast.
func textEncima(color string) string {
	if contraste(color, "#ffffff") >= contraste(color, "#0d0f12") {
		return "#ffffff"
	}
	return "#0d0f12"
}

// ajustarTo moves the color's lightness until it reads on that background, without changing its hue.
//
// It moves little by little and stops at the first value that passes: that way the administrator's color
// resembles what they chose as much as possible.
func ajustarTo(color, fondo string, min float64, aclarar bool) string {
	if contraste(color, fondo) >= min {
		return color
	}

	r, g, b := toRGB(color)
	for paso := 1; paso <= 100; paso++ {
		factor := float64(paso) / 100

		candidato := mezclar(r, g, b, "#ffffff", factor)
		if !aclarar {
			candidato = mezclar(r, g, b, "#000000", factor)
		}

		if contraste(candidato, fondo) >= min {
			return candidato
		}
	}

	// Not even the extreme reaches it: white or black is returned, which is the most legible there is.
	if aclarar {
		return "#ffffff"
	}
	return "#000000"
}

// mezclar brings one color closer to another in the given proportion (0 = the first, 1 = the second).
func mezclar(fromR, fromG, fromB int, towards string, proporcion float64) string {
	hr, hg, hb := toRGB(towards)

	r := int(math.Round(float64(fromR) + (float64(hr)-float64(fromR))*proporcion))
	g := int(math.Round(float64(fromG) + (float64(hg)-float64(fromG))*proporcion))
	b := int(math.Round(float64(fromB) + (float64(hb)-float64(fromB))*proporcion))

	return toHex(r, g, b)
}

// contraste calculates the contrast ratio between two colors, as the standard defines it (WCAG 2.1).
func contraste(uno, other string) float64 {
	a := luminancia(uno)
	b := luminancia(other)

	if a < b {
		a, b = b, a
	}

	return (a + 0.05) / (b + 0.05)
}

func luminancia(color string) float64 {
	r, g, b := toRGB(color)

	canal := func(value int) float64 {
		v := float64(value) / 255
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}

	return 0.2126*canal(r) + 0.7152*canal(g) + 0.0722*canal(b)
}

// toRGB converts a hexadecimal color into its three numbers.
func toRGB(color string) (int, int, int) {
	color = strings.TrimPrefix(strings.TrimSpace(color), "#")

	var r, g, b int
	_, _ = fmt.Sscanf(color, "%02x%02x%02x", &r, &g, &b)

	return r, g, b
}

// toHex rebuilds the hexadecimal color.
func toHex(r, g, b int) string {
	return fmt.Sprintf("#%02x%02x%02x", limitar(r), limitar(g), limitar(b))
}

func limitar(value int) int {
	if value < 0 {
		return 0
	}
	if value > 255 {
		return 255
	}
	return value
}

// folder is the brand folder, inside the files folder.
func (s *Service) folder() string {
	return filepath.Join(s.filesPath, folderBrand)
}

// logoInfo describes a logo slot, with its file data if it has one.
func (s *Service) logoInfo(variant string, name *string) LogoInfo {
	if name == nil || *name == "" {
		return LogoInfo{}
	}

	info := LogoInfo{Filled: true, FileName: *name}

	if data, err := os.Stat(filepath.Join(s.folder(), *name)); err == nil {
		info.Size = data.Size()
		info.UpdatedAt = data.ModTime().UTC()

		if ancho, alto := medidasOfFile(filepath.Join(s.folder(), *name)); ancho > 0 {
			info.Width, info.Height = ancho, alto
		}
	}

	return info
}

// medidasOfFile reads the size of the saved image, so it can be shown on the screen.
func medidasOfFile(path string) (int, int) {
	file, err := os.Open(path)
	if err != nil {
		return 0, 0
	}
	defer file.Close()

	cabeza := make([]byte, MaxLogoBytes)
	leidos, err := file.Read(cabeza)
	if err != nil && leidos == 0 {
		return 0, 0
	}

	logo, err := InspectLogo(bytes.NewReader(cabeza[:leidos]))
	if err != nil {
		return 0, 0
	}

	return logo.Width, logo.Height
}

// versionOf is the brand stamp: the date of the most recent logo. It is what is appended to the
// logo address so a browser with the old one in its cache requests it again.
func (s *Service) versionOf(installation repositories.InstallationSettings) string {
	var last time.Time

	for _, name := range []*string{installation.LogoLight, installation.LogoDark, installation.SiteIcon} {
		if name == nil || *name == "" {
			continue
		}

		if info, err := os.Stat(filepath.Join(s.folder(), *name)); err == nil && info.ModTime().After(last) {
			last = info.ModTime()
		}
	}

	if last.IsZero() {
		return ""
	}

	return last.UTC().Format("20060102T150405")
}

// deleteFile removes a brand file, and does not complain if it was already gone.
func (s *Service) deleteFile(name *string) {
	if name == nil || *name == "" {
		return
	}

	if err := os.Remove(filepath.Join(s.folder(), *name)); err != nil && !os.IsNotExist(err) {
		logs.LogWarning("no se pudo borrar un logo antiguo: " + err.Error())
	}
}

// apuntado returns the file name of that variant.
func apuntado(claro, oscuro *string, variant string) *string {
	if variant == VariantDark {
		return oscuro
	}
	return claro
}

// onlyAvisaToAssignee says whether that combination is the one that makes no sense.
func onlyAvisaToAssignee(asignacion, notice string) bool {
	return asignacion == "none" && notice == "assignee"
}

func contains(values []string, value string) bool {
	for _, candidato := range values {
		if candidato == value {
			return true
		}
	}
	return false
}

// actorID is who changes the configuration, or nothing if it is the factory account, which is not in the
// accounts table.
func actorID(actor auth.Identity) *int64 {
	if actor.Factory || actor.ID == 0 {
		return nil
	}
	return &actor.ID
}

// translate converts the repository error into the module's.
func translate(err error) error {
	if errors.Is(err, repositories.ErrSettingsNotFound) {
		return ErrSettingsNotFound
	}
	return err
}

// nameOfTheInstallation returns the saved name, or the factory one if there is none.
//
// The column does not allow empty, so this is the net that prevents an installation from ending up without a
// name if one day the database is written by another path.
// timeZoneOf returns the saved time zone, or UTC if the row does not carry one. It never
// returns empty: the public brand cannot carry a zone the interface does not know how to use.
func timeZoneOf(guardada string) string {
	zone := strings.TrimSpace(guardada)
	if zone == "" {
		return "UTC"
	}

	return zone
}

// addressPublicOf leaves the public address as it is saved and as it is used in a link: without
// spaces and without the trailing slash, which is what gets appended to /set-password/...
// validateAddressPublic checks that an address serves for a link: http or https, with its
// host. Empty is valid: it is "not configured". It is used by the Settings screen and the wizard's
// address step, so both say the same (docs/first-start.md, section 3).
func validateAddressPublic(address string) error {
	if address == "" {
		return nil
	}

	u, err := url.Parse(address)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ErrPublicURLInvalid
	}

	return nil
}

func addressPublicOf(guardada string) string {
	return strings.TrimRight(strings.TrimSpace(guardada), "/")
}
func nameOfTheInstallation(name string) string {
	limpio := strings.TrimSpace(name)
	if limpio == "" {
		return NameOfFabrica
	}

	return limpio
}

// metodoValid says whether the method is one of the three.
func methodValid(method string) bool { return auth.MethodIsValid(method) }

// metodoThisConfigurado checks that the chosen method has what it needs to work.
//
// **A method is not chosen halfway**: if `ad` were saved without a directory, the login screen would have
// nowhere to let anyone in, and the only door would be the factory account.
func (s *Service) methodConfigured(method string, directorio config.Directory, keycloak config.OIDC) error {
	switch method {
	case auth.MethodAD:
		if !directorio.Configured() {
			return ErrMethodNotConfigured
		}
	case auth.MethodKeycloak:
		if !keycloak.Configured() {
			return ErrMethodNotConfigured
		}
	}

	return nil
}

// directoryOfInput builds the directory configuration from what arrives from the screen.
//
// With `usarTheGuardada`, an empty password is filled with the one in the database: that is what allows
// **testing** a configuration without writing the secret again. When saving, on the other hand, empty means
// "do not change it" and is resolved in `cambiosOfDirectorio`.
func (s *Service) directoryOfInput(input DirectoryInput, usarTheGuardada bool) (config.Directory, error) {
	directorio := config.Directory{
		Host:         strings.TrimSpace(input.Host),
		Port:         strings.TrimSpace(input.Port),
		UseTLS:       input.UseTLS,
		BindDN:       strings.TrimSpace(input.BindDN),
		BindPass:     input.BindPassword,
		SearchBase:   strings.TrimSpace(input.SearchBase),
		UserFilter:   strings.TrimSpace(input.UserFilter),
		AttrUsername: strings.TrimSpace(input.AttrUsername),
		AttrEmail:    strings.TrimSpace(input.AttrEmail),
		AttrName:     strings.TrimSpace(input.AttrName),
		AttrLastName: strings.TrimSpace(input.AttrLastName),
		AttrID:       strings.TrimSpace(input.AttrID),
	}

	// The factory values, so no one has to write seven things to start.
	if directorio.Port == "" {
		directorio.Port = "389"
	}
	if directorio.UserFilter == "" {
		directorio.UserFilter = "(objectClass=person)"
	}
	if strings.Contains(directorio.UserFilter, "%s") {
		return config.Directory{}, ErrDirectoryIncomplete
	}
	if directorio.AttrUsername == "" {
		directorio.AttrUsername = "sAMAccountName"
	}
	if directorio.AttrEmail == "" {
		directorio.AttrEmail = "mail"
	}
	if directorio.AttrName == "" {
		directorio.AttrName = "givenName"
	}
	if directorio.AttrLastName == "" {
		directorio.AttrLastName = "sn"
	}
	if directorio.AttrID == "" {
		directorio.AttrID = "objectGUID"
	}

	if usarTheGuardada && directorio.BindPass == "" {
		guardada, err := s.repo.Directory()
		if err != nil {
			return config.Directory{}, translate(err)
		}
		directorio.BindPass = guardada.BindPassword
	}

	// A directory configured halfway is rejected: without a search base no one is found.
	if directorio.Host != "" && directorio.SearchBase == "" {
		return config.Directory{}, ErrDirectoryIncomplete
	}

	return directorio, nil
}

// keycloakOfInput builds the Keycloak configuration from what arrives from the screen, with the
// same rule for the secret as the directory.
func (s *Service) keycloakOfInput(input KeycloakInput, usarTheGuardada bool) (config.OIDC, error) {
	keycloak := config.OIDC{
		Issuer:         strings.TrimRight(strings.TrimSpace(input.Issuer), "/"),
		InternalIssuer: strings.TrimRight(strings.TrimSpace(input.InternalIssuer), "/"),
		ClientID:       strings.TrimSpace(input.ClientID),
		ClientSecret:   input.ClientSecret,
		RedirectURI:    strings.TrimSpace(input.RedirectURI),
	}

	if usarTheGuardada && keycloak.ClientSecret == "" {
		guardada, err := s.repo.Keycloak()
		if err != nil {
			return config.OIDC{}, translate(err)
		}
		keycloak.ClientSecret = guardada.ClientSecret
	}

	for _, address := range []string{keycloak.Issuer, keycloak.InternalIssuer} {
		if address != "" && !config.ValidIssuerURL(address) {
			return config.OIDC{}, ErrKeycloakIncomplete
		}
	}
	if keycloak.InternalIssuer != "" && keycloak.Issuer == "" {
		return config.OIDC{}, ErrKeycloakIncomplete
	}
	// A Keycloak configured halfway is not valid either: without a return there is no return.
	if keycloak.Issuer != "" && (keycloak.ClientID == "" || keycloak.RedirectURI == "") {
		return config.OIDC{}, ErrKeycloakIncomplete
	}

	return keycloak, nil
}

// cambiosOfDirectorio builds what is written to the database: **the password only if it comes**.
func (s *Service) cambiosOfDirectorio(directorio config.Directory) map[string]any {
	cambios := map[string]any{
		"host":           directorio.Host,
		"port":           directorio.Port,
		"use_tls":        directorio.UseTLS,
		"bind_dn":        directorio.BindDN,
		"search_base":    directorio.SearchBase,
		"user_filter":    directorio.UserFilter,
		"attr_username":  directorio.AttrUsername,
		"attr_email":     directorio.AttrEmail,
		"attr_name":      directorio.AttrName,
		"attr_last_name": directorio.AttrLastName,
		"attr_id":        directorio.AttrID,
	}
	if directorio.BindPass != "" {
		cambios["bind_password"] = directorio.BindPass
	}

	return cambios
}

// cambiosOfKeycloak builds what is written to the database: the secret only if it comes.
func (s *Service) cambiosOfKeycloak(keycloak config.OIDC) map[string]any {
	cambios := map[string]any{
		"issuer":          keycloak.Issuer,
		"internal_issuer": keycloak.InternalIssuer,
		"client_id":       keycloak.ClientID,
		"redirect_uri":    keycloak.RedirectURI,
	}
	if keycloak.ClientSecret != "" {
		cambios["client_secret"] = keycloak.ClientSecret
	}

	return cambios
}

// directorioOf translates the row into the configuration used by the AD path.
func directorioOf(fila repositories.DirectorySettings) config.Directory {
	return config.Directory{
		Host:         fila.Host,
		Port:         fila.Port,
		UseTLS:       fila.UseTLS,
		BindDN:       fila.BindDN,
		BindPass:     fila.BindPassword,
		SearchBase:   fila.SearchBase,
		UserFilter:   fila.UserFilter,
		AttrUsername: fila.AttrUsername,
		AttrEmail:    fila.AttrEmail,
		AttrName:     fila.AttrName,
		AttrLastName: fila.AttrLastName,
		AttrID:       fila.AttrID,
	}
}

// keycloakOf translates the row into the configuration used by the Keycloak path.
func keycloakOf(fila repositories.KeycloakSettings) config.OIDC {
	return config.OIDC{
		Issuer:         fila.Issuer,
		InternalIssuer: fila.InternalIssuer,
		ClientID:       fila.ClientID,
		ClientSecret:   fila.ClientSecret,
		RedirectURI:    fila.RedirectURI,
	}
}

// viewOfDirectorio is what is shown: the configuration **without the password**, and whether one is set.
func viewOfDirectorio(fila repositories.DirectorySettings) DirectoryView {
	return DirectoryView{
		DirectoryInput: DirectoryInput{
			Host:         fila.Host,
			Port:         fila.Port,
			UseTLS:       fila.UseTLS,
			BindDN:       fila.BindDN,
			SearchBase:   fila.SearchBase,
			UserFilter:   fila.UserFilter,
			AttrUsername: fila.AttrUsername,
			AttrEmail:    fila.AttrEmail,
			AttrName:     fila.AttrName,
			AttrLastName: fila.AttrLastName,
			AttrID:       fila.AttrID,
		},
		PasswordSet: fila.BindPassword != "",
	}
}

// viewOfKeycloak is what is shown: the configuration without the secret.
func viewOfKeycloak(fila repositories.KeycloakSettings) KeycloakView {
	return KeycloakView{
		KeycloakInput: KeycloakInput{
			Issuer:         fila.Issuer,
			InternalIssuer: fila.InternalIssuer,
			ClientID:       fila.ClientID,
			RedirectURI:    fila.RedirectURI,
		},
		SecretSet: fila.ClientSecret != "",
	}
}

func slaValid(total, notice1, notice2 int) bool {
	return notice2 > 0 && notice1 > notice2 && total > notice1
}
