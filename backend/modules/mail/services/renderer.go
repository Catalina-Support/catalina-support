package services

import (
	"fmt"
	"html"
	"regexp"
)

// markerPattern finds a marker in a text: {{number}}, {{ numero }}.
var markerPattern = regexp.MustCompile(`\{\{\s*([a-z0-9_]+)\s*\}\}`)

// ErrMissingMarker is returned when the template uses a marker that the sender has not provided.
//
// It is better to fail than to send an email with a hole: an empty link is not noticed until
// someone clicks it.
type ErrMissingMarker struct {
	Key    string
	Marker string
}

func (e ErrMissingMarker) Error() string {
	return fmt.Sprintf("mail.marker.missing: %s usa %s y no se ha dado su valor", e.Key, e.Marker)
}

// Validate checks that a text only uses markers that email accepts.
//
// It is called on save, which is when whoever is writing it can be warned. It does not require that
// all of them are present: that is only an editor notice (docs/modules/mail.md, section 4).
func Validate(key, subject, body string) error {
	if _, ok := Markers(key); !ok {
		return fmt.Errorf("mail.template.unknownKey: %s", key)
	}

	allowed := make(map[string]bool)
	for _, marker := range mustMarkers(key) {
		allowed[marker.Name] = true
	}

	for _, text := range []string{subject, body} {
		for _, match := range markerPattern.FindAllStringSubmatch(text, -1) {
			if !allowed[match[1]] {
				return ErrUnknownMarker{Key: key, Marker: match[1]}
			}
		}
	}

	return nil
}

// MissingEssential says which essential markers do not appear in the text. It is not an error: it is
// the notice the editor shows on save.
func MissingEssential(key, subject, body string) []string {
	// Markers are searched **with their braces**, not as a bare word: a text that says "No
	// link" does not carry the link, and checking by searching for the word would pass it.
	present := make(map[string]bool)
	for _, text := range []string{subject, body} {
		for _, match := range markerPattern.FindAllStringSubmatch(text, -1) {
			present[match[1]] = true
		}
	}

	var missing []string
	for _, marker := range mustMarkers(key) {
		if marker.Essential && !present[marker.Name] {
			missing = append(missing, marker.Name)
		}
	}

	return missing
}

// RenderSubject fills in the subject.
//
// Values are **not** HTML-escaped: the subject is not HTML, and escaping there would turn a
// quote into `&quot;` in the reader's view. Header encoding is handled by whoever
// builds the message.
func RenderSubject(key, subject string, data map[string]string) (string, error) {
	return render(key, subject, data, false)
}

// RenderBody fills in the body.
//
// Here values **are** escaped: a ticket subject is written by a person and may carry
// `<`, `>` or `&`, and the body is HTML. Escaping belongs to the code, not to the template text.
func RenderBody(key, body string, data map[string]string) (string, error) {
	return render(key, body, data, true)
}

func render(key, text string, data map[string]string, escape bool) (string, error) {
	allowed := make(map[string]bool)
	for _, marker := range mustMarkers(key) {
		allowed[marker.Name] = true
	}

	var failure error
	result := markerPattern.ReplaceAllStringFunc(text, func(match string) string {
		name := markerPattern.FindStringSubmatch(match)[1]

		if !allowed[name] {
			failure = ErrUnknownMarker{Key: key, Marker: name}
			return match
		}

		value, ok := data[name]
		if !ok {
			failure = ErrMissingMarker{Key: key, Marker: name}
			return match
		}

		if escape {
			return html.EscapeString(value)
		}
		return value
	})

	return result, failure
}

func mustMarkers(key string) []Marker {
	list, _ := Markers(key)
	return list
}
