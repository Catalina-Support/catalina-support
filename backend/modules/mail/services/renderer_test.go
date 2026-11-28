package services

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateRejectsUnknownMarkers(t *testing.T) {
	err := Validate("ticket.closed", "Tu ticket {{number}}", "<p>{{inventado}}</p>")

	var unknown ErrUnknownMarker
	if !errors.As(err, &unknown) {
		t.Fatalf("se esperaba un marcador desconocido y llegó: %v", err)
	}
	if unknown.Marker != "inventado" {
		t.Fatalf("el marcador del error debería ser «inventado» y es %q", unknown.Marker)
	}
}

func TestValidateAcceptsTheMarkersOfItsEmail(t *testing.T) {
	if err := Validate("ticket.closed", "Tu ticket {{number}}", "<p>Hola {{name}}</p><p><a href=\"{{link}}\">Ver</a></p>"); err != nil {
		t.Fatalf("no debería fallar: %v", err)
	}
}

// Template 14 uses name and link, and does not accept the markers of a password.
func TestValidateAccountCreatedFromATicket(t *testing.T) {
	if err := Validate("auth.accountCreated", "Tu cuenta", "<p>{{name}}</p><p><a href=\"{{link}}\">Entrar</a></p>"); err != nil {
		t.Fatalf("la plantilla de cuenta creada no valida: %v", err)
	}
	if err := Validate("auth.accountCreated", "Tu cuenta", "<p>{{expiry}}</p>"); err == nil {
		t.Fatal("auth.accountCreated no tiene caducidad y debería rechazarla")
	}
}

// A marker from another email is not valid: {{ip}} belongs to "your password has changed", not to a ticket.
func TestValidateRejectsMarkersOfOtherEmail(t *testing.T) {
	if err := Validate("ticket.closed", "{{ip}}", "<p>{{number}}</p>"); err == nil {
		t.Fatal("{{ip}} no es un marcador de ticket.closed y debería haber fallado")
	}
}

// The body is HTML: what a person writes is always escaped.
func TestRenderBodyEscapesTheValues(t *testing.T) {
	_, body, err := renderAll("ticket.closed", "T", "<p>{{name}}</p>", map[string]string{
		"name": `<script>alert("x")</script> & <b>negrita</b>`,
	})
	if err != nil {
		t.Fatalf("no debería fallar: %v", err)
	}

	if strings.Contains(body, "<script>") {
		t.Fatalf("el valor no se ha escapado: %s", body)
	}
	if !strings.Contains(body, "&lt;script&gt;") || !strings.Contains(body, "&amp;") {
		t.Fatalf("se esperaba el valor escapado y llegó: %s", body)
	}
}

// The subject is not HTML: escaping there would show "&quot;" instead of a quote.
func TestRenderSubjectNoEscapes(t *testing.T) {
	subject, _, err := renderAll("ticket.closed", "{{name}} y \"comillas\"", "<p>{{number}}</p>", map[string]string{
		"name":   "Ana & Cía",
		"number": "ACME-2026-0001",
	})
	if err != nil {
		t.Fatalf("no debería fallar: %v", err)
	}
	if subject != `Ana & Cía y "comillas"` {
		t.Fatalf("el asunto no debería ir escapado y es: %s", subject)
	}
}

// Missing a piece of data is an error, not a hole: an empty link is not noticed until someone clicks it.
func TestRenderFailsIfDataIsMissing(t *testing.T) {
	_, _, err := renderAll("ticket.closed", "T", "<p>{{number}}</p>", map[string]string{})

	var missing ErrMissingMarker
	if !errors.As(err, &missing) {
		t.Fatalf("se esperaba un marcador que falta y llegó: %v", err)
	}
	if missing.Marker != "number" {
		t.Fatalf("el marcador que falta debería ser «numero» y es %q", missing.Marker)
	}
}

func TestMissingEssentialWarnsAboutLink(t *testing.T) {
	missing := MissingEssential("ticket.closed", "Tu ticket {{number}}", "<p>Sin enlace</p>")

	if len(missing) != 1 || missing[0] != "link" {
		t.Fatalf("se esperaba el aviso por «enlace» y llegó: %v", missing)
	}

	if notice := MissingEssential("ticket.closed", "{{number}}", "<p>{{link}}</p>"); len(notice) != 0 {
		t.Fatalf("no debería avisar de nada y avisa de: %v", notice)
	}
}

func renderAll(key, subject, body string, data map[string]string) (string, string, error) {
	renderedSubject, err := RenderSubject(key, subject, data)
	if err != nil {
		return "", "", err
	}
	renderedBody, err := RenderBody(key, body, data)
	if err != nil {
		return "", "", err
	}
	return renderedSubject, renderedBody, nil
}
