package services

import "testing"

type languageOfAccountOfTest struct {
	language string
	err      error
}

func (i languageOfAccountOfTest) Language() (string, error) { return i.language, i.err }

func TestLanguageGlobalOfTheEmailsOfAccount(t *testing.T) {
	cases := []struct {
		name      string
		proveedor LanguageGlobal
		expected  string
	}{
		{"inglés configurado", languageOfAccountOfTest{language: "en"}, "en"},
		{"español configurado", languageOfAccountOfTest{language: "es"}, "es"},
		{"sin configuración", nil, "es"},
		{"valor desconocido", languageOfAccountOfTest{language: "fr"}, "es"},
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
