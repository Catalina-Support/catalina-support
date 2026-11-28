package services

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/abadojack/whatlanggo"
)

// engine is the client of the artificial intelligence engine: it talks to it **over HTTP using the
// OpenAI format** (`POST {URL}/v1/chat/completions`), which is what llama.cpp serves in its container
// (docs/modules/ai.md, section 2).
type engine struct {
	client *http.Client
}

// newEngine builds the client. The timeout belongs to the code: an engine that does not answer
// cannot leave a background task hanging.
func newEngine(timeout time.Duration) *engine {
	return &engine{client: &http.Client{
		Timeout: timeout,
		// A provider URL must be final. Following a 3xx could forward Bearer, Basic or a private
		// header to a destination the Administrator never approved.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// peticion is what is sent to the engine, in the OpenAI format.
type peticion struct {
	Model    string    `json:"model,omitempty"`
	Messages []message `json:"messages"`
	// Low temperature: the goal is a summary, not literature (docs/modules/ai.md, section 3).
	Temperature float64 `json:"temperature"`
	// Cap on response pieces, derived from the word cap.
	MaxTokens int `json:"max_tokens"`
	// The JSON is requested as such, which is what keeps a small model further inside the format.
	ResponseFormat formatOfResponse `json:"response_format"`
}

// message is one turn of the conversation.
type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// formatOfResponse is OpenAI's `response_format`.
type formatOfResponse struct {
	Type string `json:"type"`
}

// response is what the engine returns.
type response struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// probarSettings runs an artificial generation with the same protocol and authentication that will
// be used afterwards. It contains no ticket data.
func (m *engine) probarSettings(ctx context.Context, baseURL, model, provider, authType, authHeader, credential, language string) error {
	prompt := "Reply only with JSON: {\"text\":\"connection ok\"}."
	endpoint := addressOf(baseURL, "/v1/chat/completions")
	var body any = map[string]any{"model": model, "messages": []map[string]string{{"role": "user", "content": prompt}}, "temperature": 0, "max_tokens": 64, "response_format": map[string]string{"type": "json_object"}}
	if provider == "claude" {
		endpoint = addressOf(baseURL, "/v1/messages")
		body = map[string]any{"model": model, "messages": []map[string]string{{"role": "user", "content": prompt}}, "temperature": 0, "max_tokens": 64}
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return ErrResponseInvalid
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(encoded))
	if err != nil {
		return ErrWithoutEngine
	}
	req.Header.Set("Content-Type", "application/json")
	switch authType {
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+credential)
	case "header":
		req.Header.Set(authHeader, credential)
	case "basic":
		parts := strings.SplitN(credential, ":", 2)
		if len(parts) != 2 {
			return ErrWithoutEngine
		}
		req.SetBasicAuth(parts[0], parts[1])
	}
	if provider == "claude" {
		req.Header.Set("x-api-key", credential)
		req.Header.Set("anthropic-version", "2023-06-01")
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return ErrWithoutEngine
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		vaciar(resp.Body)
		return ErrWithoutEngine
	}
	var content string
	if provider == "claude" {
		var out struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		}
		data, readErr := readResponseLimitada(resp.Body)
		if readErr != nil || json.Unmarshal(data, &out) != nil || len(out.Content) == 0 {
			return ErrResponseInvalid
		}
		content = out.Content[0].Text
	} else {
		var out response
		data, readErr := readResponseLimitada(resp.Body)
		if readErr != nil || json.Unmarshal(data, &out) != nil || len(out.Choices) == 0 {
			return ErrResponseInvalid
		}
		content = out.Choices[0].Message.Content
	}
	obj, ok := firstJSONObject(content)
	if !ok {
		return ErrResponseInvalid
	}
	var parsed struct {
		Text string `json:"text"`
	}
	if json.Unmarshal([]byte(obj), &parsed) != nil || strings.TrimSpace(parsed.Text) == "" {
		return ErrResponseInvalid
	}
	return nil
}

func (m *engine) greet(ctx context.Context, baseURL, model, language, current string) (string, error) {
	language = "English"
	if language == "es" {
		language = "Spanish"
	}
	prompt := "Reply only with JSON {\"text\":\"...\"}. Greet the user in " + language + " and include exactly this current date and time: " + current
	body, _ := json.Marshal(peticion{Model: model, Messages: []message{{Role: "user", Content: prompt}}, Temperature: 0, MaxTokens: 128, ResponseFormat: formatOfResponse{Type: "json_object"}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, addressOf(baseURL, "/v1/chat/completions"), bytes.NewReader(body))
	if err != nil {
		return "", ErrWithoutEngine
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		return "", ErrWithoutEngine
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		vaciar(resp.Body)
		return "", ErrWithoutEngine
	}
	content, err := contentOfResponse(resp.Body, "local")
	if err != nil {
		return "", err
	}
	obj, ok := firstJSONObject(content)
	if !ok {
		return "", ErrResponseInvalid
	}
	var parsed struct {
		Text string `json:"text"`
	}
	if json.Unmarshal([]byte(obj), &parsed) != nil || strings.TrimSpace(parsed.Text) == "" {
		return "", ErrResponseInvalid
	}
	return strings.TrimSpace(parsed.Text), nil
}

// request makes **one** call to the engine and returns the two texts.
//
// The two failures come out differently because the module treats them differently: `ErrWithoutEngine`
// when it does not answer —which is retried— and `ErrResponseInvalid` when it answers something that
// is not valid —which is retried only once— (docs/modules/ai.md, decision 8).
func (m *engine) request(ctx context.Context, settings Settings, task task) (string, string, error) {
	return m.requestGlobal(ctx, settings, task)
}

// requestGlobal generates a single text in the installation language and speaks both to
// OpenAI-compatible APIs and to Claude. It is returned in both transitional slots to preserve the
// internal contract while migration 1.0 removes the bilingual columns.
func (m *engine) requestGlobal(ctx context.Context, settings Settings, task task) (string, string, error) {
	text, err := m.requestGlobalAVez(ctx, settings, task, false)
	if err != nil {
		return "", "", err
	}
	if languageCompatible(text, settings.Language) {
		return text, text, nil
	}
	if settings.Mode == "provider" {
		return "", "", errLanguageInvalid
	}
	text, err = m.requestGlobalAVez(ctx, settings, task, true)
	if err != nil {
		return "", "", err
	}
	if !languageCompatible(text, settings.Language) {
		return "", "", errLanguageInvalid
	}
	return text, text, nil
}

func (m *engine) requestGlobalAVez(ctx context.Context, settings Settings, task task, reforzado bool) (string, error) {
	language := "English"
	if settings.Language == "es" {
		language = "Spanish"
	}
	prompt := task.text + "\n\nWrite only in " + language +
		`. Return exactly {"text":"..."} and no other keys or surrounding text.`
	if reforzado {
		prompt += " Your previous answer used the wrong language. Every natural-language sentence must be in " + language + "."
	}
	endpoint := addressOf(settings.URL, "/v1/chat/completions")
	body := map[string]any{
		"model": settings.Modelo, "messages": []map[string]string{
			{"role": "system", "content": task.system}, {"role": "user", "content": prompt},
		}, "temperature": temperatura, "max_tokens": limitOfPieces(settings),
		"response_format": map[string]string{"type": "json_object"},
	}
	if settings.Provider == "claude" {
		endpoint = addressOf(settings.URL, "/v1/messages")
		body = map[string]any{"model": settings.Modelo, "system": task.system,
			"messages":    []map[string]string{{"role": "user", "content": prompt}},
			"temperature": temperatura, "max_tokens": limitOfPieces(settings)}
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return "", ErrResponseInvalid
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(encoded))
	if err != nil {
		return "", ErrWithoutEngine
	}
	req.Header.Set("Content-Type", "application/json")
	aplicarCredential(req, settings.Provider, settings.AuthType, settings.AuthHeader, settings.Credential)
	resp, err := m.client.Do(req)
	if err != nil {
		return "", ErrWithoutEngine
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		vaciar(resp.Body)
		return "", ErrWithoutEngine
	}
	content, err := contentOfResponse(resp.Body, settings.Provider)
	if err != nil {
		return "", err
	}
	obj, ok := firstJSONObject(content)
	if !ok {
		return "", ErrResponseInvalid
	}
	var parsed struct {
		Text string `json:"text"`
	}
	if json.Unmarshal([]byte(obj), &parsed) != nil || strings.TrimSpace(parsed.Text) == "" {
		return "", ErrResponseInvalid
	}
	text := trimPalabras(strings.TrimSpace(parsed.Text), settings.Palabras)
	if !textSignificativo(text) {
		return "", &responseInvalid{forma: "texto sin letras ni números significativos"}
	}
	return text, nil
}

// textSignificativo prevents a small model from saving markers copied from the contract (`...`, `—`,
// `N/A`) as a summary, or any response made up only of punctuation.
func textSignificativo(text string) bool {
	limpio := strings.TrimSpace(text)
	if limpio == "" {
		return false
	}
	marker := strings.ToLower(strings.Trim(limpio, " .…—-_/"))
	if marker == "" || marker == "n/a" || marker == "na" {
		return false
	}
	for _, r := range limpio {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func languageCompatible(text, expected string) bool {
	info := whatlanggo.Detect(text)
	if !info.IsReliable() {
		return true
	}
	if expected == "es" {
		return info.Lang == whatlanggo.Spa
	}
	return info.Lang == whatlanggo.Eng
}

func aplicarCredential(req *http.Request, provider, authType, authHeader, credential string) {
	switch authType {
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+credential)
	case "header":
		req.Header.Set(authHeader, credential)
	case "basic":
		parts := strings.SplitN(credential, ":", 2)
		if len(parts) == 2 {
			req.SetBasicAuth(parts[0], parts[1])
		}
	}
	if provider == "claude" {
		req.Header.Set("x-api-key", credential)
		req.Header.Set("anthropic-version", "2023-06-01")
	}
}

func contentOfResponse(body io.Reader, provider string) (string, error) {
	data, err := readResponseLimitada(body)
	if err != nil {
		return "", ErrResponseInvalid
	}
	if provider == "claude" {
		var out struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		}
		if json.Unmarshal(data, &out) != nil || len(out.Content) == 0 {
			return "", ErrResponseInvalid
		}
		return out.Content[0].Text, nil
	}
	var out response
	if json.Unmarshal(data, &out) != nil || len(out.Choices) == 0 {
		return "", ErrResponseInvalid
	}
	return out.Choices[0].Message.Content, nil
}

func readResponseLimitada(body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, maxResponseBytes+1))
	if err != nil || len(data) > maxResponseBytes {
		return nil, ErrResponseInvalid
	}
	return data, nil
}

// available asks whether the engine responds.
//
// It asks the health check, which answers even when there is nothing to summarize, and with a short
// timeout: "is the engine there?" is a question asked by a screen, and it cannot leave it waiting.
func (m *engine) available(ctx context.Context, settings Settings) bool {
	ctx, cancelar := context.WithTimeout(ctx, checkTimeout)
	defer cancelar()

	peticionHTTP, err := http.NewRequestWithContext(ctx, http.MethodGet, addressOf(settings.URL, "/health"), nil)
	if err != nil {
		return false
	}

	responseHTTP, err := m.client.Do(peticionHTTP)
	if err != nil {
		return false
	}
	defer responseHTTP.Body.Close()

	vaciar(responseHTTP.Body)

	return responseHTTP.StatusCode >= 200 && responseHTTP.StatusCode <= 299
}

// probar asks about the health of the engine at that address and **returns the error** instead of a
// boolean: that is what the test-connection button needs, since it has to say what happened.
//
// The timeout is set by the caller (a short context): testing a connection cannot leave the screen
// waiting for a container that is not there.
func (m *engine) probar(ctx context.Context, url string) error {
	peticionHTTP, err := http.NewRequestWithContext(ctx, http.MethodGet, addressOf(url, "/health"), nil)
	if err != nil {
		return ErrWithoutEngine
	}

	responseHTTP, err := m.client.Do(peticionHTTP)
	if err != nil {
		return ErrWithoutEngine
	}
	defer responseHTTP.Body.Close()

	vaciar(responseHTTP.Body)

	if responseHTTP.StatusCode < 200 || responseHTTP.StatusCode > 299 {
		return ErrWithoutEngine
	}

	return nil
}

// twoLanguages extracts the two texts from whatever the model answered, **tolerantly**: a small model
// answers with the requested JSON, or with the JSON wrapped in ```json … ```, or with a sentence in
// front. None of that is a reason to discard a response that is useful.
func twoLanguages(content string) (string, string, bool) {
	objeto, there_is := firstJSONObject(content)
	if !there_is {
		return "", "", false
	}

	var summary struct {
		Is string `json:"es"`
		In string `json:"en"`
	}
	if err := json.Unmarshal([]byte(objeto), &summary); err != nil {
		return "", "", false
	}

	is := strings.TrimSpace(summary.Is)
	in := strings.TrimSpace(summary.In)

	// Both must be present: half a response is not a response, and **English is not translated from
	// Spanish** on purpose (docs/modules/ai.md, section 7).
	if is == "" || in == "" {
		return "", "", false
	}

	return is, in, true
}

// responseInvalid is the error of a response that is not valid, **with its shape and without its
// content**.
//
// The shape is what gets logged: which keys arrived and how long they were. The text the model wrote
// is not copied into any log, for the same reason the ticket text is not logged.
type responseInvalid struct {
	forma string
}

// Error satisfies what `error` requires, and returns the module key: that is what travels to the
// screen.
func (e *responseInvalid) Error() string { return KeyInvalid }

// Is keeps `errors.Is(err, ErrResponseInvalid)` true even when the error carries the shape inside.
//
// **It is not a style detail**: the module uses that comparison to decide whether the failure is
// "answered wrongly" —which is retried immediately and ends in `error`— or "does not answer" —which
// waits and ends in `no_engine`—. Without this, an invalid response would be treated as a downed
// engine.
func (e *responseInvalid) Is(destination error) bool { return destination == ErrResponseInvalid }

// formaOfResponse summarizes what arrived, without copying it.
func formaOfResponse(content string) *responseInvalid {
	objeto, there_is := firstJSONObject(content)
	if !there_is {
		return &responseInvalid{forma: "sin ningún objeto JSON (" + strconv.Itoa(len(content)) + " caracteres)"}
	}

	var keys map[string]any
	if err := json.Unmarshal([]byte(objeto), &keys); err != nil {
		return &responseInvalid{forma: "un JSON que no se puede leer: " + err.Error()}
	}

	var partes []string
	for _, language := range []string{"es", "en"} {
		value, there_is := keys[language]
		if !there_is {
			partes = append(partes, language+"=falta")
			continue
		}

		text, isText := value.(string)
		if !isText {
			partes = append(partes, language+"=no es texto")
			continue
		}

		partes = append(partes, language+"="+strconv.Itoa(len(strings.TrimSpace(text)))+" caracteres")
	}

	return &responseInvalid{forma: "claves: " + strings.Join(partes, ", ")}
}

// primerObjetoJSON returns the first JSON object found inside the text, counting braces and
// respecting those that appear inside a string.
//
// It is what makes both `{"es": "…", "en": "…"}` and the same object inside a code block work, and
// what keeps a stray brace in a sentence from confusing the count.
func firstJSONObject(text string) (string, bool) {
	start := strings.IndexByte(text, '{')
	if start < 0 {
		return "", false
	}

	profundidad := 0
	insideOfCadena := false
	escapado := false

	for i := start; i < len(text); i++ {
		caracter := text[i]

		if insideOfCadena {
			switch {
			case escapado:
				escapado = false
			case caracter == '\\':
				escapado = true
			case caracter == '"':
				insideOfCadena = false
			}

			continue
		}

		switch caracter {
		case '"':
			insideOfCadena = true
		case '{':
			profundidad++
		case '}':
			profundidad--
			if profundidad == 0 {
				return text[start : i+1], true
			}
		}
	}

	return "", false
}

// addressOf joins the engine base with its path, without extra slashes.
func addressOf(base, camino string) string {
	return strings.TrimRight(strings.TrimSpace(base), "/") + camino
}

// vaciar reads and discards whatever is left in the body, which is what allows the connection to be
// reused.
func vaciar(body io.Reader) {
	_, _ = io.Copy(io.Discard, io.LimitReader(body, maxResponseBytes))
}

// limitOfPieces is the response cap, in model pieces.
//
// It is derived from the word cap with **plenty of margin**, measured against the real engine: a
// Spanish word takes one or two pieces, the response carries **two texts** (Spanish and its
// English), and the JSON keys sit on top. With 60 words, 400 pieces: the margin is not so it writes
// more —the word cap rules and trims— but so that **the JSON is not cut off halfway**, the only
// ending that cannot be fixed.
//
// And **it never exceeds half the window**, so that the request and its response fit together in the
// model context: a 6,000-character ticket is about 2,000 input pieces.
func limitOfPieces(settings Settings) int {
	limit := settings.Palabras*piecesByPalabra + margenOfTheResponse

	if half := settings.Context / 2; limit > half {
		limit = half
	}
	if limit < minPieces {
		limit = minPieces
	}

	return limit
}

const (
	// Call temperature: low, because what is wanted is a faithful summary and not a free version of
	// the ticket.
	temperatura = 0.2
	// The pieces allowed per requested word, and the fixed margin of the JSON wrapper.
	piecesByPalabra     = 4
	margenOfTheResponse = 160
	// What is accepted from a response. It is a safety cap: a runaway engine cannot fill the
	// backend's memory.
	maxResponseBytes = 1 << 20
	// The minimum number of pieces it is allowed to answer, even if the configuration says less.
	minPieces = 64
)
