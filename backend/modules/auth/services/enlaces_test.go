package services

import (
	"errors"
	"testing"
)

// servicioConDireccion builds a service with the minimum configuration: only what is needed to check
// where the links come from.
func servicioWithAddress(ofEntorno string, ofTheInstallation string) *Service {
	servicio := NewService(nil, nil, nil, nil, Config{PublicAppURL: ofEntorno})
	if ofTheInstallation != "" {
		servicio.SetEnlaces(enlacesOfMentira{address: ofTheInstallation})
	}

	return servicio
}

type enlacesOfMentira struct{ address string }

func (e enlacesOfMentira) AddressPublic() string { return e.address }

// **The address from settings overrides the one from the environment** (docs/modules/settings.md,
// decision 14): it is the one changed from the screen, and the environment one is the fallback.
func TestSettingsAddressOverridesEnvironmentAddress(t *testing.T) {
	servicio := servicioWithAddress("https://del-entorno.example.org", "https://de-la-instalacion.example.org")

	enlace, err := servicio.link("abc123")
	if err != nil {
		t.Fatalf("no debería fallar: %v", err)
	}
	if expected := "https://de-la-instalacion.example.org/set-password#token=abc123"; enlace != expected {
		t.Fatalf("enlace = %q, se esperaba %q", enlace, expected)
	}
}

// And without settings the environment one is used: that is what keeps an installation that already
// had it set working the same way.
func TestWithoutSettingsUsesEnvironmentAddress(t *testing.T) {
	servicio := servicioWithAddress("https://del-entorno.example.org/", "")

	enlace, err := servicio.link("abc123")
	if err != nil {
		t.Fatalf("no debería fallar: %v", err)
	}
	if expected := "https://del-entorno.example.org/set-password#token=abc123"; enlace != expected {
		t.Fatalf("enlace = %q, se esperaba %q", enlace, expected)
	}
}

// **Without either of the two there is no link, and it is said**: an error with its key is better
// than an email with a broken link that nobody will be able to use (decision 14).
func TestWithoutPublicAddressThereIsNoLink(t *testing.T) {
	servicio := servicioWithAddress("", "")

	enlace, err := servicio.link("abc123")
	if !errors.Is(err, ErrWithoutAddressPublic) {
		t.Fatalf("err = %v, se esperaba ErrSinDireccionPublica", err)
	}
	if enlace != "" {
		t.Fatalf("no debería haber enlace, y hay %q", enlace)
	}
}

// The Keycloak callback also comes from settings, and without it it stays a relative path: the
// browser resolves it against the same site it came from, which is better than an invented host.
func TestKeycloakCallbackComesFromSettings(t *testing.T) {
	withAddress := servicioWithAddress("", "https://de-la-instalacion.example.org")
	if vuelta := withAddress.addressOfVuelta(); vuelta != "https://de-la-instalacion.example.org/login" {
		t.Fatalf("vuelta = %q", vuelta)
	}

	withoutAddress := servicioWithAddress("", "")
	if vuelta := withoutAddress.addressOfVuelta(); vuelta != "/login" {
		t.Fatalf("vuelta = %q, se esperaba la ruta relativa", vuelta)
	}
}
