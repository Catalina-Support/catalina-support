// Package repositories is the data access layer of the settings module: the installation configuration.
package repositories

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// ErrSettingsNotFound is returned when the configuration row is not found, which is a failure
// no one can recover from: the migration seeds it and the module never deletes it.
var ErrSettingsNotFound = errors.New("settings.notFound")

// InstallationSettings is the single row of the installation's own configuration.
type InstallationSettings struct {
	ID              int64  `gorm:"primaryKey"`
	Language        string `gorm:"column:language"`
	SettingsVersion int64  `gorm:"column:settings_version"`
	// EntryMethod is **the entry method: one at a time** (`local`, `ad` or `keycloak`). The other
	// two are off, and it can be changed when needed (docs/modules/settings.md, 5.8).
	EntryMethod string `gorm:"column:entry_method"`
	// InstallationName is **the installation name**: the institution, the company or the team.
	// It is what is shown where it used to say "Catalina Support" (docs/modules/settings.md).
	InstallationName string `gorm:"column:installation_name"`
	// TimeZone is **the installation time zone** (IANA name, `America/Guayaquil`): it decides how
	// dates are read, in the interface and in emails. Stored ones remain in UTC
	// (docs/modules/settings.md, decision 15).
	TimeZone string `gorm:"column:time_zone"`
	// PublicAppURL is **the public address** of the installation: the base of email links
	// and the Keycloak return. Empty means "not configured" and the environment variable is used
	// (docs/modules/settings.md, decision 14).
	PublicAppURL string `gorm:"column:public_app_url"`
	// **The AI engine**: its address and its model. Empty means "not integrated".
	AIURL   string `gorm:"column:ai_url"`
	AIModel string `gorm:"column:ai_model"`
	// InstalledAt is **the installation seal**: null while no one has finished the first-run
	// wizard. Null means "not installed": only then is the installation view shown and its API
	// accepts configuration (docs/first-start.md, section 2).
	InstalledAt *time.Time `gorm:"column:installed_at"`
	// **Outgoing mail** (docs/first-start.md, section 5): it lives here, like the directory and
	// Keycloak, and the environment variable remains as a fallback. The password **never leaves through the API**.
	SMTPHost         string `gorm:"column:smtp_host"`
	SMTPPort         string `gorm:"column:smtp_port"`
	SMTPSecurityMode string `gorm:"column:smtp_security_mode"`
	SMTPInsecureAck  bool   `gorm:"column:smtp_insecure_ack"`
	SMTPUser         string `gorm:"column:smtp_user"`
	SMTPPassword     string `gorm:"column:smtp_password"`
	SMTPFromName     string `gorm:"column:smtp_from_name"`
	SMTPFromEmail    string `gorm:"column:smtp_from_email"`
	// LogoLight and LogoDark are the **file name** on disk, not the file. Null means "there is no
	// custom logo" and the factory one is used (docs/modules/settings.md, section 5.3).
	LogoLight   *string   `gorm:"column:logo_light"`
	LogoDark    *string   `gorm:"column:logo_dark"`
	SiteIcon    *string   `gorm:"column:site_icon"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
	UpdatedByID *int64    `gorm:"column:updated_by_id"`
}

// TableName sets the table name, which is not inferred from the type.
func (InstallationSettings) TableName() string { return "installation_settings" }

// TicketSettings is the single row of what configures ticket behavior.
type TicketSettings struct {
	ID                         int64     `gorm:"primaryKey"`
	NumberPrefix               string    `gorm:"column:number_prefix"`
	MainAssignment             string    `gorm:"column:main_assignment"`
	MainNotification           string    `gorm:"column:main_notification"`
	InternalAssignment         string    `gorm:"column:internal_assignment"`
	InternalNotification       string    `gorm:"column:internal_notification"`
	DevelopmentAssignment      string    `gorm:"column:development_assignment"`
	DevelopmentNotification    string    `gorm:"column:development_notification"`
	ReportOverdueCriticalHours int       `gorm:"column:report_overdue_critical_hours"`
	ReportOverdueHighHours     int       `gorm:"column:report_overdue_high_hours"`
	ReportOverdueMediumHours   int       `gorm:"column:report_overdue_medium_hours"`
	ReportOverdueLowHours      int       `gorm:"column:report_overdue_low_hours"`
	SLANotice1CriticalHours    int       `gorm:"column:sla_notice1_critical_hours"`
	SLANotice1HighHours        int       `gorm:"column:sla_notice1_high_hours"`
	SLANotice1MediumHours      int       `gorm:"column:sla_notice1_medium_hours"`
	SLANotice1LowHours         int       `gorm:"column:sla_notice1_low_hours"`
	SLANotice2CriticalHours    int       `gorm:"column:sla_notice2_critical_hours"`
	SLANotice2HighHours        int       `gorm:"column:sla_notice2_high_hours"`
	SLANotice2MediumHours      int       `gorm:"column:sla_notice2_medium_hours"`
	SLANotice2LowHours         int       `gorm:"column:sla_notice2_low_hours"`
	UpdatedAt                  time.Time `gorm:"column:updated_at"`
	UpdatedByID                *int64    `gorm:"column:updated_by_id"`
}

// TableName sets the table name, which is not inferred from the type.
func (TicketSettings) TableName() string { return "ticket_settings" }

// DirectorySettings is the single row of the organization directory configuration (AD).
//
// **The service account password lives here** and never leaves through the API: the one that reads it is the
// AD path, and the screen is only told whether it is set.
type DirectorySettings struct {
	ID           int64     `gorm:"primaryKey"`
	Host         string    `gorm:"column:host"`
	Port         string    `gorm:"column:port"`
	UseTLS       bool      `gorm:"column:use_tls"`
	BindDN       string    `gorm:"column:bind_dn"`
	BindPassword string    `gorm:"column:bind_password"`
	SearchBase   string    `gorm:"column:search_base"`
	UserFilter   string    `gorm:"column:user_filter"`
	AttrUsername string    `gorm:"column:attr_username"`
	AttrEmail    string    `gorm:"column:attr_email"`
	AttrName     string    `gorm:"column:attr_name"`
	AttrLastName string    `gorm:"column:attr_last_name"`
	AttrID       string    `gorm:"column:attr_id"`
	UpdatedAt    time.Time `gorm:"column:updated_at"`
	UpdatedByID  *int64    `gorm:"column:updated_by_id"`
}

// TableName sets the table name, which is not inferred from the type.
func (DirectorySettings) TableName() string { return "directory_settings" }

// KeycloakSettings is the single row of the Keycloak path configuration. The client
// secret is stored here and never leaves through the API.
type KeycloakSettings struct {
	ID             int64     `gorm:"primaryKey"`
	Issuer         string    `gorm:"column:issuer"`
	InternalIssuer string    `gorm:"column:internal_issuer"`
	ClientID       string    `gorm:"column:client_id"`
	ClientSecret   string    `gorm:"column:client_secret"`
	RedirectURI    string    `gorm:"column:redirect_uri"`
	UpdatedAt      time.Time `gorm:"column:updated_at"`
	UpdatedByID    *int64    `gorm:"column:updated_by_id"`
}

// TableName sets the table name, which is not inferred from the type.
func (KeycloakSettings) TableName() string { return "keycloak_settings" }

// AISettings is the active engine configuration. The credential only exists encrypted.
type AISettings struct {
	ID                      int64      `gorm:"primaryKey"`
	Mode                    string     `gorm:"column:mode"`
	Provider                string     `gorm:"column:provider"`
	BaseURL                 string     `gorm:"column:base_url"`
	Model                   string     `gorm:"column:model"`
	AccelerationMode        string     `gorm:"column:acceleration_mode"`
	AuthType                string     `gorm:"column:auth_type"`
	AuthHeader              string     `gorm:"column:auth_header"`
	CredentialVersion       *int16     `gorm:"column:credential_version"`
	CredentialNonce         []byte     `gorm:"column:credential_nonce"`
	CredentialCiphertext    []byte     `gorm:"column:credential_ciphertext"`
	PrivacyConfirmedAt      *time.Time `gorm:"column:privacy_confirmed_at"`
	PrivacyConfirmedByID    *int64     `gorm:"column:privacy_confirmed_by_id"`
	PrivacyConfirmedInSetup bool       `gorm:"column:privacy_confirmed_in_setup"`
	TestedAt                *time.Time `gorm:"column:tested_at"`
	UpdatedAt               time.Time  `gorm:"column:updated_at"`
	UpdatedByID             *int64     `gorm:"column:updated_by_id"`
}

func (AISettings) TableName() string { return "ai_settings" }

type AIModelAcceptance struct {
	ID              int64     `gorm:"primaryKey"`
	ModelID         string    `gorm:"column:model_id"`
	ModelVersion    string    `gorm:"column:model_version"`
	Checksum        string    `gorm:"column:checksum"`
	AcceptedAt      time.Time `gorm:"column:accepted_at"`
	AcceptedByID    *int64    `gorm:"column:accepted_by_id"`
	AcceptedInSetup bool      `gorm:"column:accepted_in_setup"`
}

func (AIModelAcceptance) TableName() string { return "ai_model_acceptances" }

// SettingsRepository reads and writes the configuration.
type SettingsRepository struct {
	db *gorm.DB
}

// NewSettingsRepository builds the repository.
func NewSettingsRepository(db *gorm.DB) *SettingsRepository {
	return &SettingsRepository{db: db}
}

// Installation returns the installation configuration.
func (r *SettingsRepository) Installation() (InstallationSettings, error) {
	var settings InstallationSettings

	result := r.db.Where("id = 1").Limit(1).Find(&settings)
	if result.Error != nil {
		return InstallationSettings{}, result.Error
	}
	if result.RowsAffected == 0 {
		return InstallationSettings{}, ErrSettingsNotFound
	}

	return settings, nil
}

// Tickets returns the ticket configuration.
func (r *SettingsRepository) Tickets() (TicketSettings, error) {
	var settings TicketSettings

	result := r.db.Where("id = 1").Limit(1).Find(&settings)
	if result.Error != nil {
		return TicketSettings{}, result.Error
	}
	if result.RowsAffected == 0 {
		return TicketSettings{}, ErrSettingsNotFound
	}

	return settings, nil
}

// Directory returns the directory configuration.
func (r *SettingsRepository) Directory() (DirectorySettings, error) {
	var settings DirectorySettings

	result := r.db.Where("id = 1").Limit(1).Find(&settings)
	if result.Error != nil {
		return DirectorySettings{}, result.Error
	}
	if result.RowsAffected == 0 {
		return DirectorySettings{}, ErrSettingsNotFound
	}

	return settings, nil
}

// Keycloak returns the Keycloak path configuration.
func (r *SettingsRepository) Keycloak() (KeycloakSettings, error) {
	var settings KeycloakSettings

	result := r.db.Where("id = 1").Limit(1).Find(&settings)
	if result.Error != nil {
		return KeycloakSettings{}, result.Error
	}
	if result.RowsAffected == 0 {
		return KeycloakSettings{}, ErrSettingsNotFound
	}

	return settings, nil
}

func (r *SettingsRepository) AI() (AISettings, error) {
	var settings AISettings
	result := r.db.Where("id = 1").Limit(1).Find(&settings)
	if result.Error != nil {
		return AISettings{}, result.Error
	}
	if result.RowsAffected == 0 {
		return AISettings{}, ErrSettingsNotFound
	}
	return settings, nil
}

func (r *SettingsRepository) UpdateAI(cambios map[string]any, updatedByID *int64) error {
	return r.update("ai_settings", cambios, updatedByID)
}

func (r *SettingsRepository) AcceptAIModel(modelID, version, checksum string, actorID *int64, setup bool) error {
	acceptance := AIModelAcceptance{ModelID: modelID, ModelVersion: version, Checksum: checksum}
	return r.db.Where(acceptance).Attrs(AIModelAcceptance{
		AcceptedAt: time.Now(), AcceptedByID: actorID, AcceptedInSetup: setup,
	}).FirstOrCreate(&acceptance).Error
}

// UpdateDirectory changes the given columns of the directory configuration.
func (r *SettingsRepository) UpdateDirectory(cambios map[string]any, updatedByID *int64) error {
	return r.update("directory_settings", cambios, updatedByID)
}

// UpdateKeycloak changes the given columns of the Keycloak configuration.
func (r *SettingsRepository) UpdateKeycloak(cambios map[string]any, updatedByID *int64) error {
	return r.update("keycloak_settings", cambios, updatedByID)
}

// UpdateInstallation changes the given columns. The map is built by the service, which is the one that decides
// what can be changed and under what rules.
func (r *SettingsRepository) UpdateInstallation(cambios map[string]any, updatedByID *int64) error {
	return r.update("installation_settings", cambios, updatedByID)
}

// UpdateTickets changes the given columns of the ticket configuration.
func (r *SettingsRepository) UpdateTickets(cambios map[string]any, updatedByID *int64) error {
	return r.update("ticket_settings", cambios, updatedByID)
}

// update writes to the single row and reports if there was none, which would be a failure no one
// can recover from: the migration seeds it and it is not created here.
func (r *SettingsRepository) update(tabla string, cambios map[string]any, updatedByID *int64) error {
	cambios["updated_at"] = time.Now()
	cambios["updated_by_id"] = updatedByID

	result := r.db.Table(tabla).Where("id = 1").Updates(cambios)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrSettingsNotFound
	}

	return nil
}
