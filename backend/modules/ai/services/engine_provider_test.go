package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAllFourAdaptersUseTheirContractWithoutLeavingTheNetwork(t *testing.T) {
	for _, provider := range []string{"openai", "deepseek", "openai-compatible", "claude"} {
		t.Run(provider, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if provider == "claude" {
					if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "secreto" {
						t.Fatalf("contrato Claude incorrecto: %s, cabecera=%q", r.URL.Path, r.Header.Get("x-api-key"))
					}
					fmt.Fprint(w, `{"content":[{"text":"{\"text\":\"ok\"}"}]}`)
					return
				}
				if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer secreto" {
					t.Fatalf("contrato compatible incorrecto: %s, cabecera=%q", r.URL.Path, r.Header.Get("Authorization"))
				}
				fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"text\":\"ok\"}"}}]}`)
			}))
			defer server.Close()

			m := newEngine(time.Second)
			if err := m.probarSettings(context.Background(), server.URL, "modelo", provider, "bearer", "", "secreto", "es"); err != nil {
				t.Fatalf("el adaptador %s rechazó una respuesta válida: %v", provider, err)
			}
			text, _, err := m.requestGlobal(context.Background(), Settings{
				URL: server.URL, Modelo: "modelo", Provider: provider, AuthType: "bearer",
				Credential: "secreto", Language: "es", Palabras: 60, Context: 4096,
			}, task{system: "resume", text: "ticket falso"})
			if err != nil || text != "ok" {
				t.Fatalf("el resumen de %s no usó su adaptador: texto=%q err=%v", provider, text, err)
			}
		})
	}
}

func TestRedirectDoesNotForwardCredential(t *testing.T) {
	var destinationLlamado atomic.Bool
	destination := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		destinationLlamado.Store(true)
	}))
	defer destination.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", destination.URL)
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	defer origin.Close()

	m := newEngine(time.Second)
	err := m.probarSettings(context.Background(), origin.URL, "modelo", "openai", "bearer", "", "no-debe-salir", "es")
	if !errors.Is(err, ErrWithoutEngine) || destinationLlamado.Load() {
		t.Fatalf("la redirección debía rechazarse sin llamar al destino: err=%v llamado=%v", err, destinationLlamado.Load())
	}
}

func TestResponseLargerThanLimitIsRejected(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"text\":\"ok\"}"}}]}`+strings.Repeat(" ", maxResponseBytes))
	}))
	defer server.Close()

	m := newEngine(time.Second)
	err := m.probarSettings(context.Background(), server.URL, "modelo", "openai", "none", "", "", "es")
	if !errors.Is(err, ErrResponseInvalid) {
		t.Fatalf("se esperaba respuesta inválida por tamaño y llegó %v", err)
	}
}

func TestLanguageIsValidatedWithOnlyOneLocalRetry(t *testing.T) {
	var llamadas atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if llamadas.Add(1) == 1 {
			fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"text\":\"The requester cannot access the application and needs help resetting the password.\"}"}}]}`)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"text\":\"La persona solicitante no puede entrar en la aplicación y necesita restablecer su contraseña.\"}"}}]}`)
	}))
	defer server.Close()

	m := newEngine(time.Second)
	text, _, err := m.requestGlobal(context.Background(), Settings{URL: server.URL, Modelo: "modelo", Mode: "local", Language: "es", Palabras: 60, Context: 4096}, task{system: "resume", text: "ticket"})
	if err != nil || !strings.HasPrefix(text, "La persona") || llamadas.Load() != 2 {
		t.Fatalf("el reintento local no corrigió el idioma: texto=%q llamadas=%d err=%v", text, llamadas.Load(), err)
	}
}

func TestPaidProviderDoesNotRetryForLanguage(t *testing.T) {
	var llamadas atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		llamadas.Add(1)
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"text\":\"The requester cannot access the application and needs help resetting the password.\"}"}}]}`)
	}))
	defer server.Close()

	m := newEngine(time.Second)
	_, _, err := m.requestGlobal(context.Background(), Settings{URL: server.URL, Modelo: "modelo", Mode: "provider", Provider: "openai", Language: "es", Palabras: 60, Context: 4096}, task{system: "resume", text: "ticket"})
	if !errors.Is(err, errLanguageInvalid) || llamadas.Load() != 1 {
		t.Fatalf("el proveedor debía fallar sin reintento: llamadas=%d err=%v", llamadas.Load(), err)
	}
}

func TestDetectorAcceptsShortOrTechnicalAmbiguousText(t *testing.T) {
	for _, text := range []string{"OK", "HTTP 500 SQL", "Qwen2.5 API"} {
		if !languageCompatible(text, "es") || !languageCompatible(text, "en") {
			t.Fatalf("el texto ambiguo %q no debe rechazarse", text)
		}
	}
}

func TestSignificantTextRejectsMarkersWithoutContent(t *testing.T) {
	for _, text := range []string{"", "...", "—", "N/A", " / - _ "} {
		if textSignificativo(text) {
			t.Fatalf("%q no contiene un resumen significativo", text)
		}
	}
	for _, text := range []string{"HTTP 500", "El usuario abrió el ticket."} {
		if !textSignificativo(text) {
			t.Fatalf("%q sí contiene información", text)
		}
	}
}

func TestLastActionUsesOpeningExampleAndRetryReinforces(t *testing.T) {
	first := taskOf(LastAction, "Subject: Error\nConversation:\n- Ana (created)", 40, "en")
	if !strings.Contains(first.user, "The requester opened the ticket") {
		t.Fatalf("el contrato no orienta el caso de apertura: %s", first.user)
	}
	segundo := reforzarTask(first, "en")
	if segundo.user == first.user || !strings.Contains(segundo.user, "previous answer was invalid") {
		t.Fatalf("el reintento debe reforzar la instrucción: %s", segundo.user)
	}
}

func TestProfessionalWritingValidInSpanishAndEnglish(t *testing.T) {
	cases := []struct {
		name, draft, proposal string
	}{
		{
			name:     "español",
			draft:    "reinicia la impresora y revisa si vuelve a fallar",
			proposal: "He reiniciado la impresora y, por el momento, su funcionamiento parece haberse restablecido correctamente. Por favor, comprueba si ya puedes imprimir y avísanos si el problema vuelve a presentarse.",
		},
		{
			name:     "inglés",
			draft:    "restart the printer and check if it fails again",
			proposal: "I restarted the printer, and it now appears to be working correctly. Please try printing again and let us know if the issue returns so we can continue investigating.",
		},
	}
	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			if !writingProfesionalValid(caso.draft, "Mañana informaremos el resultado después de revisar el servidor.", caso.proposal) {
				t.Fatalf("se rechazó una propuesta profesional: %q", caso.proposal)
			}
		})
	}
}

func TestImproveWritingUsesMinimalContextAndReturnsPlainText(t *testing.T) {
	var recibido string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		recibido = string(data)
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"text\":\"Hemos comprobado que el acceso se encuentra disponible nuevamente para tu cuenta. Por favor, intenta ingresar y comunícanos si vuelves a encontrar alguna dificultad.\"}"}}]}`)
	}))
	defer server.Close()

	servicio := newServicio(nil, Settings{
		URL: server.URL, Modelo: "modelo", Provider: "openai-compatible", Language: "es",
		Palabras: 40, Context: 4096, Timeout: time.Second,
	})
	defer servicio.Stop()

	result, err := servicio.ImproveWriting(
		"hola ana ya puedes ingresar", "", "Ana Pérez", "main", "es",
	)
	if err != nil || !strings.HasPrefix(result.Text, "Hemos comprobado") {
		t.Fatalf("resultado inesperado: texto=%q err=%v", result.Text, err)
	}
	for _, expected := range []string{"hola ana ya puedes ingresar", "Ana Pérez", "2 o 3 oraciones", "por favor", "Respuesta de ejemplo", "ticket principal de soporte"} {
		if !strings.Contains(recibido, expected) {
			t.Fatalf("la petición no contiene %q: %s", expected, recibido)
		}
	}
	for _, forbidden := range []string{"attachment", "conversation", "subject"} {
		if strings.Contains(strings.ToLower(recibido), forbidden) {
			t.Fatalf("la petición incluyó contexto no autorizado %q", forbidden)
		}
	}
}

func TestImproveWritingRegeneratesFromDraftAndAvoidsOnlyLastProposal(t *testing.T) {
	candidata := "Revisaremos el servidor de manera exhaustiva para comprobar su funcionamiento e identificar el origen del comportamiento informado. Mañana le comunicaremos el resultado obtenido y los siguientes pasos que correspondan."
	if !writingProfesionalValid("revisamos el servidor y mañana comunicamos el resultado", "Mañana informaremos el resultado después de revisar el servidor.", candidata) {
		t.Fatal("el ejemplo de regeneración debe superar la validación local")
	}
	var recibido string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		recibido = string(data)
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"text\":\"Revisaremos el servidor de manera exhaustiva para comprobar su funcionamiento e identificar el origen del comportamiento informado. Mañana le comunicaremos el resultado obtenido y los siguientes pasos que correspondan.\"}"}}]}`)
	}))
	defer server.Close()

	servicio := newServicio(nil, Settings{
		URL: server.URL, Modelo: "modelo", Provider: "openai-compatible", Language: "es",
		Palabras: 40, Context: 4096, Timeout: time.Second,
	})
	defer servicio.Stop()

	result, err := servicio.ImproveWriting(
		"revisamos el servidor y mañana comunicamos el resultado",
		"Mañana informaremos el resultado después de revisar el servidor.",
		"Usuario Cuatro", "main", "es",
	)
	if err != nil || !strings.HasPrefix(result.Text, "Revisaremos") {
		t.Fatalf("resultado inesperado: texto=%q err=%v", result.Text, err)
	}
	for _, expected := range []string{
		"revisamos el servidor y mañana comunicamos el resultado",
		"Mañana informaremos el resultado después de revisar el servidor.",
		"fuente de verdad",
		"paráfrasis claramente distinta",
	} {
		if !strings.Contains(recibido, expected) {
			t.Fatalf("la regeneración no contiene %q: %s", expected, recibido)
		}
	}
}

func TestImproveWritingRetriesAndRejectsIfSecondRemainsPoor(t *testing.T) {
	var llamadas atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llamadas.Add(1)
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"text\":\"hola necesito datos\"}"}}]}`)
	}))
	defer server.Close()

	servicio := newServicio(nil, Settings{
		URL: server.URL, Modelo: "modelo", Provider: "openai-compatible", Language: "es",
		Palabras: 40, Context: 4096, Timeout: time.Second,
	})
	defer servicio.Stop()

	result, err := servicio.ImproveWriting("hola necesito datos", "", "Ana", "main", "es")
	if !errors.Is(err, ErrResponseInvalid) {
		t.Fatalf("se esperaba rechazo de calidad, resultado=%+v err=%v", result, err)
	}
	if llamadas.Load() != 2 {
		t.Fatalf("se esperaban dos intentos: llamadas=%d", llamadas.Load())
	}
}

func TestConfiguredDoesNotCheckEngineHealth(t *testing.T) {
	servicio := newServicio(nil, Settings{URL: "http://127.0.0.1:1", Modelo: "modelo"})
	defer servicio.Stop()
	if !servicio.Configurado() {
		t.Fatal("una dirección configurada debe conservar la capacidad aunque el motor esté caído")
	}
}
