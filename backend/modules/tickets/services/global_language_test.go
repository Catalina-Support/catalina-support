package services

import "testing"

type languageGlobalOfTest struct {
	language string
	err      error
}

func (i languageGlobalOfTest) Language() (string, error) { return i.language, i.err }

func TestGlobalLanguageOfTheNotices(t *testing.T) {
	cases := []struct {
		name      string
		proveedor GlobalLanguage
		expected  string
	}{
		{"inglés configurado", languageGlobalOfTest{language: "en"}, "en"},
		{"español configurado", languageGlobalOfTest{language: "es"}, "es"},
		{"sin configuración", nil, "es"},
		{"valor desconocido", languageGlobalOfTest{language: "fr"}, "es"},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			servicio := &Service{language: caso.proveedor}
			if obtenido := servicio.languageGlobal(); obtenido != caso.expected {
				t.Fatalf("idiomaGlobal() = %q; se esperaba %q", obtenido, caso.expected)
			}
		})
	}
}
