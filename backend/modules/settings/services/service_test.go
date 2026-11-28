package services

import (
	"errors"
	"strings"
	"testing"

	"catalina-support/backend/shared/auth"
)

// The institutional color: one is chosen, but the application needs two (the light theme one and the
// dark one) and the text on top. This checks that it is **always** readable, whatever the
// administrator chooses.
func TestColorsFromAreAlwaysReadable(t *testing.T) {
	// Deliberately difficult colors: one almost white, one almost black, one garish and one muted.
	colores := []string{
		"#1d4ed8", "#ffffff", "#000000", "#ffff00", "#7f7f7f",
		"#ff0000", "#00ff00", "#0a0a0a", "#f5f5f5", "#8a2be2",
	}

	for _, elegido := range colores {
		colors := colorsFrom(elegido)

		if razon := contraste(colors.Light, "#ffffff"); razon < 4.5 {
			t.Fatalf("con %s, el color del tema claro se lee a %.2f sobre blanco", elegido, razon)
		}
		if razon := contraste(colors.Dark, "#14181d"); razon < 4.5 {
			t.Fatalf("con %s, el color del tema oscuro se lee a %.2f sobre el fondo oscuro", elegido, razon)
		}
		// And the button text, on top of its color.
		if razon := contraste(colors.OnLight, colors.Light); razon < 4.5 {
			t.Fatalf("con %s, el texto del botón claro se lee a %.2f", elegido, razon)
		}
		if razon := contraste(colors.OnDark, colors.Dark); razon < 4.5 {
			t.Fatalf("con %s, el texto del botón oscuro se lee a %.2f", elegido, razon)
		}
	}
}

// The factory color is not touched: it is the one the application ships with and it already reads.
func TestColorsFromLeavesTheFactoryColorUntouched(t *testing.T) {
	colors := colorsFrom(colorInstitucionalOfFabrica)

	if !colors.IsDefault {
		t.Fatal("el color de fábrica debería reconocerse como tal")
	}
	if colors.Light != colorInstitucionalOfFabrica {
		t.Fatalf("el color claro es %q y debería ser el elegido tal cual", colors.Light)
	}
}

// A color that is not hexadecimal is worth the same as the factory one: the brand cannot break the
// application startup.
func TestColorsFromWithGarbage(t *testing.T) {
	for _, basura := range []string{"", "azul", "#12345", "#gggggg", "rgb(1,2,3)"} {
		colors := colorsFrom(basura)
		if colors.Light == "" || colors.Dark == "" {
			t.Fatalf("con %q debería caer al color de fábrica", basura)
		}
	}
}

// The text on top is the one with the most contrast, not always white.
func TestTextOnTop(t *testing.T) {
	if textEncima("#ffffff") != "#0d0f12" {
		t.Fatal("sobre blanco el texto tiene que ser oscuro")
	}
	if textEncima("#000000") != "#ffffff" {
		t.Fatal("sobre negro el texto tiene que ser claro")
	}
	if textEncima("#ffff00") != "#0d0f12" {
		t.Fatal("sobre amarillo el texto tiene que ser oscuro")
	}
}

// The combination that makes no sense: notifying the assignee without assigning.
func TestOnlyNotifiesAssignee(t *testing.T) {
	if !onlyAvisaToAssignee("none", "assignee") {
		t.Fatal("avisar al asignado sin repartir debería rechazarse")
	}
	if onlyAvisaToAssignee("round_robin", "assignee") {
		t.Fatal("repartir y avisar al asignado es lo normal")
	}
	if onlyAvisaToAssignee("none", "nobody") {
		t.Fatal("no repartir y no avisar es válido")
	}
}

// Validations stop before touching the database: the repository is nil on purpose, so if
// any let the value through, the test would fail.
func TestUpdateValidatesBeforeTheDatabase(t *testing.T) {
	servicio := NewService(nil, t.TempDir())
	administrator := auth.Identity{ID: 1, Role: auth.RoleAdministrator}

	valid := UpdateInput{
		Name:                 NameOfFabrica,
		EntryMethod:          auth.MethodLocal,
		Language:             "es",
		PrimaryColor:         "#1d4ed8",
		NumberPrefix:         "CS",
		MainAssignment:       "round_robin",
		MainNotification:     "assignee",
		InternalAssignment:   "none",
		InternalNotification: "nobody",
	}

	cases := []struct {
		name   string
		cambia func(*UpdateInput)
		key    error
	}{
		{"idioma inventado", func(i *UpdateInput) { i.Language = "fr" }, ErrLanguageUnknown},
		{
			// The limit counts characters, not bytes: "á" is one.
			"nombre de sesenta y uno",
			func(i *UpdateInput) { i.Name = strings.Repeat("a", MaxNameLength+1) },
			ErrNameTooLong,
		},
		{
			"nombre de sesenta y uno con acentos",
			func(i *UpdateInput) { i.Name = strings.Repeat("á", MaxNameLength+1) },
			ErrNameTooLong,
		},
		{"color que no es un color", func(i *UpdateInput) { i.PrimaryColor = "azul" }, ErrPrimaryColorInvalid},
		{"prefijo en minúsculas", func(i *UpdateInput) { i.NumberPrefix = "cs" }, ErrNumberPrefixInvalid},
		{"prefijo de una letra", func(i *UpdateInput) { i.NumberPrefix = "C" }, ErrNumberPrefixInvalid},
		{"prefijo de nueve", func(i *UpdateInput) { i.NumberPrefix = "ABCDEFGHI" }, ErrNumberPrefixInvalid},
		{"asignación inventada", func(i *UpdateInput) { i.MainAssignment = "a_mano" }, ErrAssignmentUnknown},
		{"aviso inventado", func(i *UpdateInput) { i.MainNotification = "por_correo" }, ErrNotificationUnknown},
		{
			"avisar al asignado sin repartir",
			func(i *UpdateInput) { i.MainAssignment = "none"; i.MainNotification = "assignee" },
			ErrNotificationWithoutAssigment,
		},
		{
			"lo mismo en los internos",
			func(i *UpdateInput) { i.InternalAssignment = "none"; i.InternalNotification = "assignee" },
			ErrNotificationWithoutAssigment,
		},
		{"método inventado", func(i *UpdateInput) { i.EntryMethod = "saml" }, ErrMethodUnknown},
		{"método vacío", func(i *UpdateInput) { i.EntryMethod = "" }, ErrMethodUnknown},
		{
			// **A method is not chosen halfway**: with `ad` but no directory, the installation would be left without
			// a door for everyone except the factory account.
			"AD sin directorio configurado",
			func(i *UpdateInput) { i.EntryMethod = auth.MethodAD },
			ErrMethodNotConfigured,
		},
		{
			"Keycloak sin reino configurado",
			func(i *UpdateInput) { i.EntryMethod = auth.MethodKeycloak },
			ErrMethodNotConfigured,
		},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			input := valid
			caso.cambia(&input)

			_, err := servicio.Update(input, administrator)
			if !errors.Is(err, caso.key) {
				t.Fatalf("se esperaba %v y llegó %v", caso.key, err)
			}
		})
	}
}

// And with valid data, the stop is no longer validation: the database is reached. With the repository at nil
// that is a panic, so it is wrapped to check that it got past validation.
func TestUpdateWithValidDataReachesTheDatabase(t *testing.T) {
	servicio := NewService(nil, t.TempDir())

	defer func() {
		if recovered := recover(); recovered == nil {
			t.Fatal("con datos válidos debería intentar guardar, y el repositorio es nil")
		}
	}()

	_, _ = servicio.Update(UpdateInput{
		// Exactly sixty: the limit is where it says, not one less.
		Name:                 strings.Repeat("á", MaxNameLength),
		EntryMethod:          auth.MethodLocal,
		Language:             "es",
		PrimaryColor:         "#1d4ed8",
		NumberPrefix:         "ACME",
		MainAssignment:       "none",
		MainNotification:     "whole_team",
		InternalAssignment:   "none",
		InternalNotification: "nobody",
		// **The time zone and the address are required in validation** (decisions 14 and 15):
		// without them the database is not reached, which is what this test checks.
		TimeZone:     "America/Guayaquil",
		PublicAppURL: "https://soporte.example.org",
	}, auth.Identity{ID: 1})
}
