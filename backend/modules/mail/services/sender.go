package services

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// ErrNotConfigured is returned when the SMTP configuration is missing. It is its own error and not a
// generic failure: whoever reads it has to know that the problem is not the email, but the
// configuration.
var ErrNotConfigured = errors.New("mail.smtp.notConfigured")

// Sender sends emails over SMTP, with the standard library and no dependencies.
type Sender struct {
	host      string
	port      string
	user      string
	password  string
	fromName  string
	fromEmail string
	timeout   time.Duration
	lookupIP  func(string) ([]net.IP, error)
	// installation provides outgoing mail: **it lives in the configuration**, like the directory and Keycloak.
	// There is no longer an environment fallback (owner's decision, 2026-09-30).
	installation Installation
}

// NewSender builds the sender from the environment configuration.
func NewSender() *Sender {
	return &Sender{timeout: 15 * time.Second, lookupIP: net.LookupIP}
}

// SetInstallation sets where outgoing mail comes from when the installation has one set. It is
// called by the service, and the fallback is the environment one.
func (s *Sender) SetInstallation(installation Installation) { s.installation = installation }

// data is the outgoing mail for this send: **the configured one**, which is where it lives. Without it there is
// nothing to send with, and the send fails with its clear error instead of attempting a connection to nowhere
// (docs/primer-arranque.md, section 5).
func (s *Sender) data() EmailSaliente {
	if s.installation == nil {
		return EmailSaliente{}
	}

	email, _ := s.installation.SMTP()

	return email
}

// Configured says whether there is something to send with. Without this, the send fails with a clear error instead of
// attempting a connection to nowhere.
func (s *Sender) Configured() bool {
	email := s.data()

	return email.Host != "" && email.Port != "" && email.FromEmail != ""
}

// Send builds the message and delivers it.
//
// The timeout belongs to the code: a mail server that does not respond cannot leave a
// request or a background task hanging forever.
func (s *Sender) Send(to []string, subject, htmlBody string) error {
	if !s.Configured() {
		return ErrNotConfigured
	}
	if len(to) == 0 {
		return errors.New("mail.to.empty")
	}

	email := s.data()

	message, err := Build(email.FromName, email.FromEmail, to, subject, htmlBody)
	if err != nil {
		return err
	}

	return s.send(to, message, email)
}

// Probar opens the connection and **validates authentication, without sending any email**: there is no MAIL FROM,
// nor RCPT TO, nor DATA. It is what the wizard needs, where there is no recipient and the only question
// is whether the server answers and the credentials are valid (docs/primer-arranque.md, section 3).
//
// It uses **the same connection and the same authentication as the send** —`connect`—, so what is
// tested is exactly what will be used when sending.
func (s *Sender) Probar(email EmailSaliente) error {
	if email.Host == "" || email.Port == "" {
		return ErrNotConfigured
	}

	client, err := s.connect(email)
	if err != nil {
		return err
	}
	defer client.Close()

	return client.Quit()
}

// SendWithConfig delivers a message with a configuration not saved yet. It is the path of the
// real wizard and Settings test; it does not modify the Sender's active configuration.
func (s *Sender) SendWithConfig(to []string, subject, htmlBody string, email EmailSaliente) error {
	if email.Host == "" || email.Port == "" || email.FromEmail == "" {
		return ErrNotConfigured
	}
	if len(to) == 0 {
		return errors.New("mail.to.empty")
	}
	message, err := Build(email.FromName, email.FromEmail, to, subject, htmlBody)
	if err != nil {
		return err
	}
	return s.send(to, message, email)
}

// connect leaves an SMTP client **already connected and authenticated**, ready to deliver a message or to
// check the connection. Direct encryption (port 465) and STARTTLS (587) are resolved here, with the
// same timeout: a server that does not respond cannot leave a request hanging.
func (s *Sender) connect(email EmailSaliente) (*smtp.Client, error) {
	timeout := s.timeout
	if timeout == 0 {
		timeout = 15 * time.Second
	}

	var client *smtp.Client

	if email.SecurityMode == "tls_direct" {
		address := net.JoinHostPort(email.Host, email.Port)
		conexion, err := tls.DialWithDialer(
			&net.Dialer{Timeout: timeout},
			"tcp",
			address,
			&tls.Config{ServerName: email.Host, MinVersion: tls.VersionTLS12},
		)
		if err != nil {
			return nil, fmt.Errorf("mail.smtp.connect: %w", err)
		}

		client, err = smtp.NewClient(conexion, email.Host)
		if err != nil {
			conexion.Close()
			return nil, fmt.Errorf("mail.smtp.handshake: %w", err)
		}
	} else {
		address := net.JoinHostPort(email.Host, email.Port)
		if email.SecurityMode == "plain" {
			if !email.InsecureAccepted {
				return nil, fmt.Errorf("mail.smtp.connect: insecure mode not accepted")
			}
			var err error
			address, err = addressPrivate(email.Host, email.Port, s.lookupIP)
			if err != nil {
				return nil, fmt.Errorf("mail.smtp.connect: %w", err)
			}
		}
		conexion, err := net.DialTimeout("tcp", address, timeout)
		if err != nil {
			return nil, fmt.Errorf("mail.smtp.connect: %w", err)
		}

		client, err = smtp.NewClient(conexion, email.Host)
		if err != nil {
			conexion.Close()
			return nil, fmt.Errorf("mail.smtp.handshake: %w", err)
		}

		if email.SecurityMode == "starttls" {
			soportado, _ := client.Extension("STARTTLS")
			if !soportado {
				client.Close()
				return nil, fmt.Errorf("mail.smtp.handshake: STARTTLS not supported")
			}
			if err := client.StartTLS(&tls.Config{ServerName: email.Host, MinVersion: tls.VersionTLS12}); err != nil {
				client.Close()
				return nil, fmt.Errorf("mail.smtp.handshake: %w", err)
			}
		}
	}

	if email.User != "" {
		auth := smtp.PlainAuth("", email.User, email.Password, email.Host)
		if email.SecurityMode == "plain" {
			auth = loginAuth{user: email.User, password: email.Password}
		}
		if err := client.Auth(auth); err != nil {
			client.Close()
			return nil, fmt.Errorf("mail.smtp.auth: %w", err)
		}
	}

	return client, nil
}

// loginAuth implements the LOGIN mechanism advertised by the inherited internal relay. It is only selected
// after validating `plain` mode, its acceptance and the private address; encrypted modes
// keep PLAIN inside TLS.
type loginAuth struct {
	user     string
	password string
}

func (a loginAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "LOGIN", []byte(a.user), nil
}

func (a loginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	prompt := strings.ToLower(string(fromServer))
	if strings.Contains(prompt, "password") || strings.Contains(prompt, "pass") {
		return []byte(a.password), nil
	}
	return nil, errors.New("unexpected SMTP AUTH LOGIN challenge")
}

func (s *Sender) send(to []string, message []byte, email EmailSaliente) error {
	client, err := s.connect(email)
	if err != nil {
		return err
	}
	defer client.Close()

	if err := client.Mail(email.FromEmail); err != nil {
		return fmt.Errorf("mail.smtp.from: %w", err)
	}
	for _, recipient := range to {
		if err := client.Rcpt(recipient); err != nil {
			return fmt.Errorf("mail.smtp.recipient: %w", err)
		}
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("mail.smtp.data: %w", err)
	}
	if _, err := writer.Write(message); err != nil {
		return fmt.Errorf("mail.smtp.write: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("mail.smtp.close: %w", err)
	}

	return client.Quit()
}

// addressPrivate resolves once and returns one of the already checked addresses. All of them
// must be private IPv4 or loopback: a mixed DNS response cannot leak credentials off the network.
func addressPrivate(host, port string, lookup func(string) ([]net.IP, error)) (string, error) {
	addresses, err := lookup(host)
	if err != nil {
		return "", err
	}
	if len(addresses) == 0 {
		return "", errors.New("host without addresses")
	}
	var elegida net.IP
	for _, address := range addresses {
		ipv4 := address.To4()
		if ipv4 == nil || (!ipv4.IsPrivate() && !ipv4.IsLoopback()) {
			return "", errors.New("unencrypted SMTP requires a private IPv4 destination")
		}
		if elegida == nil {
			elegida = ipv4
		}
	}
	return net.JoinHostPort(elegida.String(), port), nil
}
