package services

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTrimRemovesFromBeginningAndPreservesEnd(t *testing.T) {
	beginning := "PRINCIPIO: esto ya no importa\n" + strings.Repeat("relleno que hace bulto\n", 400)
	text := beginning + "Última acción: se pidió una captura"

	recortado := trim(text)

	if utf8.RuneCountInString(recortado) > MaxText {
		t.Errorf("el texto recortado tiene %d caracteres y el tope es %d", utf8.RuneCountInString(recortado), MaxText)
	}
	if strings.Contains(recortado, "PRINCIPIO") {
		t.Error("el recorte tiene que quitar por el principio")
	}
	if !strings.HasSuffix(recortado, "Última acción: se pidió una captura") {
		t.Error("el recorte tiene que conservar el final del texto, que es lo último que pasó")
	}
}

func TestTrimLeavesTextThatAlreadyFits(t *testing.T) {
	text := "Asunto: No puedo entrar\n\nConversación (de lo más antiguo a lo más reciente):\n- user1 (comentario): Sigue fallando.\n"

	if recortado := trim(text); recortado != strings.TrimSpace(text) {
		t.Errorf("un texto que cabe no se toca, y quedó %q", recortado)
	}
}

func TestTrimDoesNotSplitLetterInHalf(t *testing.T) {
	// Each "á" takes two bytes: cutting by bytes would leave the text with a broken letter.
	text := strings.Repeat("á", MaxText*2)

	recortado := trim(text)

	if !utf8.ValidString(recortado) {
		t.Error("el recorte tiene que dejar un texto válido, sin media letra al principio")
	}
	if letras := utf8.RuneCountInString(recortado); letras > MaxText {
		t.Errorf("el texto recortado tiene %d caracteres y el tope es %d", letras, MaxText)
	}
}

func TestTrimStartsAtFullLineWhenPossible(t *testing.T) {
	// The cut falls four characters before the end of a line and there is a line break nearby, so it
	// starts at the next line instead of mid-word. The math: the head is 5,941 characters, the tail
	// 5,996, and the cut starts at 5,937 —four "a"s before the break—.
	cabeza := strings.Repeat("a", 5940) + "\n"
	queue := "EL FINAL" + strings.Repeat("z", 5988)
	text := cabeza + queue

	recortado := trim(text)

	if !strings.HasPrefix(recortado, "EL FINAL") {
		t.Errorf("el recorte tendría que empezar en la línea siguiente, y empieza por %q", recortado[:20])
	}
}

func TestWordLimitTrimsAndSaysSo(t *testing.T) {
	recortado := trimPalabras("una dos tres cuatro cinco seis", 3)

	if recortado != "una dos tres…" {
		t.Errorf("el recorte de palabras quedó %q", recortado)
	}

	if corto := trimPalabras("una dos", 3); corto != "una dos" {
		t.Errorf("un texto que cabe no se toca, y quedó %q", corto)
	}

	if withoutLimit := trimPalabras("una dos tres", 0); withoutLimit != "una dos tres" {
		t.Errorf("sin tope no se recorta nada, y quedó %q", withoutLimit)
	}
}
