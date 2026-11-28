package services

import (
	"errors"
	"testing"
	"time"

	"catalina-support/backend/modules/settings/repositories"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/config"
)

// repoOfTest is the repository double: it returns whatever it is told and touches no database.
type repoOfTest struct {
	installation              repositories.InstallationSettings
	directorio                repositories.DirectorySettings
	keycloak                  repositories.KeycloakSettings
	ia                        repositories.AISettings
	actualizacionInstallation map[string]any
}

func (r *repoOfTest) Installation() (repositories.InstallationSettings, error) {
	return r.installation, nil
}

func (r *repoOfTest) Tickets() (repositories.TicketSettings, error) {
	return repositories.TicketSettings{}, nil
}

func (r *repoOfTest) Directory() (repositories.DirectorySettings, error) {
	return r.directorio, nil
}

func (r *repoOfTest) Keycloak() (repositories.KeycloakSettings, error) {
	return r.keycloak, nil
}

func (r *repoOfTest) AI() (repositories.AISettings, error) { return r.ia, nil }

func (r *repoOfTest) UpdateInstallation(cambios map[string]any, _ *int64) error {
	r.actualizacionInstallation = cambios
	if color, ok := cambios["primary_color"].(string); ok {
		r.installation.PrimaryColor = color
	}
	return nil
}
func (r *repoOfTest) UpdateDirectory(map[string]any, *int64) error { return nil }
func (r *repoOfTest) UpdateKeycloak(map[string]any, *int64) error  { return nil }
func (r *repoOfTest) UpdateTickets(map[string]any, *int64) error   { return nil }
func (r *repoOfTest) UpdateAI(map[string]any, *int64) error        { return nil }

func TestFinishInstallationRequiresTheFiveStepsWithoutRetestingAI(t *testing.T) {
	probada := time.Now()
	completa := func() *repoOfTest {
		return &repoOfTest{
			installation: repositories.InstallationSettings{
				InstallationName: "Catalina Support", Language: "es", EntryMethod: auth.MethodLocal,
				TimeZone: "America/Guayaquil", PublicAppURL: "https://soporte.example.com",
				SMTPHost: "smtp.example.com", SMTPPort: "587", SMTPFromEmail: "soporte@example.com",
			},
			ia: repositories.AISettings{Mode: "remote", TestedAt: &probada},
		}
	}

	t.Run("a saved activation allows sealing without testing again", func(t *testing.T) {
		repo := completa()
		servicio := NewService(repo, t.TempDir())
		if _, err := servicio.FinishInstallation(); err != nil {
			t.Fatalf("una instalación completa no debería volver a probar la IA: %v", err)
		}
	})

	t.Run("without mail it is not sealed", func(t *testing.T) {
		repo := completa()
		repo.installation.SMTPHost = ""
		servicio := NewService(repo, t.TempDir())
		if _, err := servicio.FinishInstallation(); !errors.Is(err, ErrEmailIncompleto) {
			t.Fatalf("sin correo se esperaba %v y llegó %v", ErrEmailIncompleto, err)
		}
	})

	t.Run("without a location it is not sealed", func(t *testing.T) {
		repo := completa()
		repo.installation.PublicAppURL = ""
		servicio := NewService(repo, t.TempDir())
		if _, err := servicio.FinishInstallation(); !errors.Is(err, ErrPasoIncompleto) {
			t.Fatalf("sin dirección se esperaba %v y llegó %v", ErrPasoIncompleto, err)
		}
	})

	t.Run("without AI activation it is not sealed", func(t *testing.T) {
		repo := completa()
		repo.ia.TestedAt = nil
		servicio := NewService(repo, t.TempDir())
		if _, err := servicio.FinishInstallation(); !errors.Is(err, ErrPasoIncompleto) {
			t.Fatalf("sin IA probada se esperaba %v y llegó %v", ErrPasoIncompleto, err)
		}
	})
}

// proberOfTest records whether it was called and with what, and **does not go out to the network**.
type proberOfTest struct {
	directorioLlamado bool
	keycloakLlamado   bool
	directorio        config.Directory
	keycloak          config.OIDC
	err               error
}

func (p *proberOfTest) ProbeDirectory(directorio config.Directory) error {
	p.directorioLlamado = true
	p.directorio = directorio
	return p.err
}

func (p *proberOfTest) ProbeKeycloak(keycloak config.OIDC) error {
	p.keycloakLlamado = true
	p.keycloak = keycloak
	return p.err
}

// proberOfEmailOfTest collects the mail it is tested with, without talking to anyone.
type proberOfEmailOfTest struct {
	llamado   bool
	email     EmailSaliente
	recipient string
	err       error
}

func (p *proberOfEmailOfTest) ProbarEmail(email EmailSaliente, recipient, _, _ string) error {
	p.llamado = true
	p.email = email
	p.recipient = recipient
	return p.err
}

// servicioOfTest builds the service with the doubles and the unsealed installation.
func servicioOfTest(t *testing.T) (*Service, *repoOfTest) {
	t.Helper()

	repo := &repoOfTest{}
	return NewService(repo, t.TempDir()), repo
}

func sellada() *repoOfTest {
	when := time.Now()
	return &repoOfTest{installation: repositories.InstallationSettings{InstalledAt: &when}}
}

func TestSaveInstallationStepStoresThePrimaryColor(t *testing.T) {
	servicio, repo := servicioOfTest(t)

	_, err := servicio.SavePasoOfInstallation(1, PasoOfInstallation{
		Name: "Mesa", Language: "es", PrimaryColor: "#A1B2C3",
	})
	if err != nil {
		t.Fatalf("no se pudo guardar el primer paso: %v", err)
	}
	if repo.actualizacionInstallation["primary_color"] != "#a1b2c3" {
		t.Fatalf("el color no se normalizo ni guardo: %+v", repo.actualizacionInstallation)
	}

	_, err = servicio.SavePasoOfInstallation(1, PasoOfInstallation{
		Name: "Mesa", Language: "es", PrimaryColor: "azul",
	})
	if !errors.Is(err, ErrPrimaryColorInvalid) {
		t.Fatalf("un color invalido debe devolver %v y devolvio %v", ErrPrimaryColorInvalid, err)
	}
}

func TestStateOfInstallationUsesInitialEmailOnlyWhenEmpty(t *testing.T) {
	t.Run("environment without suggestions", func(t *testing.T) {
		servicio, _ := servicioOfTest(t)

		state, err := servicio.StateOfInstallation()
		if err != nil {
			t.Fatalf("no se pudo leer el estado: %v", err)
		}
		if state.MailHost != "" || state.MailPort != "" || state.MailSet {
			t.Fatalf("sin sugerencias el correo debe empezar vacio: %+v", state)
		}
	})

	t.Run("new installation", func(t *testing.T) {
		servicio, _ := servicioOfTest(t)
		servicio.SetEmailInicial(MailInput{
			Host: "mail", Port: "1025", FromName: "Catalina Support",
			FromEmail: "no-responder@catalina-support.local",
		})

		state, err := servicio.StateOfInstallation()
		if err != nil {
			t.Fatalf("no se pudo leer el estado: %v", err)
		}
		if state.MailHost != "mail" || state.MailPort != "1025" || state.MailSet {
			t.Fatalf("los valores iniciales no son los esperados: %+v", state)
		}
	})

	t.Run("saved mail", func(t *testing.T) {
		repo := &repoOfTest{installation: repositories.InstallationSettings{
			SMTPHost: "smtp.empresa.com", SMTPPort: "587", SMTPFromEmail: "mesa@empresa.com",
		}}
		servicio := NewService(repo, t.TempDir())
		servicio.SetEmailInicial(MailInput{Host: "mail", Port: "1025"})

		state, err := servicio.StateOfInstallation()
		if err != nil {
			t.Fatalf("no se pudo leer el estado: %v", err)
		}
		if state.MailHost != "smtp.empresa.com" || state.MailPort != "587" || !state.MailSet {
			t.Fatalf("el correo guardado debe tener prioridad: %+v", state)
		}
	})

	t.Run("sealed installation", func(t *testing.T) {
		servicio := NewService(sellada(), t.TempDir())
		servicio.SetEmailInicial(MailInput{Host: "mail", Port: "1025"})

		state, err := servicio.StateOfInstallation()
		if err != nil {
			t.Fatalf("no se pudo leer el estado: %v", err)
		}
		if state.MailHost != "" {
			t.Fatalf("una instalacion sellada no recibe valores iniciales: %+v", state)
		}
	})
}

// --- the step 2 test --------------------------------------------------------------------------

// With the installation sealed, the step 2 test is not performed: the wizard no longer exists.
func TestEntryStepWhenSealed(t *testing.T) {
	prober := &proberOfTest{}
	servicio := NewService(sellada(), t.TempDir())
	servicio.SetProber(prober)

	err := servicio.ProbarPasoOfTheInput(PasoOfInstallation{EntryMethod: auth.MethodAD})

	if !errors.Is(err, ErrAlreadyInstalled) {
		t.Fatalf("se esperaba %v y llegó %v", ErrAlreadyInstalled, err)
	}
	if prober.directorioLlamado || prober.keycloakLlamado {
		t.Fatal("no se puede probar nada con la instalación sellada")
	}
}

// A method that is not one of the three: the same key as when saving.
func TestEntryStepWithUnknownMethod(t *testing.T) {
	servicio, _ := servicioOfTest(t)

	if err := servicio.ProbarPasoOfTheInput(PasoOfInstallation{EntryMethod: "sso"}); !errors.Is(err, ErrMethodUnknown) {
		t.Fatalf("se esperaba %v y llegó %v", ErrMethodUnknown, err)
	}
}

// AD with a server but no search base: the same key as when saving.
func TestEntryStepWithIncompleteDirectory(t *testing.T) {
	servicio, _ := servicioOfTest(t)

	err := servicio.ProbarPasoOfTheInput(PasoOfInstallation{
		EntryMethod: auth.MethodAD,
		Directory:   DirectoryInput{Host: "ldap", Port: "389"},
	})

	if !errors.Is(err, ErrDirectoryIncomplete) {
		t.Fatalf("se esperaba %v y llegó %v", ErrDirectoryIncomplete, err)
	}
}

// Choosing a method without configuring it does not pass either: it is what would leave the installation without a door.
func TestEntryStepWithUnconfiguredMethod(t *testing.T) {
	servicio, _ := servicioOfTest(t)

	if err := servicio.ProbarPasoOfTheInput(PasoOfInstallation{EntryMethod: auth.MethodAD}); !errors.Is(err, ErrMethodNotConfigured) {
		t.Fatalf("se esperaba %v y llegó %v", ErrMethodNotConfigured, err)
	}
}

// With valid data, **the directory test** is called and no other.
func TestEntryStepCallsTheDirectoryProber(t *testing.T) {
	prober := &proberOfTest{}
	servicio, _ := servicioOfTest(t)
	servicio.SetProber(prober)

	err := servicio.ProbarPasoOfTheInput(PasoOfInstallation{
		EntryMethod: auth.MethodAD,
		Directory: DirectoryInput{
			Host:         "ldap",
			BindDN:       "cn=consulta,dc=empresa,dc=local",
			BindPassword: "secreta",
			SearchBase:   "ou=personas,dc=empresa,dc=local",
		},
	})

	if err != nil {
		t.Fatalf("la prueba no debería fallar: %v", err)
	}
	if !prober.directorioLlamado || prober.keycloakLlamado {
		t.Fatal("se debía probar sólo el directorio")
	}
	if prober.directorio.Host != "ldap" || prober.directorio.Port != "389" || prober.directorio.BindPass != "secreta" {
		t.Fatalf("la configuración que llegó a la prueba no es la esperada: %+v", prober.directorio)
	}
}

// With Keycloak chosen, the test that is called is the realm one.
func TestEntryStepCallsTheKeycloakProber(t *testing.T) {
	prober := &proberOfTest{}
	servicio, _ := servicioOfTest(t)
	servicio.SetProber(prober)

	err := servicio.ProbarPasoOfTheInput(PasoOfInstallation{
		EntryMethod: auth.MethodKeycloak,
		Keycloak: KeycloakInput{
			Issuer:      "https://sso.empresa.com/realms/empresa",
			ClientID:    "catalina",
			RedirectURI: "https://mesa.empresa.com/login",
		},
	})

	if err != nil {
		t.Fatalf("la prueba no debería fallar: %v", err)
	}
	if prober.directorioLlamado || !prober.keycloakLlamado {
		t.Fatal("se debía probar sólo el reino")
	}
}

// If the test fails, the screen receives the module key and not the detail.
func TestEntryStepWhenTheProbeFails(t *testing.T) {
	servicio, _ := servicioOfTest(t)
	servicio.SetProber(&proberOfTest{err: errors.New("dial tcp: connection refused")})

	err := servicio.ProbarPasoOfTheInput(PasoOfInstallation{
		EntryMethod: auth.MethodKeycloak,
		Keycloak: KeycloakInput{
			Issuer:      "https://sso.empresa.com/realms/empresa",
			ClientID:    "catalina",
			RedirectURI: "https://mesa.empresa.com/login",
		},
	})

	if !errors.Is(err, ErrKeycloakUnreachable) {
		t.Fatalf("se esperaba %v y llegó %v", ErrKeycloakUnreachable, err)
	}
	if err.Error() == "dial tcp: connection refused" {
		t.Fatal("el detalle de la prueba no puede salir en la clave")
	}
}

// The local method has nothing to connect to: there is nothing to test and no network is contacted.
func TestEntryStepLocalTestsNothing(t *testing.T) {
	prober := &proberOfTest{}
	servicio, _ := servicioOfTest(t)
	servicio.SetProber(prober)

	if err := servicio.ProbarPasoOfTheInput(PasoOfInstallation{EntryMethod: auth.MethodLocal}); err != nil {
		t.Fatalf("el método local no debería dar error: %v", err)
	}
	if prober.directorioLlamado || prober.keycloakLlamado {
		t.Fatal("el método local no tiene nada que probar")
	}
}

// --- the mail test ---------------------------------------------------------------------------

// Without a server there is nothing to test: the same key as when saving.
func TestEmailIncomplete(t *testing.T) {
	cases := []struct {
		name  string
		email MailInput
	}{
		{"sin servidor", MailInput{Port: "587", FromEmail: "mesa@empresa.com"}},
		{"sin puerto", MailInput{Host: "smtp.empresa.com", FromEmail: "mesa@empresa.com"}},
		{"sin remitente", MailInput{Host: "smtp.empresa.com", Port: "587"}},
		{"remitente sin arroba", MailInput{Host: "smtp.empresa.com", Port: "587", FromEmail: "mesa"}},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			servicio, _ := servicioOfTest(t)
			caso.email.TestRecipient = "destino@empresa.com"
			_, err := servicio.ProbarEmailOfInstallation(caso.email, t.Name())
			if !errors.Is(err, ErrEmailIncompleto) {
				t.Fatalf("se esperaba %v y llegó %v", ErrEmailIncompleto, err)
			}
		})
	}
}

// With valid data the mail test is called, with **what is on the screen**.
func TestEmailCallsTheProber(t *testing.T) {
	prober := &proberOfEmailOfTest{}
	servicio, _ := servicioOfTest(t)
	servicio.SetProberOfEmail(prober)

	_, err := servicio.ProbarEmailOfInstallation(MailInput{
		Host:          "smtp.empresa.com",
		Port:          "587",
		SecurityMode:  "starttls",
		User:          "mesa",
		Password:      "secreta",
		FromName:      "Mesa de ayuda",
		FromEmail:     "mesa@empresa.com",
		TestRecipient: "destino@empresa.com",
	}, t.Name())

	if err != nil {
		t.Fatalf("la prueba no debería fallar: %v", err)
	}
	if !prober.llamado {
		t.Fatal("no se llamó a la prueba del correo")
	}
	if prober.email.Host != "smtp.empresa.com" || prober.email.Password != "secreta" || prober.email.SecurityMode != "starttls" {
		t.Fatalf("el correo que llegó a la prueba no es el esperado: %+v", prober.email)
	}
}

// An empty password uses the saved one: that is what allows testing without writing the secret again.
func TestEmailUsesTheSavedPassword(t *testing.T) {
	prober := &proberOfEmailOfTest{}
	servicio := NewService(&repoOfTest{installation: repositories.InstallationSettings{SMTPPassword: "guardada"}}, t.TempDir())
	servicio.SetProberOfEmail(prober)

	_, err := servicio.ProbarEmailOfInstallation(MailInput{
		Host:          "smtp.empresa.com",
		Port:          "587",
		FromEmail:     "mesa@empresa.com",
		TestRecipient: "destino@empresa.com",
	}, t.Name())

	if err != nil {
		t.Fatalf("la prueba no debería fallar: %v", err)
	}
	if prober.email.Password != "guardada" {
		t.Fatalf("se esperaba la contraseña guardada y llegó %q", prober.email.Password)
	}
}

// A server that does not answer leaves its key, not the detail.
func TestEmailWhenTheProbeFails(t *testing.T) {
	servicio, _ := servicioOfTest(t)
	servicio.SetProberOfEmail(&proberOfEmailOfTest{err: errors.New("mail.smtp.connect: dial tcp: refused")})

	_, err := servicio.ProbarEmailOfInstallation(MailInput{
		Host:          "smtp.empresa.com",
		Port:          "587",
		FromEmail:     "mesa@empresa.com",
		TestRecipient: "destino@empresa.com",
	}, t.Name())

	if !errors.Is(err, ErrEmailInalcanzable) {
		t.Fatalf("se esperaba %v y llegó %v", ErrEmailInalcanzable, err)
	}
}

// With the installation sealed, the mail test is not performed either.
func TestEmailWhenSealed(t *testing.T) {
	prober := &proberOfEmailOfTest{}
	servicio := NewService(sellada(), t.TempDir())
	servicio.SetProberOfEmail(prober)

	_, err := servicio.ProbarEmailOfInstallation(MailInput{
		Host:          "smtp.empresa.com",
		Port:          "587",
		FromEmail:     "mesa@empresa.com",
		TestRecipient: "destino@empresa.com",
	}, t.Name())

	if !errors.Is(err, ErrAlreadyInstalled) {
		t.Fatalf("se esperaba %v y llegó %v", ErrAlreadyInstalled, err)
	}
	if prober.llamado {
		t.Fatal("no se puede probar nada con la instalación sellada")
	}
}

func TestEmailRequiresValidRecipient(t *testing.T) {
	servicio, _ := servicioOfTest(t)
	_, err := servicio.ProbarEmailOfInstallation(MailInput{Host: "smtp.empresa.com", Port: "587", FromEmail: "mesa@empresa.com", TestRecipient: "no-es-correo"}, t.Name())
	if !errors.Is(err, ErrEmailDestinationInvalid) {
		t.Fatalf("se esperaba destino inválido y llegó %v", err)
	}
}

func TestEmailPublicLimitIsFiveAttempts(t *testing.T) {
	servicio, _ := servicioOfTest(t)
	servicio.SetProberOfEmail(&proberOfEmailOfTest{})
	input := MailInput{Host: "smtp.empresa.com", Port: "587", FromEmail: "mesa@empresa.com", TestRecipient: "destino@empresa.com"}
	for intento := 1; intento <= 5; intento++ {
		if _, err := servicio.ProbarEmailOfInstallation(input, t.Name()); err != nil {
			t.Fatalf("intento %d: %v", intento, err)
		}
	}
	if _, err := servicio.ProbarEmailOfInstallation(input, t.Name()); !errors.Is(err, ErrEmailLimit) {
		t.Fatalf("el sexto intento debería limitarse y llegó %v", err)
	}
}

func TestAddressInternalOfRealm(t *testing.T) {
	s := NewService(&repoOfTest{}, t.TempDir())
	base := KeycloakInput{Issuer: "https://public.example/realms/catalina", InternalIssuer: "http://keycloak:8080/sso/realms/catalina", ClientID: "cliente", RedirectURI: "https://app.example/callback"}
	cfg, err := s.keycloakOfInput(base, false)
	if err != nil || cfg.InternalIssuer != base.InternalIssuer {
		t.Fatalf("configuración interna: %v, %v", cfg, err)
	}
	for _, value := range []string{"ftp://keycloak/realm", "http://user:password@keycloak/realm", "http://keycloak/realm?x=1", "http://keycloak/realm#fragment", "http://keycloak/a/../realm"} {
		input := base
		input.InternalIssuer = value
		if _, err := s.keycloakOfInput(input, false); !errors.Is(err, ErrKeycloakIncomplete) {
			t.Fatalf("se aceptó %s: %v", value, err)
		}
	}
}
