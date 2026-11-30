// Package dtos defines what goes in and out through the settings module API.
package dtos

import (
	"time"

	"catalina-support/backend/modules/settings/services"
)

// SettingsResponse is the whole configuration, as an Administrator sees it.
type SettingsResponse struct {
	Name string `json:"name"`
	// EntryMethod is the entry method currently set: `local`, `ad` or `keycloak`.
	EntryMethod string `json:"entryMethod"`
	// TimeZone is the installation time zone (IANA name) and PublicAppURL its public
	// address (docs/modules/settings.md, decisions 14 and 15).
	TimeZone     string `json:"timeZone"`
	PublicAppURL string `json:"publicAppUrl"`
	// Directory and Keycloak go **without their secrets**: instead they say whether one is set.
	Directory                  DirectoryDto `json:"directory"`
	Keycloak                   KeycloakDto  `json:"keycloak"`
	Mail                       MailViewDto  `json:"mail"`
	Language                   string       `json:"language"`
	PrimaryColor               string       `json:"primaryColor"`
	NumberPrefix               string       `json:"numberPrefix"`
	MainAssignment             string       `json:"mainAssignment"`
	MainNotification           string       `json:"mainNotification"`
	InternalAssignment         string       `json:"internalAssignment"`
	InternalNotification       string       `json:"internalNotification"`
	ReportOverdueCriticalHours int          `json:"reportOverdueCriticalHours"`
	ReportOverdueHighHours     int          `json:"reportOverdueHighHours"`
	ReportOverdueMediumHours   int          `json:"reportOverdueMediumHours"`
	ReportOverdueLowHours      int          `json:"reportOverdueLowHours"`
	SLANotice1CriticalHours    int          `json:"slaNotice1CriticalHours"`
	SLANotice1HighHours        int          `json:"slaNotice1HighHours"`
	SLANotice1MediumHours      int          `json:"slaNotice1MediumHours"`
	SLANotice1LowHours         int          `json:"slaNotice1LowHours"`
	SLANotice2CriticalHours    int          `json:"slaNotice2CriticalHours"`
	SLANotice2HighHours        int          `json:"slaNotice2HighHours"`
	SLANotice2MediumHours      int          `json:"slaNotice2MediumHours"`
	SLANotice2LowHours         int          `json:"slaNotice2LowHours"`
	UpdatedAt                  string       `json:"updatedAt"`
	// AIURL and AIModel are **the AI engine**: its address and its model. Empty means "not integrated".
	AIURL   string                  `json:"aiUrl"`
	AIModel string                  `json:"aiModel"`
	AI      AIConfigurationResponse `json:"ai"`
	Brand   BrandDto                `json:"brand"`
}

// BrandDto is the state of the brand: both slots.
type BrandDto struct {
	Light    LogoDto `json:"light"`
	Dark     LogoDto `json:"dark"`
	SiteIcon LogoDto `json:"siteIcon"`
}

// LogoDto is a logo slot. `filled` false means that slot uses the factory one.
type LogoDto struct {
	Filled    bool   `json:"filled"`
	FileName  string `json:"fileName,omitempty"`
	Size      int64  `json:"size,omitempty"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// DirectoryDto is the directory configuration, **without the password**: `passwordSet` says whether one
// is set, and the password never leaves through here.
type DirectoryDto struct {
	Host         string `json:"host"`
	Port         string `json:"port"`
	UseTLS       bool   `json:"useTls"`
	BindDN       string `json:"bindDn"`
	SearchBase   string `json:"searchBase"`
	UserFilter   string `json:"userFilter"`
	AttrUsername string `json:"attrUsername"`
	AttrEmail    string `json:"attrEmail"`
	AttrName     string `json:"attrName"`
	AttrLastName string `json:"attrLastName"`
	AttrID       string `json:"attrId"`
	PasswordSet  bool   `json:"passwordSet"`
	// BindPassword is **inbound only**: empty means "do not change it". What is returned
	// carries `passwordSet` and never the password.
	BindPassword string `json:"bindPassword,omitempty"`
}

// KeycloakDto is the Keycloak configuration, **without the secret**.
type KeycloakDto struct {
	Issuer         string `json:"issuer"`
	InternalIssuer string `json:"internalIssuer"`
	ClientID       string `json:"clientId"`
	RedirectURI    string `json:"redirectUri"`
	SecretSet      bool   `json:"secretSet"`
	// ClientSecret is inbound only, with the same rule as the directory password.
	ClientSecret string `json:"clientSecret,omitempty"`
}

// UpdateSettingsRequest is what arrives on save. Everything is included: it is a `PUT`.
type UpdateSettingsRequest struct {
	Name                       string       `json:"name"`
	EntryMethod                string       `json:"entryMethod"`
	Directory                  DirectoryDto `json:"directory"`
	Keycloak                   KeycloakDto  `json:"keycloak"`
	Language                   string       `json:"language"`
	PrimaryColor               string       `json:"primaryColor"`
	NumberPrefix               string       `json:"numberPrefix"`
	MainAssignment             string       `json:"mainAssignment"`
	MainNotification           string       `json:"mainNotification"`
	InternalAssignment         string       `json:"internalAssignment"`
	InternalNotification       string       `json:"internalNotification"`
	ReportOverdueCriticalHours int          `json:"reportOverdueCriticalHours"`
	ReportOverdueHighHours     int          `json:"reportOverdueHighHours"`
	ReportOverdueMediumHours   int          `json:"reportOverdueMediumHours"`
	ReportOverdueLowHours      int          `json:"reportOverdueLowHours"`
	SLANotice1CriticalHours    int          `json:"slaNotice1CriticalHours"`
	SLANotice1HighHours        int          `json:"slaNotice1HighHours"`
	SLANotice1MediumHours      int          `json:"slaNotice1MediumHours"`
	SLANotice1LowHours         int          `json:"slaNotice1LowHours"`
	SLANotice2CriticalHours    int          `json:"slaNotice2CriticalHours"`
	SLANotice2HighHours        int          `json:"slaNotice2HighHours"`
	SLANotice2MediumHours      int          `json:"slaNotice2MediumHours"`
	SLANotice2LowHours         int          `json:"slaNotice2LowHours"`
	// TimeZone is the installation time zone (IANA name, `America/Guayaquil`). It decides
	// how dates are read; stored ones remain in UTC (docs/modules/settings.md, decision 15).
	TimeZone string `json:"timeZone"`
	// PublicAppURL is the public address: the base of email links and of the Keycloak
	// return (docs/modules/settings.md, decision 14).
	PublicAppURL string `json:"publicAppUrl"`
	// AIURL and AIModel are **the AI engine**: its address and its model. Empty means "not integrated"
	// (docs/modules/ai.md).
	AIURL   string `json:"aiUrl"`
	AIModel string `json:"aiModel"`
}

// AITestRequest is what arrives to test the AI engine. An empty `URL` means "test the saved
// one", which is what allows checking the already configured engine without writing it again.
type AITestRequest struct {
	URL string `json:"url"`
}

type AIConfigurationRequest struct {
	Mode             string `json:"mode"`
	Provider         string `json:"provider"`
	BaseURL          string `json:"baseUrl"`
	Model            string `json:"model"`
	AuthType         string `json:"authType"`
	AuthHeader       string `json:"authHeader"`
	Credential       string `json:"credential"`
	PrivacyConfirmed bool   `json:"privacyConfirmed"`
	Language         string `json:"language"`
	AccelerationMode string `json:"accelerationMode"`
}

type AIConfigurationResponse struct {
	Mode             string `json:"mode"`
	Provider         string `json:"provider"`
	BaseURL          string `json:"baseUrl"`
	Model            string `json:"model"`
	AuthType         string `json:"authType"`
	AuthHeader       string `json:"authHeader"`
	CredentialSet    bool   `json:"credentialSet"`
	PrivacyConfirmed bool   `json:"privacyConfirmed"`
	Tested           bool   `json:"tested"`
	AccelerationMode string `json:"accelerationMode"`
}

func NewAIConfigurationInput(in AIConfigurationRequest) services.AIConfigurationInput {
	return services.AIConfigurationInput{Mode: in.Mode, Provider: in.Provider, BaseURL: in.BaseURL, Model: in.Model, AuthType: in.AuthType, AuthHeader: in.AuthHeader, Credential: in.Credential, PrivacyConfirmed: in.PrivacyConfirmed, Language: in.Language, AccelerationMode: in.AccelerationMode}
}
func NewAIConfigurationResponse(in services.AIConfigurationView) AIConfigurationResponse {
	return AIConfigurationResponse{Mode: in.Mode, Provider: in.Provider, BaseURL: in.BaseURL, Model: in.Model, AuthType: in.AuthType, AuthHeader: in.AuthHeader, CredentialSet: in.CredentialSet, PrivacyConfirmed: in.PrivacyConfirmed, Tested: in.Tested, AccelerationMode: in.AccelerationMode}
}

// BrandResponse is what the application needs **before anyone has signed in**: the institutional
// color already resolved for the two factory themes, and whether there is a custom logo.
type BrandResponse struct {
	// Name is the installation name: it is what the login screen and the sidebar show.
	Name string `json:"name"`
	// TimeZone is the installation time zone (IANA name): all interface dates are read with
	// it. It travels in the brand because the login screen is painted before signing in (decision 15).
	TimeZone string `json:"timeZone"`
	// Version is the software version, **without the `v`**: the interface adds the `v`. It goes here because
	// the brand is what the application requests at startup, and that way the menu and the login screen
	// have it without a second call (docs/modules/settings.md, section 5.9).
	Version                string    `json:"version"`
	License                string    `json:"license"`
	SourceURL              string    `json:"sourceUrl"`
	Development            bool      `json:"development"`
	EnvironmentDevelopment bool      `json:"environmentDevelopment"`
	Language               string    `json:"language"`
	SettingsVersion        int64     `json:"settingsVersion"`
	PrimaryColor           string    `json:"primaryColor"`
	Colors                 ColorsDto `json:"colors"`
	Logo                   BrandDto  `json:"logo"`
	SiteIconRaster         bool      `json:"siteIconRaster"`
	LogoVersion            string    `json:"logoVersion"`
	SharedEnvironment      bool      `json:"sharedEnvironment"`
	SharedNotice           string    `json:"sharedNotice"`
	SharedReset            string    `json:"sharedReset"`
}

// ColorsDto are the four values of the institutional color, already resolved.
type ColorsDto struct {
	Light     string `json:"light"`
	Dark      string `json:"dark"`
	OnLight   string `json:"onLight"`
	OnDark    string `json:"onDark"`
	IsDefault bool   `json:"isDefault"`
}

// NewSettingsResponse builds the configuration that is shown.
func NewSettingsResponse(config services.Config) SettingsResponse {
	return SettingsResponse{
		Name:         config.Name,
		EntryMethod:  config.EntryMethod,
		TimeZone:     config.TimeZone,
		PublicAppURL: config.PublicAppURL,
		Directory: DirectoryDto{
			Host:         config.Directory.Host,
			Port:         config.Directory.Port,
			UseTLS:       config.Directory.UseTLS,
			BindDN:       config.Directory.BindDN,
			SearchBase:   config.Directory.SearchBase,
			UserFilter:   config.Directory.UserFilter,
			AttrUsername: config.Directory.AttrUsername,
			AttrEmail:    config.Directory.AttrEmail,
			AttrName:     config.Directory.AttrName,
			AttrLastName: config.Directory.AttrLastName,
			AttrID:       config.Directory.AttrID,
			PasswordSet:  config.Directory.PasswordSet,
		},
		Keycloak: KeycloakDto{
			Issuer:         config.Keycloak.Issuer,
			InternalIssuer: config.Keycloak.InternalIssuer,
			ClientID:       config.Keycloak.ClientID,
			RedirectURI:    config.Keycloak.RedirectURI,
			SecretSet:      config.Keycloak.SecretSet,
		},
		Mail: MailViewDto{Host: config.Mail.Host, Port: config.Mail.Port,
			SecurityMode: config.Mail.SecurityMode, InsecureAccepted: config.Mail.InsecureAccepted,
			User: config.Mail.User, FromName: config.Mail.FromName, FromEmail: config.Mail.FromEmail,
			PasswordSet: config.Mail.PasswordSet},
		Language:                   config.Language,
		PrimaryColor:               config.PrimaryColor,
		NumberPrefix:               config.NumberPrefix,
		MainAssignment:             config.MainAssignment,
		MainNotification:           config.MainNotification,
		InternalAssignment:         config.InternalAssignment,
		InternalNotification:       config.InternalNotification,
		ReportOverdueCriticalHours: config.ReportOverdueCriticalHours,
		ReportOverdueHighHours:     config.ReportOverdueHighHours,
		ReportOverdueMediumHours:   config.ReportOverdueMediumHours,
		ReportOverdueLowHours:      config.ReportOverdueLowHours,
		SLANotice1CriticalHours:    config.SLANotice1CriticalHours,
		SLANotice1HighHours:        config.SLANotice1HighHours,
		SLANotice1MediumHours:      config.SLANotice1MediumHours,
		SLANotice1LowHours:         config.SLANotice1LowHours,
		SLANotice2CriticalHours:    config.SLANotice2CriticalHours,
		SLANotice2HighHours:        config.SLANotice2HighHours,
		SLANotice2MediumHours:      config.SLANotice2MediumHours,
		SLANotice2LowHours:         config.SLANotice2LowHours,
		UpdatedAt:                  config.UpdatedAt.UTC().Format(time.RFC3339),
		AIURL:                      config.AIURL,
		AIModel:                    config.AIModel,
		AI:                         NewAIConfigurationResponse(config.AI),
		Brand: BrandDto{
			Light:    newLogoDto(config.Brand.Light),
			Dark:     newLogoDto(config.Brand.Dark),
			SiteIcon: newLogoDto(config.Brand.SiteIcon),
		},
	}
}

// NewBrandResponse builds what is shown on the login screen.
func NewBrandResponse(public services.Public) BrandResponse {
	return BrandResponse{
		Name:                   public.Name,
		Version:                public.Version,
		License:                public.License,
		SourceURL:              public.SourceURL,
		Development:            public.Development,
		EnvironmentDevelopment: public.EnvironmentDevelopment,
		Language:               public.Language,
		SettingsVersion:        public.SettingsVersion,
		TimeZone:               public.TimeZone,
		PrimaryColor:           public.Colors.Light,
		Colors: ColorsDto{
			Light:     public.Colors.Light,
			Dark:      public.Colors.Dark,
			OnLight:   public.Colors.OnLight,
			OnDark:    public.Colors.OnDark,
			IsDefault: public.Colors.IsDefault,
		},
		Logo: BrandDto{
			Light:    LogoDto{Filled: public.HasLight},
			Dark:     LogoDto{Filled: public.HasDark},
			SiteIcon: LogoDto{Filled: public.HasSiteIcon},
		},
		SiteIconRaster:    public.SiteIconRaster,
		LogoVersion:       public.LogoVersion,
		SharedEnvironment: public.SharedEnvironment,
		SharedNotice:      public.SharedNotice,
		SharedReset:       public.SharedReset,
	}
}

func newLogoDto(info services.LogoInfo) LogoDto {
	logo := LogoDto{
		Filled:   info.Filled,
		FileName: info.FileName,
		Size:     info.Size,
		Width:    info.Width,
		Height:   info.Height,
	}

	if !info.UpdatedAt.IsZero() {
		logo.UpdatedAt = info.UpdatedAt.Format(time.RFC3339)
	}

	return logo
}

// NewDirectoryInput translates what arrives from the screen into what the service understands.
func NewDirectoryInput(dto DirectoryDto) services.DirectoryInput {
	return services.DirectoryInput{
		Host:         dto.Host,
		Port:         dto.Port,
		UseTLS:       dto.UseTLS,
		BindDN:       dto.BindDN,
		BindPassword: dto.BindPassword,
		SearchBase:   dto.SearchBase,
		UserFilter:   dto.UserFilter,
		AttrUsername: dto.AttrUsername,
		AttrEmail:    dto.AttrEmail,
		AttrName:     dto.AttrName,
		AttrLastName: dto.AttrLastName,
		AttrID:       dto.AttrID,
	}
}

// NewKeycloakInput translates what arrives from the screen into what the service understands.
func NewKeycloakInput(dto KeycloakDto) services.KeycloakInput {
	return services.KeycloakInput{
		Issuer:         dto.Issuer,
		InternalIssuer: dto.InternalIssuer,
		ClientID:       dto.ClientID,
		ClientSecret:   dto.ClientSecret,
		RedirectURI:    dto.RedirectURI,
	}
}
