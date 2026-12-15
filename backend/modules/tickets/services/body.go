package services

import (
	"io"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// A ticket's text and a comment's text are formatted HTML, and **the allowlist is the only
// door**: what is not here is not stored (docs/modules/tickets.md, section 2.3).
//
// There is deliberately no tag blacklist. By naming the ones that enter, `script`, `style`, `iframe`,
// `object`, `embed`, and `form` are left out by not being present —and they are rejected, which is different from cleaning them
// silently: a text stored halfway is worse than one rejected—, and a tag that a browser
// invents tomorrow does not enter either unless someone adds it here, which is the review that is
// wanted.
var tagsAdmitidas = map[string]bool{
	"p":  true,
	"br": true,
	// Bold, italic, underline, and strikethrough, each with its two names: the editor writes
	// `strong` and `em`, and the same formatting copied from another site arrives as `b` and `i`.
	"strong": true, "b": true,
	"em": true, "i": true,
	"u": true,
	"s": true, "strike": true,
	"ul": true, "ol": true, "li": true,
	"a": true, "img": true, "video": true,
	// `span` exists only to **tag a person**: it names by identifier, not by the
	// hand-written name (docs/modules/tickets.md, decision 58).
	"span": true,
}

// atributoOfAttachment is the reference to an attachment **by its name**, and the only way the
// text has to name a file: the address is resolved when rendering, with the ticket's attachment list
// that has already been read.
//
// It is what makes there be no stored address inside the text, and with it three
// problems disappear at once: an external image —a counter that tells a third party that someone opened the
// ticket—, a `data:` that grows endlessly inside a row, and a signed address that expires.
const atributoOfAttachment = "data-adjunto"

// atributoOfTheMencion is the way the text has to **tag a person**: the
// identifier of their account, never their hand-written name (docs/modules/tickets.md, decision 58).
//
// It is the same idea as `data-adjunto`: what is shown —the name— is decoration and the datum is the
// identifier, so if someone changes their surname, or there are two people with the same name,
// the mention still points to whom it pointed.
const atributoOfTheMencion = "data-mencion"

// mencionValid is the format of a mention's identifier: **only digits, no leading
// zeros, and 1 to 18 digits** (docs/modules/tickets.md, decision 58). A `0`, a `007`, an `abc`,
// or a `12a` are not account identifiers and are rejected like everything else: here nothing is cleaned
// silently.
//
// The 18-digit limit is that of a signed `bigint`: any real identifier fits and it does not let
// in a number that would not fit in the column.
var mencionValid = regexp.MustCompile(`^[1-9][0-9]{0,17}$`)

// Only a relative link to a ticket's page is accepted. It is what the automatic reclassification
// comment uses and it does not open the door to arbitrary paths.
var enlaceOfTicket = regexp.MustCompile(`^/tickets/(INT-)?[A-Za-z0-9]+-[0-9]{4}-[0-9]+$`)

// The schemes a link may carry.
var esquemasOfEnlace = []string{"http://", "https://", "mailto:"}

// And the ones that never enter. The list above already leaves them out —an address beginning with
// `http://` cannot begin with `javascript:`—, but they are named because they are exactly what a reader
// looks for when they want to know what is rejected: `javascript:` executes code, `data:` puts the file
// inside the text, and `blob:` is a provisional browser address that, once stored, means
// nothing.
var esquemasForbiddens = []string{"javascript:", "data:", "blob:"}

// SanitizeBody checks that a ticket's or comment's text is HTML from the allowlist, and
// returns it **as is**: what passes the door is stored as it arrived.
//
// When it does not pass, it is reported, with `ErrBodyNotAllowed`, and **nothing is stored**: neither the half-done text nor the
// ticket without its description.
//
// **HTML comments and `<!DOCTYPE …>` are let through**: they are not tags and cannot be
// executed, and the browser inserts an `<!--StartFragment-->` when someone pastes formatted text, so
// rejecting them would break pasting. What is checked, one by one, is each tag and each attribute.
//
// It uses Go's own HTML parser and not a regular expression. HTML has its rules
// —a tag closes, an attribute can come without quotes, `&` can be an entity that hides
// a letter— and guessing where each thing ends with patterns is exactly what lets through what it
// should not.
func SanitizeBody(body string) (string, error) {
	analizador := html.NewTokenizer(strings.NewReader(body))

	for {
		switch analizador.Next() {
		case html.ErrorToken:
			// Reaching the end is not a failure: it means the text is over, and everything that was there passed.
			if analizador.Err() == io.EOF {
				return body, nil
			}

			return "", ErrBodyNotAllowed

		case html.StartTagToken, html.SelfClosingTagToken:
			if err := revisarTag(analizador); err != nil {
				return "", err
			}

		case html.EndTagToken:
			name, _ := analizador.TagName()
			if !tagAdmitida(string(name)) {
				return "", ErrBodyNotAllowed
			}
		}
	}
}

// revisarTag checks an open tag and its attributes: the tag must be in the list, and
// each attribute must be one that the tag accepts.
//
// Also, `img`, `video`, and `a` **require their own**: an image or a video exists to show its
// attachment and a link to take somewhere, so without their reference they are nothing, and storing them
// like that would be storing a hole.
func revisarTag(analizador *html.Tokenizer) error {
	name, there_isAtributos := analizador.TagName()

	tag := string(name)
	if !tagAdmitida(tag) {
		return ErrBodyNotAllowed
	}

	referencia := false
	enlace := false
	mencion := false

	for there_isAtributos {
		var key, value []byte
		key, value, there_isAtributos = analizador.TagAttr()

		atributo, content := string(key), string(value)
		if !atributoAdmitido(tag, atributo, content) {
			return ErrBodyNotAllowed
		}

		switch atributo {
		case atributoOfAttachment:
			referencia = true
		case atributoOfTheMencion:
			mencion = true
		case "href":
			enlace = true
		}
	}

	switch tag {
	case "img", "video":
		if !referencia {
			return ErrBodyNotAllowed
		}

	case "a":
		if !referencia && !enlace {
			return ErrBodyNotAllowed
		}

	case "span":
		// `span` is **only** valid with its mention, and without any other attribute: a loose one does not say
		// who is tagged, and it is not a tag stored for its pretty face.
		if !mencion {
			return ErrBodyNotAllowed
		}
	}

	return nil
}

// tagAdmitida says whether the tag is in the allowlist. The parser already returns it in
// lowercase, so `<SCRIPT>` and `<script>` are the same thing and there is no way to sneak it in through case.
func tagAdmitida(tag string) bool { return tagsAdmitidas[tag] }

// atributoAdmitido is the attribute allowlist, which goes **by tag**: `img` and `video` carry
// only the reference to their attachment and `a` carries the reference or its address, and no other tag
// carries any.
//
// Forbidden names are checked separately, even though not being in the list already rejects them, so that
// what is being left out can be read: a `src` would bring in an image or video from outside, a `style` is an
// address inside the text —and it also overrides the conversation width—, and an `on…` is code that
// executes by itself, with an image's `onerror` as the usual case.
func atributoAdmitido(tag, key, value string) bool {
	if atributoForbidden(key) {
		return false
	}

	switch tag {
	case "img", "video":
		return key == atributoOfAttachment && there_isReferenciaOfAttachment(value)

	case "a":
		if key == atributoOfAttachment {
			return there_isReferenciaOfAttachment(value)
		}

		return key == "href" && enlaceAdmitido(value)

	case "span":
		// A `span` **only** carries its mention: any other attribute —a `class`, a `style` that is already
		// forbidden, an invented `data-`— is rejected, and the whole body with it.
		return key == atributoOfTheMencion && mencionValid.MatchString(value)
	}

	return false
}

// atributoForbidden lists the attributes that do not enter even on an allowed tag.
func atributoForbidden(key string) bool {
	if strings.HasPrefix(key, "on") {
		return true
	}

	switch key {
	case "src", "style":
		return true
	}

	return false
}

// there_isReferenciaOfAttachment says whether the file name comes filled in. The name is compared when rendering
// with the ticket's attachments, so what does not exist is left without an address and is not shown: here it only
// checks that the reference says something.
func there_isReferenciaOfAttachment(name string) bool { return strings.TrimSpace(name) != "" }

// enlaceAdmitido says whether a link's address can be stored.
//
// It must start with one of the allowed schemes, and on the **already unescaped** value —the
// parser turns `&#115;` into `s` before we see it—: thus `java&#115;cript:` is looked at as what
// it really is. Leading spaces are removed because the browser ignores them too, and an
// address with a line break inside does not start with any of the three and is left out.
func enlaceAdmitido(destination string) bool {
	value := strings.ToLower(strings.TrimSpace(destination))
	if value == "" {
		return false
	}

	for _, forbidden := range esquemasForbiddens {
		if strings.HasPrefix(value, forbidden) {
			return false
		}
	}

	if enlaceOfTicket.MatchString(strings.TrimSpace(destination)) {
		return true
	}
	for _, admitido := range esquemasOfEnlace {
		if strings.HasPrefix(value, admitido) {
			return true
		}
	}

	return false
}

// TextPlano returns what a formatted text says, without its tags: the text pieces, one
// after another, without inventing separations.
//
// **The inbox search does not use this**: it strips tags in SQL, which is where it has to
// do it to look at all rows at once (docs/modules/tickets.md, section 2.3). It is for whoever
// needs the text from Go, which today is the tests: thus a test can say that what was stored is
// read the same without writing here again a `strings.ReplaceAll` that would not be the same as the browser's.
// navegador.
func TextPlano(body string) string {
	var text strings.Builder

	analizador := html.NewTokenizer(strings.NewReader(body))

	for {
		switch analizador.Next() {
		case html.ErrorToken:
			return text.String()

		case html.TextToken:
			text.Write(analizador.Text())
		}
	}
}

// CommentTextForEmail turns a sanitized comment body into readable plain text for a mail
// template. Paragraphs, list items and explicit line breaks become newlines. The mail renderer
// still escapes the resulting text, so the email never receives unescaped HTML.
func CommentTextForEmail(body string) string {
	var text strings.Builder
	tokenizer := html.NewTokenizer(strings.NewReader(body))

	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return normalizeEmailText(text.String())
		case html.TextToken:
			text.Write(tokenizer.Text())
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := tokenizer.TagName()
			switch string(name) {
			case "br":
				text.WriteString("\n")
			case "p", "div":
				text.WriteString("\n")
			case "li":
				text.WriteString("\n- ")
			}
		case html.EndTagToken:
			name, _ := tokenizer.TagName()
			switch string(name) {
			case "p", "div":
				text.WriteString("\n")
			}
		}
	}
}

// normalizeEmailText trims line edges and collapses repeated blank lines, preserving the
// paragraph separation that the mail template renders with white-space: pre-line.
func normalizeEmailText(text string) string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			if len(out) > 0 && out[len(out)-1] != "" {
				out = append(out, "")
			}
			continue
		}
		out = append(out, line)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}

// TextLikeHtml converts plain text to HTML by escaping what HTML eats —`&`, `<`, and `>`—, and
// leaving line breaks as they are.
//
// It is what the **reason for a re-escalation** needs, which is stored as an internal comment
// (docs/modules/tickets.md, decision 30) while being plain, unformatted text: the reason is not sanitized —Support cannot
// be told that their explanation has one `<` too many— but the comment it lands in is HTML,
// and without escaping, a reason with a `<` would be read as a tag. The `&` goes first: otherwise, the
// `&` of the `&lt;` that were just written would be escaped.
func TextLikeHtml(textPlano string) string {
	escapado := strings.ReplaceAll(textPlano, "&", "&amp;")
	escapado = strings.ReplaceAll(escapado, "<", "&lt;")

	return strings.ReplaceAll(escapado, ">", "&gt;")
}
