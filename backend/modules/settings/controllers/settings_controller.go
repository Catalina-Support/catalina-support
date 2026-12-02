// Package controllers is the HTTP layer of the settings module. Permissions are set by the middleware on
// the route (docs/modules/settings.md, section 6).
package controllers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/juanky-estevez/go-logs"

	"catalina-support/backend/modules/settings/dtos"
	"catalina-support/backend/modules/settings/services"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/httpx"
)

// KeyInternal is what is returned when the failure is ours.
const KeyInternal = "error interno"

// SettingsController handles the configuration and the brand.
type SettingsController struct {
	service *services.Service
}

// NewSettingsController builds the controller.
func NewSettingsController(service *services.Service) *SettingsController {
	return &SettingsController{service: service}
}

// Show returns the whole configuration, for the administration screen.
func (c *SettingsController) Show(w http.ResponseWriter, r *http.Request) {
	config, err := c.service.Config()
	if err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.NewSettingsResponse(config))
}

func (c *SettingsController) AIModels(w http.ResponseWriter, r *http.Request) {
	catalog, err := c.service.AIModels()
	if err != nil {
		c.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, catalog)
}
func (c *SettingsController) DownloadAIModel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AcceptLicense bool `json:"acceptLicense"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		httpx.WriteError(w, 400, KeyInternal)
		return
	}
	actor := auth.MustFromContext(r.Context())
	if err := c.service.DownloadAIModel(r.PathValue("id"), in.AcceptLicense, &actor, false); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}
func (c *SettingsController) ActivateAIModel(w http.ResponseWriter, r *http.Request) {
	if err := c.service.ActivateAIModel(r.PathValue("id")); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (c *SettingsController) DeactivateAIModel(w http.ResponseWriter, r *http.Request) {
	if err := c.service.DeactivateAIModel(r.PathValue("id")); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (c *SettingsController) DeleteAIModel(w http.ResponseWriter, r *http.Request) {
	if err := c.service.DeleteAIModel(r.PathValue("id")); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (c *SettingsController) CancelAIModelDownload(w http.ResponseWriter, r *http.Request) {
	if err := c.service.CancelAIModelDownload(r.PathValue("id")); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (c *SettingsController) DeleteAIModelPartial(w http.ResponseWriter, r *http.Request) {
	if err := c.service.DeleteAIModelPartial(r.PathValue("id")); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (c *SettingsController) TestActiveAIModel(w http.ResponseWriter, r *http.Request) {
	out, err := c.service.TestActiveAIModel()
	if err != nil {
		c.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Update saves the configuration.
func (c *SettingsController) Update(w http.ResponseWriter, r *http.Request) {
	var input dtos.UpdateSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	config, err := c.service.Update(services.UpdateInput{
		Name:                       input.Name,
		EntryMethod:                input.EntryMethod,
		Directory:                  dtos.NewDirectoryInput(input.Directory),
		Keycloak:                   dtos.NewKeycloakInput(input.Keycloak),
		Language:                   input.Language,
		PrimaryColor:               input.PrimaryColor,
		NumberPrefix:               input.NumberPrefix,
		MainAssignment:             input.MainAssignment,
		MainNotification:           input.MainNotification,
		InternalAssignment:         input.InternalAssignment,
		InternalNotification:       input.InternalNotification,
		ReportOverdueCriticalHours: input.ReportOverdueCriticalHours,
		ReportOverdueHighHours:     input.ReportOverdueHighHours,
		ReportOverdueMediumHours:   input.ReportOverdueMediumHours,
		ReportOverdueLowHours:      input.ReportOverdueLowHours,
		SLANotice1CriticalHours:    input.SLANotice1CriticalHours,
		SLANotice1HighHours:        input.SLANotice1HighHours,
		SLANotice1MediumHours:      input.SLANotice1MediumHours,
		SLANotice1LowHours:         input.SLANotice1LowHours,
		SLANotice2CriticalHours:    input.SLANotice2CriticalHours,
		SLANotice2HighHours:        input.SLANotice2HighHours,
		SLANotice2MediumHours:      input.SLANotice2MediumHours,
		SLANotice2LowHours:         input.SLANotice2LowHours,
		TimeZone:                   input.TimeZone,
		PublicAppURL:               input.PublicAppURL,
		AIURL:                      input.AIURL,
		AIModel:                    input.AIModel,
	}, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.NewSettingsResponse(config))
}

// Manifest serves the installable PWA manifest. It is public because the browser
// requests it before authentication.
func (c *SettingsController) Manifest(w http.ResponseWriter, r *http.Request) {
	manifest, err := c.service.Manifest()
	if err != nil {
		c.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_ = json.NewEncoder(w).Encode(manifest)
}

// Brand is what the application needs **before anyone has signed in**: the institutional color
// and whether there is a custom logo. It is public on purpose: the login screen is painted before signing in.
func (c *SettingsController) Brand(w http.ResponseWriter, r *http.Request) {
	public, err := c.service.PublicBrand()
	if err != nil {
		c.fail(w, r, err)
		return
	}

	// With a color, it is a **preview**: the colors resolved for that color are returned and nothing
	// is saved. It is what allows seeing how it looks before changing the house color.
	if color := r.URL.Query().Get("color"); color != "" {
		public.Colors = c.service.ResolveColors(color)
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.NewBrandResponse(public))
}

// UploadLogo receives the logo file and saves it in the requested slot.
func (c *SettingsController) UploadLogo(w http.ResponseWriter, r *http.Request) {
	variant := r.URL.Query().Get("variant")

	// The body is cut off before reading it whole: a file over the limit is rejected without
	// spending memory on it.
	r.Body = http.MaxBytesReader(w, r.Body, services.MaxLogoBytes+1024)

	file, _, err := r.FormFile("logo")
	if err != nil {
		// If the body exceeded the limit, `FormFile` fails with that reason: it is distinguished so it can
		// say the file is too big and not that it is malformed.
		var too *http.MaxBytesError
		if errors.As(err, &too) {
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, "settings.logo.tooBig")
			return
		}
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.logo.invalid")
		return
	}
	defer file.Close()

	info, err := c.service.SaveLogo(variant, file, auth.MustFromContext(r.Context()))
	if err != nil {
		c.fail(w, r, err)
		return
	}

	config, err := c.service.Config()
	if err != nil {
		c.fail(w, r, err)
		return
	}

	logs.LogSuccess("logo de la instalación subido (" + variant + ", " + info.FileName + ")")
	httpx.WriteJSON(w, http.StatusOK, dtos.NewSettingsResponse(config))
}

// DeleteLogo removes the custom logo from a slot and returns it to the factory one.
func (c *SettingsController) DeleteLogo(w http.ResponseWriter, r *http.Request) {
	variant := r.URL.Query().Get("variant")

	if err := c.service.RemoveLogo(variant, auth.MustFromContext(r.Context())); err != nil {
		c.fail(w, r, err)
		return
	}

	config, err := c.service.Config()
	if err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dtos.NewSettingsResponse(config))
}

// UploadSiteIcon saves the custom tab icon.
func (c *SettingsController) UploadSiteIcon(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, services.MaxLogoBytes+1024)
	file, _, err := r.FormFile("icon")
	if err != nil {
		var too *http.MaxBytesError
		if errors.As(err, &too) {
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, "settings.logo.tooBig")
			return
		}
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.logo.invalid")
		return
	}
	defer file.Close()
	if _, err = c.service.SaveSiteIcon(file, auth.MustFromContext(r.Context())); err != nil {
		c.fail(w, r, err)
		return
	}
	config, err := c.service.Config()
	if err != nil {
		c.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.NewSettingsResponse(config))
}

func (c *SettingsController) DeleteSiteIcon(w http.ResponseWriter, r *http.Request) {
	if err := c.service.RemoveSiteIcon(auth.MustFromContext(r.Context())); err != nil {
		c.fail(w, r, err)
		return
	}
	config, err := c.service.Config()
	if err != nil {
		c.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.NewSettingsResponse(config))
}

func (c *SettingsController) SiteIconFile(w http.ResponseWriter, r *http.Request) {
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	if size > 0 {
		data, contentType, err := c.service.SiteIconPNG(size)
		if err != nil {
			c.fail(w, r, err)
			return
		}
		if contentType == "image/svg+xml" {
			w.Header().Set("Content-Security-Policy", "sandbox")
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		_, _ = w.Write(data)
		return
	}

	icon, err := c.service.SiteIconFor()
	if err != nil {
		c.fail(w, r, err)
		return
	}
	if icon.ContentType == "image/svg+xml" {
		w.Header().Set("Content-Security-Policy", "sandbox")
	}
	w.Header().Set("Content-Type", icon.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Query().Get("v") == icon.Version {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	file, err := os.Open(icon.Path)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "settings.logo.notFound")
		return
	}
	defer file.Close()
	_, _ = io.Copy(w, file)
}

// LogoFile serves the logo file for that theme.
//
// **It is public**: the login screen shows it before anyone has signed in. It only returns the
// institution's brand, and nothing else.
func (c *SettingsController) LogoFile(w http.ResponseWriter, r *http.Request) {
	logo, err := c.service.LogoFor(r.URL.Query().Get("theme"))
	if err != nil {
		if errors.Is(err, services.ErrLogoNotFound) {
			// There is no custom logo: it is normal in a new installation. The frontend shows the
			// factory one, which comes with the application.
			httpx.WriteError(w, http.StatusNotFound, "settings.logo.notFound")
			return
		}
		c.fail(w, r, err)
		return
	}

	// The SVG is served **isolated**: if someone opens its address directly, it cannot execute anything.
	// Inside the application it is used as an image, where an SVG cannot do anything anyway.
	if logo.ContentType == "image/svg+xml" {
		w.Header().Set("Content-Security-Policy", "sandbox")
	}

	w.Header().Set("Content-Type", logo.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")

	// The version stamp: if the address carries it and it matches, the browser can cache it
	// forever; if it does not, it is told to ask, so as not to show an old logo.
	if r.URL.Query().Get("v") == logo.Version {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}

	file, err := os.Open(logo.Path)
	if err != nil {
		// It was in the database but no longer on disk: for whoever asks, there is no logo.
		logs.LogWarning("el logo de la instalación no está en el disco: " + err.Error())
		httpx.WriteError(w, http.StatusNotFound, "settings.logo.notFound")
		return
	}
	defer file.Close()

	_, _ = io.Copy(w, file)
}

// TestDirectory tests a directory configuration **without saving it**.
//
// It is what the "Test connection" button does: it connects and validates the service account. **It does not validate
// anyone's password** —that is only known when someone signs in— and it does not touch the database.
func (c *SettingsController) TestDirectory(w http.ResponseWriter, r *http.Request) {
	var input dtos.DirectoryDto
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	if err := c.service.TestDirectory(dtos.NewDirectoryInput(input)); err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// TestKeycloak tests a Keycloak configuration without saving it: it reads its realm document.
func (c *SettingsController) TestKeycloak(w http.ResponseWriter, r *http.Request) {
	var input dtos.KeycloakDto
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	if err := c.service.TestKeycloak(dtos.NewKeycloakInput(input)); err != nil {
		c.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// TestMail sends a real message with the written values, without saving any of them.
func (c *SettingsController) TestMail(w http.ResponseWriter, r *http.Request) {
	var input dtos.MailDto
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	recipient, err := c.service.ProbarEmailOfSettings(dtos.NewMailInput(input), ipOf(r))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "recipient": recipient})
}

// TestAI tests the AI engine **without saving it**: it asks its health check.
//
// It tests **the address that arrives in the body** —what is on the screen—, and never the saved one: if
// it arrives empty it is reported that there is nothing to test (docs/modules/ai.md).
func (c *SettingsController) TestAI(w http.ResponseWriter, r *http.Request) {
	var input dtos.AITestRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}

	if err := c.service.TestAI(input.URL); err != nil {
		c.fail(w, r, err)
		return
	}

	// **The same shape as the directory and Keycloak tests**: all three answer the same,
	// so the screen does not have to know which one it is testing.
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// AIConfiguration returns the active integration without revealing its credential.
func (c *SettingsController) AIConfiguration(w http.ResponseWriter, r *http.Request) {
	view, err := c.service.AIConfiguration()
	if err != nil {
		c.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.NewAIConfigurationResponse(view))
}

// ActivateAI tests with a real generation and only then replaces the active configuration.
func (c *SettingsController) ActivateAI(w http.ResponseWriter, r *http.Request) {
	var input dtos.AIConfigurationRequest
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		httpx.WriteError(w, http.StatusBadRequest, KeyInternal)
		return
	}
	actor := auth.MustFromContext(r.Context())
	view, err := c.service.TestAndActivateAI(dtos.NewAIConfigurationInput(input), &actor, false)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dtos.NewAIConfigurationResponse(view))
}

// fail translates the service error into the key and status code it belongs to
// (docs/modules/settings.md, section 7).
func (c *SettingsController) fail(w http.ResponseWriter, r *http.Request, err error) {
	var memory *services.AIInsufficientMemoryError
	switch {
	case errors.As(err, &memory):
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error": memory.Error(), "requiredBytes": memory.RequiredBytes, "availableBytes": memory.AvailableBytes,
		})
	case errors.Is(err, services.ErrNameTooLong):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.name.tooLong")
	case errors.Is(err, services.ErrMethodUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.method.unknown")
	case errors.Is(err, services.ErrMethodNotConfigured):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.method.notConfigured")
	case errors.Is(err, services.ErrDirectoryIncomplete):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.directory.incomplete")
	case errors.Is(err, services.ErrKeycloakIncomplete):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.keycloak.incomplete")
	case errors.Is(err, services.ErrDirectoryUnreachable):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.directory.unreachable")
	case errors.Is(err, services.ErrKeycloakUnreachable):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.keycloak.unreachable")
	case errors.Is(err, services.ErrEmailIncompleto):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "setup.mail.incomplete")
	case errors.Is(err, services.ErrEmailDestinationInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "setup.mail.recipientInvalid")
	case errors.Is(err, services.ErrEmailInalcanzable):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "setup.mail.unreachable")
	case errors.Is(err, services.ErrAIURLInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.aiUrl.invalid")
	case errors.Is(err, services.ErrAIUnreachable):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.ai.unreachable")
	case errors.Is(err, services.ErrAIModeUnknown), errors.Is(err, services.ErrAIProviderUnknown), errors.Is(err, services.ErrAIAuthUnknown), errors.Is(err, services.ErrAIModelRequired), errors.Is(err, services.ErrAIPrivacyRequired), errors.Is(err, services.ErrAICredentialInvalid), errors.Is(err, services.ErrAIAccelerationUnknown), errors.Is(err, services.ErrAINVIDIAUnavailable):
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, services.ErrAILicenseRequired):
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, services.ErrAIManagerUnavailable):
		httpx.WriteError(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, services.ErrLanguageUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.language.unknown")
	case errors.Is(err, services.ErrLanguageReviewRequired):
		httpx.WriteError(w, http.StatusConflict, "settings.language.reviewRequired")
	case errors.Is(err, services.ErrLanguageLocked):
		httpx.WriteError(w, http.StatusConflict, "settings.language.locked")
	case errors.Is(err, services.ErrPrimaryColorInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.primaryColor.invalid")
	case errors.Is(err, services.ErrTimeZoneUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.timeZone.unknown")
	case errors.Is(err, services.ErrPublicURLInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.publicUrl.invalid")
	case errors.Is(err, services.ErrNumberPrefixInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.numberPrefix.invalid")
	case errors.Is(err, services.ErrAssignmentUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.assignment.unknown")
	case errors.Is(err, services.ErrNotificationUnknown):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.notification.unknown")
	case errors.Is(err, services.ErrNotificationWithoutAssigment):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.notification.withoutAssignment")
	case errors.Is(err, services.ErrLogoFormat):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.logo.format")
	case errors.Is(err, services.ErrLogoInvalid):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.logo.invalid")
	case errors.Is(err, services.ErrLogoTooBig):
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "settings.logo.tooBig")
	case errors.Is(err, services.ErrSiteIconTooSmall):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "settings.siteIcon.tooSmall")
	case errors.Is(err, services.ErrLogoVariantUnknown):
		httpx.WriteError(w, http.StatusNotFound, "settings.logo.variantUnknown")
	case errors.Is(err, services.ErrLogoNotFound):
		httpx.WriteError(w, http.StatusNotFound, "settings.logo.notFound")
	default:
		logs.LogError("error inesperado en settings: " + err.Error())
		httpx.WriteError(w, http.StatusInternalServerError, KeyInternal)
	}
}
