package services

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"catalina-support/backend/modules/ai/repositories"
)

// The test ticket: the same numbers that are read in the emails.
const (
	ticketOfTest    = "ACME-2026-0042"
	internalTest    = "INT-ACME-2026-0042"
	modeloOfTest    = "qwen2.5-1.5b-instruct"
	testText        = "Asunto: No puedo entrar\nDescripción: me rechaza la contraseña desde esta mañana\n"
	subjectOfTest   = "Asunto: No puedo entrar"
	expectedSummary = "El usuario no puede entrar desde esta mañana."
	summaryIngles   = "The user cannot sign in since this morning."
)

// ============================================================================
// The fake engine
// ============================================================================

// responseOfMentira is what the fake engine answers to a call.
type responseOfMentira struct {
	code    int
	content string
	// colgado leaves the request waiting until the client gives up: it is an engine that does not
	// answer.
	colgado bool
	// espera delays the response: it is a slow engine.
	timeout time.Duration
	// suelta leaves the request waiting for the test to release it, so it can observe what happens
	// with a call in flight.
	suelta chan struct{}
}

// motorDeMentira is the tests' AI engine: an HTTP server that answers whatever it is told and
// **records what it was asked for**, which is what allows checking the tasks and the calls.
type fakeEngine struct {
	server *httptest.Server
	suelta chan struct{}

	mu    sync.Mutex
	tasks []task
	// last is the last request body received, as is: it is what allows checking that the JSON is
	// requested as such (`response_format`), the temperature and the piece cap.
	last peticion
}

// newFakeEngine starts the server. The real engine lives in a separate container, so here it is
// spoken to over HTTP: what is tested is the client and the queue, not the model.
func newFakeEngine(t *testing.T, answer func(veces int) responseOfMentira) *fakeEngine {
	t.Helper()

	mentira := &fakeEngine{suelta: make(chan struct{})}

	mentira.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}

		var received peticion
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &received)

		mentira.mu.Lock()
		mentira.last = received
		mentira.tasks = append(mentira.tasks, task{
			system: contentOf(received.Messages, "system"),
			user:   contentOf(received.Messages, "user"),
		})
		veces := len(mentira.tasks)
		mentira.mu.Unlock()

		contestar := answer(veces)

		switch {
		case contestar.colgado:
			select {
			case <-r.Context().Done():
			case <-mentira.suelta:
			}
			return
		case contestar.suelta != nil:
			select {
			case <-contestar.suelta:
			case <-r.Context().Done():
				return
			}
		case contestar.timeout > 0:
			select {
			case <-time.After(contestar.timeout):
			case <-r.Context().Done():
				return
			}
		}

		if contestar.code != 0 && contestar.code != http.StatusOK {
			w.WriteHeader(contestar.code)
			return
		}

		output, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"role": "assistant", "content": contestar.content}},
			},
		})

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(output)
	}))

	// The server is closed **after** releasing whatever is hanging: otherwise closing would wait for
	// requests that will never answer.
	t.Cleanup(mentira.server.Close)
	t.Cleanup(func() { close(mentira.suelta) })

	return mentira
}

// engineThatResponds is an engine that always says the same thing.
func engineThatResponds(t *testing.T, content string) *fakeEngine {
	t.Helper()

	return newFakeEngine(t, func(int) responseOfMentira {
		return responseOfMentira{content: content}
	})
}

// engineThatDoesNotRespond leaves requests hanging: it is the container that is off.
func engineThatDoesNotRespond(t *testing.T) *fakeEngine {
	t.Helper()

	return newFakeEngine(t, func(int) responseOfMentira {
		return responseOfMentira{colgado: true}
	})
}

func (m *fakeEngine) URL() string { return m.server.URL }

// veces says how many times a summary has been requested from the engine.
func (m *fakeEngine) veces() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.tasks)
}

// tasksDones returns the tasks received, in order.
func (m *fakeEngine) tasksDones() []task {
	m.mu.Lock()
	defer m.mu.Unlock()

	copiados := make([]task, len(m.tasks))
	copy(copiados, m.tasks)

	return copiados
}

// peticionHecha returns the last request body received.
func (m *fakeEngine) peticionHecha() peticion {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.last
}

// jsonOfTwoLanguages keeps the helper's historical name; the current contract returns a single text
// in the global language.
func jsonOfTwoLanguages(is, in string) string {
	output, _ := json.Marshal(map[string]string{"text": is})

	return string(output)
}

// contentOf extracts the content of one role from the conversation.
func contentOf(messages []message, role string) string {
	for _, m := range messages {
		if m.Role == role {
			return m.Content
		}
	}

	return ""
}

// ============================================================================
// The fake database
// ============================================================================

// almacenOfMentira is the tests' database: it keeps rows in memory and **counts what is requested
// from it**, which is what allows checking that the list is read in a single query.
type almacenOfMentira struct {
	mu    sync.Mutex
	filas map[string]repositories.AIInsight

	lecturas int
	intentos int
	results  int
}

// almacenVersionado adds to the fake database the contract the real repository uses to discard
// outdated writes and limit recovery to one cycle.
type almacenVersionado struct{ *almacenOfMentira }

func newAlmacenVersionado() *almacenVersionado {
	return &almacenVersionado{almacenOfMentira: newAlmacenOfMentira()}
}

func (a *almacenVersionado) MarkPendingWithGeneracion(number, kind string) (int64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	key := keyOfTest(number, kind)
	fila := a.filas[key]
	fila.TicketNumber, fila.Kind, fila.State = number, kind, repositories.StatePending
	fila.Generation++
	fila.RecoveryCount, fila.RetryAt, fila.Attempts, fila.ErrorKey = 0, nil, 0, nil
	fila.RequestedAt = time.Now()
	a.filas[key] = fila
	return fila.Generation, nil
}

func (a *almacenVersionado) SaveResultIfCurrent(number, kind string, generacion int64, is, in, modelo string, generado time.Time) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	key := keyOfTest(number, kind)
	fila := a.filas[key]
	if fila.Generation != generacion {
		return false, nil
	}
	fila.State, fila.TextIs, fila.TextIn, fila.Model, fila.GeneratedAt, fila.ErrorKey = repositories.StateReady, &is, &in, &modelo, &generado, nil
	a.filas[key] = fila
	a.results++
	return true, nil
}

func (a *almacenVersionado) UploadAttemptsIfCurrent(number, kind string, generacion int64) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	key := keyOfTest(number, kind)
	fila := a.filas[key]
	if fila.Generation != generacion {
		return false, nil
	}
	fila.Attempts++
	a.filas[key] = fila
	a.intentos++
	return true, nil
}

func (a *almacenVersionado) MarkFailureIfCurrent(number, kind string, generacion int64, state, keyError string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	key := keyOfTest(number, kind)
	fila := a.filas[key]
	if fila.Generation != generacion {
		return false, nil
	}
	fila.State, fila.ErrorKey, fila.RetryAt = state, &keyError, nil
	a.filas[key] = fila
	return true, nil
}

func (a *almacenVersionado) PrepararRecuperacion(number, kind string, generacion int64, noBefore time.Time) (int64, bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	key := keyOfTest(number, kind)
	fila := a.filas[key]
	if fila.Generation != generacion || fila.RecoveryCount != 0 {
		return 0, false, nil
	}
	fila.Generation++
	fila.State, fila.ErrorKey, fila.Attempts = repositories.StatePending, nil, 0
	fila.RecoveryCount, fila.RetryAt = 1, &noBefore
	a.filas[key] = fila
	return fila.Generation, true, nil
}

func (a *almacenVersionado) CurrentGeneration(number, kind string, generacion int64) (bool, error) {
	return a.fila(number, kind).Generation == generacion, nil
}

func newAlmacenOfMentira() *almacenOfMentira {
	return &almacenOfMentira{filas: make(map[string]repositories.AIInsight)}
}

func (a *almacenOfMentira) MarkPending(number, kind string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.filas == nil {
		a.filas = make(map[string]repositories.AIInsight)
	}

	a.filas[keyOfTest(number, kind)] = repositories.AIInsight{
		TicketNumber: number,
		Kind:         kind,
		State:        repositories.StatePending,
		RequestedAt:  time.Now(),
	}

	return nil
}

func (a *almacenOfMentira) SaveResult(number, kind, is, in, modelo string, generadoIn time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	fila := a.filas[keyOfTest(number, kind)]
	fila.TicketNumber = number
	fila.Kind = kind
	fila.State = repositories.StateReady
	fila.TextIs = &is
	fila.TextIn = &in
	fila.Model = &modelo
	fila.ErrorKey = nil
	fila.GeneratedAt = &generadoIn

	a.filas[keyOfTest(number, kind)] = fila
	a.results++

	return nil
}

func (a *almacenOfMentira) MarkError(number, kind, key string) error {
	return a.markFailure(number, kind, repositories.StateError, key)
}

func (a *almacenOfMentira) MarkWithoutEngine(number, kind, key string) error {
	return a.markFailure(number, kind, repositories.StateWithoutEngine, key)
}

func (a *almacenOfMentira) markFailure(number, kind, state, key string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	fila := a.filas[keyOfTest(number, kind)]
	fila.TicketNumber = number
	fila.Kind = kind
	fila.State = state
	fila.ErrorKey = &key
	fila.TextIs = nil
	fila.TextIn = nil
	fila.Model = nil
	fila.GeneratedAt = nil

	a.filas[keyOfTest(number, kind)] = fila

	return nil
}

func (a *almacenOfMentira) UploadIntentos(number, kind string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	key := keyOfTest(number, kind)

	fila, there_is := a.filas[key]
	if !there_is {
		// Like the real `UPDATE`: if there is no row, there is nothing to count.
		return nil
	}

	fila.Attempts++
	a.filas[key] = fila
	a.intentos++

	return nil
}

func (a *almacenOfMentira) ByNumbers(numbers []string) ([]repositories.AIInsight, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	// **One query**, no matter how many tickets are requested: that is what is being checked.
	a.lecturas++

	pedidos := make(map[string]bool, len(numbers))
	for _, number := range numbers {
		pedidos[number] = true
	}

	var filas []repositories.AIInsight
	for _, fila := range a.filas {
		if pedidos[fila.TicketNumber] {
			filas = append(filas, fila)
		}
	}

	return filas, nil
}

func (a *almacenOfMentira) Pending(maxIntentos int) ([]repositories.AIInsight, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	// The same rule as the real repository: what was left unfinished and what did not exhaust its
	// attempts. What is in `error` **does not** come out of here.
	var filas []repositories.AIInsight
	for _, fila := range a.filas {
		if fila.State == repositories.StatePending ||
			(fila.State == repositories.StateWithoutEngine && fila.Attempts < maxIntentos) {
			filas = append(filas, fila)
		}
	}

	return filas, nil
}

// The rows left ready before starting a test.

func (a *almacenOfMentira) pending(number, kind string) {
	a.put(repositories.AIInsight{
		TicketNumber: number, Kind: kind, State: repositories.StatePending, RequestedAt: time.Now(),
	})
}

func (a *almacenOfMentira) caido(number, kind string, intentos int) {
	a.put(repositories.AIInsight{
		TicketNumber: number, Kind: kind, State: repositories.StateWithoutEngine,
		ErrorKey: puntero(KeyWithoutEngine), Attempts: intentos, RequestedAt: time.Now(),
	})
}

func (a *almacenOfMentira) inError(number, kind string) {
	a.put(repositories.AIInsight{
		TicketNumber: number, Kind: kind, State: repositories.StateError,
		ErrorKey: puntero(KeyInvalid), RequestedAt: time.Now(),
	})
}

func (a *almacenOfMentira) withText(number, kind, is, in string) {
	a.put(repositories.AIInsight{
		TicketNumber: number, Kind: kind, State: repositories.StateReady,
		TextIs: &is, TextIn: &in, RequestedAt: time.Now(),
	})
}

func (a *almacenOfMentira) put(fila repositories.AIInsight) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.filas[keyOfTest(fila.TicketNumber, fila.Kind)] = fila
}

// The reads the tests make.

func (a *almacenOfMentira) state(number, kind string) string {
	return a.fila(number, kind).State
}

func (a *almacenOfMentira) fila(number, kind string) repositories.AIInsight {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.filas[keyOfTest(number, kind)]
}

func (a *almacenOfMentira) consultas() int {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.lecturas
}

func (a *almacenOfMentira) intentosDones() int {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.intentos
}

func (a *almacenOfMentira) summariesGuardados() int {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.results
}

// fuenteOfMentira stands in for `tickets` in the catch-up: it is who rebuilds the text.
type fuenteOfMentira struct {
	mu      sync.Mutex
	numbers []string
}

func (f *fuenteOfMentira) TextToEngine(number string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.numbers = append(f.numbers, number)

	return "Asunto: ticket " + number, nil
}

func (f *fuenteOfMentira) pedidos() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	copiados := make([]string, len(f.numbers))
	copy(copiados, f.numbers)

	return copiados
}

// ============================================================================
// Helpers
// ============================================================================

// settingsOfTest are the settings of an installation with an engine.
func settingsOfTest(url string) Settings {
	return Settings{
		URL:      url,
		Modelo:   modeloOfTest,
		Context:  4096,
		Palabras: 40,
		Timeout:  2 * time.Second,
		Language: "es",
	}
}

// servicioOfTest mounts the service with an engine and a fake store. Without an engine
// —`engine == nil`— it is an installation that does not have one configured.
func servicioOfTest(t *testing.T, engine *fakeEngine, almacen Store) *Service {
	t.Helper()

	url := ""
	if engine != nil {
		url = engine.URL()
	}

	settings := settingsOfTest(url)

	servicio := newServicio(almacen, settings)
	// Real waits are seconds long: in a test they are shortened, since what is checked is that a
	// retry happens, not how long it waits.
	servicio.baseTimeout = 5 * time.Millisecond

	t.Cleanup(servicio.Stop)

	return servicio
}

// waitFor waits for something to happen, instead of sleeping for a fixed while: the queue works in
// the background and a test that sleeps too much is a test that will fail one day.
func waitFor(t *testing.T, thatExceeds func() bool) {
	t.Helper()

	limit := time.Now().Add(5 * time.Second)
	for time.Now().Before(limit) {
		if thatExceeds() {
			return
		}

		time.Sleep(2 * time.Millisecond)
	}

	t.Fatal("se agotó el tiempo esperando a que el módulo hiciera su trabajo")
}

func keyOfTest(number, kind string) string {
	return trabajo{number: number, kind: Kind(kind)}.key()
}

func puntero(text string) *string { return &text }

// ============================================================================
// The tests
// ============================================================================

func TestValidJSONIsStoredInBothLanguages(t *testing.T) {
	engine := engineThatResponds(t, jsonOfTwoLanguages(expectedSummary, summaryIngles))
	almacen := newAlmacenOfMentira()
	servicio := servicioOfTest(t, engine, almacen)

	servicio.Request(Input{Number: ticketOfTest, Kind: SummaryKind, Text: testText})

	waitFor(t, func() bool { return almacen.state(ticketOfTest, "summary") == repositories.StateReady })

	fila := almacen.fila(ticketOfTest, "summary")
	if textOf(fila.TextIs) != expectedSummary {
		t.Errorf("el español guardado es %q y se esperaba %q", textOf(fila.TextIs), expectedSummary)
	}
	if textOf(fila.TextIn) != expectedSummary {
		t.Errorf("el segundo hueco transitorio es %q y se esperaba el texto global %q", textOf(fila.TextIn), expectedSummary)
	}
	if textOf(fila.Model) != modeloOfTest {
		t.Errorf("el modelo guardado es %q y se esperaba %q", textOf(fila.Model), modeloOfTest)
	}
	if fila.GeneratedAt == nil {
		t.Error("el resumen quedó sin fecha de generación")
	}
	if textOf(fila.ErrorKey) != "" {
		t.Errorf("un resumen listo no lleva clave de error, y lleva %q", textOf(fila.ErrorKey))
	}

	// The engine received the ticket text, which is the only thing it can summarize.
	tasks := engine.tasksDones()
	if len(tasks) != 1 {
		t.Fatalf("el motor recibió %d encargos y se esperaba uno", len(tasks))
	}
	if !strings.Contains(tasks[0].user, subjectOfTest) {
		t.Errorf("el texto que recibió el motor no lleva el asunto del ticket: %q", tasks[0].user)
	}
}

func TestWrappedJSONInCodeBlockIsRescued(t *testing.T) {
	envuelto := "Aquí tienes el resumen:\n```json\n" + jsonOfTwoLanguages(expectedSummary, summaryIngles) +
		"\n```\nEspero que sirva."

	engine := engineThatResponds(t, envuelto)
	almacen := newAlmacenOfMentira()
	servicio := servicioOfTest(t, engine, almacen)

	servicio.Request(Input{Number: ticketOfTest, Kind: LastAction, Text: testText})

	waitFor(t, func() bool { return almacen.state(ticketOfTest, "last_action") == repositories.StateReady })

	fila := almacen.fila(ticketOfTest, "last_action")
	if textOf(fila.TextIs) != expectedSummary || textOf(fila.TextIn) != expectedSummary {
		t.Errorf("el JSON envuelto no se rescató: es=%q en=%q", textOf(fila.TextIs), textOf(fila.TextIn))
	}
}

func TestInvalidResponseLeavesErrorWithItsKey(t *testing.T) {
	engine := engineThatResponds(t, "Pues no sé, depende del ticket.")
	almacen := newAlmacenOfMentira()
	servicio := servicioOfTest(t, engine, almacen)

	servicio.Request(Input{Number: ticketOfTest, Kind: SummaryKind, Text: testText})

	waitFor(t, func() bool { return almacen.state(ticketOfTest, "summary") == repositories.StateError })

	fila := almacen.fila(ticketOfTest, "summary")
	if textOf(fila.ErrorKey) != KeyInvalid {
		t.Errorf("la clave del error es %q y se esperaba %q", textOf(fila.ErrorKey), KeyInvalid)
	}
	if textOf(fila.TextIs) != "" || textOf(fila.TextIn) != "" {
		t.Error("un campo en error no puede quedarse con texto")
	}

	// **It is retried, but not forever**: asking a model that already answered badly again makes
	// sense because it is stochastic, and keeping it in a loop does not (decision 8).
	if veces := engine.veces(); veces != intentosResponse {
		t.Errorf("el motor recibió %d peticiones y se esperaban %d", veces, intentosResponse)
	}
	if fila.Attempts != intentosResponse {
		t.Errorf("el contador de intentos quedó en %d y se esperaba %d", fila.Attempts, intentosResponse)
	}
}

func TestNewTicketLastActionHasFallbackAfterRetry(t *testing.T) {
	engine := engineThatResponds(t, `{"text":"..."}`)
	almacen := newAlmacenOfMentira()
	servicio := servicioOfTest(t, engine, almacen)
	text := "Subject: Error E-451\nDescription: Falla al guardar.\n\nConversation (oldest to newest):\n- Ana (created): "

	servicio.Request(Input{Number: ticketOfTest, Kind: LastAction, Text: text})
	waitFor(t, func() bool { return almacen.state(ticketOfTest, "last_action") == repositories.StateReady })

	fila := almacen.fila(ticketOfTest, "last_action")
	if textOf(fila.TextIs) != "El ticket fue abierto y se describió el problema reportado." {
		t.Fatalf("el fallback de apertura no quedó guardado: %+v", fila)
	}
	if engine.veces() != intentosResponse {
		t.Fatalf("el fallback debe usarse después del reintento: llamadas=%d", engine.veces())
	}
}

func TestEngineThatDoesNotAnswerLeavesWithoutEngineAndDoesNotBlock(t *testing.T) {
	engine := engineThatDoesNotRespond(t)
	almacen := newAlmacenOfMentira()

	settings := settingsOfTest(engine.URL())
	settings.Timeout = 150 * time.Millisecond

	servicio := newServicio(almacen, settings)
	servicio.baseTimeout = 5 * time.Millisecond
	t.Cleanup(servicio.Stop)

	empezado := time.Now()
	servicio.Request(Input{Number: ticketOfTest, Kind: SummaryKind, Text: testText})

	if tardanza := time.Since(empezado); tardanza > 100*time.Millisecond {
		t.Fatalf("Pedir tardó %s: no puede esperar al motor", tardanza)
	}

	waitFor(t, func() bool { return almacen.state(ticketOfTest, "summary") == repositories.StateWithoutEngine })

	fila := almacen.fila(ticketOfTest, "summary")
	if textOf(fila.ErrorKey) != KeyWithoutEngine {
		t.Errorf("la clave del error es %q y se esperaba %q", textOf(fila.ErrorKey), KeyWithoutEngine)
	}
	if fila.Attempts != intentosEngine || engine.veces() != intentosEngine {
		t.Errorf("se intentó %d veces y el motor recibió %d peticiones: se esperaban %d",
			fila.Attempts, engine.veces(), intentosEngine)
	}

	// What was `pending` was already recorded from the first moment: the screen could say it was
	// being written without waiting for anyone.
	if fila.RequestedAt.IsZero() {
		t.Error("el campo no quedó apuntado como pedido")
	}
}

func TestRequestDoesNotBlockEvenIfEngineIsSlow(t *testing.T) {
	engine := newFakeEngine(t, func(int) responseOfMentira {
		return responseOfMentira{
			content: jsonOfTwoLanguages(expectedSummary, summaryIngles),
			timeout: 2 * time.Second,
		}
	})
	almacen := newAlmacenOfMentira()
	servicio := servicioOfTest(t, engine, almacen)

	empezado := time.Now()
	servicio.Request(Input{Number: ticketOfTest, Kind: SummaryKind, Text: testText})
	tardanza := time.Since(empezado)

	if tardanza > 250*time.Millisecond {
		t.Fatalf("Pedir tardó %s: quien crea un ticket no puede esperar al motor", tardanza)
	}

	// And the field was `pending` in the database from the first moment.
	if state := almacen.state(ticketOfTest, "summary"); state != repositories.StatePending {
		t.Errorf("el campo quedó en %q y se esperaba %q", state, repositories.StatePending)
	}
}

func TestTwoTasksAreDifferentAndAreTwoRequests(t *testing.T) {
	engine := engineThatResponds(t, jsonOfTwoLanguages(expectedSummary, summaryIngles))
	almacen := newAlmacenOfMentira()
	servicio := servicioOfTest(t, engine, almacen)

	servicio.Request(Input{Number: ticketOfTest, Kind: SummaryKind, Text: testText})
	servicio.Request(Input{Number: ticketOfTest, Kind: LastAction, Text: testText})

	waitFor(t, func() bool {
		return almacen.state(ticketOfTest, "summary") == repositories.StateReady &&
			almacen.state(ticketOfTest, "last_action") == repositories.StateReady
	})

	tasks := engine.tasksDones()
	if len(tasks) != 2 {
		t.Fatalf("el motor recibió %d encargos y se esperaban dos, uno por campo", len(tasks))
	}
	if tasks[0].system == tasks[1].system {
		t.Error("el encargo del motivo y el de la última acción no pueden ser el mismo texto")
	}
}

func TestTaskPerTicketAndFieldReplacesWaitingOne(t *testing.T) {
	suelta := make(chan struct{})

	engine := newFakeEngine(t, func(veces int) responseOfMentira {
		contestar := responseOfMentira{content: jsonOfTwoLanguages(expectedSummary, summaryIngles)}
		if veces == 1 {
			// The first call stays in flight: whatever is requested meanwhile has to replace the task
			// that is waiting, and must not be queued five times.
			contestar.suelta = suelta
		}

		return contestar
	})

	almacen := newAlmacenOfMentira()

	settings := settingsOfTest(engine.URL())
	settings.Timeout = 5 * time.Second

	servicio := newServicio(almacen, settings)
	servicio.baseTimeout = 5 * time.Millisecond
	t.Cleanup(servicio.Stop)

	servicio.Request(Input{Number: ticketOfTest, Kind: SummaryKind, Text: "Texto de la primera vez"})
	waitFor(t, func() bool { return engine.veces() == 1 })

	for i := 0; i < 5; i++ {
		servicio.Request(Input{
			Number: ticketOfTest,
			Kind:   SummaryKind,
			Text:   fmt.Sprintf("Texto que ya no sirve, %d", i),
		})
	}

	close(suelta)

	waitFor(t, func() bool { return almacen.state(ticketOfTest, "summary") == repositories.StateReady })
	waitFor(t, func() bool { return engine.veces() == 2 })

	if veces := engine.veces(); veces != 2 {
		t.Errorf("el motor recibió %d peticiones y sólo pueden ser dos: la que estaba en vuelo y la que sustituye a las demás", veces)
	}
}

func TestOldResponseDoesNotOverwriteNewerRequest(t *testing.T) {
	suelta := make(chan struct{})
	engine := newFakeEngine(t, func(veces int) responseOfMentira {
		if veces == 1 {
			return responseOfMentira{content: jsonOfTwoLanguages("Resumen antiguo con suficiente contenido.", ""), suelta: suelta}
		}
		return responseOfMentira{content: jsonOfTwoLanguages("Resumen nuevo con la información vigente.", "")}
	})
	almacen := newAlmacenVersionado()
	servicio := servicioOfTest(t, engine, almacen)

	servicio.Request(Input{Number: ticketOfTest, Kind: SummaryKind, Text: "Contexto anterior suficientemente detallado"})
	waitFor(t, func() bool { return engine.veces() == 1 })
	servicio.Request(Input{Number: ticketOfTest, Kind: SummaryKind, Text: "Contexto vigente suficientemente detallado"})
	waitFor(t, func() bool { return almacen.state(ticketOfTest, "summary") == repositories.StateReady })
	close(suelta)
	waitFor(t, func() bool { return engine.veces() == 2 })

	time.Sleep(20 * time.Millisecond)
	if textOf(almacen.fila(ticketOfTest, "summary").TextIs) != "Resumen nuevo con la información vigente." {
		t.Fatalf("una respuesta antigua sobrescribió la revisión vigente: %+v", almacen.fila(ticketOfTest, "summary"))
	}
}

func TestFailureReceivesOnlyOneRecoveryCycle(t *testing.T) {
	engine := engineThatResponds(t, `{"text":"..."}`)
	almacen := newAlmacenVersionado()
	servicio := servicioOfTest(t, engine, almacen)
	servicio.SetFuente(&fuenteOfMentira{})
	servicio.recoveryTimeout = time.Millisecond

	servicio.Request(Input{Number: ticketOfTest, Kind: SummaryKind, Text: testText})
	waitFor(t, func() bool { return almacen.state(ticketOfTest, "summary") == repositories.StateError })

	fila := almacen.fila(ticketOfTest, "summary")
	if fila.RecoveryCount != 1 || engine.veces() != intentosResponse*2 {
		t.Fatalf("la recuperación no fue exactamente un ciclo: fila=%+v llamadas=%d", fila, engine.veces())
	}
}

func TestOfReturnsTwoFieldsOfSeveralTicketsInOneQuery(t *testing.T) {
	almacen := newAlmacenOfMentira()
	almacen.withText(ticketOfTest, "summary", "No puede entrar.", "Cannot sign in.")
	almacen.withText(ticketOfTest, "last_action", "Se pidió una captura.", "A screenshot was requested.")
	almacen.withText(internalTest, "last_action", "Desarrollo lo está mirando.", "Development is on it.")
	almacen.pending("ACME-2026-0043", "summary")

	servicio := servicioOfTest(t, nil, almacen)

	summaries, err := servicio.Of([]string{ticketOfTest, internalTest, "ACME-2026-0043", "ACME-2026-9999"})
	if err != nil {
		t.Fatalf("De devolvió un error: %v", err)
	}

	if len(summaries) != 3 {
		t.Fatalf("el mapa trae %d tickets y se esperaban 3", len(summaries))
	}
	if summaries[ticketOfTest].Summary.Is != "No puede entrar." {
		t.Errorf("el motivo es %q", summaries[ticketOfTest].Summary.Is)
	}
	if summaries[ticketOfTest].LastAction.In != "A screenshot was requested." {
		t.Errorf("la última acción en inglés es %q", summaries[ticketOfTest].LastAction.In)
	}
	if summaries[ticketOfTest].Summary.State != StateReady {
		t.Errorf("el estado del motivo es %q", summaries[ticketOfTest].Summary.State)
	}
	if summaries[internalTest].LastAction.Is != "Desarrollo lo está mirando." {
		t.Errorf("la última acción del interno es %q", summaries[internalTest].LastAction.Is)
	}
	if summaries["ACME-2026-0043"].Summary.State != StatePending {
		t.Error("un campo pendiente se lee con su estado")
	}

	// **One single query** for the whole list, not one per row (decision 9).
	if consultas := almacen.consultas(); consultas != 1 {
		t.Errorf("la lista se leyó en %d consultas y tiene que ser una", consultas)
	}

	// A ticket without a summary does not appear: there is nothing to show and nothing is invented.
	if _, there_is := summaries["ACME-2026-9999"]; there_is {
		t.Error("un ticket sin resumen no puede salir en el mapa")
	}
}

func TestOfWithoutNumbersDoesNotQueryDatabase(t *testing.T) {
	almacen := newAlmacenOfMentira()
	servicio := servicioOfTest(t, nil, almacen)

	summaries, err := servicio.Of(nil)
	if err != nil {
		t.Fatalf("De devolvió un error: %v", err)
	}
	if len(summaries) != 0 {
		t.Errorf("el mapa trae %d tickets y no se pidió ninguno", len(summaries))
	}
	if consultas := almacen.consultas(); consultas != 0 {
		t.Errorf("se preguntó %d veces a la base sin tener nada que preguntar", consultas)
	}
}

func TestWithoutEngineNothingIsQueuedAndFieldStaysWithoutEngine(t *testing.T) {
	almacen := newAlmacenOfMentira()
	servicio := servicioOfTest(t, nil, almacen)

	if servicio.Available() {
		t.Error("sin URL configurada no hay motor disponible")
	}

	servicio.Request(Input{Number: ticketOfTest, Kind: LastAction, Text: testText})

	fila := almacen.fila(ticketOfTest, "last_action")
	if fila.State != repositories.StateWithoutEngine {
		t.Errorf("el campo quedó en %q y se esperaba %q", fila.State, repositories.StateWithoutEngine)
	}
	if textOf(fila.ErrorKey) != KeyWithoutEngine {
		t.Errorf("la clave del error es %q y se esperaba %q", textOf(fila.ErrorKey), KeyWithoutEngine)
	}

	// Nothing was queued and nothing was requested from anyone: the whole application works without
	// an engine.
	servicio.mu.Lock()
	esperando := len(servicio.queue)
	servicio.mu.Unlock()

	if esperando != 0 {
		t.Errorf("la cola tiene %d trabajos y sin motor no puede haber ninguno", esperando)
	}
	if intentos := almacen.intentosDones(); intentos != 0 {
		t.Errorf("se contaron %d intentos y sin motor no se intenta nada", intentos)
	}
}

func TestWithoutEngineListStillReadsAndTicketsKeepTheirLife(t *testing.T) {
	almacen := newAlmacenOfMentira()
	almacen.caido(ticketOfTest, "summary", 1)

	servicio := servicioOfTest(t, nil, almacen)

	// What remains from when there was an engine is still read the same way: the list does not
	// depend on the container being up (decision 2).
	summaries, err := servicio.Of([]string{ticketOfTest})
	if err != nil {
		t.Fatalf("De devolvió un error sin motor: %v", err)
	}
	if summaries[ticketOfTest].Summary.State != StateWithoutEngine {
		t.Errorf("el estado leído es %q y se esperaba %q", summaries[ticketOfTest].Summary.State, StateWithoutEngine)
	}

	// And without an engine there is nothing to resume.
	servicio.Retomar()
	if almacen.summariesGuardados() != 0 {
		t.Error("sin motor no se puede haber escrito ningún resumen")
	}
}

func TestResumeRequestsItsOwnAndForgetsWhatIsInError(t *testing.T) {
	engine := engineThatResponds(t, jsonOfTwoLanguages(expectedSummary, summaryIngles))
	almacen := newAlmacenOfMentira()

	// What was left unfinished when the backend shut down, and what is already decided.
	almacen.pending("ACME-2026-0001", "summary")
	almacen.pending("ACME-2026-0002", "last_action")
	almacen.caido("ACME-2026-0003", "summary", 1)
	almacen.inError("ACME-2026-0004", "summary")
	almacen.caido("ACME-2026-0005", "summary", intentosEngine)

	fuente := &fuenteOfMentira{}

	servicio := servicioOfTest(t, engine, almacen)
	servicio.SetFuente(fuente)

	servicio.Retomar()

	waitFor(t, func() bool { return almacen.summariesGuardados() == 3 })

	if veces := engine.veces(); veces != 3 {
		t.Errorf("el motor recibió %d peticiones y se esperaban 3", veces)
	}
	if pedidos := fuente.pedidos(); len(pedidos) != 3 {
		t.Errorf("se volvió a armar el texto de %d tickets y se esperaban 3", len(pedidos))
	}

	// **What is in `error` is not retried by itself**, and neither is a field that exhausted its
	// attempts: restarting the backend cannot be the way to bypass the cap (decisions 8 and 10).
	if state := almacen.state("ACME-2026-0004", "summary"); state != repositories.StateError {
		t.Errorf("el campo en error quedó en %q", state)
	}
	if state := almacen.state("ACME-2026-0005", "summary"); state != repositories.StateWithoutEngine {
		t.Errorf("el campo que agotó sus intentos quedó en %q", state)
	}
}

func TestResumeWithoutTextBuilderLosesNothing(t *testing.T) {
	engine := engineThatResponds(t, jsonOfTwoLanguages(expectedSummary, summaryIngles))
	almacen := newAlmacenOfMentira()
	almacen.pending(ticketOfTest, "summary")

	servicio := servicioOfTest(t, engine, almacen)

	// Without a source the task cannot be rebuilt, and what existed stays as it was: `pending`, so
	// the next start's catch-up picks it up.
	servicio.Retomar()

	if veces := engine.veces(); veces != 0 {
		t.Errorf("se le pidieron %d resúmenes al motor sin poder armar su texto", veces)
	}
	if state := almacen.state(ticketOfTest, "summary"); state != repositories.StatePending {
		t.Errorf("el campo quedó en %q y se esperaba %q", state, repositories.StatePending)
	}
}

func TestAvailableSaysWhetherEngineResponds(t *testing.T) {
	almacen := newAlmacenOfMentira()

	withEngine := servicioOfTest(t, engineThatResponds(t, jsonOfTwoLanguages("Uno", "One")), almacen)
	if !withEngine.Available() {
		t.Error("un motor que responde tiene que estar disponible")
	}

	withoutEngine := servicioOfTest(t, nil, almacen)
	if withoutEngine.Available() {
		t.Error("sin URL configurada no hay motor disponible")
	}

	// An engine that does not respond is not available, even if a URL is set: "available" is what
	// is happening now and not what the configuration says.
	apagado := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := apagado.URL
	apagado.Close()

	settings := settingsOfTest(url)
	settings.Timeout = time.Second

	caido := newServicio(almacen, settings)
	t.Cleanup(caido.Stop)

	if caido.Available() {
		t.Error("un motor que no responde no puede estar disponible")
	}
}

func TestStopClosesQueueWithoutWaitingForEngine(t *testing.T) {
	engine := engineThatDoesNotRespond(t)
	almacen := newAlmacenOfMentira()

	settings := settingsOfTest(engine.URL())
	// An engine that hangs forever: shutdown cannot keep waiting for it.
	settings.Timeout = 30 * time.Second

	servicio := newServicio(almacen, settings)
	servicio.baseTimeout = 5 * time.Millisecond

	servicio.Request(Input{Number: ticketOfTest, Kind: SummaryKind, Text: testText})
	waitFor(t, func() bool { return engine.veces() >= 1 })

	empezado := time.Now()
	servicio.Stop()

	if tardanza := time.Since(empezado); tardanza > time.Second {
		t.Errorf("Parar tardó %s: tiene que cortar la llamada en vuelo", tardanza)
	}

	// Stopping twice does not crash, and requesting something after stopping does not either: the
	// backend shuts down without anything breaking along the way.
	servicio.Stop()
	servicio.Request(Input{Number: ticketOfTest, Kind: LastAction, Text: testText})
}

func TestWordLimitIsPreservedEvenIfModelExceedsIt(t *testing.T) {
	largo := strings.TrimSpace(strings.Repeat("palabra ", 200))

	engine := engineThatResponds(t, jsonOfTwoLanguages(largo, largo))
	almacen := newAlmacenOfMentira()

	settings := settingsOfTest(engine.URL())
	settings.Palabras = 20

	servicio := newServicio(almacen, settings)
	servicio.baseTimeout = 5 * time.Millisecond
	t.Cleanup(servicio.Stop)

	servicio.Request(Input{Number: ticketOfTest, Kind: SummaryKind, Text: testText})

	waitFor(t, func() bool { return almacen.state(ticketOfTest, "summary") == repositories.StateReady })

	fila := almacen.fila(ticketOfTest, "summary")
	if palabras := len(strings.Fields(textOf(fila.TextIs))); palabras > 20 {
		t.Errorf("el resumen guardado tiene %d palabras y el tope es 20", palabras)
	}
	if !strings.HasSuffix(textOf(fila.TextIs), "…") {
		t.Error("lo que se corta tiene que decirse con unos puntos suspensivos")
	}
}

func TestEngineReceivesAnchorsAndEndOfText(t *testing.T) {
	engine := engineThatResponds(t, jsonOfTwoLanguages(expectedSummary, summaryIngles))
	almacen := newAlmacenOfMentira()
	servicio := servicioOfTest(t, engine, almacen)

	// The structured header and the recent end are not lost; the old conversation in the middle is
	// what gives up space.
	text := "[TARGET_LAST_EVENT] comentario\nPRINCIPIO: datos base del objetivo\n" + strings.Repeat("relleno que hace bulto\n", 400) +
		"Última acción: se pidió una captura"

	servicio.Request(Input{Number: ticketOfTest, Kind: SummaryKind, Text: text})

	waitFor(t, func() bool { return almacen.state(ticketOfTest, "summary") == repositories.StateReady })

	enviado := engine.tasksDones()[0].user

	if !strings.Contains(enviado, "[TARGET_LAST_EVENT] comentario") || !strings.Contains(enviado, "PRINCIPIO") {
		t.Error("al motor no le llegaron las anclas y los datos base del objetivo")
	}
	if !strings.Contains(enviado, "Última acción: se pidió una captura") {
		t.Errorf("al motor no le llegó el final del texto: %q", enviado[len(enviado)-80:])
	}
}

// The request body is what makes the model answer the requested JSON, and it is measured against
// the real engine: `response_format` **plus** the requirement in the user message. If either of the
// two fails, the model makes up the keys.
func TestRequestCarriesResponseFormatTemperatureAndPieceLimit(t *testing.T) {
	engine := engineThatResponds(t, jsonOfTwoLanguages(expectedSummary, summaryIngles))
	almacen := newAlmacenOfMentira()

	settings := settingsOfTest(engine.URL())
	settings.Palabras = 60

	servicio := newServicio(almacen, settings)
	servicio.baseTimeout = 5 * time.Millisecond
	t.Cleanup(servicio.Stop)

	servicio.Request(Input{Number: ticketOfTest, Kind: SummaryKind, Text: testText})
	waitFor(t, func() bool { return almacen.state(ticketOfTest, "summary") == repositories.StateReady })

	peticion := engine.peticionHecha()

	if peticion.ResponseFormat.Type != "json_object" {
		t.Errorf("no se está pidiendo el JSON como tal: response_format=%q", peticion.ResponseFormat.Type)
	}
	if peticion.Temperature != temperatura {
		t.Errorf("la temperatura es %v y tiene que ser %v", peticion.Temperature, temperatura)
	}
	// With 60 words, 400 pieces: plenty of margin, but without exceeding half the window.
	if peticion.MaxTokens < 400 {
		t.Errorf("el tope de piezas es %d y con 60 palabras no puede bajar de 400", peticion.MaxTokens)
	}
	if peticion.MaxTokens > settings.Context/2 {
		t.Errorf("el tope de piezas es %d y no puede pasar de media ventana (%d)", peticion.MaxTokens, settings.Context/2)
	}
	if peticion.Model != modeloOfTest {
		t.Errorf("el modelo pedido es %q y se esperaba %q", peticion.Model, modeloOfTest)
	}
	if len(peticion.Messages) != 2 || peticion.Messages[0].Role != "system" || peticion.Messages[1].Role != "user" {
		t.Errorf("la conversación no es la de dos papeles: %+v", peticion.Messages)
	}
}

// The task carries the word cap and **the exact object template**, and it carries it in the user
// message, at the end: it is the last thing the model reads before writing.
func TestTaskCarriesLanguageAndRequestedFormat(t *testing.T) {
	engine := engineThatResponds(t, jsonOfTwoLanguages(expectedSummary, summaryIngles))
	almacen := newAlmacenOfMentira()

	settings := settingsOfTest(engine.URL())
	settings.Palabras = 25

	servicio := newServicio(almacen, settings)
	servicio.baseTimeout = 5 * time.Millisecond
	t.Cleanup(servicio.Stop)

	servicio.Request(Input{Number: ticketOfTest, Kind: SummaryKind, Text: testText})
	waitFor(t, func() bool { return almacen.state(ticketOfTest, "summary") == repositories.StateReady })

	task := engine.tasksDones()[0]

	if !strings.Contains(task.user, "Write only in Spanish") || !strings.Contains(task.user, `{"text":"..."}`) {
		t.Errorf("el encargo no exige el idioma global y el objeto exacto: %q", task.user)
	}
	// The ticket text comes before the requirement: first the ticket is given, then the format is
	// requested.
	if !strings.HasPrefix(task.user, subjectOfTest) {
		t.Errorf("el encargo tendría que empezar por el texto del ticket: %q", task.user[:60])
	}
	if !strings.Contains(task.system, "DE QUÉ VA EL TICKET") {
		t.Errorf("el mensaje de sistema no dice el oficio: %q", task.system)
	}
}
