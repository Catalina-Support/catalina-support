package services

import (
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/juanky-estevez/go-logs"

	"catalina-support/backend/modules/mail/repositories"
)

// Service is what the rest of the system uses to send mail.
//
// No one outside touches the templates or the sender: a send is requested with a key, a language,
// some recipients and some data. Who receives the mail is decided by the caller, not by this module
// (docs/modules/mail.md, section 2).
// Installation is what this module needs to know about the installation configuration: **the
// public address**, for the preview links, and **the time zone**, to write
// dates. It is declared by the consumer and implemented by the `settings` module
// (docs/modules/settings.md, decisions 14 and 15).
type Installation interface {
	AddressPublic() string
	TimeZone() string
	// SMTP is **the outgoing mail configured in the installation**. The second value says whether
	// any is set: when false, the sender uses the environment one, which is how it worked before
	// (docs/first-start.md, section 5).
	SMTP() (EmailSaliente, bool)
}

// EmailSaliente is the outgoing mail as the sender needs it. It is declared by this
// module and implemented by the settings module, translated by the wiring.
type EmailSaliente struct {
	Host             string
	Port             string
	SecurityMode     string
	InsecureAccepted bool
	User             string
	Password         string
	FromName         string
	FromEmail        string
}

type Service struct {
	repo         *repositories.TemplateRepository
	sender       *Sender
	publicAppURL string
	// installation is where the address and the zone really come from; what is in `publicAppURL`
	// is the environment fallback, for an installation that already had it set.
	installation Installation
}

// NewService builds the service.
func NewService(repo *repositories.TemplateRepository, sender *Sender, publicAppURL string) *Service {
	return &Service{repo: repo, sender: sender, publicAppURL: publicAppURL}
}

// SetInstallation sets where the public address and the time zone come from. It is called by the wiring,
// with the settings module: that way this module does not know who provides them (docs/architecture.md, 4).
func (s *Service) SetInstallation(installation Installation) {
	s.installation = installation
	// **The sender resolves on every send**, so it is given the same provider: changing it on the
	// screen takes effect without restarting anything (docs/first-start.md, section 5).
	if s.sender != nil {
		s.sender.SetInstallation(installation)
	}
}

// baseOfTheEnlaces is the public address: **the configured one** and, if there is none, the environment one.
func (s *Service) baseOfTheEnlaces() string {
	if s.installation != nil {
		if base := strings.TrimRight(strings.TrimSpace(s.installation.AddressPublic()), "/"); base != "" {
			return base
		}
	}

	return strings.TrimRight(strings.TrimSpace(s.publicAppURL), "/")
}

// timeZone is the installation's, or **UTC** if it cannot be read: the preview never ends up
// without a date.
func (s *Service) timeZone() *time.Location {
	if s.installation != nil {
		if zone, err := time.LoadLocation(s.installation.TimeZone()); err == nil {
			return zone
		}
	}

	return time.UTC
}

// activeLanguage is the only language of a configured installation.
func (s *Service) activeLanguage() string {
	if provider, ok := s.installation.(interface{ Language() (string, error) }); ok {
		if language, err := provider.Language(); err == nil && LanguageIsValid(language) {
			return language
		}
	}
	return "en"
}

// Templates returns one row per template in the active installation language.
func (s *Service) Templates() ([]repositories.Template, error) {
	return s.repo.FindAllByLanguage(s.activeLanguage())
}

// RetainOnly removes the other language after setup. It is called once the installation is sealed.
func (s *Service) RetainOnly(language string) error {
	if !LanguageIsValid(language) {
		return fmt.Errorf("mail.language.invalid")
	}
	return s.repo.DeleteOtherLanguages(language)
}

// Template returns a specific template.
func (s *Service) Template(key, _ string) (repositories.Template, error) {
	return s.repo.Find(key, s.activeLanguage())
}

// Update saves a template's text, if its markers are the ones for that email.
func (s *Service) Update(key, _, subject, body string, updatedByID *int64) error {
	language := s.activeLanguage()
	if err := validateTarget(key, language); err != nil {
		return err
	}
	if strings.TrimSpace(subject) == "" {
		return fmt.Errorf("mail.subject.required")
	}
	if strings.TrimSpace(body) == "" {
		return fmt.Errorf("mail.body.required")
	}
	if err := Validate(key, subject, body); err != nil {
		return err
	}

	return s.repo.Update(key, language, subject, body, updatedByID)
}

// Reset returns a template to its factory text.
func (s *Service) Reset(key, _ string) error {
	language := s.activeLanguage()
	if err := validateTarget(key, language); err != nil {
		return err
	}
	return s.repo.Reset(key, language)
}

// Link builds a link with the application's public address.
//
// Links are not written by hand in the templates: the same text has to work in
// development and in production (docs/modules/mail.md, section 4).
func (s *Service) Link(path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	// **The configured address wins** (decision 14): the preview has to show the
	// link that will really go out, not the environment one.
	return s.baseOfTheEnlaces() + path
}

// MissingEssential says which essential markers are missing from a template, so the editor
// can warn without preventing a save.
func (s *Service) MissingEssential(key, subject, body string) []string {
	return MissingEssential(key, subject, body)
}

// Send sends an email and returns the error if something fails.
//
// It is synchronous on purpose: it is used by the editor test and by whoever wants to know whether it went out. For the rest
// of the notifications there is SendAsync.
func (s *Service) Send(key, language string, to []string, data map[string]string) error {
	// Notifications always use the global language. The argument is kept temporarily to
	// avoid coupling to modules that still pass the account's historical language.
	if global, ok := s.installation.(interface{ Language() (string, error) }); ok {
		if chosen, err := global.Language(); err == nil && LanguageIsValid(chosen) {
			language = chosen
		}
	}
	if err := validateTarget(key, language); err != nil {
		return err
	}
	if len(to) == 0 {
		return fmt.Errorf("mail.to.empty")
	}

	template, err := s.repo.Find(key, language)
	if err != nil {
		return err
	}

	subject, err := RenderSubject(key, template.Subject, data)
	if err != nil {
		return err
	}
	body, err := RenderBody(key, template.Body, data)
	if err != nil {
		return err
	}

	if err := s.sender.Send(to, subject, body); err != nil {
		logs.LogError(fmt.Sprintf("correo %s (%s) a %s: %v", key, language, strings.Join(to, ", "), err))
		return err
	}

	logs.LogSuccess(fmt.Sprintf("correo %s (%s) enviado a %s", key, language, strings.Join(to, ", ")))

	return nil
}

// Probar checks **the connection and authentication** of outgoing mail, with the data it is
// given, **without sending any email**: it is used by the first-run wizard, where there is still no
// recipient and the only question is whether the server answers and the credentials are valid
// (docs/first-start.md, section 3).
//
// It is the test the module offers outward; the protocol lives in the sender, which is the one that knows
// how to talk to a mail server.
func (s *Service) Probar(email EmailSaliente) error {
	if s.sender == nil {
		return ErrNotConfigured
	}

	return s.sender.Probar(email)
}

// ProbarEnvio delivers the fixed technical message with the written configuration. It neither uses nor modifies
// templates: its goal is to check MAIL FROM, RCPT TO and DATA as well.
func (s *Service) ProbarEnvio(email EmailSaliente, recipient, language, installation string) error {
	if s.sender == nil {
		return ErrNotConfigured
	}
	language = strings.TrimSpace(language)
	if language != "en" {
		language = "es"
	}
	name := strings.TrimSpace(installation)
	if name == "" {
		name = "Catalina Support"
	}
	subject := "[prueba] Correo de prueba de " + name
	nameHTML := html.EscapeString(name)
	body := "<p>Este es un correo de prueba de <strong>" + nameHTML + "</strong>.</p><p>El servidor de correo aceptó el envío. No es necesario responder ni realizar ninguna acción.</p>"
	if language == "en" {
		subject = "[test] Test email from " + name
		body = "<p>This is a test email from <strong>" + nameHTML + "</strong>.</p><p>The mail server accepted the message. No reply or action is required.</p>"
	}
	return s.sender.SendWithConfig([]string{recipient}, subject, body, email)
}

// SendAsync sends an email in the background and returns nothing.
//
// It is what notifications use: whoever creates a ticket does not have to wait for the mail
// server to answer, and a mail failure cannot bring down the action that triggered it
// (docs/architecture.md, section 9). **The failure stays in the log**, and that is part of the contract: an
// email that does not go out and is not reported is an email nobody misses.
func (s *Service) SendAsync(key, language string, to []string, data map[string]string) {
	if len(to) == 0 {
		logs.LogWarning(fmt.Sprintf("correo %s (%s) sin destinatarios: no se envía", key, language))
		return
	}

	go func() {
		// Here the only goal is to prevent a goroutine panic from bringing down the whole process.
		defer func() {
			if recovered := recover(); recovered != nil {
				logs.LogError(fmt.Sprintf("correo %s (%s): pánico al enviar: %v", key, language, recovered))
			}
		}()

		// **The error is logged here, and it is not lost**: no one else looks at it —the notification comes from a
		// goroutine and the action that triggered it has already finished—, so without this line a badly
		// configured template or a downed mail server **notifies no one, not even the log**. It is exactly what
		// happened on 2026-09-27 with the mention notification: the template existed in the migration,
		// `markers.go` did not know it, and the email neither went out nor left a trace
		// (docs/modules/mail.md, decision 20).
		if err := s.Send(key, language, to, data); err != nil {
			// The recipient address **is** logged, which is what allows answering "it never
			// arrived"; the content of the email, never (AGENTS.md).
			logs.LogWarning(fmt.Sprintf(
				"no se ha podido enviar el correo %s (%s) a %s: %s",
				key,
				language,
				strings.Join(to, ", "),
				err.Error(),
			))
		}
	}()
}

// Preview returns the email already rendered, with the same example data as the test.
//
// **The backend renders it on purpose**: marker substitution and escaping live here, and
// a second version in the frontend would end up showing a preview that lies
// (docs/modules/mail.md, decision 17).
//
// `subject` and `body` are **the draft being written**. If they arrive empty, what is saved
// is rendered: that way the preview works before saving, which is when it is needed.
func (s *Service) Preview(key, _, subject, body string) (Preview, error) {
	language := s.activeLanguage()
	if err := validateTarget(key, language); err != nil {
		return Preview{}, err
	}

	if strings.TrimSpace(subject) == "" && strings.TrimSpace(body) == "" {
		template, err := s.repo.Find(key, language)
		if err != nil {
			return Preview{}, err
		}

		subject, body = template.Subject, template.Body
	}

	data := s.exampleData(key)

	var err error
	subject, err = RenderSubject(key, subject, data)
	if err != nil {
		return Preview{}, err
	}

	body, err = RenderBody(key, body, data)
	if err != nil {
		return Preview{}, err
	}

	return Preview{Subject: subject, Body: body, Text: HTMLToText(body)}, nil
}

// Preview is an already rendered email, as someone is going to receive it.
type Preview struct {
	Subject string
	Body    string
	// Text is the text version, which is what someone who does not render HTML reads.
	Text string
}

// exampleData is the example data with the link already composed.
func (s *Service) exampleData(key string) map[string]string {
	data := ExampleData(key, s.Link("/"))
	// **The example date is written in the installation zone** (decision 15): the preview
	// has to show the same as what will go out, and in UTC it would go out at another time.
	data["when"] = time.Now().In(s.timeZone()).Format("2006-01-02 15:04")
	data["link"] = s.Link("/tickets/ACME-2026-0042")

	return data
}

// SendTest sends a test of a template to whoever is editing it.
//
// It carries example data and says so in the subject, so no one confuses a test with a real
// email.
func (s *Service) SendTest(key, _, to string) error {
	return s.SendTestWithData(key, "", to, s.exampleData(key))
}

// SendTestWithData is SendTest with whatever data is wanted, for the module's tests.
func (s *Service) SendTestWithData(key, _ string, to string, data map[string]string) error {
	language := s.activeLanguage()
	if err := validateTarget(key, language); err != nil {
		return err
	}

	template, err := s.repo.Find(key, language)
	if err != nil {
		return err
	}

	subject, err := RenderSubject(key, template.Subject, data)
	if err != nil {
		return err
	}
	body, err := RenderBody(key, template.Body, data)
	if err != nil {
		return err
	}

	return s.sender.Send([]string{to}, "[prueba] "+subject, body)
}

// ExampleData is the example data used by the editor test.
func ExampleData(key, link string) map[string]string {
	return map[string]string{
		"number":    "ACME-2026-0042",
		"subject":   "No puedo entrar al sistema",
		"requester": "Ana Pérez",
		"reason":    "Es un cambio en el cálculo de la fecha de calibración",
		"name":      "Ana",
		"link":      link,
		"expiry":    "24 horas",
		"when":      time.Now().Format("2006-01-02 15:04"),
		"ip":        "10.0.0.1",
		// The priority and SLA notices use these two: without a value the preview and the test
		// fail with `mail.marker.missing`, even with the factory text.
		"priority":  "Alta",
		"remaining": "2 horas",
		"author":    "Ana Pérez",
		"comment":   "¿Puedes revisar esto, por favor?",
	}
}

func validateTarget(key, language string) error {
	if _, ok := Markers(key); !ok {
		return fmt.Errorf("mail.template.unknownKey: %s", key)
	}
	if !LanguageIsValid(language) {
		return fmt.Errorf("mail.language.unknown: %s", language)
	}
	return nil
}
