package repositories

import (
	"testing"
	"time"
)

// TestClosedTicketsGoLast checks the ordering that the list promises: the active queue comes
// first, ordered by priority and age, and closed tickets are pushed to the end.
func TestClosedTicketsGoLast(t *testing.T) {
	_, tickets, tx := repositorioOfTest(t)

	var requesterID, categoryID int64
	if err := tx.Raw(`SELECT requester_id, category_id FROM tickets WHERE category_id IS NOT NULL LIMIT 1`).
		Row().Scan(&requesterID, &categoryID); err != nil || requesterID == 0 || categoryID == 0 {
		t.Skip("no hay un ticket con solicitante y categoría para preparar el caso")
	}

	insert := func(number string, seq int, state, priority string, createdAt time.Time) {
		t.Helper()
		if err := tx.Exec(`
			INSERT INTO tickets
				(number, request_type, number_year, number_seq, subject, description, state, priority,
				 requester_id, created_by_id, category_id, created_at, updated_at)
			VALUES (?, 'incident', 2026, ?, ?, 'descripción', ?, ?, ?, ?, ?, ?, ?)`,
			number, seq, "orden-"+number, state, priority,
			requesterID, requesterID, categoryID, createdAt, createdAt).Error; err != nil {
			t.Fatalf("no se pudo insertar %s: %v", number, err)
		}
	}

	old := time.Now().Add(-3 * time.Hour)
	insert("ORD-2026-0001", 9201, StateClosed, PriorityCritical, old)
	insert("ORD-2026-0002", 9202, StateInProgreso, PriorityLow, old.Add(time.Minute))
	insert("ORD-2026-0003", 9203, StateNew, PriorityCritical, old.Add(2*time.Minute))
	insert("ORD-2026-0004", 9204, StateClosed, PriorityLow, old.Add(3*time.Minute))

	found, _, err := tickets.List(Filters{Query: "ORD-2026-", Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("List falló: %v", err)
	}
	if len(found) != 4 {
		t.Fatalf("se esperaban 4 tickets y llegaron %d", len(found))
	}
	if found[0].State == StateClosed || found[1].State == StateClosed {
		t.Fatalf("los cerrados no pueden ocupar la cabecera: %+v", found)
	}
	if found[0].Number != "ORD-2026-0003" || found[1].Number != "ORD-2026-0002" {
		t.Fatalf("la cola activa debe ir por prioridad y antigüedad: %+v", found)
	}
	if found[2].State != StateClosed || found[3].State != StateClosed {
		t.Fatalf("los cerrados deben quedar al final: %+v", found)
	}
}

// TestClosedInternalsGoLast uses the shared closure (`closed_at`), because an internal ticket
// keeps `resuelto` as its stored state.
func TestClosedInternalsGoLast(t *testing.T) {
	_, tickets, tx := repositorioOfTest(t)

	var requesterID, categoryID int64
	if err := tx.Raw(`SELECT requester_id, category_id FROM tickets WHERE category_id IS NOT NULL LIMIT 1`).
		Row().Scan(&requesterID, &categoryID); err != nil || requesterID == 0 || categoryID == 0 {
		t.Skip("no hay un ticket con solicitante y categoría para preparar el caso")
	}

	old := time.Now().Add(-2 * time.Hour)
	createMain := func(number string, seq int) int64 {
		t.Helper()
		if err := tx.Exec(`
			INSERT INTO tickets
				(number, request_type, number_year, number_seq, subject, description, state, priority,
				 requester_id, created_by_id, category_id, created_at, updated_at)
			VALUES (?, 'incident', 2026, ?, ?, 'descripción', 'escalated', 'medium', ?, ?, ?, ?, ?)`,
			number, seq, number, requesterID, requesterID, categoryID, old, old).Error; err != nil {
			t.Fatalf("no se pudo insertar el principal %s: %v", number, err)
		}
		var id int64
		if err := tx.Raw(`SELECT id FROM tickets WHERE number = ?`, number).Scan(&id).Error; err != nil {
			t.Fatalf("no se pudo leer el principal %s: %v", number, err)
		}
		return id
	}

	openID := createMain("ORDINT-2026-0001", 9101)
	closedID := createMain("ORDINT-2026-0002", 9102)
	if err := tx.Exec(`
		INSERT INTO internal_tickets
			(ticket_id, number, state, escalation_reason, created_by_id, created_at, updated_at)
		VALUES (?, 'INT-ORDINT-2026-0001', 'in_progress', 'motivo', ?, ?, ?)`,
		openID, requesterID, old, old).Error; err != nil {
		t.Fatalf("no se pudo insertar el interno abierto: %v", err)
	}
	if err := tx.Exec(`
		INSERT INTO internal_tickets
			(ticket_id, number, state, escalation_reason, created_by_id, resolved_at, closed_at, created_at, updated_at)
		VALUES (?, 'INT-ORDINT-2026-0002', 'resolved', 'motivo', ?, ?, ?, ?, ?)`,
		closedID, requesterID, old, old, old, old).Error; err != nil {
		t.Fatalf("no se pudo insertar el interno cerrado: %v", err)
	}

	found, _, err := tickets.ListInternals(Filters{Query: "ORDINT-2026-", Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("ListInternals falló: %v", err)
	}
	if len(found) != 2 {
		t.Fatalf("se esperaban 2 internos y llegaron %d", len(found))
	}
	if found[0].ClosedAt != nil {
		t.Fatalf("el interno abierto debe ir primero: %+v", found)
	}
	if found[1].ClosedAt == nil {
		t.Fatalf("el interno cerrado debe quedar al final: %+v", found)
	}
}

// TestBoardOrderUsesPriorityThenUpdated checks the order the Kanban board promises: priority first,
// then the most recently updated card.
func TestBoardOrderUsesPriorityThenUpdated(t *testing.T) {
	_, tickets, tx := repositorioOfTest(t)

	var requesterID, categoryID int64
	if err := tx.Raw(`SELECT requester_id, category_id FROM tickets WHERE category_id IS NOT NULL LIMIT 1`).
		Row().Scan(&requesterID, &categoryID); err != nil || requesterID == 0 || categoryID == 0 {
		t.Skip("no hay un ticket con solicitante y categoría para preparar el caso")
	}

	old := time.Now().Add(-3 * time.Hour)
	insert := func(number string, seq int, priority string, updated time.Time) {
		t.Helper()
		if err := tx.Exec(`
			INSERT INTO tickets
				(number, request_type, number_year, number_seq, subject, description, state, priority,
				 requester_id, created_by_id, category_id, created_at, updated_at)
			VALUES (?, 'incident', 2026, ?, ?, 'descripción', 'in_progress', ?, ?, ?, ?, ?, ?)`,
			number, seq, "board-"+number, priority,
			requesterID, requesterID, categoryID, old, updated).Error; err != nil {
			t.Fatalf("no se pudo insertar %s: %v", number, err)
		}
	}

	insert("ORDB-2026-0001", 9301, PriorityMedium, old.Add(10*time.Minute))
	insert("ORDB-2026-0002", 9302, PriorityCritical, old)
	insert("ORDB-2026-0003", 9303, PriorityMedium, old.Add(5*time.Minute))

	found, _, err := tickets.List(Filters{Query: "ORDB-2026-", Order: "board", Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("List falló: %v", err)
	}
	if len(found) != 3 {
		t.Fatalf("se esperaban 3 tickets y llegaron %d", len(found))
	}
	if found[0].Number != "ORDB-2026-0002" ||
		found[1].Number != "ORDB-2026-0001" ||
		found[2].Number != "ORDB-2026-0003" {
		t.Fatalf("orden del tablero = %+v", found)
	}
}
