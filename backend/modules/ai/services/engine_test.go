package services

import (
	"strings"
	"testing"
)

// The real engine is a small model: it is asked for JSON and answers with the JSON, or with the JSON
// inside a code block, or with a sentence in front. These tests pin down what is accepted and what
// is not.

func TestFirstJSONObject(t *testing.T) {
	cases := []struct {
		name     string
		text     string
		expected string
		there_is bool
	}{
		{
			name:     "el JSON a secas",
			text:     `{"es": "Uno", "en": "One"}`,
			expected: `{"es": "Uno", "en": "One"}`,
			there_is: true,
		},
		{
			name:     "envuelto en un bloque de código",
			text:     "```json\n{\"es\": \"Uno\", \"en\": \"One\"}\n```",
			expected: `{"es": "Uno", "en": "One"}`,
			there_is: true,
		},
		{
			name:     "con una frase delante y otra detrás",
			text:     "Claro, aquí lo tienes: {\"es\": \"Uno\", \"en\": \"One\"} Espero que sirva.",
			expected: `{"es": "Uno", "en": "One"}`,
			there_is: true,
		},
		{
			name:     "con llaves dentro de una cadena",
			text:     `{"es": "Se ve {esto} raro", "en": "It looks {weird}"}`,
			expected: `{"es": "Se ve {esto} raro", "en": "It looks {weird}"}`,
			there_is: true,
		},
		{
			name:     "con una llave escapada dentro de una cadena",
			text:     `{"es": "Usa \" así", "en": "Use \" like this"}`,
			expected: `{"es": "Usa \" así", "en": "Use \" like this"}`,
			there_is: true,
		},
		{
			name:     "un objeto sin cerrar",
			text:     `{"es": "Uno", "en": "One"`,
			expected: "",
			there_is: false,
		},
		{
			name:     "sin ninguna llave",
			text:     "No sé qué decirte.",
			expected: "",
			there_is: false,
		},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			objeto, there_is := firstJSONObject(caso.text)

			if there_is != caso.there_is {
				t.Fatalf("hay=%v y se esperaba %v", there_is, caso.there_is)
			}
			if objeto != caso.expected {
				t.Errorf("el objeto es %q y se esperaba %q", objeto, caso.expected)
			}
		})
	}
}

func TestTwoLanguages(t *testing.T) {
	cases := []struct {
		name     string
		text     string
		there_is bool
	}{
		{
			name:     "las dos redacciones",
			text:     `{"es": "El usuario no puede entrar.", "en": "The user cannot sign in."}`,
			there_is: true,
		},
		{
			name:     "con espacios de más",
			text:     `{"es": "  El usuario no puede entrar.  ", "en": "  The user cannot sign in.  "}`,
			there_is: true,
		},
		{
			name:     "sólo el español: media respuesta no es una respuesta",
			text:     `{"es": "El usuario no puede entrar."}`,
			there_is: false,
		},
		{
			name:     "el inglés vacío",
			text:     `{"es": "El usuario no puede entrar.", "en": "   "}`,
			there_is: false,
		},
		{
			name:     "un JSON que no es el pedido",
			text:     `{"resumen": "El usuario no puede entrar."}`,
			there_is: false,
		},
		{
			name:     "texto que no es JSON",
			text:     "El usuario no puede entrar, seguramente sea la contraseña.",
			there_is: false,
		},
		{
			name:     "un JSON roto",
			text:     `{"es": "El usuario no puede entrar.", "en": }`,
			there_is: false,
		},
		{
			name:     "vacío",
			text:     "",
			there_is: false,
		},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			is, in, there_is := twoLanguages(caso.text)

			if there_is != caso.there_is {
				t.Fatalf("hay=%v y se esperaba %v (es=%q en=%q)", there_is, caso.there_is, is, in)
			}
			if there_is && (is == "" || in == "") {
				t.Errorf("cuando vale, las dos redacciones tienen que venir: es=%q en=%q", is, in)
			}
			if there_is && (is != strings.TrimSpace(is) || in != strings.TrimSpace(in)) {
				t.Errorf("las redacciones tienen que venir sin espacios de más: es=%q en=%q", is, in)
			}
		})
	}
}

func TestLimitOfPiecesNeverExceedsHalfWindow(t *testing.T) {
	cases := []struct {
		name     string
		settings Settings
		expected int
	}{
		{"la ventana manda cuando el tope de palabras es grande", Settings{Palabras: 1000, Context: 4096}, 2048},
		{"el tope de palabras manda cuando la ventana es grande", Settings{Palabras: 40, Context: 32768}, 320},
		{"con 60 palabras, 400 piezas de margen", Settings{Palabras: 60, Context: 4096}, 400},
		{"con pocas palabras queda el mínimo", Settings{Palabras: 1, Context: 4096}, 164},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			if pieces := limitOfPieces(caso.settings); pieces != caso.expected {
				t.Errorf("el tope es %d y se esperaba %d", pieces, caso.expected)
			}
		})
	}
}

func TestAddressOfJoinsPathWithoutExtraSlashes(t *testing.T) {
	cases := map[string]string{
		"http://catalina_support_ai:8080":     "http://catalina_support_ai:8080/health",
		"http://catalina_support_ai:8080/":    "http://catalina_support_ai:8080/health",
		" http://catalina_support_ai:8080// ": "http://catalina_support_ai:8080/health",
	}

	for base, expected := range cases {
		if address := addressOf(base, "/health"); address != expected {
			t.Errorf("la dirección de %q es %q y se esperaba %q", base, address, expected)
		}
	}
}
