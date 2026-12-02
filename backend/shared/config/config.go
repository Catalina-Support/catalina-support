// Package config reads the backend configuration from the environment.
//
// Only variables that change between environments are read. What is the same in
// development and production is written as a constant in the code, not as a variable
// (docs/architecture.md, section 8).
//
// **It also stores the types that travel between modules without any of them importing another**: the
// organization directory, the Keycloak realm and the `Access` that joins them with the entry method. They do
// not come from the environment —they live in the database and are changed from the screen— but they are the contract between `settings`
// and `auth`, and that contract has to be in `shared` (docs/modules/settings.md, section 5.8).
package config

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"
)

// Directory is the organization directory configuration (AD over LDAP).
//
// It is kept together in a type and not loose in `Config` because it is used whole or not at all: the one
// that reads it is the AD path, and the first thing it checks is whether there is a host.
type Directory struct {
	Host     string
	Port     string
	UseTLS   bool
	BindDN   string
	BindPass string
	// SearchBase is where the search happens, and UserFilter is the base condition that limits the allowed accounts.
	SearchBase string
	UserFilter string
	// The attributes from which the username, email, name, last name and identifier come.
	AttrUsername string
	AttrEmail    string
	AttrName     string
	AttrLastName string
	AttrID       string
}

// Configured reports whether there is a directory to ask.
func (d Directory) Configured() bool { return d.Host != "" }

// OIDC is the Keycloak path configuration.
//
// The four values go together because without all four there is no path: an issuer without a client is
// useless, and a client without its secret is too. **Without a configured issuer there is no Keycloak
// path**, and as with AD, there is no separate switch (docs/modules/auth.md, section 5.3).
type OIDC struct {
	// Issuer is the realm base: the discovery document comes from there. **The same for the
	// browser and the realm identity**: if they are seen through different addresses, the one the browser
	// sees wins, because it is what signs the callback.
	Issuer string
	// InternalIssuer allows connecting to the same realm from the internal network. Empty uses Issuer.
	InternalIssuer string
	// ClientID and ClientSecret belong to the confidential client registered in the realm. Its
	// secret is not written in the documentation or the code: **it lives in the database**, it is saved from
	// Settings and is never returned by the API (docs/modules/settings.md, section 5.8).
	ClientID     string
	ClientSecret string
	// RedirectURI is where Keycloak returns: this module's callback route.
	RedirectURI string
}

// Configured reports whether there is Keycloak to go to.
func (o OIDC) Configured() bool {
	return o.Issuer != "" && o.ClientID != "" && o.RedirectURI != ""
}

// Access is **how this installation is entered**: the method that is set and the two
// directory path configurations, with their secrets.
//
// It is what `settings` stores and what `auth` reads to sign in. It lives here, in `shared`, because both
// use it and neither can import the other (docs/architecture.md, section 4). **It is never shown
// as is**: what leaves through the API goes without the secrets (docs/modules/settings.md, section 5.8).
type Access struct {
	// Method is `local`, `ad` or `keycloak`.
	Method    string
	Directory Directory
	OIDC      OIDC
	// TimeZone is **the installation time zone** (IANA name). It goes here because it is a fact about
	// what this installation is like, like the method used to enter, and whoever has to write a
	// date —the account emails— needs to know it (docs/modules/settings.md, decision 15).
	TimeZone string
}

// Config is the backend configuration after validation.
type Config struct {
	// Environment is used by go-logs to name the file and each line.
	Environment string

	// AppPort is the port the HTTP server listens on.
	AppPort string

	// LogsFolder is the folder where go-logs writes the day's files.
	LogsFolder string

	// FilesPath is the folder where the files people upload live: ticket attachments and the
	// installation logo. It is mandatory in both environments: an installation without a files
	// folder cannot save anything, and it is better not to start than to start half-way.
	FilesPath string

	// TokenSecret signs the session token. Mandatory in production: without it no session can be
	// validated.
	TokenSecret string
	// AICredentialKey encrypts AI provider credentials with authentication. It is always
	// mandatory and different from the session secret.
	AICredentialKey []byte
	AIManagerToken  string

	// AdminPassword is the password of the `admin` factory account, which is not in the database
	// (docs/users-and-permissions.md, section 8).
	AdminPassword string

	// PublicAppURL is the base of the links that go in emails. Mandatory in production:
	// a link written with a hard-coded host cannot serve both environments at once
	// (docs/modules/mail.md, section 4).
	PublicAppURL string

	// SharedEnvironment presents a public, disposable installation. Empty values keep
	// the behavior of a normal installation; the demo defines them from its private repository.
	SharedEnvironment       bool
	SharedEnvironmentNotice string
	SharedEnvironmentReset  string
	ProtectedEmailSuffix    string
	AntivirusAddress        string
	LoginPerMinute          int
	AIPerMinute             int
	AIPerDay                int
	CommentsPerMinute       int
	AttachmentBytesPerDay   int
	ExportsPerHour          int

	// AI is the AI engine that writes the ticket reason and last action
	// (docs/modules/ai.md). **It may be missing**: without an engine, both fields stay without text and the
	// help desk works in full; it is the condition that rules over this module.
	AIURL      string
	AIModel    string
	AIPalabras int
	AITimeout  time.Duration

	// SetupMail are suggestions for the first-run wizard's email. Only development
	// declares them; they do not configure sending or replace values saved in the installation.
	SetupMailHost             string
	SetupMailPort             string
	SetupMailSecurityMode     string
	SetupMailInsecureAccepted bool
	SetupMailUser             string
	SetupMailFromName         string
	SetupMailFromEmail        string

	PostgresHost     string
	PostgresPort     string
	PostgresUser     string
	PostgresPassword string
	PostgresName     string
}

// Load reads the environment and fails if something mandatory is missing: it is preferable not to
// start than to start half-way with an incomplete configuration.
func Load() (Config, error) {
	aiCredentialKey, err := credentialKey(os.Getenv("AI_CREDENTIAL_KEY"))
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		Environment:             get("ENVIRONMENT", "dev"),
		AppPort:                 get("APP_PORT", "11002"),
		LogsFolder:              get("LOGS_FOLDER", "/logs"),
		FilesPath:               get("FILES_PATH", "/files"),
		TokenSecret:             strings.TrimSpace(os.Getenv("TOKEN_SECRET")),
		AICredentialKey:         aiCredentialKey,
		AIManagerToken:          strings.TrimSpace(os.Getenv("AI_MANAGER_TOKEN")),
		AdminPassword:           os.Getenv("ADMIN_PASSWORD"),
		PublicAppURL:            strings.TrimSpace(os.Getenv("PUBLIC_APP_URL")),
		SharedEnvironment:       getBool("SHARED_ENVIRONMENT", false),
		SharedEnvironmentNotice: strings.TrimSpace(os.Getenv("SHARED_ENVIRONMENT_NOTICE")),
		SharedEnvironmentReset:  strings.TrimSpace(os.Getenv("SHARED_ENVIRONMENT_RESET")),
		ProtectedEmailSuffix:    strings.ToLower(strings.TrimSpace(os.Getenv("PROTECTED_EMAIL_SUFFIX"))),
		AntivirusAddress:        strings.TrimSpace(os.Getenv("ANTIVIRUS_ADDRESS")),
		LoginPerMinute:          getInt("LIMIT_LOGIN_PER_MINUTE", 0),
		AIPerMinute:             getInt("LIMIT_AI_PER_MINUTE", 0),
		AIPerDay:                getInt("LIMIT_AI_PER_DAY", 0),
		CommentsPerMinute:       getInt("LIMIT_COMMENTS_PER_MINUTE", 0),
		AttachmentBytesPerDay:   getInt("LIMIT_ATTACHMENT_BYTES_PER_DAY", 0),
		ExportsPerHour:          getInt("LIMIT_EXPORTS_PER_HOUR", 0),
		AIURL:                   strings.TrimSpace(os.Getenv("AI_URL")),
		AIModel:                 get("AI_MODEL", "qwen2.5-1.5b-instruct"),
		AIPalabras:              getInt("AI_PALABRAS", 40),
		// **Four minutes by default**, and it is not a round number: measured, a 6,000-character
		// ticket takes ~82 s just to read and then writes at 5-9 words per second
		// (`docs/modules/ai.md`, section 2). A short time would make exactly the long tickets fail.
		AITimeout:                 time.Duration(getInt("AI_ESPERA_SEGUNDOS", 240)) * time.Second,
		SetupMailHost:             strings.TrimSpace(os.Getenv("SETUP_MAIL_HOST")),
		SetupMailPort:             strings.TrimSpace(os.Getenv("SETUP_MAIL_PORT")),
		SetupMailSecurityMode:     get("SETUP_MAIL_SECURITY_MODE", "starttls"),
		SetupMailInsecureAccepted: getBool("SETUP_MAIL_INSECURE_ACCEPTED", false),
		SetupMailUser:             strings.TrimSpace(os.Getenv("SETUP_MAIL_USER")),
		SetupMailFromName:         strings.TrimSpace(os.Getenv("SETUP_MAIL_FROM_NAME")),
		SetupMailFromEmail:        strings.TrimSpace(os.Getenv("SETUP_MAIL_FROM_EMAIL")),
		PostgresHost:              get("POSTGRES_HOST", "database"),
		PostgresPort:              get("PGPORT", "11003"),
		PostgresUser:              os.Getenv("POSTGRES_USER"),
		PostgresPassword:          os.Getenv("POSTGRES_PASSWORD"),
		PostgresName:              os.Getenv("POSTGRES_DB"),
	}

	var missing []string
	if cfg.PostgresUser == "" {
		missing = append(missing, "POSTGRES_USER")
	}
	if cfg.PostgresPassword == "" {
		missing = append(missing, "POSTGRES_PASSWORD")
	}
	if cfg.PostgresName == "" {
		missing = append(missing, "POSTGRES_DB")
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("faltan variables de entorno obligatorias: %s", strings.Join(missing, ", "))
	}

	// The files folder cannot be left empty: without it neither an attachment nor the installation
	// logo can be saved, and failing when uploading something is worse than not starting.
	if cfg.FilesPath == "" {
		return Config{}, fmt.Errorf("falta FILES_PATH, la carpeta donde se guardan los archivos")
	}

	// **The public address is no longer mandatory in the environment** (docs/modules/settings.md,
	// decision 14): it lives in the installation settings, which are changed from the screen, and
	// this variable remains as a fallback. Without either of them, emails with links **fail with
	// their key** instead of sending a broken link, so starting without it is safe.

	// Nor without the signing secret: without it no session can be validated.
	if cfg.Environment == "prod" && cfg.TokenSecret == "" {
		return Config{}, fmt.Errorf("falta TOKEN_SECRET, obligatorio en producción")
	}

	// Nor without the factory account password: it is the only way into a freshly
	// set-up installation.
	if cfg.Environment == "prod" && cfg.AdminPassword == "" {
		return Config{}, fmt.Errorf("falta ADMIN_PASSWORD, obligatoria en producción")
	}

	return cfg, nil
}

func credentialKey(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, fmt.Errorf("falta AI_CREDENTIAL_KEY, obligatoria en todos los entornos")
	}
	decoded, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(decoded) != 32 {
		return nil, fmt.Errorf("AI_CREDENTIAL_KEY debe contener 32 bytes codificados en base64")
	}
	return decoded, nil
}

// DSN is the GORM connection string.
//
// sslmode=disable is fixed: the database lives on the internal Compose network and does not
// speak TLS. If it ever leaves that network, it becomes an environment variable.
func (c Config) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		c.PostgresHost, c.PostgresPort, c.PostgresUser, c.PostgresPassword, c.PostgresName,
	)
}

// getInt reads a number from the environment, with its usual fallback if it is missing or not a number.
func getInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	number, err := strconv.Atoi(value)
	if err != nil || number <= 0 {
		return fallback
	}

	return number
}

func getBool(key string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	booleano, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}

	return booleano
}

func get(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

// ValidIssuerURL accepts HTTP(S) realm bases, without credentials or ambiguous components.
func ValidIssuerURL(value string) bool {
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" || u.RawPath != "" {
		return false
	}
	p := strings.TrimRight(u.Path, "/")
	return p == "" || path.Clean(p) == p
}
