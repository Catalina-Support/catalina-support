package services

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
)

// serverSMTPOfTest is a minimal mail server, **in memory and on this machine**: it exists
// to check that the connection test speaks the protocol and sends nothing. It does not go out to the network.
type serverSMTPOfTest struct {
	ln          net.Listener
	rejectsAuth bool

	mu       sync.Mutex
	comandos []string
}

func newServerSMTPOfTest(t *testing.T, rejectsAuth bool) *serverSMTPOfTest {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("no se pudo abrir el servidor de prueba: %v", err)
	}

	server := &serverSMTPOfTest{ln: ln, rejectsAuth: rejectsAuth}
	go server.atender()

	t.Cleanup(func() { ln.Close() })

	return server
}

func (s *serverSMTPOfTest) puerto() string {
	_, puerto, _ := net.SplitHostPort(s.ln.Addr().String())
	return puerto
}

func (s *serverSMTPOfTest) apuntar(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.comandos = append(s.comandos, line)
}

// apuntado returns everything the client has said, so it can be asserted what it did and what it did not.
func (s *serverSMTPOfTest) apuntado() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.comandos, "\n")
}

func (s *serverSMTPOfTest) atender() {
	for {
		conexion, err := s.ln.Accept()
		if err != nil {
			return
		}

		go s.atenderConexion(conexion)
	}
}

func (s *serverSMTPOfTest) atenderConexion(conexion net.Conn) {
	defer conexion.Close()

	lector := bufio.NewReader(conexion)
	fmt.Fprint(conexion, "220 prueba\r\n")

	esperaPassword := false
	inData := false
	for {
		line, err := lector.ReadString('\n')
		if err != nil {
			return
		}

		comando := strings.TrimRight(line, "\r\n")
		s.apuntar(comando)
		if inData {
			if comando == "." {
				inData = false
				fmt.Fprint(conexion, "250 2.0.0 queued\r\n")
			}
			continue
		}
		if esperaPassword {
			if s.rejectsAuth {
				fmt.Fprint(conexion, "535 5.7.8 Authentication credentials invalid\r\n")
			} else {
				fmt.Fprint(conexion, "235 2.7.0 Authentication successful\r\n")
			}
			esperaPassword = false
			continue
		}

		switch {
		case strings.HasPrefix(strings.ToUpper(comando), "EHLO"):
			// **No STARTTLS**: the test runs in cleartext against this machine and with AUTH advertised.
			fmt.Fprint(conexion, "250-prueba\r\n250-AUTH LOGIN PLAIN\r\n250 OK\r\n")
		case strings.HasPrefix(strings.ToUpper(comando), "HELO"):
			fmt.Fprint(conexion, "250 prueba\r\n")
		case strings.HasPrefix(strings.ToUpper(comando), "AUTH"):
			if strings.HasPrefix(strings.ToUpper(comando), "AUTH LOGIN") {
				esperaPassword = true
				fmt.Fprint(conexion, "334 UGFzc3dvcmQ6\r\n")
				continue
			}
			if s.rejectsAuth {
				fmt.Fprint(conexion, "535 5.7.8 Authentication credentials invalid\r\n")
				continue
			}
			fmt.Fprint(conexion, "235 2.7.0 Authentication successful\r\n")
		case strings.HasPrefix(strings.ToUpper(comando), "QUIT"):
			fmt.Fprint(conexion, "221 Bye\r\n")
			return
		case strings.EqualFold(comando, "DATA"):
			inData = true
			fmt.Fprint(conexion, "354 End data with <CR><LF>.<CR><LF>\r\n")
		default:
			fmt.Fprint(conexion, "250 OK\r\n")
		}
	}
}

func TestSendDeliversSenderRecipientAndBody(t *testing.T) {
	server := newServerSMTPOfTest(t, false)
	servicio := NewService(nil, NewSender(), "")
	err := servicio.ProbarEnvio(EmailSaliente{
		Host: "127.0.0.1", Port: server.puerto(), SecurityMode: "plain", InsecureAccepted: true,
		FromName: "AMC Soporte", FromEmail: "soporte@empresa.com",
	}, "destino@empresa.com", "es", "Catalina AMC")
	if err != nil {
		t.Fatalf("el envío de prueba no debería fallar: %v", err)
	}
	dicho := server.apuntado()
	for _, expected := range []string{"MAIL FROM:<soporte@empresa.com>", "RCPT TO:<destino@empresa.com>", "DATA", "Subject: [prueba] Correo de prueba de Catalina AMC", "No es necesario responder"} {
		if !strings.Contains(dicho, expected) {
			t.Fatalf("falta %q en:\n%s", expected, dicho)
		}
	}
}

// Without a server there is nothing to test.
func TestProbeWithoutSettings(t *testing.T) {
	sender := NewSender()

	if err := sender.Probar(EmailSaliente{}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("se esperaba %v y llegó %v", ErrNotConfigured, err)
	}
}

// The test **connects and authenticates, but sends no email**: there is no MAIL FROM, nor RCPT TO, nor
// DATA (docs/primer-arranque.md, section 3).
func TestProbeConnectsAndAuthenticatesWithoutSending(t *testing.T) {
	server := newServerSMTPOfTest(t, false)
	sender := NewSender()

	err := sender.Probar(EmailSaliente{
		Host:             "127.0.0.1",
		Port:             server.puerto(),
		SecurityMode:     "plain",
		InsecureAccepted: true,
		User:             "mesa",
		Password:         "secreta",
	})
	if err != nil {
		t.Fatalf("la prueba no debería fallar: %v", err)
	}

	dicho := server.apuntado()
	for _, expected := range []string{"EHLO", "AUTH"} {
		if !strings.Contains(dicho, expected) {
			t.Fatalf("la prueba debería haber dicho %s:\n%s", expected, dicho)
		}
	}
	for _, forbidden := range []string{"MAIL FROM", "RCPT TO", "DATA"} {
		if strings.Contains(dicho, forbidden) {
			t.Fatalf("la prueba no puede mandar %s:\n%s", forbidden, dicho)
		}
	}
	// And the password does not travel in cleartext over the protocol.
	if strings.Contains(dicho, "secreta") {
		t.Fatal("la contraseña no puede salir en claro")
	}
}

// Without a user there is no authentication: it is only checked that the server answers.
func TestProbeWithoutCredentials(t *testing.T) {
	server := newServerSMTPOfTest(t, false)
	sender := NewSender()

	if err := sender.Probar(EmailSaliente{Host: "127.0.0.1", Port: server.puerto(), SecurityMode: "plain", InsecureAccepted: true}); err != nil {
		t.Fatalf("la prueba no debería fallar: %v", err)
	}

	if strings.Contains(server.apuntado(), "AUTH") {
		t.Fatal("sin usuario no hay nada que autenticar")
	}
}

// If the server rejects the credentials, the test fails with the authentication key.
func TestProbeWithRejectedCredentials(t *testing.T) {
	server := newServerSMTPOfTest(t, true)
	sender := NewSender()

	err := sender.Probar(EmailSaliente{
		Host:             "127.0.0.1",
		Port:             server.puerto(),
		SecurityMode:     "plain",
		InsecureAccepted: true,
		User:             "mesa",
		Password:         "mala",
	})
	if err == nil {
		t.Fatal("con las credenciales rechazadas la prueba tiene que fallar")
	}
	if !strings.Contains(err.Error(), "mail.smtp.auth") {
		t.Fatalf("el fallo debería llevar la clave de autenticación: %v", err)
	}
}

func TestPlainRequiresAcceptance(t *testing.T) {
	server := newServerSMTPOfTest(t, false)
	err := NewSender().Probar(EmailSaliente{Host: "127.0.0.1", Port: server.puerto(), SecurityMode: "plain"})
	if err == nil || !strings.Contains(err.Error(), "not accepted") {
		t.Fatalf("se esperaba rechazo sin aceptación y llegó %v", err)
	}
}

func TestStartTLSDoesNotFallBackToPlaintext(t *testing.T) {
	server := newServerSMTPOfTest(t, false)
	err := NewSender().Probar(EmailSaliente{Host: "127.0.0.1", Port: server.puerto(), SecurityMode: "starttls"})
	if err == nil || !strings.Contains(err.Error(), "STARTTLS not supported") {
		t.Fatalf("se esperaba rechazo sin STARTTLS y llegó %v", err)
	}
	if strings.Contains(server.apuntado(), "AUTH") {
		t.Fatal("STARTTLS ausente no puede degradarse ni autenticar")
	}
}

func TestPlainRejectsMixedResolution(t *testing.T) {
	sender := NewSender()
	sender.lookupIP = func(string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("172.20.0.10"), net.ParseIP("203.0.113.10")}, nil
	}
	err := sender.Probar(EmailSaliente{Host: "relay.example", Port: "587", SecurityMode: "plain", InsecureAccepted: true})
	if err == nil || !strings.Contains(err.Error(), "private IPv4") {
		t.Fatalf("se esperaba rechazo de DNS mixto y llegó %v", err)
	}
}

func TestPlainRejectsIPv6(t *testing.T) {
	_, err := addressPrivate("relay.example", "587", func(string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("fd00::1")}, nil
	})
	if err == nil || !strings.Contains(err.Error(), "private IPv4") {
		t.Fatalf("se esperaba rechazo de IPv6 y llegó %v", err)
	}
}
