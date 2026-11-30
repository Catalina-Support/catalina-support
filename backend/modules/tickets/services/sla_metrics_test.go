package services

import (
	"testing"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

func TestSLAMilestonesPersistFirstResolutionAndClosure(t *testing.T) {
	service, tx, _ := servicioOfCierre(t)
	number, ticketID, requester := createMainOfUser(t, tx)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	service.SetAccounts(accountsStub{requester.ID: requester, support.ID: support})
	service.SetConfiguration(settingsWithSLA())
	actor := auth.Identity{ID: support.ID, Role: auth.RoleSupport}

	if _, err := service.Move(number, repositories.StateInProgreso, "", actor); err != nil {
		t.Fatalf("no se pudo poner en progreso: %v", err)
	}
	if _, err := service.Move(number, repositories.StateResolved, "", actor); err != nil {
		t.Fatalf("no se pudo resolver: %v", err)
	}

	var first struct {
		ResolvedAt *string
		Met        *bool
		ClosedAt   *string
	}
	if err := tx.Raw(`SELECT first_resolved_at::text resolved_at, first_resolution_met met, closed_at::text closed_at
		FROM ticket_sla_metrics WHERE ticket_id = ?`, ticketID).Scan(&first).Error; err != nil {
		t.Fatal(err)
	}
	if first.ResolvedAt == nil || first.Met == nil || first.ClosedAt != nil {
		t.Fatalf("el primer hito quedó incompleto: %+v", first)
	}

	if _, err := service.Move(number, repositories.StateClosed, "<p>Cerrado para probar.</p>", actor); err != nil {
		t.Fatalf("no se pudo cerrar: %v", err)
	}
	var closed struct {
		ResolvedAt *string
		ClosedAt   *string
		Met        *bool
	}
	if err := tx.Raw(`SELECT first_resolved_at::text resolved_at, closed_at::text closed_at, closure_met met
		FROM ticket_sla_metrics WHERE ticket_id = ?`, ticketID).Scan(&closed).Error; err != nil {
		t.Fatal(err)
	}
	if closed.ResolvedAt == nil || closed.ClosedAt == nil || closed.Met == nil {
		t.Fatalf("el cierre no guardó su hito: %+v", closed)
	}

	if _, err := service.Reopen(number, actor); err != nil {
		t.Fatalf("no se pudo reabrir: %v", err)
	}
	var reopened struct {
		ResolvedAt *string
		ClosedAt   *string
	}
	if err := tx.Raw(`SELECT first_resolved_at::text resolved_at, closed_at::text closed_at
		FROM ticket_sla_metrics WHERE ticket_id = ?`, ticketID).Scan(&reopened).Error; err != nil {
		t.Fatal(err)
	}
	if reopened.ResolvedAt == nil || reopened.ClosedAt != nil {
		t.Fatalf("la reapertura alteró los hitos: %+v", reopened)
	}
}

func TestWaitingPausesActiveTimeAndReopenResumesIt(t *testing.T) {
	service, tx, _ := servicioOfCierre(t)
	number, ticketID, requester := createMainOfUser(t, tx)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	service.SetAccounts(accountsStub{requester.ID: requester, support.ID: support})
	service.SetConfiguration(settingsWithSLA())

	if err := tx.Exec(`UPDATE tickets SET created_at = now() - interval '3 hours', state = 'waiting' WHERE id = ?`, ticketID).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec(`INSERT INTO ticket_history (ticket_id, event, from_state, to_state, created_at)
		VALUES (?, 'state', 'new', 'waiting', now() - interval '2 hours')`, ticketID).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec(`INSERT INTO ticket_history (ticket_id, event, from_state, to_state, created_at)
		VALUES (?, 'state', 'waiting', 'in_progress', now() - interval '1 hour')`, ticketID).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec(`UPDATE tickets SET state = 'in_progress' WHERE id = ?`, ticketID).Error; err != nil {
		t.Fatal(err)
	}

	active, err := service.tickets.ActiveSeconds(ticketID, tx.NowFunc())
	if err != nil {
		t.Fatal(err)
	}
	if active < 7100 || active > 7300 {
		t.Fatalf("tiempo activo = %d; waiting no debe contar", active)
	}

	if err := tx.Exec(`UPDATE tickets SET state = 'waiting' WHERE id = ?`, ticketID).Error; err != nil {
		t.Fatal(err)
	}
	var ticket repositories.Ticket
	if err := tx.First(&ticket, ticketID).Error; err != nil {
		t.Fatal(err)
	}
	status, err := service.SLAStatusFor(ticket, tx.NowFunc())
	if err != nil {
		t.Fatal(err)
	}
	if status == nil || !status.Paused {
		t.Fatalf("el SLA en waiting no está pausado: %+v", status)
	}
	if number == "" {
		t.Fatal("ticket sin número")
	}
}

func TestProcessSLADoesNotSendNoticesWhileWaiting(t *testing.T) {
	service, tx, _ := servicioOfCierre(t)
	_, ticketID, requester := createMainOfUser(t, tx)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	service.SetAccounts(accountsStub{requester.ID: requester, support.ID: support})
	service.SetConfiguration(settingsWithSLA())
	mail := &emailSLA{}
	service.SetMailer(mail)
	if err := tx.Exec(`UPDATE tickets SET state='closed' WHERE id <> ? AND request_type='incident'`, ticketID).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec(`UPDATE tickets SET state='waiting', priority='critical', assignee_id=?, created_at=now()-interval '2 hours 10 minutes' WHERE id=?`, support.ID, ticketID).Error; err != nil {
		t.Fatal(err)
	}
	if err := service.ProcessSLA(tx.NowFunc()); err != nil {
		t.Fatal(err)
	}
	if len(mail.keys) != 0 {
		t.Fatalf("se enviaron avisos con el SLA pausado: %v", mail.keys)
	}
}
