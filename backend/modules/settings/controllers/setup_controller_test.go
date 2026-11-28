package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"catalina-support/backend/modules/settings/repositories"
	"catalina-support/backend/modules/settings/services"
	"catalina-support/backend/shared/config"
)

// repoOfTest is the repository double: it answers whatever it is told and does not touch the database.
type repoOfTest struct {
	installation repositories.InstallationSettings
}

func (r *repoOfTest) Installation() (repositories.InstallationSettings, error) {
	return r.installation, nil
}

func (r *repoOfTest) Tickets() (repositories.TicketSettings, error) {
	return repositories.TicketSettings{}, nil
}

func (r *repoOfTest) Directory() (repositories.DirectorySettings, error) {
	return repositories.DirectorySettings{}, nil
}

func (r *repoOfTest) Keycloak() (repositories.KeycloakSettings, error) {
	return repositories.KeycloakSettings{}, nil
}

func (r *repoOfTest) UpdateInstallation(map[string]any, *int64) error { return nil }
func (r *repoOfTest) UpdateDirectory(map[string]any, *int64) error    { return nil }
func (r *repoOfTest) UpdateKeycloak(map[string]any, *int64) error     { return nil }
func (r *repoOfTest) UpdateTickets(map[string]any, *int64) error      { return nil }

type proberOfTest struct {
	llamado bool
	err     error
}

func (p *proberOfTest) ProbeDirectory(config.Directory) error {
	p.llamado = true
	return p.err
}

func (p *proberOfTest) ProbeKeycloak(config.OIDC) error {
	p.llamado = true
	return p.err
}

type proberOfEmailOfTest struct {
	llamado bool
	email   services.EmailSaliente
	err     error
}

func (p *proberOfEmailOfTest) ProbarEmail(email services.EmailSaliente, _ string, _ string, _ string) error {
	p.llamado = true
	p.email = email
	return p.err
}

// sellada returns a repository with the seal set.
func sellada() *repoOfTest {
	when := time.Now()
	return &repoOfTest{installation: repositories.InstallationSettings{InstalledAt: &when}}
}

// peticionOfTest builds the request for a wizard endpoint.
func peticionOfTest(path, body string) *http.Request {
	return httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
}

// keyOfTheResponse reads the key from the error body.
func keyOfTheResponse(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()

	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("la respuesta no es JSON: %v", err)
	}

	return body["error"]
}

// With the installation sealed, both tests answer **409** with their key, like the rest of the
// wizard (docs/primer-arranque.md, sections 2 and 6).
func TestTheWizardTestsAreSealed(t *testing.T) {
	cases := []struct {
		name    string
		path    string
		body    string
		handler func(*SetupController, http.ResponseWriter, *http.Request)
	}{
		{
			"prueba de la entrada",
			"/api/setup/entry/test",
			`{"entryMethod":"local"}`,
			func(c *SetupController, w http.ResponseWriter, r *http.Request) { c.TestEntry(w, r) },
		},
		{
			"prueba del correo",
			"/api/setup/mail/test",
			`{"mail":{"host":"smtp.empresa.com","port":"587","fromEmail":"mesa@empresa.com"}}`,
			func(c *SetupController, w http.ResponseWriter, r *http.Request) { c.TestMail(w, r) },
		},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			servicio := services.NewService(sellada(), t.TempDir())
			controlador := NewSetupController(servicio)

			response := httptest.NewRecorder()
			caso.handler(controlador, response, peticionOfTest(caso.path, caso.body))

			if response.Code != http.StatusConflict {
				t.Fatalf("el código es %d y se esperaba 409", response.Code)
			}
			if key := keyOfTheResponse(t, response); key != "setup.alreadyInstalled" {
				t.Fatalf("la clave es %q y se esperaba setup.alreadyInstalled", key)
			}
		})
	}
}

// With bad data, each test answers the same key it would answer when saving.
func TestTheWizardTestsValidateLikeSave(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		expected string
		handler  func(*SetupController, http.ResponseWriter, *http.Request)
	}{
		{
			"método inventado",
			`{"entryMethod":"sso"}`,
			"settings.method.unknown",
			func(c *SetupController, w http.ResponseWriter, r *http.Request) { c.TestEntry(w, r) },
		},
		{
			"método sin configurar",
			`{"entryMethod":"ad"}`,
			"settings.method.notConfigured",
			func(c *SetupController, w http.ResponseWriter, r *http.Request) { c.TestEntry(w, r) },
		},
		{
			"directorio a medias",
			`{"entryMethod":"ad","directory":{"host":"ldap","port":"389"}}`,
			"settings.directory.incomplete",
			func(c *SetupController, w http.ResponseWriter, r *http.Request) { c.TestEntry(w, r) },
		},
		{
			"keycloak a medias",
			`{"entryMethod":"keycloak","keycloak":{"issuer":"https://sso.empresa.com/realms/x"}}`,
			"settings.keycloak.incomplete",
			func(c *SetupController, w http.ResponseWriter, r *http.Request) { c.TestEntry(w, r) },
		},
		{
			"correo a medias",
			`{"mail":{"host":"smtp.empresa.com","fromEmail":"mesa@empresa.com"}}`,
			"setup.mail.incomplete",
			func(c *SetupController, w http.ResponseWriter, r *http.Request) { c.TestMail(w, r) },
		},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			servicio := services.NewService(&repoOfTest{}, t.TempDir())
			controlador := NewSetupController(servicio)

			response := httptest.NewRecorder()
			caso.handler(controlador, response, peticionOfTest("/api/setup/x", caso.body))

			if response.Code != http.StatusUnprocessableEntity {
				t.Fatalf("el código es %d y se esperaba 422", response.Code)
			}
			if key := keyOfTheResponse(t, response); key != caso.expected {
				t.Fatalf("la clave es %q y se esperaba %q", key, caso.expected)
			}
		})
	}
}

func TestSaveInstallationRejectsColorInvalidWithItsKeyPublic(t *testing.T) {
	servicio := services.NewService(&repoOfTest{}, t.TempDir())
	controlador := NewSetupController(servicio)
	response := httptest.NewRecorder()

	controlador.SaveInstallation(response, peticionOfTest(
		"/api/setup/installation",
		`{"name":"Mesa","language":"es","primaryColor":"azul"}`,
	))

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("el código es %d y se esperaba 422", response.Code)
	}
	if key := keyOfTheResponse(t, response); key != "settings.primaryColor.invalid" {
		t.Fatalf("la clave es %q y se esperaba settings.primaryColor.invalid", key)
	}
}

// With valid data, the test calls **the module test** and answers the same as Settings.
func TestTheWizardTestsCallTheProbe(t *testing.T) {
	t.Run("the entry", func(t *testing.T) {
		prober := &proberOfTest{}
		servicio := services.NewService(&repoOfTest{}, t.TempDir())
		servicio.SetProber(prober)
		controlador := NewSetupController(servicio)

		response := httptest.NewRecorder()
		controlador.TestEntry(response, peticionOfTest("/api/setup/entry/test",
			`{"entryMethod":"ad","directory":{"host":"ldap","port":"389","searchBase":"ou=personas,dc=empresa,dc=local"}}`))

		if response.Code != http.StatusOK {
			t.Fatalf("el código es %d y se esperaba 200: %s", response.Code, response.Body.String())
		}
		if !prober.llamado {
			t.Fatal("no se llamó a la prueba del directorio")
		}

		var body map[string]string
		_ = json.Unmarshal(response.Body.Bytes(), &body)
		if body["status"] != "ok" {
			t.Fatalf("la respuesta es %q y se esperaba status ok", response.Body.String())
		}
	})

	t.Run("the mail", func(t *testing.T) {
		prober := &proberOfEmailOfTest{}
		servicio := services.NewService(&repoOfTest{}, t.TempDir())
		servicio.SetProberOfEmail(prober)
		controlador := NewSetupController(servicio)

		response := httptest.NewRecorder()
		controlador.TestMail(response, peticionOfTest("/api/setup/mail/test",
			`{"mail":{"host":"smtp.empresa.com","port":"587","user":"mesa","password":"secreta","fromEmail":"mesa@empresa.com","testRecipient":"destino@empresa.com"}}`))

		if response.Code != http.StatusOK {
			t.Fatalf("el código es %d y se esperaba 200: %s", response.Code, response.Body.String())
		}
		if !prober.llamado {
			t.Fatal("no se llamó a la prueba del correo")
		}
		if prober.email.Host != "smtp.empresa.com" || prober.email.Password != "secreta" {
			t.Fatalf("el correo que llegó a la prueba no es el esperado: %+v", prober.email)
		}
	})
}

// A test that does not answer leaves its key, not the technical detail.
func TestTheWizardTestsReportFailure(t *testing.T) {
	t.Run("the directory", func(t *testing.T) {
		servicio := services.NewService(&repoOfTest{}, t.TempDir())
		servicio.SetProber(&proberOfTest{err: errors.New("dial tcp: refused")})
		controlador := NewSetupController(servicio)

		response := httptest.NewRecorder()
		controlador.TestEntry(response, peticionOfTest("/api/setup/entry/test",
			`{"entryMethod":"ad","directory":{"host":"ldap","port":"389","searchBase":"ou=personas,dc=empresa,dc=local"}}`))

		if response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("el código es %d y se esperaba 422", response.Code)
		}
		if key := keyOfTheResponse(t, response); key != "settings.directory.unreachable" {
			t.Fatalf("la clave es %q y se esperaba settings.directory.unreachable", key)
		}
	})

	t.Run("the mail", func(t *testing.T) {
		servicio := services.NewService(&repoOfTest{}, t.TempDir())
		servicio.SetProberOfEmail(&proberOfEmailOfTest{err: errors.New("mail.smtp.connect: refused")})
		controlador := NewSetupController(servicio)

		response := httptest.NewRecorder()
		controlador.TestMail(response, peticionOfTest("/api/setup/mail/test",
			`{"mail":{"host":"smtp.empresa.com","port":"587","fromEmail":"mesa@empresa.com","testRecipient":"destino@empresa.com"}}`))

		if response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("el código es %d y se esperaba 422", response.Code)
		}
		if key := keyOfTheResponse(t, response); key != "setup.mail.unreachable" {
			t.Fatalf("la clave es %q y se esperaba setup.mail.unreachable", key)
		}
	})
}
