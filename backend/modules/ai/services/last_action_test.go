package services

import (
	"strings"
	"testing"
)

func TestLastActionRequiresActorActionAndDoesNotCopyReason(t *testing.T) {
	context := `[TARGET_REASON] El aviso de caducidad no existe: hay que añadirlo al módulo de acceso.
[TARGET_LAST_EVENT] closed
[TARGET_LAST_ACTOR] Soporte Uno
[TARGET_LAST_STATE] closed
[TARGET_LAST_COMMENT] El incidente quedó solucionado.`

	if lastActionValid("El aviso de caducidad no existe: hay que añadirlo al módulo de acceso.", context) {
		t.Fatal("copiar la razón no puede ser una última acción válida")
	}
	if lastActionValid("El ticket fue cerrado.", context) {
		t.Fatal("la última acción debe conservar el nombre visible del actor")
	}
	if !lastActionValid("Soporte Uno cerró el ticket porque el incidente quedó solucionado.", context) {
		t.Fatal("una frase con actor y cierre debería ser válida")
	}
}

func TestHierarchicalTrimPreservesTargetAnchorsAndEnd(t *testing.T) {
	text := "[TARGET_LAST_EVENT] closed\n[TARGET_LAST_ACTOR] Soporte Uno\n" + strings.Repeat("historial antiguo\n", 600) + "evento final"
	recortado := trimJerarquizado(text)
	if !strings.Contains(recortado, "[TARGET_LAST_EVENT] closed") || !strings.Contains(recortado, "evento final") {
		t.Fatalf("el recorte perdió anclas: %q", recortado)
	}
}

func TestLastActionFallbackCombinesEventAndComment(t *testing.T) {
	context := `[TARGET_LAST_EVENT] closed
[TARGET_LAST_ACTOR] Soporte Uno
[TARGET_LAST_STATE] closed
[TARGET_LAST_COMMENT] El incidente quedó solucionado.`

	text, there_is := respaldoOfLastAction(context, "es", 40)
	if !there_is || text != "Soporte Uno cerró el ticket: El incidente quedó solucionado." {
		t.Fatalf("respaldo inesperado: %q, hay=%v", text, there_is)
	}
}

func TestLastActionFallbackCoversMovementsWithoutComment(t *testing.T) {
	cases := map[string]string{
		"edited": "actualizó el ticket", "priority": "cambió la prioridad del ticket",
		"escalated": "escaló el ticket", "returned": "devolvió el ticket",
		"observer_added": "añadió un observador", "observer": "quitó un observador",
	}
	for evento, action := range cases {
		text, there_is := respaldoOfLastAction("[TARGET_LAST_EVENT] "+evento+"\n[TARGET_LAST_ACTOR] Soporte Uno", "es", 40)
		if !there_is || text != "Soporte Uno "+action {
			t.Errorf("%s: respaldo inesperado %q (hay=%v)", evento, text, there_is)
		}
	}
}
