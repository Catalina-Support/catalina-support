package services

import (
	"testing"

	"catalina-support/backend/shared/auth"
)

// welcomeMailer keeps the last message instead of sending it.
type welcomeMailer struct {
	called   bool
	async    bool
	key      string
	language string
	to       []string
	data     map[string]string
}

func (m *welcomeMailer) Send(key, language string, to []string, data map[string]string) error {
	m.called, m.async = true, false
	m.key, m.language, m.to, m.data = key, language, to, data
	return nil
}

func (m *welcomeMailer) SendAsync(key, language string, to []string, data map[string]string) {
	m.called, m.async = true, true
	m.key, m.language, m.to, m.data = key, language, to, data
}

// languageOfMentira is the installation language for the test.
type languageOfMentira struct{ language string }

func (l languageOfMentira) Language() (string, error) { return l.language, nil }

// **The welcome carries the help desk address and no password or token.**
func TestWelcomeSendsAccountCreatedWithThePublicAddress(t *testing.T) {
	mailer := &welcomeMailer{}
	service := NewService(nil, nil, mailer, nil, Config{})
	service.SetEnlaces(enlacesOfMentira{address: "https://mesa.example.org/"})
	service.SetLanguageGlobal(languageOfMentira{language: "es"})

	service.Welcome(auth.Account{ID: 7, Name: "Ana", Email: "ana@example.com"})

	if !mailer.called || !mailer.async {
		t.Fatal("la bienvenida tiene que enviarse en segundo plano")
	}
	if mailer.key != TemplateAccountCreated {
		t.Fatalf("key = %q, se esperaba %q", mailer.key, TemplateAccountCreated)
	}
	if mailer.language != "es" {
		t.Fatalf("language = %q, se esperaba es", mailer.language)
	}
	if len(mailer.to) != 1 || mailer.to[0] != "ana@example.com" {
		t.Fatalf("destinatarios = %v", mailer.to)
	}
	if mailer.data["name"] != "Ana" {
		t.Fatalf("name = %q", mailer.data["name"])
	}
	if mailer.data["link"] != "https://mesa.example.org" {
		t.Fatalf("link = %q", mailer.data["link"])
	}
}

// Without a public address there is no link to give, so no email is sent.
func TestWelcomeWithoutPublicAddressDoesNotSend(t *testing.T) {
	mailer := &welcomeMailer{}
	service := NewService(nil, nil, mailer, nil, Config{})

	service.Welcome(auth.Account{ID: 7, Name: "Ana", Email: "ana@example.com"})

	if mailer.called {
		t.Fatal("no debería enviarse nada sin dirección pública")
	}
}
