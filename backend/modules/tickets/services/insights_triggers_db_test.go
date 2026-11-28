package services

import (
	"testing"

	"catalina-support/backend/shared/auth"
)

// insightsDouble records what the tickets module asked the engine for, without an engine or a queue.
type insightsDoble struct {
	pedidos []SummaryInput
}

func (i *insightsDoble) Request(input SummaryInput) {
	i.pedidos = append(i.pedidos, input)
}

func (i *insightsDoble) Of([]string) (map[string]Summaries, error) {
	return map[string]Summaries{}, nil
}

func kindsPedidos(doble *insightsDoble) []string {
	kinds := make([]string, 0, len(doble.pedidos))
	for _, pedido := range doble.pedidos {
		kinds = append(kinds, pedido.Kind)
	}
	return kinds
}

func countKind(doble *insightsDoble, kind string) int {
	total := 0
	for _, pedido := range doble.pedidos {
		if pedido.Kind == kind {
			total++
		}
	}
	return total
}

// TestCommentDoesNotRequestStableSummary fixes the 1.0.3 rule: a comment only moves the last action.
// Both versions of the main ticket —public and internal— keep requesting their Last action.
func TestCommentDoesNotRequestStableSummary(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)
	number, _, requester := createMainOfUser(t, tx)
	servicio.SetAccounts(accountsStub{requester.ID: requester})
	doble := &insightsDoble{}
	servicio.SetInsights(doble)

	if _, err := servicio.Comment(number, "Comentario que no cambia el motivo", auth.Identity{ID: requester.ID, Role: requester.Role}); err != nil {
		t.Fatalf("el comentario falló: %v", err)
	}

	if got := countKind(doble, KindSummary); got != 0 {
		t.Fatalf("un comentario pidió %d Summary; se esperaba ninguno (%v)", got, kindsPedidos(doble))
	}
	if got := countKind(doble, KindLastAction); got != 2 {
		t.Fatalf("un comentario pidió %d Last action; se esperaban las dos versiones (%v)", got, kindsPedidos(doble))
	}
}

// TestEditCommentDoesNotRequestSummary covers editing and deletion: they change the conversation, not the
// ticket's reason.
func TestEditCommentDoesNotRequestSummary(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)
	number, _, requester := createMainOfUser(t, tx)
	servicio.SetAccounts(accountsStub{requester.ID: requester})
	actor := auth.Identity{ID: requester.ID, Role: requester.Role}

	comment, err := servicio.Comment(number, "Texto original", actor)
	if err != nil {
		t.Fatalf("no se pudo crear el comentario: %v", err)
	}

	doble := &insightsDoble{}
	servicio.SetInsights(doble)
	if _, err := servicio.EditComment(number, comment.ID, "Texto corregido", actor); err != nil {
		t.Fatalf("no se pudo editar el comentario: %v", err)
	}
	if got := countKind(doble, KindSummary); got != 0 {
		t.Fatalf("editar un comentario pidió %d Summary (%v)", got, kindsPedidos(doble))
	}

	doble.pedidos = nil
	if err := servicio.DeleteComment(number, comment.ID, actor); err != nil {
		t.Fatalf("no se pudo borrar el comentario: %v", err)
	}
	if got := countKind(doble, KindSummary); got != 0 {
		t.Fatalf("borrar un comentario pidió %d Summary (%v)", got, kindsPedidos(doble))
	}
}

// TestEditOnlyCategoryDoesNotRequestSummary separates text editing from classification: changing the
// category updates the last action, but does not rewrite the reason.
func TestEditOnlyCategoryDoesNotRequestSummary(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)
	number, mainID, requester := createMainOfUser(t, tx)
	servicio.SetAccounts(accountsStub{requester.ID: requester})

	var current, other int64
	if err := tx.Raw(`SELECT category_id FROM tickets WHERE id = ?`, mainID).Scan(&current).Error; err != nil {
		t.Fatalf("no se pudo leer la categoría actual: %v", err)
	}
	if err := tx.Raw(`SELECT c.id FROM ticket_categories c
		WHERE c.active AND c.id <> ? AND NOT EXISTS (
			SELECT 1 FROM ticket_subcategories s WHERE s.category_id = c.id AND s.active
		) ORDER BY c.id LIMIT 1`, current).Scan(&other).Error; err != nil {
		t.Fatalf("no se pudo elegir otra categoría: %v", err)
	}
	if other == 0 {
		t.Skip("no hay otra categoría sin subcategorías activas")
	}

	var fila struct {
		Subject     string
		Description string
	}
	if err := tx.Raw(`SELECT subject, description FROM tickets WHERE id = ?`, mainID).Scan(&fila).Error; err != nil {
		t.Fatalf("no se pudo leer el texto del ticket: %v", err)
	}
	subject, description := fila.Subject, fila.Description

	doble := &insightsDoble{}
	servicio.SetInsights(doble)
	if _, err := servicio.Update(number, UpdateInput{
		Subject:     subject,
		Description: description,
		CategoryID:  &other,
	}, auth.Identity{ID: requester.ID, Role: requester.Role}); err != nil {
		t.Fatalf("cambiar sólo la categoría falló: %v", err)
	}

	if got := countKind(doble, KindSummary); got != 0 {
		t.Fatalf("cambiar sólo la categoría pidió %d Summary (%v)", got, kindsPedidos(doble))
	}
	if got := countKind(doble, KindLastAction); got != 2 {
		t.Fatalf("cambiar sólo la categoría pidió %d Last action; se esperaban dos (%v)", got, kindsPedidos(doble))
	}
}

// TestEditSubjectRequestsSummary keeps the right trigger: the text that feeds the reason does
// change.
func TestEditSubjectRequestsSummary(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)
	number, mainID, requester := createMainOfUser(t, tx)
	servicio.SetAccounts(accountsStub{requester.ID: requester})

	var description string
	if err := tx.Raw(`SELECT description FROM tickets WHERE id = ?`, mainID).Scan(&description).Error; err != nil {
		t.Fatalf("no se pudo leer la descripción: %v", err)
	}

	doble := &insightsDoble{}
	servicio.SetInsights(doble)
	if _, err := servicio.Update(number, UpdateInput{
		Subject:     "Asunto corregido para el motor",
		Description: description,
	}, auth.Identity{ID: requester.ID, Role: requester.Role}); err != nil {
		t.Fatalf("editar el asunto falló: %v", err)
	}

	if got := countKind(doble, KindSummary); got != 2 {
		t.Fatalf("editar el asunto pidió %d Summary; se esperaban las dos versiones (%v)", got, kindsPedidos(doble))
	}
	if got := countKind(doble, KindLastAction); got != 2 {
		t.Fatalf("editar el asunto pidió %d Last action; se esperaban dos (%v)", got, kindsPedidos(doble))
	}
}
