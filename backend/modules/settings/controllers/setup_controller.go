package controllers

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"

	"catalina-support/backend/modules/settings/dtos"
	"catalina-support/backend/modules/settings/services"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/httpx"
)

// SetupController handles **the first-run view**: what is requested to get the installation
// running, step by step, before any account to sign in with exists.
//
// **It carries no session, and it cannot**: the door is configured here, so there is still no door
// to enter through. What protects these routes is not a permission, it is **the seal**: as soon as the
// installation is sealed, they all answer **409** and there is no way to rewrite it from here
// (docs/primer-arranque.md, sections 2 and 6).
type SetupController struct {
	service *services.Service
}

// NewSetupController builds the wizard controller.
func NewSetupController(service *services.Service) *SetupController {
	return &SetupController{service: service}
}

// Show says whether the installation is not installed and what is set, so it can continue where it left off.
func (c *SetupController) Show(w http.ResponseWriter, r *http.Request) {
	state, err := c.service.StateOfInstallation()
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.NewSetupResponse(state))
}

func (c *SetupController) AIModels(w http.ResponseWriter, r *http.Request) {
	if installed, err := c.service.IsInstalled(); err != nil {
		c.fail(w, err)
		return
	} else if installed {
		c.fail(w, services.ErrAlreadyInstalled)
		return
	}
	catalog, err := c.service.AIModels()
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, catalog)
}
func (c *SetupController) DownloadAIModel(w http.ResponseWriter, r *http.Request) {
	if installed, err := c.service.IsInstalled(); err != nil {
		c.fail(w, err)
		return
	} else if installed {
		c.fail(w, services.ErrAlreadyInstalled)
		return
	}
	var in struct {
		AcceptLicense bool `json:"acceptLicense"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		httpx.WriteError(w, 400, KeyInternal)
		return
	}
	if err := c.service.DownloadAIModel(r.PathValue("id"), in.AcceptLicense, nil, true); err != nil {
		c.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}
func (c *SetupController) ActivateAIModel(w http.ResponseWriter, r *http.Request) {
	if installed, err := c.service.IsInstalled(); err != nil {
		c.fail(w, err)
		return
	} else if installed {
		c.fail(w, services.ErrAlreadyInstalled)
		return
	}
	if err := c.service.ActivateAIModel(r.PathValue("id")); err != nil {
		c.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (c *SetupController) DeactivateAIModel(w http.ResponseWriter, r *http.Request) {
	if installed, err := c.service.IsInstalled(); err != nil {
		c.fail(w, err)
		return
	} else if installed {
		c.fail(w, services.ErrAlreadyInstalled)
		return
	}
	if err := c.service.DeactivateAIModel(r.PathValue("id")); err != nil {
		c.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (c *SetupController) DeleteAIModel(w http.ResponseWriter, r *http.Request) {
	if installed, err := c.service.IsInstalled(); err != nil {
		c.fail(w, err)
		return
	} else if installed {
		c.fail(w, services.ErrAlreadyInstalled)
		return
	}
	if err := c.service.DeleteAIModel(r.PathValue("id")); err != nil {
		c.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (c *SetupController) CancelAIModelDownload(w http.ResponseWriter, r *http.Request) {
	if installed, err := c.service.IsInstalled(); err != nil {
		c.fail(w, err)
		return
	} else if installed {
		c.fail(w, services.ErrAlreadyInstalled)
		return
	}
	if err := c.service.CancelAIModelDownload(r.PathValue("id")); err != nil {
		c.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (c *SetupController) DeleteAIModelPartial(w http.ResponseWriter, r *http.Request) {
	if installed, err := c.service.IsInstalled(); err != nil {
		c.fail(w, err)
		return
	} else if installed {
		c.fail(w, services.ErrAlreadyInstalled)
		return
	}
	if err := c.service.DeleteAIModelPartial(r.PathValue("id")); err != nil {
		c.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (c *SetupController) UploadLogo(w http.ResponseWriter, r *http.Request) {
	if installed, err := c.service.IsInstalled(); err != nil {
		c.fail(w, err)
		return
	} else if installed {
		c.fail(w, services.ErrAlreadyInstalled)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, services.MaxLogoBytes+1024)
	file, _, err := r.FormFile("logo")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, "settings.logo.tooBig")
			return
		}
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.logo.invalid")
		return
	}
	defer file.Close()
	if _, err = c.service.SaveLogo(r.URL.Query().Get("variant"), file, auth.Identity{Factory: true}); err != nil {
		c.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (c *SetupController) DeleteLogo(w http.ResponseWriter, r *http.Request) {
	if installed, err := c.service.IsInstalled(); err != nil {
		c.fail(w, err)
		return
	} else if installed {
		c.fail(w, services.ErrAlreadyInstalled)
		return
	}
	if err := c.service.RemoveLogo(r.URL.Query().Get("variant"), auth.Identity{Factory: true}); err != nil {
		c.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (c *SetupController) UploadSiteIcon(w http.ResponseWriter, r *http.Request) {
	if installed, err := c.service.IsInstalled(); err != nil {
		c.fail(w, err)
		return
	} else if installed {
		c.fail(w, services.ErrAlreadyInstalled)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, services.MaxLogoBytes+1024)
	file, _, err := r.FormFile("icon")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, "settings.logo.tooBig")
			return
		}
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.logo.invalid")
		return
	}
	defer file.Close()
	if _, err = c.service.SaveSiteIcon(file, auth.Identity{Factory: true}); err != nil {
		c.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (c *SetupController) DeleteSiteIcon(w http.ResponseWriter, r *http.Request) {
	if installed, err := c.service.IsInstalled(); err != nil {
		c.fail(w, err)
		return
	} else if installed {
		c.fail(w, services.ErrAlreadyInstalled)
		return
	}
	if err := c.service.RemoveSiteIcon(auth.Identity{Factory: true}); err != nil {
		c.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (c *SetupController) TestActiveAIModel(w http.ResponseWriter, r *http.Request) {
	if installed, err := c.service.IsInstalled(); err != nil {
		c.fail(w, err)
		return
	} else if installed {
		c.fail(w, services.ErrAlreadyInstalled)
		return
	}
	out, err := c.service.TestActiveAIModel()
	if err != nil {
		c.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// SaveInstallation saves the first step: the name and the language.
func (c *SetupController) SaveInstallation(w http.ResponseWriter, r *http.Request) {
	c.save(w, r, 1)
}

// SaveEntry saves the second: the entry method and its data.
func (c *SetupController) SaveEntry(w http.ResponseWriter, r *http.Request) {
	c.save(w, r, 2)
}

// SaveLocation saves the third: the time zone and the public address.
func (c *SetupController) SaveLocation(w http.ResponseWriter, r *http.Request) {
	c.save(w, r, 3)
}

// SaveMail saves the fourth: outgoing mail.
func (c *SetupController) SaveMail(w http.ResponseWriter, r *http.Request) {
	c.save(w, r, 4)
}

// SaveAI tests a real generation and only then saves and activates the fifth step.
func (c *SetupController) SaveAI(w http.ResponseWriter, r *http.Request) {
	c.save(w, r, 5)
}

// Finish seals the installation: **it is what makes the wizard never appear again**.
func (c *SetupController) Finish(w http.ResponseWriter, r *http.Request) {
	state, err := c.service.FinishInstallation()
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.NewSetupResponse(state))
}

// TestEntry tests the step 2 connection —the directory or Keycloak, depending on the method— **with the data
// that arrives**, which is what is written on screen and not saved yet. It does not touch the
// database and saves nothing: it answers the same as the Settings tests.
func (c *SetupController) TestEntry(w http.ResponseWriter, r *http.Request) {
	var input dtos.SetupRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	if err := c.service.ProbarPasoOfTheInput(dtos.NewSetupStep(input)); err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// TestMail sends the step 4 technical message with the data and recipient that arrive.
func (c *SetupController) TestMail(w http.ResponseWriter, r *http.Request) {
	var input dtos.SetupRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	recipient, err := c.service.ProbarEmailOfInstallation(dtos.NewSetupStep(input).Mail, ipOf(r))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "recipient": recipient})
}

func ipOf(r *http.Request) string {
	if reenviada := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0]); reenviada != "" {
		return reenviada
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

// save reads a step and saves it. The five steps share the same body because they share the same
// shape: the incoming step carries **its own part** and the rest arrives empty on purpose.
func (c *SetupController) save(w http.ResponseWriter, r *http.Request, paso int) {
	var input dtos.SetupRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	state, err := c.service.SavePasoOfInstallation(paso, dtos.NewSetupStep(input))
	if err != nil {
		c.fail(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.NewSetupResponse(state))
}

// fail translates the service error into the key and status code it belongs to
// (docs/primer-arranque.md, section 6).
func (c *SetupController) fail(w http.ResponseWriter, err error) {
	var memory *services.AIInsufficientMemoryError
	switch {
	case errors.As(err, &memory):
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error": memory.Error(), "requiredBytes": memory.RequiredBytes, "availableBytes": memory.AvailableBytes,
		})
	case errors.Is(err, services.ErrAlreadyInstalled):
		// **The installation is already sealed**: it is not configured twice.
		httpx.WriteError(w, http.StatusConflict, "setup.alreadyInstalled")
	case errors.Is(err, services.ErrPasoIncompleto):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "setup.step.incomplete")
	case errors.Is(err, services.ErrEmailIncompleto):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "setup.mail.incomplete")
	case errors.Is(err, services.ErrEmailDestinationInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "setup.mail.recipientInvalid")
	case errors.Is(err, services.ErrEmailLimit):
		httpx.WriteError(w, http.StatusTooManyRequests, "setup.mail.rateLimited")
	case errors.Is(err, services.ErrNameTooLong):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.name.tooLong")
	case errors.Is(err, services.ErrLanguageUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.language.unknown")
	case errors.Is(err, services.ErrPrimaryColorInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.primaryColor.invalid")
	case errors.Is(err, services.ErrLogoFormat):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.logo.format")
	case errors.Is(err, services.ErrLogoInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.logo.invalid")
	case errors.Is(err, services.ErrLogoTooBig):
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "settings.logo.tooBig")
	case errors.Is(err, services.ErrSiteIconTooSmall):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.siteIcon.tooSmall")
	case errors.Is(err, services.ErrMethodUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.method.unknown")
	case errors.Is(err, services.ErrMethodNotConfigured):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.method.notConfigured")
	case errors.Is(err, services.ErrDirectoryIncomplete):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.directory.incomplete")
	case errors.Is(err, services.ErrKeycloakIncomplete):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.keycloak.incomplete")
	// The wizard's two connection tests: the detail stays in the log and the screen receives
	// the same key that Settings uses, so both say the same.
	case errors.Is(err, services.ErrDirectoryUnreachable):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.directory.unreachable")
	case errors.Is(err, services.ErrKeycloakUnreachable):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.keycloak.unreachable")
	case errors.Is(err, services.ErrEmailInalcanzable):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "setup.mail.unreachable")
	case errors.Is(err, services.ErrTimeZoneUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.timeZone.unknown")
	case errors.Is(err, services.ErrPublicURLInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.publicUrl.invalid")
	case errors.Is(err, services.ErrAIModeUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.ai.modeUnknown")
	case errors.Is(err, services.ErrAIProviderUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.ai.providerUnknown")
	case errors.Is(err, services.ErrAIAuthUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.ai.authUnknown")
	case errors.Is(err, services.ErrAIModelRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.ai.modelRequired")
	case errors.Is(err, services.ErrAIPrivacyRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.ai.privacyRequired")
	case errors.Is(err, services.ErrAICredentialInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.ai.credentialInvalid")
	case errors.Is(err, services.ErrAIAccelerationUnknown), errors.Is(err, services.ErrAINVIDIAUnavailable):
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, services.ErrAIURLInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.ai.urlInvalid")
	case errors.Is(err, services.ErrAIUnreachable):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.ai.unreachable")
	case errors.Is(err, services.ErrAILicenseRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, services.ErrAIManagerUnavailable):
		httpx.WriteError(w, http.StatusServiceUnavailable, err.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, KeyInternal)
	}
}
