package services

import (
	"errors"
	"strings"
	"testing"
)

// TestSanitizedBody walks the allowlist in docs/modules/tickets.md, section 2.3: what enters is
// stored **as is** —the sanitizer rewrites nothing, it only lets through or rejects— and what does not, is rejected
// with its key instead of being silently cleaned.
func TestSanitizedBody(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		expected bool
	}{
		// The tags in the list, which are the editor's: paragraph, line break, bold, italic,
		// underline, strikethrough, the two lists, and the link.
		{"un párrafo", `<p>Hola</p>`, true},
		{"un salto de línea", `<p>Hola<br>qué tal</p>`, true},
		{"la negrita", `<p><strong>Hola</strong> y <b>adiós</b></p>`, true},
		{"la cursiva", `<p><em>Hola</em> y <i>adiós</i></p>`, true},
		{"el subrayado", `<p><u>Hola</u></p>`, true},
		{"el tachado, con sus dos nombres", `<p><s>Hola</s> y <strike>adiós</strike></p>`, true},
		{"una lista con viñetas", `<ul><li>uno</li><li>dos</li></ul>`, true},
		{"una lista numerada", `<ol><li>uno</li><li>dos</li></ol>`, true},
		{"un enlace de fuera", `<p><a href="https://ejemplo.com">la web</a></p>`, true},
		{"un enlace http", `<p><a href="http://ejemplo.com">la web</a></p>`, true},
		{"un correo", `<p><a href="mailto:alguien@ejemplo.com">escríbeme</a></p>`, true},
		{"texto a secas, que es HTML válido", `Hola, mi PC no funciona`, true},
		{"un texto vacío, que es un comentario sin escribir", ``, true},
		{"un menor suelto, que no es una etiqueta", `<p>Compara: 5 < 3</p>`, true},
		// HTML that does not close properly is not dangerous: what enters consists of tags from the list.
		{"sin cerrar la etiqueta", `<p>Hola`, true},

		// The attachment goes **by its name**, and the image, video, and link carry it.
		{`una imagen adjunta`, `<img data-adjunto="captura.png">`, true},
		{`un vídeo adjunto`, `<video data-adjunto="grabacion.mp4"></video>`, true},
		{`un enlace a un adjunto`, `<a data-adjunto="informe.pdf">el informe</a>`, true},

		// **The mention**: a `span` with its `data-mencion` by identifier, which is what tags a
		// person and makes them an observer of the ticket (docs/modules/tickets.md, decision 58). The
		// name shown is decoration; the datum is the number.
		{`una mención`, `<p><span data-mencion="12">María Pérez</span>, ¿lo ves?</p>`, true},
		{`una mención con el identificador más largo`, `<span data-mencion="123456789012345678">x</span>`, true},

		// And this is what is rejected. Each one is named because it is what must be said to
		// whoever writes: what is it that does not enter.
		{"un script", `<p>Hola</p><script>alert(1)</script>`, false},
		{"un style", `<style>p{color:red}</style>`, false},
		{"un iframe", `<iframe src="https://ejemplo.com"></iframe>`, false},
		{"un object", `<object data="x.swf"></object>`, false},
		{"un embed", `<embed src="x.swf">`, false},
		{"un formulario", `<form action="/x"><input></form>`, false},
		{"una imagen con onerror", `<img data-adjunto="captura.png" onerror="alert(1)">`, false},
		{"un enlace con onclick", `<a href="https://ejemplo.com" onclick="alert(1)">x</a>`, false},
		{"una etiqueta con style", `<p style="position:fixed">Hola</p>`, false},
		// **No `src`**: the address is resolved when rendering, with the ticket's attachment list.
		{"una imagen con src", `<img src="https://ejemplo.com/x.png">`, false},
		{"una imagen con src de datos", `<img src="data:image/png;base64,AAAA">`, false},
		{"un vídeo con src", `<video src="https://ejemplo.com/x.mp4"></video>`, false},
		{"un src junto al adjunto", `<img data-adjunto="captura.png" src="https://ejemplo.com/x.png">`, false},
		{"un enlace con javascript", `<a href="javascript:alert(1)">x</a>`, false},
		{"un enlace con javascript escondido en una entidad", `<a href="java&#115;cript:alert(1)">x</a>`, false},
		{"un enlace con data", `<a href="data:text/html,<script>alert(1)</script>">x</a>`, false},
		{"un enlace con blob", `<a href="blob:https://ejemplo.com/1234">x</a>`, false},
		{"un enlace con un espacio antes del esquema", `<a href=" javascript:alert(1)">x</a>`, false},
		{"un enlace relativo, que no es de los tres esquemas", `<a href="/tickets/1">x</a>`, false},
		{"un enlace a la ficha de un ticket", `<a href="/tickets/IN-2026-0005">x</a>`, true},
		// A tag that is not in the list either, regardless of which one it is.
		{"una tabla", `<table><tr><td>x</td></tr></table>`, false},
		{"un div", `<div>Hola</div>`, false},
		{"una imagen sin su adjunto", `<img>`, false},
		{"un adjunto sin nombre", `<img data-adjunto="">`, false},
		{"un atributo de más en un párrafo", `<p class="grande">Hola</p>`, false},
		{"una etiqueta en mayúsculas", `<SCRIPT>alert(1)</SCRIPT>`, false},
		// And the same with the mention: a `data-mencion` that is not an account identifier —neither
		// zero, nor leading zeros, nor letters, nor empty— is rejected, and the whole body with it.
		{"una mención al cero", `<span data-mencion="0">x</span>`, false},
		{"una mención con ceros a la izquierda", `<span data-mencion="007">x</span>`, false},
		{"una mención que no es un número", `<span data-mencion="abc">x</span>`, false},
		{"una mención vacía", `<span data-mencion="">x</span>`, false},
		{"una mención de más de dieciocho cifras", `<span data-mencion="1234567890123456789">x</span>`, false},
		{"un span con un atributo de más", `<span data-mencion="12" class="grande">x</span>`, false},
		{"un span sin su mención", `<span>x</span>`, false},
		{"una mención en otra etiqueta", `<p data-mencion="12">x</p>`, false},
	}

	for _, caso := range cases {
		obtenido, err := SanitizeBody(caso.body)

		if !caso.expected {
			if !errors.Is(err, ErrBodyNotAllowed) {
				t.Fatalf("%s: se esperaba %v y salió %v", caso.name, ErrBodyNotAllowed, err)
			}

			continue
		}

		if err != nil {
			t.Fatalf("%s: se esperaba que pasara y se rechazó con %v", caso.name, err)
		}

		// What enters is stored **as is**: neither is the HTML completed nor are tags removed.
		if obtenido != caso.body {
			t.Fatalf("%s: se esperaba guardar %q y se guardó %q", caso.name, caso.body, obtenido)
		}
	}
}

// TestTextOfBody checks that the text of an allowed HTML is read for what it says: it is what makes
// a formatted description still say the same as it did without formatting.
func TestTextOfBody(t *testing.T) {
	body := `<p>Hola mi PC <strong>no funciona</strong>, me aparece esto:</p><img data-adjunto="captura.png"><ul><li>Error 1</li></ul>`

	text := TextPlano(body)

	if !strings.Contains(text, "no funciona") {
		t.Fatalf("el texto plano no lleva lo que se escribió: %q", text)
	}
	if strings.Contains(text, "data-adjunto") || strings.Contains(text, "<p>") {
		t.Fatalf("el texto plano lleva etiquetas: %q", text)
	}
}

// TestTextLikeHtml checks the conversion of plain text to HTML, which is what the reason for
// a re-escalation needs: it is stored as a comment on the internal ticket, and a reason with a `<` cannot be read as
// a tag. The `&` goes first, or the newly written `&lt;` would be escaped again.
func TestTextLikeHtml(t *testing.T) {
	convertido := TextLikeHtml(`El error <NULL> sale con & y "comillas"`)

	quiere := `El error &lt;NULL&gt; sale con &amp; y "comillas"`
	if convertido != quiere {
		t.Fatalf("TextoComoHtml = %q, se esperaba %q", convertido, quiere)
	}
}

// TestVideoExtensions checks the four added on 2026-09-26 (decision 47), which are
// served **inline** so they can be viewed inside the ticket.
func TestVideoExtensions(t *testing.T) {
	kinds := map[string]string{
		"grabacion.mp4":  "video/mp4",
		"grabacion.webm": "video/webm",
		"grabacion.mov":  "video/quicktime",
		"grabacion.avi":  "video/x-msvideo",
	}

	for name, kind := range kinds {
		if !extensionAdmitida(name) {
			t.Fatalf("%s debería estar en la lista cerrada de extensiones", name)
		}

		// The attachment's hyphen and distribution are uppercased without changing anything: the extension is compared
		// in lowercase.
		if !extensionAdmitida(strings.ToUpper(name)) {
			t.Fatalf("%s debería admitirse también en mayúsculas", strings.ToUpper(name))
		}

		if obtenido := kindOfFile(name); obtenido != kind {
			t.Fatalf("tipoDeArchivo(%s) = %q, se esperaba %q", name, obtenido, kind)
		}

		if !itselfCanPrevisualizar(name) {
			t.Fatalf("%s debería servirse en línea", name)
		}

		if _, disposicion := ServirWith(name, true); disposicion != "inline" {
			t.Fatalf("%s debería servirse en línea y se sirve como %q", name, disposicion)
		}
	}

	// `svg` is accepted **only as a download**: it can carry code inside and the browser executes it when
	// opening it inline.
	if _, disposicion := ServirWith("dibujo.svg", true); disposicion != "attachment" {
		t.Fatalf("el svg debería descargarse siempre y se sirve como %q", disposicion)
	}
}

func TestCommentTextForEmail(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"paragraphs", "<p>Hola</p><p>Mundo</p>", "Hola\n\nMundo"},
		{"line break", "<p>Hola<br>Mundo</p>", "Hola\nMundo"},
		{"list", "<ul><li>Uno</li><li>Dos</li></ul>", "- Uno\n- Dos"},
		{"link text", `<p>Mira <a href="https://example.test">esto</a></p>`, "Mira esto"},
		{"image ignored", `<p>Texto</p><img src="https://example.test/imagen.png">`, "Texto"},
		{"empty", "<p></p>", ""},
		{"entities", "<p>A &amp; B &lt; C</p>", "A & B < C"},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := CommentTextForEmail(test.body); got != test.want {
				t.Fatalf("CommentTextForEmail(%q) = %q, se esperaba %q", test.body, got, test.want)
			}
		})
	}
}
