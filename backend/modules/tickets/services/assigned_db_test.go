package services

import (
	"testing"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// TestManualAssignmentMovesNewToAssigned checks the state change that now accompanies the first
// assignment. It runs inside the transaction undone by the shared test helper.
func TestManualAssignmentMovesNewToAssigned(t *testing.T) {
	service, tx, accounts := servicioOfCierre(t)

	var fila struct {
		ID     int64
		Number string
	}
	if err := tx.Raw(`SELECT id, number FROM tickets WHERE state = 'new' AND assignee_id IS NULL AND request_type = 'incident' ORDER BY id LIMIT 1`).
		Scan(&fila).Error; err != nil {
		t.Fatalf("no se pudo leer un ticket nuevo: %v", err)
	}
	if fila.ID == 0 {
		t.Skip("no hay un ticket nuevo sin responsable: aplica el seed")
	}

	var support auth.Account
	if err := tx.Raw(`SELECT id, name, last_name, email, role, is_active FROM users WHERE role = 'support' AND is_active ORDER BY id LIMIT 1`).
		Scan(&support).Error; err != nil || support.ID == 0 {
		t.Skip("no hay una cuenta de Soporte activa")
	}
	accounts[support.ID] = support
	service.SetAccounts(accounts)

	actor := auth.Identity{ID: support.ID, Role: auth.RoleSupport}
	if _, err := service.Assign(fila.Number, support.ID, actor); err != nil {
		t.Fatalf("Assign falló: %v", err)
	}

	var state string
	if err := tx.Raw(`SELECT state FROM tickets WHERE id = ?`, fila.ID).Scan(&state).Error; err != nil {
		t.Fatal(err)
	}
	if state != repositories.StateAssigned {
		t.Fatalf("se esperaba %q y quedó %q", repositories.StateAssigned, state)
	}

	var history struct {
		FromState string
		ToState   string
	}
	if err := tx.Raw(`SELECT from_state, to_state FROM ticket_history WHERE ticket_id = ? AND event = 'assigned' ORDER BY id DESC LIMIT 1`, fila.ID).
		Scan(&history).Error; err != nil {
		t.Fatal(err)
	}
	if history.FromState != repositories.StateNew || history.ToState != repositories.StateAssigned {
		t.Fatalf("el historial de asignación quedó %+v", history)
	}
}

// TestReassignmentKeepsTheStartedState proves that assigning again never sends an in-progress
// ticket back to the assigned phase.
func TestReassignmentKeepsTheStartedState(t *testing.T) {
	service, tx, accounts := servicioOfCierre(t)

	var fila struct {
		ID     int64
		Number string
	}
	if err := tx.Raw(`SELECT id, number FROM tickets WHERE state = 'new' AND assignee_id IS NULL AND request_type = 'incident' ORDER BY id LIMIT 1`).
		Scan(&fila).Error; err != nil || fila.ID == 0 {
		t.Skip("no hay un ticket nuevo sin responsable")
	}
	if err := tx.Exec(`UPDATE tickets SET state = 'in_progress', assignee_id = (SELECT id FROM users WHERE role = 'support' AND is_active ORDER BY id LIMIT 1) WHERE id = ?`, fila.ID).Error; err != nil {
		t.Fatal(err)
	}
	var support auth.Account
	if err := tx.Raw(`SELECT id, name, last_name, email, role, is_active FROM users WHERE role = 'support' AND is_active ORDER BY id DESC LIMIT 1`).
		Scan(&support).Error; err != nil || support.ID == 0 {
		t.Skip("no hay una cuenta de Soporte activa")
	}
	accounts[support.ID] = support
	service.SetAccounts(accounts)
	if _, err := service.Assign(fila.Number, support.ID, auth.Identity{ID: support.ID, Role: auth.RoleSupport}); err != nil {
		t.Fatalf("Assign falló: %v", err)
	}
	var state string
	if err := tx.Raw(`SELECT state FROM tickets WHERE id = ?`, fila.ID).Scan(&state).Error; err != nil {
		t.Fatal(err)
	}
	if state != repositories.StateInProgreso {
		t.Fatalf("reasignar no debe devolver a assigned: quedó %q", state)
	}
}
