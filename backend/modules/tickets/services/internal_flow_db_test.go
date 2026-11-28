package services

import (
	"errors"
	"strings"
	"testing"

	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

func createInternalOfTest(t *testing.T, tx *gorm.DB, mainID int64, number, state string, creadorID int64) repositories.InternalTicket {
	t.Helper()

	var id int64
	if err := tx.Raw(`INSERT INTO internal_tickets
		(ticket_id, number, state, escalation_reason, created_by_id)
		VALUES (?, ?, ?, 'Motivo de prueba', ?) RETURNING id`,
		mainID, number, state, creadorID).Scan(&id).Error; err != nil {
		t.Fatalf("no se pudo crear el interno de prueba: %v", err)
	}

	var internal repositories.InternalTicket
	if err := tx.Raw(`SELECT id, ticket_id, number, state, resolved_at, closed_at, resolution_kind
		FROM internal_tickets WHERE id = ?`, id).Scan(&internal).Error; err != nil {
		t.Fatalf("no se pudo leer el interno de prueba: %v", err)
	}
	return internal
}

func stateMainOfTest(t *testing.T, tx *gorm.DB, mainID int64) string {
	t.Helper()

	var state string
	if err := tx.Raw(`SELECT state FROM tickets WHERE id = ?`, mainID).Scan(&state).Error; err != nil {
		t.Fatalf("no se pudo leer el estado del principal: %v", err)
	}
	return state
}

func stateInternalOfTest(t *testing.T, tx *gorm.DB, internalID int64) repositories.InternalTicket {
	t.Helper()

	var internal repositories.InternalTicket
	if err := tx.Raw(`SELECT id, state, resolved_at, closed_at, resolution_kind
		FROM internal_tickets WHERE id = ?`, internalID).Scan(&internal).Error; err != nil {
		t.Fatalf("no se pudo leer el interno: %v", err)
	}
	return internal
}

// TestMainClosureWithInternalPending: closure is shared and is not allowed while the
// internal ticket is not resolved. When it is resolved, closure sets closed_at without changing its state.
func TestMainClosureWithInternalPending(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)
	number, mainID, requester := createMainOfUser(t, tx)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	development := createAccountToComment(t, tx, auth.RoleDevelopment)
	servicio.SetAccounts(accountsStub{requester.ID: requester, support.ID: support, development.ID: development})

	if err := tx.Exec(`UPDATE tickets SET state = ? WHERE id = ?`, repositories.StateInProgreso, mainID).Error; err != nil {
		t.Fatalf("no se pudo preparar el principal: %v", err)
	}
	internal := createInternalOfTest(t, tx, mainID, "INT-"+number, repositories.StateWaiting, support.ID)
	actor := auth.Identity{ID: support.ID, Role: auth.RoleSupport}

	if _, err := servicio.Move(number, repositories.StateClosed, "Se cierra", actor); !errors.Is(err, ErrCierreWithInternalPending) {
		t.Fatalf("se esperaba ErrCierreConInternoPendiente y salió %v", err)
	}
	if state := stateMainOfTest(t, tx, mainID); state != repositories.StateInProgreso {
		t.Fatalf("el principal quedó en %q tras un cierre bloqueado", state)
	}

	if err := tx.Exec(`UPDATE internal_tickets SET state = ? WHERE id = ?`, repositories.StateResolved, internal.ID).Error; err != nil {
		t.Fatalf("no se pudo resolver el interno: %v", err)
	}
	if _, err := servicio.Move(number, repositories.StateClosed, "Ya está resuelto", actor); err != nil {
		t.Fatalf("el cierre con interno resuelto falló: %v", err)
	}

	closed := stateInternalOfTest(t, tx, internal.ID)
	if closed.State != repositories.StateResolved {
		t.Fatalf("el interno cambió a %q; debía seguir resuelto", closed.State)
	}
	if closed.ClosedAt == nil {
		t.Fatal("el cierre del principal no dejó closed_at en el interno")
	}
	if _, err := servicio.Move(internal.Number, repositories.StateInProgreso, "", auth.Identity{ID: development.ID, Role: auth.RoleDevelopment}); !errors.Is(err, ErrClosed) {
		t.Fatalf("el interno cerrado debía rechazar movimientos y salió %v", err)
	}

	// Reopening the main ticket removes the shared closure, but does not change the internal ticket's state.
	if _, err := servicio.Reopen(number, actor); err != nil {
		t.Fatalf("reabrir el principal falló: %v", err)
	}
	reabierto := stateInternalOfTest(t, tx, internal.ID)
	if reabierto.ClosedAt != nil || reabierto.State != repositories.StateResolved {
		t.Fatalf("el interno tras reabrir el principal quedó %+v", reabierto)
	}
}

// TestResolvingMainResolvesInternalAndDoesNotReopenIt: resolving the main ticket resolves the internal one, and
// later movements of the internal ticket do not return the main ticket to in progress.
func TestResolvingMainResolvesInternalAndDoesNotReopenIt(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)
	number, mainID, requester := createMainOfUser(t, tx)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	development := createAccountToComment(t, tx, auth.RoleDevelopment)
	servicio.SetAccounts(accountsStub{requester.ID: requester, support.ID: support, development.ID: development})

	if err := tx.Exec(`UPDATE tickets SET state = ? WHERE id = ?`, repositories.StateInProgreso, mainID).Error; err != nil {
		t.Fatalf("no se pudo preparar el principal: %v", err)
	}
	internal := createInternalOfTest(t, tx, mainID, "INT-"+number, repositories.StateWaiting, support.ID)

	actorSupport := auth.Identity{ID: support.ID, Role: auth.RoleSupport}
	actorDevelopment := auth.Identity{ID: development.ID, Role: auth.RoleDevelopment}
	if _, err := servicio.Move(number, repositories.StateResolved, "Resuelto por Soporte", actorSupport); err != nil {
		t.Fatalf("resolver el principal falló: %v", err)
	}

	resolved := stateInternalOfTest(t, tx, internal.ID)
	if resolved.State != repositories.StateResolved {
		t.Fatalf("el interno quedó en %q; se esperaba resuelto", resolved.State)
	}
	if resolved.ResolutionKind == nil || *resolved.ResolutionKind != ResolutionCierreMain {
		t.Fatalf("el resultado del interno es %v; se esperaba cierre_principal", resolved.ResolutionKind)
	}
	if resolved.ResolvedAt == nil {
		t.Fatal("el interno resuelto no tiene resolved_at")
	}

	// Development reopens the internal ticket: the main ticket must remain resolved.
	if _, err := servicio.Move(internal.Number, repositories.StateInProgreso, "", actorDevelopment); err != nil {
		t.Fatalf("reabrir el interno falló: %v", err)
	}
	if state := stateMainOfTest(t, tx, mainID); state != repositories.StateResolved {
		t.Fatalf("el principal quedó en %q; debía seguir resuelto", state)
	}
	reabierto := stateInternalOfTest(t, tx, internal.ID)
	if reabierto.ResolvedAt != nil || reabierto.ResolutionKind != nil {
		t.Fatalf("reabrir el interno no limpió resolución: %+v", reabierto)
	}

	// With the internal ticket open again, the main ticket cannot be closed.
	if _, err := servicio.Move(number, repositories.StateClosed, "No debería", actorSupport); !errors.Is(err, ErrCierreWithInternalPending) {
		t.Fatalf("se esperaba cierre bloqueado y salió %v", err)
	}

	var resoluciones int64
	if err := tx.Raw(`SELECT count(*) FROM ticket_history
		WHERE ticket_id = ? AND event = 'resolved'`, mainID).Scan(&resoluciones).Error; err != nil {
		t.Fatalf("no se pudo contar el historial: %v", err)
	}
	if resoluciones == 0 {
		t.Fatal("el primer resuelto no quedó en el historial")
	}
}

// TestReturningInternalRecordsResult: “this is not a code change” resolves the internal ticket with result
// returned, requires a comment, and returns the main ticket to in progress if it was escalated.
func TestReturningInternalRecordsResult(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)
	number, mainID, requester := createMainOfUser(t, tx)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	development := createAccountToComment(t, tx, auth.RoleDevelopment)
	servicio.SetAccounts(accountsStub{requester.ID: requester, support.ID: support, development.ID: development})

	if err := tx.Exec(`UPDATE tickets SET state = ? WHERE id = ?`, repositories.StateEscalated, mainID).Error; err != nil {
		t.Fatalf("no se pudo preparar el principal: %v", err)
	}
	internal := createInternalOfTest(t, tx, mainID, "INT-"+number, repositories.StateInProgreso, support.ID)
	actor := auth.Identity{ID: development.ID, Role: auth.RoleDevelopment}

	if _, err := servicio.MoveWithResolution(internal.Number, repositories.StateResolved, "", ResolutionReturned, actor); !errors.Is(err, ErrDevolucionWithoutComment) {
		t.Fatalf("se esperaba ErrDevolucionSinComentario y salió %v", err)
	}
	if _, err := servicio.MoveWithResolution(internal.Number, repositories.StateResolved, "No es un cambio de código", ResolutionReturned, actor); err != nil {
		t.Fatalf("devolver el interno falló: %v", err)
	}

	returned := stateInternalOfTest(t, tx, internal.ID)
	if returned.State != repositories.StateResolved {
		t.Fatalf("el interno quedó en %q; se esperaba resuelto", returned.State)
	}
	if returned.ResolutionKind == nil || *returned.ResolutionKind != ResolutionReturned {
		t.Fatalf("el resultado del interno es %v; se esperaba devuelto", returned.ResolutionKind)
	}
	if state := stateMainOfTest(t, tx, mainID); state != repositories.StateInProgreso {
		t.Fatalf("el principal quedó en %q; se esperaba en progreso", state)
	}

	var devoluciones int64
	if err := tx.Raw(`SELECT count(*) FROM ticket_history
		WHERE internal_ticket_id = ? AND event = 'returned'`, internal.ID).Scan(&devoluciones).Error; err != nil {
		t.Fatalf("no se pudo contar el historial: %v", err)
	}
	if devoluciones != 1 {
		t.Fatalf("se esperaba una entrada devuelto y hubo %d", devoluciones)
	}
}

// TestResolvedMainOnlyChangesManually: the resolved main ticket is not moved by the internal ticket and
// does not accept resolution results either.
func TestResolvedMainOnlyChangesManually(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)
	number, mainID, requester := createMainOfUser(t, tx)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	servicio.SetAccounts(accountsStub{requester.ID: requester, support.ID: support})

	if _, err := servicio.MoveWithResolution(number, repositories.StateInProgreso, "", ResolutionTrabajo, auth.Identity{ID: support.ID, Role: auth.RoleSupport}); !errors.Is(err, ErrResolutionUnknown) {
		t.Fatalf("un resultado en el principal debía rechazarse y salió %v", err)
	}
	if err := tx.Exec(`UPDATE tickets SET state = ? WHERE id = ?`, repositories.StateResolved, mainID).Error; err != nil {
		t.Fatalf("no se pudo preparar el principal: %v", err)
	}
	if _, err := servicio.Move(number, repositories.StateInProgreso, "", auth.Identity{ID: support.ID, Role: auth.RoleSupport}); err != nil {
		t.Fatalf("la vuelta manual de resuelto a en progreso falló: %v", err)
	}
	if state := stateMainOfTest(t, tx, mainID); state != repositories.StateInProgreso {
		t.Fatalf("el principal quedó en %q", state)
	}
}

// TestReclassifyCreatesNewTicketAndPreservesTheOldOne: changing type does not renumber the old row; it creates
// another row with the target type's number, links it, and leaves the private comment.
func TestReclassifyCreatesNewTicketAndPreservesTheOldOne(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)
	number, mainID, requester := createMainOfUser(t, tx)
	adminAccount := createAccountToComment(t, tx, auth.RoleSupport)
	if err := tx.Exec(`UPDATE users SET is_admin = true WHERE id = ?`, adminAccount.ID).Error; err != nil {
		t.Fatalf("no se pudo hacer administrador: %v", err)
	}
	admin := auth.Identity{ID: adminAccount.ID, Role: auth.RoleSupport, IsAdmin: true}
	servicio.SetAccounts(accountsStub{requester.ID: requester, adminAccount.ID: adminAccount})
	if err := tx.Exec(`UPDATE tickets SET state = ? WHERE id = ?`, repositories.StateInProgreso, mainID).Error; err != nil {
		t.Fatalf("no se pudo preparar el principal: %v", err)
	}
	internal := createInternalOfTest(t, tx, mainID, "INT-"+number, repositories.StateWaiting, adminAccount.ID)

	var systemID int64
	if err := tx.Raw(`SELECT id FROM systems WHERE normalized = 'general'`).Scan(&systemID).Error; err != nil || systemID == 0 {
		t.Fatalf("no se pudo leer el sistema General: %v", err)
	}
	nuevo, err := servicio.Reclassify(number, ReclassifyInput{RequestType: "development", Reason: "Es una mejora", SystemID: &systemID}, admin)
	if err != nil {
		t.Fatalf("reclasificar falló: %v", err)
	}
	if nuevo.RequestType != "development" {
		t.Fatalf("tipo nuevo = %q", nuevo.RequestType)
	}
	if !strings.HasPrefix(nuevo.Number, "DEV-") {
		t.Fatalf("número nuevo = %q; se esperaba prefijo DEV", nuevo.Number)
	}
	if nuevo.PreviousTicket == nil || nuevo.PreviousTicket.Number != number {
		t.Fatalf("el nuevo no apunta al anterior: %+v", nuevo.PreviousTicket)
	}
	var viejo struct {
		State          string
		Previous       *int64
		RequestType    string
		ReclassifiedTo *int64
	}
	if err := tx.Raw(`SELECT state, previous_ticket_id previous, request_type, (SELECT id FROM tickets WHERE previous_ticket_id = ?) reclassified_to FROM tickets WHERE id = ?`, mainID, mainID).Scan(&viejo).Error; err != nil {
		t.Fatalf("no se pudo leer el viejo: %v", err)
	}
	if viejo.State != repositories.StateClosed || viejo.RequestType != "incident" {
		t.Fatalf("el viejo quedó %+v", viejo)
	}
	if viejo.ReclassifiedTo == nil {
		t.Fatal("el viejo no apunta al nuevo")
	}
	internalFinal := stateInternalOfTest(t, tx, internal.ID)
	if internalFinal.State != repositories.StateResolved || internalFinal.ResolutionKind == nil || *internalFinal.ResolutionKind != "reclassified" {
		t.Fatalf("el interno no quedó reclasificado: %+v", internalFinal)
	}
	var comment struct{ Body, Visibility string }
	if err := tx.Raw(`SELECT body, visibility FROM ticket_comments WHERE ticket_id = ? ORDER BY id LIMIT 1`, nuevo.ID).Scan(&comment).Error; err != nil {
		t.Fatalf("no se pudo leer el comentario: %v", err)
	}
	if comment.Visibility != "private" || !strings.Contains(comment.Body, number) || !strings.Contains(comment.Body, "/tickets/"+number) {
		t.Fatalf("comentario automático inesperado: %+v", comment)
	}
}

// TestCreateDevelopmentDoesNotCreateInternalAndAssignsDevelopment: the direct flow does not use an internal ticket.
type settingsOfTest struct{}

func (settingsOfTest) TicketSettings() (TicketSettings, error) {
	return TicketSettings{
		NumberPrefix: "CS", MainAssignment: AssignmentRoundRobin, MainNotification: NotifyAssigned,
		InternalAssignment: AssignmentRoundRobin, InternalNotification: NotifyAssigned,
	}, nil
}

func TestCreateDevelopmentDoesNotCreateInternalAndAssignsDevelopment(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)
	servicio.SetConfiguration(settingsOfTest{})
	requester := createAccountToComment(t, tx, auth.RoleUser)
	development := createAccountToComment(t, tx, auth.RoleDevelopment)
	servicio.SetAccounts(accountsStub{requester.ID: requester, development.ID: development})
	var systemID int64
	if err := tx.Raw(`SELECT id FROM systems WHERE normalized = 'general'`).Scan(&systemID).Error; err != nil || systemID == 0 {
		t.Fatalf("no se pudo leer el sistema General: %v", err)
	}
	result, err := servicio.Create(CreateInput{
		RequestType: "development", SystemID: &systemID, Subject: "Nueva pantalla", Description: "<p>Detalle</p>",
		Priority: "medium",
	}, auth.Identity{ID: requester.ID, Role: auth.RoleUser})
	if err != nil {
		t.Fatalf("crear Desarrollo falló: %v", err)
	}
	if result.Ticket.RequestType != "development" {
		t.Fatalf("tipo = %q", result.Ticket.RequestType)
	}
	if !strings.HasPrefix(result.Ticket.Number, "DEV-") {
		t.Fatalf("número = %q", result.Ticket.Number)
	}
	var internals int64
	if err := tx.Raw(`SELECT count(*) FROM internal_tickets WHERE ticket_id = (SELECT id FROM tickets WHERE number = ?)`, result.Ticket.Number).Scan(&internals).Error; err != nil {
		t.Fatalf("no se pudo contar internos: %v", err)
	}
	if internals != 0 {
		t.Fatalf("el ticket de Desarrollo creó %d internos", internals)
	}
	state := stateMainOfTest(t, tx, result.Ticket.ID)
	if state != repositories.StateNew {
		t.Fatalf("estado inicial = %q", state)
	}
}
