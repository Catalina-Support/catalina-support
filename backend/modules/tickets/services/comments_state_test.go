package services

import (
	"fmt"
	"testing"
	"time"

	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// TestRequesterResponseReactivatesMain verifies the full behavior against
// PostgreSQL: comment, state, and history are born together, and the actor of the movement is whoever
// requested the ticket (docs/modules/tickets.md, section 27.3).
func TestRequesterResponseReactivatesMain(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)
	number, mainID, requester := createMainOfUser(t, tx)
	servicio.SetAccounts(accountsStub{requester.ID: requester})
	prepareMainWaiting(t, tx, mainID)
	historyBefore := countTransicionesExactas(t, tx, mainID, repositories.StateWaiting, repositories.StateInProgreso)

	actor := auth.Identity{ID: requester.ID, Role: requester.Role}
	if _, err := servicio.Comment(number, "Ya envié la información solicitada", actor); err != nil {
		t.Fatalf("el comentario del solicitante falló: %v", err)
	}

	if state := stateOfMain(t, tx, mainID); state != repositories.StateInProgreso {
		t.Fatalf("el ticket quedó en %q; se esperaba %q", state, repositories.StateInProgreso)
	}
	if after := countTransicionesExactas(t, tx, mainID, repositories.StateWaiting, repositories.StateInProgreso); after != historyBefore+1 {
		t.Fatalf("se esperaba una transición nueva y hubo %d (antes %d)", after, historyBefore)
	}

	var actorID int64
	if err := tx.Raw(`SELECT actor_id FROM ticket_history
		WHERE ticket_id = ? AND from_state = ? AND to_state = ?
		ORDER BY id DESC LIMIT 1`, mainID, repositories.StateWaiting, repositories.StateInProgreso).
		Scan(&actorID).Error; err != nil {
		t.Fatalf("no se pudo leer el actor del historial: %v", err)
	}
	if actorID != requester.ID {
		t.Fatalf("el actor del movimiento es %d; se esperaba al solicitante %d", actorID, requester.ID)
	}
}

// TestEmptyRequesterResponseReactivatesMain covers the comment that is born without a body to
// receive an attachment later: it is still a new response and applies the same transition.
func TestEmptyRequesterResponseReactivatesMain(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)
	number, mainID, requester := createMainOfUser(t, tx)
	servicio.SetAccounts(accountsStub{requester.ID: requester})
	prepareMainWaiting(t, tx, mainID)

	if _, err := servicio.Comment(number, "", auth.Identity{ID: requester.ID, Role: requester.Role}); err != nil {
		t.Fatalf("el comentario vacío del solicitante falló: %v", err)
	}
	if state := stateOfMain(t, tx, mainID); state != repositories.StateInProgreso {
		t.Fatalf("el comentario vacío dejó el ticket en %q", state)
	}
}

// TestOtherPersonsCommentDoesNotReactivateMain fixes the exact identity: not even another person
// authorized to comment on the main ticket replaces the requester for this automation.
func TestOtherPersonsCommentDoesNotReactivateMain(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)
	number, mainID, requester := createMainOfUser(t, tx)
	prepareMainWaiting(t, tx, mainID)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	servicio.SetAccounts(accountsStub{requester.ID: requester, support.ID: support})

	if _, err := servicio.Comment(number, "Seguimos pendientes de tu respuesta", auth.Identity{ID: support.ID, Role: support.Role}); err != nil {
		t.Fatalf("el comentario de Soporte falló: %v", err)
	}
	if state := stateOfMain(t, tx, mainID); state != repositories.StateWaiting {
		t.Fatalf("un comentario ajeno cambió el estado a %q", state)
	}
}

// TestInternalResponseDoesNotReactivateMain avoids extending the rule to the internal thread: even if the person
// commenting matches the requester, that thread has an independent lifecycle.
func TestInternalResponseDoesNotReactivateMain(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)
	internal, main := aInternal(t, tx)
	prepareMainWaiting(t, tx, main.ID)

	// To isolate the rule from the thread type, the test temporarily makes the requester and an
	// actor authorized on the internal ticket match. Everything is undone when the test transaction ends.
	development := accountOfTheBase(t, tx, auth.RoleDevelopment, true)
	if err := tx.Exec(`UPDATE tickets SET requester_id = ? WHERE id = ?`, development.ID, main.ID).Error; err != nil {
		t.Fatalf("no se pudo preparar el solicitante: %v", err)
	}
	if err := tx.Exec(`UPDATE internal_tickets SET state = ? WHERE id = ?`, repositories.StateInProgreso, internal.ID).Error; err != nil {
		t.Fatalf("no se pudo preparar el interno: %v", err)
	}

	if _, err := servicio.Comment(internal.Number, "Comentario en el hilo interno", auth.Identity{ID: development.ID, Role: development.Role}); err != nil {
		t.Fatalf("el comentario del interno falló: %v", err)
	}
	if state := stateOfMain(t, tx, main.ID); state != repositories.StateWaiting {
		t.Fatalf("un comentario interno cambió el principal a %q", state)
	}
}

// TestEditCommentDoesNotReactivateMain demonstrates that the automation belongs only to comment
// creation. Editing an earlier response later does not count as a new response.
func TestEditCommentDoesNotReactivateMain(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)
	number, mainID, requester := createMainOfUser(t, tx)
	servicio.SetAccounts(accountsStub{requester.ID: requester})
	actor := auth.Identity{ID: requester.ID, Role: requester.Role}

	if err := tx.Exec(`UPDATE tickets SET state = ? WHERE id = ?`, repositories.StateInProgreso, mainID).Error; err != nil {
		t.Fatalf("no se pudo preparar el principal: %v", err)
	}
	comment, err := servicio.Comment(number, "Respuesta anterior", actor)
	if err != nil {
		t.Fatalf("no se pudo crear el comentario que se editará: %v", err)
	}
	prepareMainWaiting(t, tx, mainID)

	if _, err := servicio.EditComment(number, comment.ID, "Respuesta anterior corregida", actor); err != nil {
		t.Fatalf("no se pudo editar el comentario: %v", err)
	}
	if state := stateOfMain(t, tx, mainID); state != repositories.StateWaiting {
		t.Fatalf("editar el comentario cambió el estado a %q", state)
	}
}

// createMainOfUser builds the whole contract these tests need inside their
// transaction. It reads no tickets or seeder accounts, and the service helper's rollback removes it.
func createMainOfUser(t *testing.T, tx *gorm.DB) (string, int64, auth.Account) {
	t.Helper()

	requester := createAccountToComment(t, tx, auth.RoleUser)
	var categoryID int64
	if err := tx.Raw(`SELECT id FROM ticket_categories WHERE normalized = 'general'`).Scan(&categoryID).Error; err != nil {
		t.Fatalf("no se pudo leer la categoría de fábrica: %v", err)
	}
	if categoryID == 0 {
		t.Fatal("no existe la categoría de fábrica de la migración")
	}

	var secuencia int
	if err := tx.Raw(`SELECT COALESCE(MAX(number_seq), 0) + 1 FROM tickets WHERE number_year = 2099`).Scan(&secuencia).Error; err != nil {
		t.Fatalf("no se pudo reservar el número del ticket de prueba: %v", err)
	}
	number := fmt.Sprintf("TEST-2099-%04d", secuencia)
	var mainID int64
	if err := tx.Raw(`INSERT INTO tickets
		(number, number_year, number_seq, subject, description, state, priority, category_id, requester_id, created_by_id)
		VALUES (?, 2099, ?, 'Respuesta del solicitante', 'Contrato aislado de prueba', 'new', 'medium', ?, ?, ?)
		RETURNING id`, number, secuencia, categoryID, requester.ID, requester.ID).Scan(&mainID).Error; err != nil {
		t.Fatalf("no se pudo crear el ticket de prueba: %v", err)
	}

	return number, mainID, requester
}

func createAccountToComment(t *testing.T, tx *gorm.DB, rol string) auth.Account {
	t.Helper()
	unico := time.Now().UnixNano()
	account := auth.Account{
		Name: "Prueba", LastName: "Comentarios", Role: rol, Origin: auth.OriginLocal, IsActive: true,
		Email: fmt.Sprintf("comentarios-%s-%d@example.test", rol, unico),
	}
	if err := tx.Raw(`INSERT INTO users (name, last_name, email, role, origin, is_active)
		VALUES (?, ?, ?, ?, ?, true) RETURNING id`, account.Name, account.LastName, account.Email, account.Role, account.Origin).
		Scan(&account.ID).Error; err != nil {
		t.Fatalf("no se pudo crear la cuenta %s de prueba: %v", rol, err)
	}
	return account
}

func prepareMainWaiting(t *testing.T, tx *gorm.DB, mainID int64) {
	t.Helper()
	if err := tx.Exec(`UPDATE tickets SET state = ? WHERE id = ?`, repositories.StateWaiting, mainID).Error; err != nil {
		t.Fatalf("no se pudo dejar el principal en espera: %v", err)
	}
}

func countTransicionesExactas(t *testing.T, tx *gorm.DB, mainID int64, from, to string) int64 {
	t.Helper()
	var total int64
	if err := tx.Raw(`SELECT count(*) FROM ticket_history
		WHERE ticket_id = ? AND from_state = ? AND to_state = ?`, mainID, from, to).Scan(&total).Error; err != nil {
		t.Fatalf("no se pudo contar el historial de estado: %v", err)
	}
	return total
}
