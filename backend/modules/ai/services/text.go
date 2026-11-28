package services

import "strings"

// MaxText is the most that is sent to the engine, in characters (docs/modules/ai.md, decision 6).
//
// The cap belongs to the `ai` module and not to `tickets` on purpose: whoever sends the text sends
// what there is, and whoever knows the engine knows how much fits.
const MaxText = 6000

// trim leaves the text at the cap **by removing from the beginning**.
//
// What happened last is exactly what has to be read: if a ticket has two hundred comments, the
// summary is written from the current ones and not from the first (docs/modules/ai.md, decision 6).
//
// The cut is measured in characters and not in bytes —Spanish text carries accents, and each one
// takes two bytes: cutting by bytes would split a letter in half— and, when there is a line break
// near the cut, it starts at the next line so as not to begin mid-word.
func trim(text string) string {
	text = strings.TrimSpace(text)
	if len(text) <= MaxText {
		return text
	}

	letras := []rune(text)
	corte := string(letras[len(letras)-MaxText:])

	if salto := strings.IndexByte(corte, '\n'); salto >= 0 && salto <= maxSettingOfLine {
		corte = corte[salto+1:]
	}

	return corte
}

// trimJerarquizado preserves the structured header and the base data of the target ticket, plus the
// recent end. That way a long context loses neither the mandatory fact nor the latest part of the
// timeline; only the old conversation in the middle disappears first.
func trimJerarquizado(text string) string {
	text = strings.TrimSpace(text)
	letras := []rune(text)
	if len(letras) <= MaxText {
		return text
	}

	const prefijo = 2200
	beginning := string(letras[:prefijo])
	if corte := strings.LastIndex(beginning, "\n"); corte > 0 {
		beginning = beginning[:corte]
	}
	restantes := MaxText - len([]rune(beginning))
	final := string(letras[len(letras)-restantes:])
	if corte := strings.Index(final, "\n"); corte >= 0 {
		final = final[corte+1:]
	}
	return strings.TrimSpace(beginning) + "\n[OLDER_TIMELINE_TRUNCATED]\n" + strings.TrimSpace(final)
}

// trimPalabras cuts a text down to the word cap.
//
// The cap is requested from the engine in the task, but **it is not trusted**: a small model goes
// over it, and a list field that takes up half the screen stops being a summary. What is cut is
// marked with an ellipsis, so it does not look like the text is complete.
func trimPalabras(text string, palabras int) string {
	text = strings.TrimSpace(text)
	if palabras <= 0 {
		return text
	}

	partes := strings.Fields(text)
	if len(partes) <= palabras {
		return text
	}

	return strings.Join(partes[:palabras], " ") + "…"
}

// maxSettingOfLine is how far a line break is searched for so the cut starts at a whole line. Beyond
// that, it cuts wherever it has to: removing another hundred characters just to avoid starting
// mid-word would lose text that is actually needed.
const maxSettingOfLine = 200
