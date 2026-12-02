// Package services is the ai module: the two summaries written by the artificial intelligence
// engine —**the ticket reason** and **its last action**— in the global language
// (docs/modules/ai.md).
//
// The engine lives in a separate container and **may be down**: that is why everything is requested
// in the background, with an in-memory queue and retries, and nothing this module does keeps whoever
// opens, comments on or moves a ticket waiting. **The whole application works without an engine**:
// that is the condition that rules over the others (decision 2).
package services

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"catalina-support/backend/modules/ai/repositories"

	"github.com/juanky-estevez/go-logs"
)

// Kind is the field requested from the engine. **One per call**: "Summary" and "Last action" are
// different tasks and are two requests (docs/modules/ai.md, decision 7).
type Kind string

const (
	// SummaryKind is what the ticket is about.
	SummaryKind Kind = "summary"
	// LastAction is what happened last.
	LastAction Kind = "last_action"
)

// State is where a field has ended up.
type State string

const (
	StatePending State = "pending"
	StateReady   State = "ready"
	StateError   State = "error"
	// StateWithoutEngine: an engine is configured but does not answer. **It is not the same as
	// `error`**: one is a downed container and the other a model that answered badly
	// (docs/modules/ai.md, decision 8).
	StateWithoutEngine State = "no_engine"
)

// The module error keys, with the code each one gets. They are stored in the field row so the screen
// can say what happened without making anything up.
const (
	// KeyWithoutEngine is an engine that does not answer.
	KeyWithoutEngine = "ai.unavailable"
	// KeyInvalid is a response that is not valid.
	KeyInvalid = "ai.invalid"
)

// The two failures, as errors, so they can be told apart inside the module.
var (
	ErrWithoutEngine   = errors.New(KeyWithoutEngine)
	ErrResponseInvalid = errors.New(KeyInvalid)
	errLanguageInvalid = errors.New("la respuesta no está en el idioma global")
)

// Input is the task given to the engine: a ticket, a field and the already assembled text.
type Input struct {
	Number string
	Kind   Kind
	// Text is assembled by `tickets`, which is who has the ticket: subject, description, attachments
	// by their name, and the conversation, already in plain text (docs/modules/ai.md, section 3).
	Text string
}

// Summary is what exists for a field. Text and Language are the current global-language contract;
// Is and In only allow reading rows created before the update.
type Summary struct {
	State      State
	Text       string
	Language   string
	Is         string
	In         string
	ErrorKey   string
	GeneradoIn time.Time
}

// TwoSummaries are the two fields of a ticket.
type TwoSummaries struct {
	Summary    Summary
	LastAction Summary
}

// Settings is what the module needs to know about the engine.
type Settings struct {
	// Engine URL, for example `http://catalina_support_ai:8080`. **Empty means "this installation
	// has no engine"**, and with that nothing is queued and everything else works the same
	// (decision 2).
	URL string
	// Model used for requests, so each text knows what generated it.
	Modelo string
	// Context is the model window, in pieces: it bounds what can be requested as a response.
	Context int
	// Palabras is the cap for each text. It is requested from the engine and, if exceeded, trimmed.
	Palabras int
	// Timeout is the maximum time of **one** engine call.
	Timeout                                                    time.Duration
	Mode, Provider, AuthType, AuthHeader, Credential, Language string
}

// Configurado says whether there is an engine to ask.
//
// It is not a failure that there is none: it is an installation that does not have one configured,
// and that is the main condition of this module (docs/modules/ai.md, decision 2).
func (a Settings) Configurado() bool { return strings.TrimSpace(a.URL) != "" }

// AIData is **the AI engine as reported by the installation configuration**: its address, its model
// and whether one is configured.
//
// It is a type of this module on purpose: the configuration is declared by `settings` and is not
// imported here, because one module does not import another. The wiring translates from one to the
// other (docs/architecture.md, section 4).
type AIData struct {
	URL    string
	Modelo string
	// There_is set to false means "this installation has no engine": the environment fallback is
	// used.
	There_is                                                   bool
	Mode, Provider, AuthType, AuthHeader, Credential, Language string
}

// Configuration is what this module needs from the installation configuration: **the engine**.
//
// It is declared here, in whoever uses it, and is implemented by the `settings` module; it is wired
// in `main.go`. It is read **on every request**, not at startup: changing the address or model from
// Settings has to work without restarting anything (docs/modules/ai.md).
type Configuration interface {
	AI() (AIData, error)
}

// The factory values for whatever is not set, so an incomplete configuration does not leave the
// module without knowing how long to wait.
const (
	palabrasOfFabrica = 40
	factoryContext    = 4096
	// The timeout of an engine call, measured against the real engine without a GPU: it reads at
	// ~24 pieces per second, so **a 6,000-character ticket alone takes about 82 seconds**, and it
	// writes at 5-9 pieces per second: a long call reaches 95-100 seconds. With 30 seconds a working
	// engine would be considered down, and the field would stay in `no_engine` for no reason.
	factoryTimeout = 240 * time.Second

	// The attempts for an engine that does not answer and for a response with an invalid format.
	intentosEngine = 3
	// Language is validated separately: local and own server get a single reinforced retry, and a
	// paid provider none.
	intentosResponse = 2

	// The wait between attempts for a downed engine, which grows with each one: 2 s, 4 s.
	factoryBaseTimeout = 2 * time.Second
	// Recovery is another cycle, not another immediate attempt. Ten seconds allow an overloaded
	// engine to finish the previous task without turning the module into periodic polling.
	factoryRecoveryTimeout = 10 * time.Second

	// The time of the "is the engine there?" check: asking it cannot leave a screen hanging.
	checkTimeout = 3 * time.Second

	// The time of the Settings connection test: the same, and shorter than a real call, because
	// whoever requests it is looking at a screen.
	esperaOfTheTest = 3 * time.Second

	// **Two workers**, because the engine is the expensive part: without a queue, ten consecutive
	// comments would request ten summaries at once from a model that serves one at a time
	// (docs/modules/ai.md, section 6).
	trabajadores = 2
)

// Fuente is whoever knows **how to rebuild a ticket's text**.
//
// It is needed for the startup catch-up: `Request` receives the text already made and does not store
// it —ticket text is not stored in the summaries table—, so on restart it has to be asked again to
// whoever assembled it, which is `tickets`. It is declared here, in whoever uses it, and `tickets`
// implements it without knowing it exists: the same shape as `Accounts`, `Mailer` and `Insights`
// (docs/architecture.md, section 4).
type Fuente interface {
	TextToEngine(number string) (string, error)
}

// Store is what the service needs from the database: the same methods as the module repository,
// behind an interface so the queue, retries and states can be tested without a real database.
type Store interface {
	MarkPending(number, kind string) error
	SaveResult(number, kind, is, in, modelo string, generadoIn time.Time) error
	MarkError(number, kind, key string) error
	MarkWithoutEngine(number, kind, key string) error
	UploadIntentos(number, kind string) error
	ByNumbers(numbers []string) ([]repositories.AIInsight, error)
	Pending(maxIntentos int) ([]repositories.AIInsight, error)
}

// Service is the module: the queue, the workers and the engine.
type Service struct {
	store    Store
	settings Settings
	engine   *engine

	// configuration provides **the engine configured in the installation**. It is optional: without
	// it, the environment settings are used, which is what existed before. It is read on every
	// request, not at startup.
	configuration Configuration

	// The queue lives **in memory** and is lost on restart: that is why the catch-up exists
	// (docs/modules/ai.md, decision 10). It is keyed by (ticket, field) so requesting the same thing
	// twice does not queue it twice.
	mu       sync.Mutex
	queue    map[string]trabajo
	notice   chan struct{}
	stop     chan struct{}
	closed   bool
	inMarcha sync.WaitGroup

	// The context of engine calls: cancelling it cuts off the one in flight, so `Stop` does not have
	// to wait for a slow engine to answer.
	ctx    context.Context
	apagar context.CancelFunc

	// fuente may be nil: without it the catch-up cannot rebuild the task.
	fuente Fuente

	// esperaBase is the wait between attempts for a downed engine. It lives here, and not in a
	// constant, so tests do not have to wait real seconds.
	baseTimeout     time.Duration
	recoveryTimeout time.Duration

	now func() time.Time
}

// NewService builds the service and **starts the queue**: the two workers begin listening from here,
// and `Stop` shuts them down.
func NewService(repositorio *repositories.AIRepository, settings Settings) *Service {
	return newServicio(repositorio, settings)
}

// nuevoServicio is the same constructor with the store behind an interface: it is the one used by
// tests.
func newServicio(repositorio Store, settings Settings) *Service {
	settings = withValuesOfFabrica(settings)

	ctx, apagar := context.WithCancel(context.Background())

	servicio := &Service{
		store:           repositorio,
		settings:        settings,
		engine:          newEngine(settings.Timeout),
		queue:           make(map[string]trabajo),
		notice:          make(chan struct{}, 1),
		stop:            make(chan struct{}),
		ctx:             ctx,
		apagar:          apagar,
		baseTimeout:     factoryBaseTimeout,
		recoveryTimeout: factoryRecoveryTimeout,
		now:             time.Now,
	}

	for i := 0; i < trabajadores; i++ {
		servicio.inMarcha.Add(1)
		go servicio.trabajador()
	}

	return servicio
}

// SetFuente hooks up whoever rebuilds a ticket's text. It is called at startup, before `Retomar`, and
// is optional: without a source, the catch-up can only report how many fields were left unfinished.
func (s *Service) SetFuente(fuente Fuente) { s.fuente = fuente }

// SetSettings hooks up where the engine comes from: **the installation configuration**, with the
// environment fallback that `Settings` already provides. It is called at startup and does not need to
// be called again: the module rereads it on every request (docs/modules/ai.md).
func (s *Service) SetSettings(configuration Configuration) { s.configuration = configuration }

// settingsOfNow resolves the engine with whatever the configuration says **right now**.
//
// If there is no configuration, or it has no engine set, or it cannot be read, it returns the
// environment settings: they are the fallback for an installation that was already configured that
// way. A failed read cannot leave without an engine someone who had one.
func (s *Service) settingsOfNow() Settings {
	settings := s.settings
	if s.configuration == nil {
		return settings
	}

	data, err := s.configuration.AI()
	if err != nil || !data.There_is {
		return settings
	}

	settings.URL = strings.TrimSpace(data.URL)
	if modelo := strings.TrimSpace(data.Modelo); modelo != "" {
		settings.Modelo = modelo
	}
	settings.Provider = data.Provider
	settings.Mode = data.Mode
	settings.AuthType = data.AuthType
	settings.AuthHeader = data.AuthHeader
	settings.Credential = data.Credential
	settings.Language = data.Language

	return settings
}

// Request records a task and **returns immediately**: it does not wait for the engine
// (docs/modules/ai.md, decision 2).
//
// It can be called from anywhere and as many times as needed. A new task for the same ticket and
// field **replaces the one that was waiting**: the old text is no longer useful, and the field is
// written again in its same row (decision 4).
func (s *Service) Request(input Input) {
	if input.Number == "" {
		return
	}
	if input.Kind != SummaryKind && input.Kind != LastAction {
		logs.LogWarning("el módulo ai recibió un campo que no conoce: " + string(input.Kind))
		return
	}
	if strings.TrimSpace(input.Text) == "" {
		// Without text there is nothing to summarize: requesting it would be asking the model to make
		// up the ticket.
		logs.LogWarning("no hay texto que resumir para el ticket " + input.Number + " (" + string(input.Kind) + ")")
		return
	}

	// The `pending` state is recorded **before** queueing: if the backend shuts down between the two
	// things, the row is already recorded so the startup catch-up picks it up (decision 10).
	generacion, err := s.markPending(input.Number, input.Kind)
	if err != nil {
		logs.LogError("no se pudo apuntar el resumen pendiente del ticket " + input.Number + ": " + err.Error())
		return
	}

	// Without a configured engine the revision is marked as failed, but the ticket keeps working. A
	// later configuration and the recovery sweep will be able to pick it up once.
	if !s.settingsOfNow().Configurado() {
		s.failOrRecover(trabajo{number: input.Number, kind: input.Kind, text: input.Text, generacion: generacion}, StateWithoutEngine, KeyWithoutEngine)
		return
	}

	s.enqueue(trabajo{number: input.Number, kind: input.Kind, text: input.Text, generacion: generacion})
}

func (s *Service) markPending(number string, kind Kind) (int64, error) {
	if versionado, ok := s.store.(interface {
		MarkPendingWithGeneracion(string, string) (int64, error)
	}); ok {
		return versionado.MarkPendingWithGeneracion(number, string(kind))
	}
	return 0, s.store.MarkPending(number, string(kind))
}

// Of returns what exists for those tickets, **in a batch**: one query per page and not one per row
// (docs/modules/ai.md, decision 9).
//
// Only fields that have a row come out. A ticket that has never requested a summary —one from
// before the engine existed— does not appear in the map, and whoever reads it will know there is
// nothing.
func (s *Service) Of(numbers []string) (map[string]TwoSummaries, error) {
	summaries := make(map[string]TwoSummaries, len(numbers))
	if len(numbers) == 0 {
		return summaries, nil
	}

	filas, err := s.store.ByNumbers(numbers)
	if err != nil {
		return nil, err
	}

	for _, fila := range filas {
		two := summaries[fila.TicketNumber]

		summary := Summary{
			State:    State(fila.State),
			Is:       textOf(fila.TextIs),
			In:       textOf(fila.TextIn),
			ErrorKey: textOf(fila.ErrorKey),
		}
		if fila.Text != nil {
			summary.Text = *fila.Text
			summary.Language = textOf(fila.Language)
		} else if summary.Is != "" || summary.In != "" {
			// Read compatibility during the update: the global language decides which of the two
			// previous columns comes out through the new contract.
			summary.Language = s.settingsOfNow().Language
			if summary.Language == "en" {
				summary.Text = summary.In
			} else {
				summary.Text = summary.Is
			}
		}
		if fila.GeneratedAt != nil {
			summary.GeneradoIn = *fila.GeneratedAt
		}
		// A previous result is not presented as current during a regeneration or after a failure.
		// The row may keep it for diagnosis, but the contract delivers text only in the `ready`
		// state and the interface represents the rest with a dash.
		if summary.State != StateReady {
			summary.Text = ""
			summary.Is = ""
			summary.In = ""
		}

		switch Kind(fila.Kind) {
		case SummaryKind:
			two.Summary = summary
		case LastAction:
			two.LastAction = summary
		}

		summaries[fila.TicketNumber] = two
	}

	return summaries, nil
}

// Retomar is the startup catch-up: the queue lives in memory and is lost on restart, so whatever was
// left unfinished is requested again (docs/modules/ai.md, decision 10).
//
// Pending items continue their revision. Errors from before the recovery contract receive a single
// persisted additional cycle; restarting cannot reset that limit.
func (s *Service) Retomar() {
	settings := s.settingsOfNow()
	if !settings.Configurado() {
		logs.LogInfo("el motor de IA no está configurado: no hay nada que retomar")
		return
	}
	if s.fuente == nil {
		logs.LogWarning("no hay quién vuelva a armar el contexto de los resúmenes pendientes")
		return
	}
	queued := make(map[string]bool)

	// One batch per start also includes tickets that did not have a row yet. Each class keeps its own
	// version: this amendment regenerates Summary without regenerating a Last action that is already
	// current.
	if fuenteCompleta, okFuente := s.fuente.(interface{ NumbersToRegenerateInsights() ([]string, error) }); okFuente {
		if versiones, okStore := s.store.(interface {
			NumbersWithCurrentInsight(string, int) ([]string, error)
		}); okStore {
			all, errorAll := fuenteCompleta.NumbersToRegenerateInsights()
			if errorAll != nil {
				logs.LogError("no se pudo enumerar los tickets para regenerar sus insights")
			} else {
				clases := []struct {
					kind    Kind
					version int
				}{{SummaryKind, repositories.SummaryContextVersion}, {LastAction, repositories.LastActionContextVersion}}
				for _, clase := range clases {
					currentItems, errorVigentes := versiones.NumbersWithCurrentInsight(string(clase.kind), clase.version)
					if errorVigentes != nil {
						logs.LogError("no se pudo preparar la regeneración de " + string(clase.kind))
						continue
					}
					already := make(map[string]bool, len(currentItems))
					for _, number := range currentItems {
						already[number] = true
					}
					pedidosVersion := 0
					for _, number := range all {
						if already[number] || pedidosVersion >= 200 {
							continue
						}
						text, errorText := s.fuente.TextToEngine(number)
						generacion, errorPending := s.markPending(number, clase.kind)
						if errorText != nil || errorPending != nil {
							continue
						}
						s.enqueue(trabajo{number: number, kind: clase.kind, text: text, generacion: generacion})
						queued[number+"\x00"+string(clase.kind)] = true
						pedidosVersion++
					}
					if pedidosVersion > 0 {
						logs.LogInfo("puesta al día de contexto: se encolaron " + strconv.Itoa(pedidosVersion) + " campos " + string(clase.kind))
					}
				}
			}
		}
	}

	pending, err := s.store.Pending(intentosEngine)
	if err != nil {
		logs.LogError("no se pudieron leer los resúmenes que quedaron a medias: " + err.Error())
		return
	}
	if len(pending) == 0 {
		logs.LogInfo("no hay resúmenes a medias que retomar")
	}

	pedidos := 0
	for _, fila := range pending {
		if queued[fila.TicketNumber+"\x00"+fila.Kind] {
			continue
		}
		text, err := s.fuente.TextToEngine(fila.TicketNumber)
		if err != nil {
			logs.LogWarning("no se pudo armar el texto del ticket " + fila.TicketNumber + " para retomar su resumen")
			continue
		}

		trabajoRetomado := trabajo{number: fila.TicketNumber, kind: Kind(fila.Kind), text: text, generacion: fila.Generation, recuperacion: fila.RecoveryCount > 0, noBefore: timeOfRetry(fila)}
		if trabajoRetomado.noBefore.IsZero() {
			s.enqueue(trabajoRetomado)
		} else {
			s.programar(trabajoRetomado)
		}
		pedidos++
	}

	// A single catch-up collects errors from the previous contract. `recovery_count` makes the sweep
	// idempotent even if the backend restarts halfway through.
	if recuperables, ok := s.store.(interface {
		ErrorsToRecover(int) ([]repositories.AIInsight, error)
		PrepararRecuperacion(string, string, int64, time.Time) (int64, bool, error)
	}); ok {
		filas, errorFilas := recuperables.ErrorsToRecover(200)
		if errorFilas != nil {
			logs.LogError("no se pudieron leer los resúmenes fallidos para recuperarlos")
		} else {
			for _, fila := range filas {
				noBefore := s.now().Add(s.recoveryTimeout)
				nueva, preparada, errorPreparar := recuperables.PrepararRecuperacion(fila.TicketNumber, fila.Kind, fila.Generation, noBefore)
				if errorPreparar != nil || !preparada {
					continue
				}
				s.programar(trabajo{number: fila.TicketNumber, kind: Kind(fila.Kind), generacion: nueva, recuperacion: true, noBefore: noBefore})
				pedidos++
			}
		}
	}

	logs.LogInfo("puesta al día del motor de IA: se vuelven a pedir " + strconv.Itoa(pedidos) + " resúmenes")
}

func timeOfRetry(fila repositories.AIInsight) time.Time {
	if fila.RetryAt != nil {
		return *fila.RetryAt
	}
	return time.Time{}
}

// Available says whether an engine is configured **and responds**.
//
// It actually asks, with a short timeout: a downed engine is not noticed until something is
// requested from it, and "available" has to mean what is happening now, not what the configuration
// says. The address comes from the configuration **right now**, so changing it in Settings takes
// effect instantly.
func (s *Service) Available() bool {
	settings := s.settingsOfNow()
	if !settings.Configurado() {
		return false
	}

	return s.engine.available(s.ctx, settings)
}

// Configurado reports whether there is an effective engine without making any network request. A
// temporary outage does not change this answer: the interface uses this condition to offer the
// writing aid and lets the attempt show the error inside its modal.
func (s *Service) Configurado() bool { return s.settingsOfNow().Configurado() }

// Translate translates an administrative text, such as an email template, with the active
// configuration. Protected placeholders are prepared and validated by the module that knows the
// template.
func (s *Service) Translate(text, language string) (string, error) {
	settings := s.settingsOfNow()
	if !settings.Configurado() {
		return "", ErrWithoutEngine
	}
	settings.Language = language
	// A template can be considerably longer than a summary. The context still sets the real limit;
	// this cap keeps it from being trimmed to the forty words used for tickets.
	settings.Palabras = 2000
	ctx, cancelar := context.WithTimeout(context.Background(), settings.Timeout)
	defer cancelar()
	system := "Translate the supplied email template faithfully. Preserve every protected token exactly, including its position. Return no explanations."
	if language == "es" {
		system = "Traduce fielmente la plantilla de correo proporcionada. Conserva exactamente cada marcador protegido, incluida su posición. No devuelvas explicaciones."
	}
	traducido, _, err := s.engine.requestGlobal(ctx, settings, task{
		system: system,
		text:   text,
	})
	return traducido, err
}

// ImproveWriting reviews a draft already authorized by the module that knows the ticket. It stores
// neither input nor output: it returns plain text so the person can review it before deciding
// whether to use it.
type ResultWriting struct {
	Text string
}

func (s *Service) ImproveWriting(draft, propuestaPrevious, recipient, kind, language string) (ResultWriting, error) {
	settings := s.settingsOfNow()
	if !settings.Configurado() {
		return ResultWriting{}, ErrWithoutEngine
	}
	settings.Language = language
	settings.Palabras = 2000

	clase := "main support ticket"
	if kind == "internal" {
		clase = "internal ticket between Support and Development"
	}
	system := "Rewrite the supplied support message as a clear, natural and professional response in the same language as the draft. Write 2 or 3 complete sentences, normally 25 to 60 words. State what the technician did or found, politely ask the user to verify the result using 'please' when appropriate, and explain what to do if the issue continues. Substantially reorganize and expand informal wording while preserving every fact, name, number and technical detail. Never invent completed work, results or commitments. Do not force a greeting or sign-off. Use the recipient name only when natural. Return only plain text without Markdown, HTML, mentions or explanations."
	prompt := "Example draft: restarted the router and it seems okay, check if it fails again.\nExample response: We restarted the router and its connection now appears to be operating normally. Please verify that you can connect successfully, and let us know if the issue returns so we can continue investigating.\n\nDraft:\n" + draft + "\n\nRecipient name: " + recipient + "\nTicket type: " + clase
	if propuestaPrevious != "" {
		prompt += "\n\nPrevious proposal to avoid:\n" + propuestaPrevious + "\n\nWrite a clearly different paraphrase of the draft. Keep the draft as the source of truth; do not paraphrase the previous proposal."
	}
	if language == "es" {
		clase = "ticket principal de soporte"
		if kind == "internal" {
			clase = "ticket interno entre Soporte y Desarrollo"
		}
		system = "Reescribe el mensaje de soporte como una respuesta clara, natural y profesional en el mismo idioma del borrador. Escribe 2 o 3 oraciones completas, normalmente entre 25 y 60 palabras. Explica qué hizo o encontró el técnico, pide cortésmente al usuario que compruebe el resultado usando «por favor» cuando corresponda e indica qué hacer si el problema continúa. Reorganiza y amplía de forma sustancial una redacción informal, conservando cada hecho, nombre, número y detalle técnico. Nunca inventes trabajos realizados, resultados ni compromisos. No fuerces saludo ni despedida. Usa el nombre del destinatario sólo si resulta natural. Devuelve únicamente texto plano sin Markdown, HTML, menciones ni explicaciones."
		prompt = "Borrador de ejemplo: reiniciamos el router y parece funcionar, revisa si vuelve a fallar.\nRespuesta de ejemplo: Reiniciamos el router y, por el momento, la conexión parece funcionar correctamente. Por favor, comprueba que puedes conectarte y avísanos si el problema vuelve a presentarse para que podamos continuar investigando.\n\nBorrador:\n" + draft + "\n\nNombre del destinatario: " + recipient + "\nTipo de ticket: " + clase
		if propuestaPrevious != "" {
			prompt += "\n\nPropuesta anterior que debes evitar:\n" + propuestaPrevious + "\n\nRedacta una paráfrasis claramente distinta del borrador. Conserva el borrador como fuente de verdad; no parafrasees la propuesta anterior."
		}
	}
	for intento := 0; intento < 2; intento++ {
		attemptText := prompt
		if intento == 1 {
			attemptText += "\n\nYour previous answer failed the quality requirements. Produce 2 or 3 complete professional sentences with a substantially different structure and enough detail. When the draft asks the user to check or report back, include a polite request with 'please' and a clear next step if the issue continues. Preserve exactly the same facts and do not invent any."
			if language == "es" {
				attemptText += "\n\nLa respuesta anterior no cumplió los requisitos de calidad. Produce 2 o 3 oraciones profesionales completas, con una estructura claramente distinta y suficiente desarrollo. Cuando el borrador pide comprobar o informar el resultado, incluye una petición cortés con «por favor» y un siguiente paso claro si el problema continúa. Conserva exactamente los mismos hechos y no inventes ninguno."
			}
		}
		ctx, cancelar := context.WithTimeout(context.Background(), settings.Timeout)
		mejorado, _, err := s.engine.requestGlobal(ctx, settings, task{system: system, text: attemptText})
		cancelar()
		if err != nil {
			return ResultWriting{}, err
		}
		mejorado = strings.TrimSpace(mejorado)
		if mejorado == "" {
			return ResultWriting{}, ErrResponseInvalid
		}
		if writingProfesionalValid(draft, propuestaPrevious, mejorado) {
			return ResultWriting{Text: mejorado}, nil
		}
		if intento == 1 {
			return ResultWriting{}, ErrResponseInvalid
		}
	}
	return ResultWriting{}, ErrResponseInvalid
}

func writingProfesionalValid(draft, previous, proposal string) bool {
	proposal = strings.TrimSpace(proposal)
	runas := []rune(proposal)
	if len(runas) == 0 || !unicode.IsUpper(runas[0]) {
		return false
	}
	candidata := palabrasRelevantes(proposal)
	if len(candidata) < 20 || len(candidata) > 70 || similitudOfPalabras(palabrasRelevantes(draft), candidata) >= 0.80 {
		return false
	}
	if previous != "" && similitudOfPalabras(palabrasRelevantes(previous), candidata) >= 0.80 {
		return false
	}
	oraciones := 0
	for _, r := range proposal {
		if r == '.' || r == '?' || r == '!' {
			oraciones++
		}
	}
	if oraciones < 2 || oraciones > 3 {
		return false
	}
	if draftNeedsConfirmation(draft) && !propuestaIsCortes(proposal) {
		return false
	}
	return true
}

func draftNeedsConfirmation(text string) bool {
	text = strings.ToLower(text)
	for _, pista := range []string{"revisa si", "revise si", "comprueba", "compruebe", "confirma", "confirme", "avísanos", "avísenos", "por favor", "check if", "please check", "verify", "confirm", "let us know", "if it happens", "if the issue"} {
		if strings.Contains(text, pista) {
			return true
		}
	}
	return false
}

func propuestaIsCortes(text string) bool {
	text = strings.ToLower(text)
	for _, pista := range []string{"por favor", "podría", "podrías", "agradeceríamos", "please", "could you", "would you", "kindly"} {
		if strings.Contains(text, pista) {
			return true
		}
	}
	return false
}

func palabrasRelevantes(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func similitudOfPalabras(a, b []string) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1
	}
	conjuntoTO, conjuntoB := map[string]struct{}{}, map[string]struct{}{}
	for _, palabra := range a {
		conjuntoTO[palabra] = struct{}{}
	}
	for _, palabra := range b {
		conjuntoB[palabra] = struct{}{}
	}
	interseccion := 0
	for palabra := range conjuntoTO {
		if _, there_is := conjuntoB[palabra]; there_is {
			interseccion++
		}
	}
	union := len(conjuntoTO) + len(conjuntoB) - interseccion
	if union == 0 {
		return 1
	}
	return float64(interseccion) / float64(union)
}

func (s *Service) IsProveedorComercial() bool { return s.settingsOfNow().Mode == "provider" }

// Probar checks that the engine at that address answers, for the "Test connection" button in
// Settings.
//
// It is the same question as `Available` —its health check— but with an error instead of a boolean,
// and **with the address it is given**: the test is of what is on screen, not of what is saved
// (docs/modules/ai.md).
func (s *Service) Probar(url string) error {
	address := strings.TrimSpace(url)
	if address == "" {
		return ErrWithoutEngine
	}

	ctx, cancelar := context.WithTimeout(context.Background(), esperaOfTheTest)
	defer cancelar()

	return s.engine.probar(ctx, address)
}

// ProbarSettings performs a real artificial generation to validate protocol, credential, model and
// format before activating an integration.
func (s *Service) ProbarSettings(url, model, provider, authType, authHeader, credential, language string) error {
	ctx, cancel := context.WithTimeout(context.Background(), s.settings.Timeout)
	defer cancel()
	return s.engine.probarSettings(ctx, url, model, provider, authType, authHeader, credential, language)
}
func (s *Service) ProbarGreeting(url, model, language, current string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), s.settings.Timeout)
	defer cancel()
	return s.engine.greet(ctx, url, model, language, current)
}

// Stop shuts down the queue: the workers finish what they are doing and leave, and the engine call
// in flight is cut off. Without this, shutting down the backend would leave goroutines talking to a
// container that may not be there.
func (s *Service) Stop() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.mu.Unlock()

	s.apagar()
	close(s.stop)
	s.inMarcha.Wait()
}

// apuntarFailure records the state and its key in the database.
//
// It does not crash if the database fails: the two summaries are a nicety and the ticket is the
// ticket.
func (s *Service) apuntarFailure(number string, kind Kind, state State, key string) {
	var err error

	switch state {
	case StateError:
		err = s.store.MarkError(number, string(kind), key)
	default:
		err = s.store.MarkWithoutEngine(number, string(kind), key)
	}

	if err != nil {
		logs.LogError("no se pudo apuntar el resumen del ticket " + number + " (" + string(kind) + "): " + err.Error())
	}
}

// withValuesOfFabrica fills in whatever is not set.
func withValuesOfFabrica(settings Settings) Settings {
	if settings.Palabras <= 0 {
		settings.Palabras = palabrasOfFabrica
	}
	if settings.Context <= 0 {
		settings.Context = factoryContext
	}
	if settings.Timeout <= 0 {
		settings.Timeout = factoryTimeout
	}

	return settings
}

// textOf reads a column that may be null.
func textOf(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}
