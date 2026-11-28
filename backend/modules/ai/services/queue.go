package services

import (
	"errors"
	"strings"
	"time"

	"github.com/juanky-estevez/go-logs"
)

// trabajo is what waits in the queue: a ticket, a field, and the text to read.
type trabajo struct {
	number       string
	kind         Kind
	text         string
	generacion   int64
	recuperacion bool
	noBefore     time.Time
}

// clave identifies a job: **one per ticket and field**. Requesting the same thing twice does not
// queue it twice, and the new task replaces the one that was waiting because the old text is no
// longer useful (docs/modules/ai.md, section 6).
func (t trabajo) key() string { return t.number + "|" + string(t.kind) }

// enqueue leaves the job waiting and wakes a worker.
//
// **It never blocks**, which is why the notification is a signal and not the job itself: if one is
// already pending, the worker will drain the whole queue when it arrives, and whoever requests a
// summary does not wait for anyone.
func (s *Service) enqueue(t trabajo) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.queue[t.key()] = t
	s.mu.Unlock()

	select {
	case s.notice <- struct{}{}:
	default:
	}
}

// programar keeps the wait outside the workers: two deferred recoveries cannot take both engine
// slots and stop another new ticket from making progress.
func (s *Service) programar(t trabajo) {
	timeout := time.Until(t.noBefore)
	if t.noBefore.IsZero() || timeout <= 0 {
		s.enqueue(t)
		return
	}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.inMarcha.Add(1)
	s.mu.Unlock()

	go func() {
		defer s.inMarcha.Done()
		if s.wait(timeout) {
			s.enqueue(t)
		}
	}()
}

// siguiente takes out whichever job is next.
//
// Order does not matter —they are independent summaries and none runs ahead of another— which is why
// no separate list is kept alongside the map: what matters is that there are never two tasks for the
// same field at once.
func (s *Service) next() (trabajo, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for key, t := range s.queue {
		delete(s.queue, key)
		return t, true
	}

	return trabajo{}, false
}

// trabajador drains the queue while there is work.
func (s *Service) trabajador() {
	defer s.inMarcha.Done()

	for {
		select {
		case <-s.stop:
			return
		case <-s.notice:
		}

		for {
			t, there_is := s.next()
			if !there_is {
				break
			}

			s.atender(t)
		}
	}
}

// atender asks the engine for a field, with its retries.
//
// The two failures are not treated the same, and that is decision 8 exactly: **an engine that does
// not answer is retried three times with growing waits** —it is a container that may be starting, or
// slow— and **a response that is not valid is retried only once**, after which the field stays in
// `error`, because asking the same thing again to a model that already answered badly is asking it
// to repeat itself.
func (s *Service) atender(t trabajo) {
	if !t.noBefore.IsZero() {
		timeout := time.Until(t.noBefore)
		if timeout > 0 && !s.wait(timeout) {
			return
		}
		if !s.trabajoVigente(t) {
			return
		}
		if s.fuente != nil {
			text, err := s.fuente.TextToEngine(t.number)
			if err != nil {
				s.apuntarFailureOfTrabajo(t, StateError, KeyInvalid)
				return
			}
			t.text = text
		}
	}
	// **The engine is resolved here, for each job**: the address and the model come from the
	// installation configuration at this moment, so changing them in Settings takes effect without
	// restarting anything (docs/modules/ai.md).
	settings := s.settingsOfNow()

	for intento := 1; ; intento++ {
		pedido := taskOf(t.kind, t.text, settings.Palabras, settings.Language)
		if intento > 1 {
			pedido = reforzarTask(pedido, settings.Language)
		}
		is, in, err := s.engine.request(s.ctx, settings, pedido)
		if err == nil && t.kind == LastAction && !lastActionValid(is, t.text) {
			err = ErrResponseInvalid
		}

		if err == nil {
			s.countIntento(t)
			s.save(t, is, in, settings)
			return
		}

		// An attempt cut off by shutdown is not an engine attempt, and it is neither counted nor
		// recorded: the field stays as it was and the next start's catch-up will pick it up.
		if s.apagando() {
			return
		}

		s.countIntento(t)

		if errors.Is(err, errLanguageInvalid) {
			s.failOrRecover(t, StateError, KeyInvalid)
			logs.LogWarning("el motor de IA contestó en otro idioma para el ticket " + t.number + " (" + string(t.kind) + ")")
			return
		}

		if errors.Is(err, ErrResponseInvalid) {
			if intento >= intentosResponse {
				if t.kind == LastAction {
					if respaldo, there_is := respaldoOfLastAction(t.text, settings.Language, settings.Palabras); there_is {
						s.save(t, respaldo, respaldo, settings)
						return
					}
				}
				if t.kind == LastAction && isATicketRecienOpen(t.text) {
					is, in := summaryOfApertura()
					if settings.Language == "en" {
						is = in
					}
					s.save(t, is, in, settings)
					return
				}
				s.failOrRecover(t, StateError, KeyInvalid)
				// **The shape is logged, never the content**: which keys arrived and how long they
				// were. Without this, "it answered something that is not valid" cannot be
				// investigated; with it, one knows whether English was missing, whether it came
				// empty, or whether it was cut off halfway.
				logs.LogWarning("el motor de IA contestó algo que no vale para el ticket " +
					t.number + " (" + string(t.kind) + "): " + formaOf(err))
				return
			}

			// The retry is immediate: it is not a slow engine, it is a model that explained itself
			// badly.
			continue
		}

		if intento >= intentosEngine {
			if t.kind == LastAction {
				if respaldo, there_is := respaldoOfLastAction(t.text, settings.Language, settings.Palabras); there_is {
					s.save(t, respaldo, respaldo, settings)
					return
				}
			}
			s.failOrRecover(t, StateWithoutEngine, KeyWithoutEngine)
			logs.LogWarning("el motor de IA no contesta para el ticket " + t.number + " (" + string(t.kind) + ")")
			return
		}

		// The wait grows with each attempt: an engine that ran out of memory has to be given more
		// than one that just hiccuped.
		if !s.wait(s.baseTimeout * time.Duration(intento)) {
			return
		}
	}
}

func brandsOfContext(text string) map[string]string {
	brands := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "[") {
			continue
		}
		end := strings.Index(line, "]")
		if end < 2 {
			continue
		}
		brands[line[1:end]] = strings.TrimSpace(line[end+1:])
	}
	return brands
}

func lastActionValid(response, context string) bool {
	m := brandsOfContext(context)
	evento := strings.ToLower(m["TARGET_LAST_EVENT"])
	actor := strings.TrimSpace(m["TARGET_LAST_ACTOR"])
	if evento == "" {
		return true
	}
	text := strings.ToLower(response)
	if actor != "" && !strings.Contains(text, strings.ToLower(actor)) {
		return false
	}
	palabras := map[string][]string{
		"closed": {"cerr", "clos"}, "resolved": {"resolv", "solucion"},
		"reopened": {"reab", "reopen"}, "assigned": {"asign", "assign"},
		"created": {"abri", "cre", "open"}, "state": {"state", "state", "pasó", "moved"},
		"comentario": {"coment", "indic", "escrib", "said", "wrote", "reported"},
		"edited":     {"edit", "actualiz", "updat"}, "priority": {"priority", "priority"},
		"escalated": {"escal"}, "returned": {"devol", "return"},
		"observer_added": {"observ", "watch"}, "observer": {"observ", "watch"},
	}
	if esperadas := palabras[evento]; len(esperadas) > 0 {
		there_is := false
		for _, palabra := range esperadas {
			if strings.Contains(text, palabra) {
				there_is = true
				break
			}
		}
		if !there_is {
			return false
		}
	}
	razon := strings.ToLower(strings.TrimSpace(m["TARGET_REASON"]))
	return razon == "" || normalizeComparison(text) != normalizeComparison(razon)
}

func normalizeComparison(text string) string {
	return strings.Join(strings.Fields(strings.Trim(strings.ToLower(text), " .,:;!¡?¿")), " ")
}

func respaldoOfLastAction(context, language string, palabras int) (string, bool) {
	m := brandsOfContext(context)
	evento, actor := strings.ToLower(m["TARGET_LAST_EVENT"]), strings.TrimSpace(m["TARGET_LAST_ACTOR"])
	if evento == "" || actor == "" {
		return "", false
	}
	verbosIS := map[string]string{
		"closed": "cerró el ticket", "resolved": "resolvió el ticket", "reopened": "reabrió el ticket",
		"assigned": "actualizó la asignación", "created": "abrió el ticket", "state": "cambió el estado del ticket",
		"comentario": "añadió un comentario", "edited": "actualizó el ticket", "priority": "cambió la prioridad del ticket",
		"escalated": "escaló el ticket", "returned": "devolvió el ticket", "observer_added": "añadió un observador",
		"observer": "quitó un observador",
	}
	verbosIN := map[string]string{
		"closed": "closed the ticket", "resolved": "resolved the ticket", "reopened": "reopened the ticket",
		"assigned": "updated the assignment", "created": "opened the ticket", "state": "changed the ticket status",
		"comentario": "added a comment", "edited": "updated the ticket", "priority": "changed the ticket priority",
		"escalated": "escalated the ticket", "returned": "returned the ticket", "observer_added": "added a watcher",
		"observer": "removed a watcher",
	}
	verbo := verbosIS[evento]
	separador := ": "
	if language == "en" {
		verbo = verbosIN[evento]
	}
	if verbo == "" {
		return "", false
	}
	frase := actor + " " + verbo
	if comment := strings.TrimSpace(m["TARGET_LAST_COMMENT"]); comment != "" {
		frase += separador + comment
	}
	return trimPalabras(frase, palabras), true
}

func isATicketRecienOpen(text string) bool {
	lines := strings.Split(text, "\n")
	eventos := make([]string, 0, 2)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "-") {
			eventos = append(eventos, strings.ToLower(line))
		}
	}
	if len(eventos) != 1 {
		return false
	}
	return strings.Contains(eventos[0], "(created)") || strings.Contains(eventos[0], "(creado)")
}

func summaryOfApertura() (string, string) {
	return "El ticket fue abierto y se describió el problema reportado.", "The ticket was opened and the reported problem was described."
}

// guardar writes the two texts into the field row.
func (s *Service) save(t trabajo, is, in string, settings Settings) {
	var err error
	guardado := true
	if global, ok := s.store.(interface {
		SaveResultGlobalSiVigente(string, string, int64, string, string, string, string, time.Time) (bool, error)
	}); ok && t.generacion > 0 && settings.Language != "" {
		guardado, err = global.SaveResultGlobalSiVigente(t.number, string(t.kind), t.generacion, is, settings.Language, settings.Provider, settings.Modelo, s.now())
	} else if current, ok := s.store.(interface {
		SaveResultIfCurrent(string, string, int64, string, string, string, time.Time) (bool, error)
	}); ok && t.generacion > 0 {
		guardado, err = current.SaveResultIfCurrent(t.number, string(t.kind), t.generacion, is, in, settings.Modelo, s.now())
	} else if global, ok := s.store.(interface {
		SaveResultGlobal(string, string, string, string, string, string, time.Time) error
	}); ok && settings.Language != "" {
		err = global.SaveResultGlobal(t.number, string(t.kind), is, settings.Language, settings.Provider, settings.Modelo, s.now())
	} else {
		err = s.store.SaveResult(t.number, string(t.kind), is, in, settings.Modelo, s.now())
	}
	if err != nil {
		logs.LogError("no se pudo guardar el resumen del ticket " + t.number + " (" + string(t.kind) + "): " + err.Error())
		return
	}
	if !guardado {
		logs.LogInfo("se descartó un resumen obsoleto del ticket " + t.number + " (" + string(t.kind) + ")")
		return
	}

	// The number, the field and the state are logged, and **never the ticket text** or the text the
	// engine writes: logs are for knowing what happened, not for reading anyone's tickets.
	logs.LogSuccess("resumen escrito para el ticket " + t.number + " (" + string(t.kind) + ")")
}

// countIntento adds one to the field counter. It is what stops infinite retries across backend
// restarts (decision 8).
// formaOf describes **without the content** why a response was not valid: which keys arrived and how
// long each one was.
//
// It is what makes "it answered something that is not valid" investigable: whether English is
// missing, whether it arrived empty, or whether the model stopped halfway. The ticket text is **never**
// logged.
func formaOf(err error) string {
	var ofResponse *responseInvalid
	if errors.As(err, &ofResponse) {
		return ofResponse.forma
	}

	return "sin detalle"
}

func (s *Service) countIntento(t trabajo) {
	var err error
	if current, ok := s.store.(interface {
		UploadAttemptsIfCurrent(string, string, int64) (bool, error)
	}); ok && t.generacion > 0 {
		_, err = current.UploadAttemptsIfCurrent(t.number, string(t.kind), t.generacion)
	} else {
		err = s.store.UploadIntentos(t.number, string(t.kind))
	}
	if err != nil {
		logs.LogError("no se pudo contar el intento del resumen del ticket " + t.number + ": " + err.Error())
	}
}

func (s *Service) trabajoVigente(t trabajo) bool {
	if comprobable, ok := s.store.(interface {
		CurrentGeneration(string, string, int64) (bool, error)
	}); ok && t.generacion > 0 {
		current, err := comprobable.CurrentGeneration(t.number, string(t.kind), t.generacion)
		return err == nil && current
	}
	return true
}

func (s *Service) failOrRecover(t trabajo, state State, key string) {
	if !t.recuperacion && t.generacion > 0 && s.fuente != nil {
		if recuperable, ok := s.store.(interface {
			PrepararRecuperacion(string, string, int64, time.Time) (int64, bool, error)
		}); ok {
			noBefore := s.now().Add(s.recoveryTimeout)
			nueva, preparada, err := recuperable.PrepararRecuperacion(t.number, string(t.kind), t.generacion, noBefore)
			if err != nil {
				logs.LogError("no se pudo programar la recuperación del resumen del ticket " + t.number + ": " + err.Error())
			} else if preparada {
				s.programar(trabajo{number: t.number, kind: t.kind, generacion: nueva, recuperacion: true, noBefore: noBefore})
				return
			} else {
				return // Another revision already replaced this one.
			}
		}
	}
	s.apuntarFailureOfTrabajo(t, state, key)
}

func (s *Service) apuntarFailureOfTrabajo(t trabajo, state State, key string) {
	if current, ok := s.store.(interface {
		MarkFailureIfCurrent(string, string, int64, string, string) (bool, error)
	}); ok && t.generacion > 0 {
		_, err := current.MarkFailureIfCurrent(t.number, string(t.kind), t.generacion, string(state), key)
		if err != nil {
			logs.LogError("no se pudo apuntar el resumen del ticket " + t.number + " (" + string(t.kind) + "): " + err.Error())
		}
		return
	}
	s.apuntarFailure(t.number, t.kind, state, key)
}

// esperar sleeps between attempts and **wakes up if the backend is shutting down**: shutdown cannot
// wait for a timer to expire.
func (s *Service) wait(timeout time.Duration) bool {
	temporizador := time.NewTimer(timeout)
	defer temporizador.Stop()

	select {
	case <-temporizador.C:
		return true
	case <-s.stop:
		return false
	}
}

// apagando reports whether the service is closing.
func (s *Service) apagando() bool {
	select {
	case <-s.stop:
		return true
	default:
		return false
	}
}
