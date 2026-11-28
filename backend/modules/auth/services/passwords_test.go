package services

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// The password is stored hashed and checked without ever seeing it.
func TestHashPassword(t *testing.T) {
	hash, err := HashPassword("una-contraseña-larga")
	if err != nil {
		t.Fatalf("no se pudo cifrar: %v", err)
	}

	if strings.Contains(hash, "una-contraseña-larga") {
		t.Fatal("el hash no puede llevar la contraseña dentro")
	}
	if !strings.HasPrefix(hash, "$2a$12$") && !strings.HasPrefix(hash, "$2b$12$") {
		t.Fatalf("el hash no parece de bcrypt con coste 12: %q", hash[:7])
	}
	if !PasswordMatches(hash, "una-contraseña-larga") {
		t.Fatal("la contraseña correcta debería coincidir")
	}
	if PasswordMatches(hash, "una-contraseña-larg") {
		t.Fatal("una contraseña distinta no debería coincidir")
	}
}

// The same text hashed twice gives different hashes: otherwise, looking at the database would say
// who shares a password with whom.
func TestHashPasswordCarriesSalt(t *testing.T) {
	first, _ := HashPassword("una-contraseña-larga")
	segundo, _ := HashPassword("una-contraseña-larga")

	if first == segundo {
		t.Fatal("dos hashes de la misma contraseña no pueden ser iguales")
	}
}

// The only rule of the policy: **eight characters** (decision of the person in charge, 2026-09-25).
func TestPasswordTooShort(t *testing.T) {
	if _, err := HashPassword("1234567"); !errors.Is(err, ErrPasswordTooShort) {
		t.Fatalf("se esperaba ErrPasswordTooShort y llegó %v", err)
	}

	// Exactly eight are valid, and characters are counted rather than bytes: with accents, eight
	// letters take more than eight bytes and must still be valid.
	if _, err := HashPassword("12345678"); err != nil {
		t.Fatalf("ocho caracteres deberían valer: %v", err)
	}
	if _, err := HashPassword(strings.Repeat("á", 8)); err != nil {
		t.Fatalf("ocho caracteres acentuados deberían valer: %v", err)
	}
	if _, err := HashPassword(strings.Repeat("á", 7)); !errors.Is(err, ErrPasswordTooShort) {
		t.Fatal("siete caracteres acentuados no deberían valer")
	}
}

// An account without a password does not match anything, not even the empty string.
func TestPasswordMatchesWithoutHash(t *testing.T) {
	if PasswordMatches("", "") {
		t.Fatal("sin hash no puede coincidir nada")
	}
	if PasswordMatches("", "loquesea") {
		t.Fatal("sin hash no puede coincidir nada")
	}
}

// The token is 43 base64url characters, and two in a row are never the same.
func TestNewToken(t *testing.T) {
	uno, err := newToken()
	if err != nil {
		t.Fatalf("no se pudo generar: %v", err)
	}
	other, _ := newToken()

	if len(uno) != 43 {
		t.Fatalf("el token mide %d caracteres y debería medir 43", len(uno))
	}
	if uno == other {
		t.Fatal("dos tokens seguidos no pueden ser iguales")
	}
	if !TokenIsWellFormed(uno) {
		t.Fatal("el token que generamos debe pasar su propia comprobación de forma")
	}
}

func TestTokenIsWellFormed(t *testing.T) {
	cases := map[string]bool{
		"":                            false,
		"corto":                       false,
		strings.Repeat("a", 43):       true,
		strings.Repeat("a", 42):       false,
		strings.Repeat("a", 44):       false,
		strings.Repeat("!", 43):       false,
		strings.Repeat("a", 42) + " ": false,
	}

	for token, expected := range cases {
		if obtenido := TokenIsWellFormed(token); obtenido != expected {
			t.Fatalf("TokenIsWellFormed(%q) = %v y se esperaba %v", token, obtenido, expected)
		}
	}

	// Spaces around it are accepted: they come from copying and pasting a link.
	if !TokenIsWellFormed("  " + strings.Repeat("a", 43) + " ") {
		t.Fatal("un token copiado con espacios debería valer")
	}
}

// The hash is stable and does not look like the token.
func TestHashToken(t *testing.T) {
	token := strings.Repeat("a", 43)
	huella := hashToken(token)

	if huella == token {
		t.Fatal("la huella no puede ser el token")
	}
	if len(huella) != 64 {
		t.Fatalf("la huella mide %d caracteres y debería medir 64", len(huella))
	}
	if hashToken(token) != huella {
		t.Fatal("la misma entrada debe dar la misma huella")
	}
	if hashToken(strings.Repeat("b", 43)) == huella {
		t.Fatal("dos tokens distintos no pueden dar la misma huella")
	}
}

// The expiry text that goes in the email: in the global language and with the right duration.
func TestExpiryTextFor(t *testing.T) {
	cases := []struct {
		language string
		duration time.Duration
		expected string
	}{
		{"es", InvitationDuration, "24 horas"},
		{"es", RecoveryDuration, "1 hora"},
		{"en", InvitationDuration, "24 hours"},
		{"en", RecoveryDuration, "1 hour"},
		// A language we do not know: it falls back to Spanish, the default installation language.
		{"fr", InvitationDuration, "24 horas"},
		{"", RecoveryDuration, "1 hora"},
	}

	for _, caso := range cases {
		if obtenido := expiryTextFor(caso.language, caso.duration); obtenido != caso.expected {
			t.Fatalf("expiryTextFor(%q, %v) = %q y se esperaba %q", caso.language, caso.duration, obtenido, caso.expected)
		}
	}
}
