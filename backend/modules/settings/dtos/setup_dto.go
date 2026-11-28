package dtos

import "catalina-support/backend/modules/settings/services"

// SetupRequest is what arrives in **one step** of the first-run wizard. The five steps
// share a body because they share a shape: each one brings its own part and leaves the rest empty
// (docs/primer-arranque.md, section 3).
type SetupRequest struct {
	// Step 1: the installation.
	Name         string `json:"name"`
	Language     string `json:"language"`
	PrimaryColor string `json:"primaryColor"`

	// Step 2: how one signs in.
	EntryMethod string       `json:"entryMethod"`
	Directory   DirectoryDto `json:"directory"`
	Keycloak    KeycloakDto  `json:"keycloak"`

	// Step 3: where it is.
	TimeZone     string `json:"timeZone"`
	PublicAppURL string `json:"publicAppUrl"`

	// Step 4: outgoing mail.
	Mail MailDto `json:"mail"`

	// Step 5: mandatory AI. The credential is inbound only; it never returns in SetupResponse.
	AI AIConfigurationRequest `json:"ai"`
}

// MailDto is outgoing mail as it arrives from the screen. An empty `Password` means **"do not
// change it"**: the saved password never leaves through the API, so the screen cannot send it
// back. It is the same rule as the directory and Keycloak.
type MailDto struct {
	Host             string `json:"host"`
	Port             string `json:"port"`
	SecurityMode     string `json:"securityMode"`
	InsecureAccepted bool   `json:"insecureAccepted"`
	User             string `json:"user"`
	Password         string `json:"password"`
	FromName         string `json:"fromName"`
	FromEmail        string `json:"fromEmail"`
	TestRecipient    string `json:"testRecipient"`
}

func NewMailInput(input MailDto) services.MailInput {
	return services.MailInput{
		Host: input.Host, Port: input.Port, SecurityMode: input.SecurityMode,
		InsecureAccepted: input.InsecureAccepted, User: input.User, Password: input.Password,
		FromName: input.FromName, FromEmail: input.FromEmail, TestRecipient: input.TestRecipient,
	}
}

// NewSetupStep translates the incoming body into the step the service understands.
func NewSetupStep(input SetupRequest) services.PasoOfInstallation {
	return services.PasoOfInstallation{
		Name:         input.Name,
		Language:     input.Language,
		PrimaryColor: input.PrimaryColor,
		EntryMethod:  input.EntryMethod,
		Directory:    NewDirectoryInput(input.Directory),
		Keycloak:     NewKeycloakInput(input.Keycloak),
		TimeZone:     input.TimeZone,
		PublicAppURL: input.PublicAppURL,
		Mail:         NewMailInput(input.Mail),
		AI:           NewAIConfigurationInput(input.AI),
	}
}

// SetupResponse is the installation state as the wizard sees it: whether it is already sealed —and
// then it is not shown— and what is set, so it can **continue where it left off**.
//
// **Without secrets**: about the mail password it only says whether one is set.
type SetupResponse struct {
	Installed    bool   `json:"installed"`
	AIRequired   bool   `json:"aiRequired"`
	Name         string `json:"name"`
	Language     string `json:"language"`
	PrimaryColor string `json:"primaryColor"`
	EntryMethod  string `json:"entryMethod"`
	TimeZone     string `json:"timeZone"`
	PublicAppURL string `json:"publicAppUrl"`

	Directory DirectoryDto `json:"directory"`
	Keycloak  KeycloakDto  `json:"keycloak"`
	Mail      MailViewDto  `json:"mail"`

	// AiAvailable says whether the configured engine responds now. A later outage does not block
	// tickets: it leaves their summaries pending until the engine returns (docs/modules/ai.md).
	AiAvailable bool                    `json:"aiAvailable"`
	AI          AIConfigurationResponse `json:"ai"`
}

// MailViewDto is outgoing mail **without its password**: instead it says whether one is saved.
type MailViewDto struct {
	Host             string `json:"host"`
	Port             string `json:"port"`
	SecurityMode     string `json:"securityMode"`
	InsecureAccepted bool   `json:"insecureAccepted"`
	User             string `json:"user"`
	FromName         string `json:"fromName"`
	FromEmail        string `json:"fromEmail"`
	PasswordSet      bool   `json:"passwordSet"`
}

// NewSetupResponse builds the wizard response from the service state.
func NewSetupResponse(state services.StateOfInstallation) SetupResponse {
	return SetupResponse{
		Installed:    state.Installed,
		AIRequired:   state.AIRequired,
		Name:         state.Name,
		Language:     state.Language,
		PrimaryColor: state.PrimaryColor,
		EntryMethod:  state.EntryMethod,
		TimeZone:     state.TimeZone,
		PublicAppURL: state.PublicAppURL,
		Directory: DirectoryDto{
			Host:         state.Directory.Host,
			Port:         state.Directory.Port,
			UseTLS:       state.Directory.UseTLS,
			BindDN:       state.Directory.BindDN,
			SearchBase:   state.Directory.SearchBase,
			UserFilter:   state.Directory.UserFilter,
			AttrUsername: state.Directory.AttrUsername,
			AttrEmail:    state.Directory.AttrEmail,
			AttrName:     state.Directory.AttrName,
			AttrLastName: state.Directory.AttrLastName,
			AttrID:       state.Directory.AttrID,
			PasswordSet:  state.Directory.PasswordSet,
		},
		Keycloak: KeycloakDto{
			Issuer:         state.Keycloak.Issuer,
			InternalIssuer: state.Keycloak.InternalIssuer,
			ClientID:       state.Keycloak.ClientID,
			RedirectURI:    state.Keycloak.RedirectURI,
			SecretSet:      state.Keycloak.SecretSet,
		},
		Mail: MailViewDto{
			Host:             state.MailHost,
			Port:             state.MailPort,
			SecurityMode:     state.MailSecurityMode,
			InsecureAccepted: state.MailInsecureAccepted,
			User:             state.MailUser,
			FromName:         state.MailFromName,
			FromEmail:        state.MailFromEmail,
			PasswordSet:      state.MailSet,
		},
		AiAvailable: state.AiAvailable,
		AI:          NewAIConfigurationResponse(state.AI),
	}
}
