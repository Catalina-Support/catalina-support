package dtos

import (
	"encoding/json"
	"testing"

	"catalina-support/backend/modules/settings/services"
	"catalina-support/backend/shared/version"
)

// The public brand carries **the system version**, and it reaches the JSON with that name
// (docs/modules/settings.md, section 5.9).
//
// It is tested here, in the translation, because this is where it can break silently: the data leaves the
// service and gets lost on the way if no one copies it to the DTO. What the installation has in its database
// does not matter for this, and that is why a repository is not needed.
func TestTheBrandPublicCarriesTheVersion(t *testing.T) {
	response := NewBrandResponse(services.Public{
		Name:        "Mesa de ayuda de Acme",
		Version:     version.Version,
		License:     version.License,
		SourceURL:   version.SourceURL,
		Development: version.Development,
	})

	if response.Version != version.Version {
		t.Fatalf("la marca debería llevar la versión %q y llevó %q", version.Version, response.Version)
	}

	// And in the JSON it goes as `version`, which is what the frontend reads.
	data, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("no se pudo serializar la marca: %v", err)
	}

	var suelto map[string]any
	if err := json.Unmarshal(data, &suelto); err != nil {
		t.Fatalf("no se pudo leer lo serializado: %v", err)
	}
	if suelto["version"] != version.Version {
		t.Fatalf("el JSON debería llevar `version` y llevó %v", suelto["version"])
	}
	if suelto["license"] != "AGPL-3.0-only" || suelto["sourceUrl"] != version.SourceURL {
		t.Fatalf("la marca debería identificar licencia y fuente, y llevó %v", suelto)
	}
	if suelto["development"] != true {
		t.Fatalf("el árbol abierto debería identificarse como desarrollo, y llevó %v", suelto["development"])
	}
}

// And without a version —a brand that does not carry it— the field is empty and nothing is invented: the screen
// then shows no number.
func TestTheBrandPublicWithoutVersionInventsNothing(t *testing.T) {
	response := NewBrandResponse(services.Public{Name: "Catalina Support"})

	if response.Version != "" {
		t.Fatalf("sin versión el campo debería ir vacío y llevó %q", response.Version)
	}
}
