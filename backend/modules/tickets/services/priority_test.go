package services

import (
	"errors"
	"testing"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

type emailPriority struct {
	envios        int
	failure       error
	destinatarios []string
}

func (c *emailPriority) Send(_ string, _ string, to []string, _ map[string]string) error {
	c.envios++
	c.destinatarios = append(c.destinatarios, to...)
	return c.failure
}
func (*emailPriority) SendAsync(string, string, []string, map[string]string) {}
func (*emailPriority) Link(path string) string                               { return path }

func TestChangePriorityIsTransactionalAndTheNoticeIsUnique(t *testing.T) {
	servicio, tx, accounts := servicioOfCierre(t)
	number, id, requesterID := aMainCerrable(t, tx)
	support := accountOfTheBase(t, tx, auth.RoleSupport, true)
	requester := accountOfTheBaseByID(t, tx, requesterID)
	accounts[support.ID], accounts[requester.ID] = support, requester
	servicio.SetAccounts(accounts)
	email := &emailPriority{}
	servicio.SetMailer(email)

	if err := tx.Model(&repositories.Ticket{}).Where("id = ?", id).
		Updates(map[string]any{"priority": repositories.PriorityMedium, "critical_notified_at": nil}).Error; err != nil {
		t.Fatal(err)
	}
	actor := auth.Identity{ID: support.ID, Role: auth.RoleSupport}
	cambiado, notice, err := servicio.ChangePriority(number, repositories.PriorityCritical, actor)
	if err != nil || notice != "" || cambiado.Priority != repositories.PriorityCritical {
		t.Fatalf("el cambio crítico falló: ticket=%+v aviso=%q err=%v", cambiado, notice, err)
	}
	if email.envios != 1 {
		t.Fatalf("se esperaba un aviso y salieron %d", email.envios)
	}

	if _, _, err = servicio.ChangePriority(number, repositories.PriorityLow, actor); err != nil {
		t.Fatal(err)
	}
	if _, _, err = servicio.ChangePriority(number, repositories.PriorityCritical, actor); err != nil {
		t.Fatal(err)
	}
	if _, _, err = servicio.ChangePriority(number, repositories.PriorityCritical, actor); err != nil {
		t.Fatal(err)
	}
	if email.envios != 1 {
		t.Fatalf("volver a crítica no debe avisar otra vez: salieron %d avisos", email.envios)
	}

	var history int64
	if err := tx.Model(&repositories.HistoryEntry{}).
		Where("ticket_id = ? AND event = ?", id, "priority").Count(&history).Error; err != nil {
		t.Fatal(err)
	}
	if history != 3 {
		t.Fatalf("se esperaban tres cambios en historial y hay %d", history)
	}
}

func TestCriticalDevelopmentNotifiesTheDevelopmentTeam(t *testing.T) {
	mail := &emailPriority{}
	service := &Service{accounts: accountsStub{
		1: {ID: 1, Role: auth.RoleSupport, IsActive: true, Email: "support@example.invalid"},
		2: {ID: 2, Role: auth.RoleDevelopment, IsActive: true, Email: "development@example.invalid"},
	}, mailer: mail}

	if err := service.notifyCriticalPriority(repositories.Ticket{
		Number: "DEV-2026-0001", RequestType: "development", Subject: "Critical request",
	}, auth.Account{Name: "Requester", Email: "requester@example.invalid"}); err != nil {
		t.Fatalf("el aviso crítico falló: %v", err)
	}
	if len(mail.destinatarios) != 1 || mail.destinatarios[0] != "development@example.invalid" {
		t.Fatalf("el aviso crítico de Desarrollo fue a %v", mail.destinatarios)
	}
}

func TestPermissionsToChangePriority(t *testing.T) {
	incidentMain := Ticket{RequestType: "incident"}
	incidentInternal := Ticket{Internal: true, RequestType: "incident"}
	developmentMain := Ticket{RequestType: "development"}

	cases := []struct {
		name   string
		actor  auth.Identity
		ticket Ticket
		quiere bool
	}{
		{"el usuario no cambia el principal", auth.Identity{Role: auth.RoleUser}, incidentMain, false},
		{"desarrollo no cambia el principal", auth.Identity{Role: auth.RoleDevelopment}, incidentMain, false},
		{"soporte cambia el principal", auth.Identity{Role: auth.RoleSupport}, incidentMain, true},
		{"el administrador cambia el principal", auth.Identity{Role: auth.RoleAdministrator}, incidentMain, true},
		{"soporte no cambia desde el interno", auth.Identity{Role: auth.RoleSupport}, incidentInternal, false},
		{"desarrollo cambia el interno", auth.Identity{Role: auth.RoleDevelopment}, incidentInternal, true},
		{"el usuario no cambia el interno", auth.Identity{Role: auth.RoleUser}, incidentInternal, false},
		{"el administrador cambia el interno", auth.Identity{Role: auth.RoleAdministrator}, incidentInternal, true},
		{"soporte no cambia Desarrollo", auth.Identity{Role: auth.RoleSupport}, developmentMain, false},
		{"desarrollo cambia Desarrollo", auth.Identity{Role: auth.RoleDevelopment}, developmentMain, true},
		{"el administrador cambia Desarrollo", auth.Identity{Role: auth.RoleAdministrator}, developmentMain, true},
	}
	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			if got := canChangePriority(caso.actor, caso.ticket); got != caso.quiere {
				t.Fatalf("se esperaba %v y salió %v", caso.quiere, got)
			}
		})
	}
}

func TestDevelopmentChangesThePriorityFromTheInternal(t *testing.T) {
	servicio, tx, accounts := servicioOfCierre(t)
	internal, main := internalOpen(t, tx)
	desarrollador := accountOfTheBase(t, tx, auth.RoleDevelopment, true)
	accounts[desarrollador.ID] = desarrollador
	servicio.SetAccounts(accounts)

	cambiado, notice, err := servicio.ChangePriority(
		internal.Number,
		repositories.PriorityHigh,
		auth.Identity{ID: desarrollador.ID, Role: auth.RoleDevelopment},
	)
	if err != nil || notice != "" || cambiado.Priority != repositories.PriorityHigh {
		t.Fatalf("el cambio desde el interno falló: ticket=%+v aviso=%q err=%v", cambiado, notice, err)
	}

	var guardada string
	if err := tx.Raw(`SELECT priority FROM tickets WHERE id = ?`, main.ID).Scan(&guardada).Error; err != nil {
		t.Fatal(err)
	}
	if guardada != repositories.PriorityHigh {
		t.Fatalf("el principal conserva %q y se esperaba %q", guardada, repositories.PriorityHigh)
	}
}

func TestNoticeFailureDoesNotRevertThePriority(t *testing.T) {
	servicio, tx, accounts := servicioOfCierre(t)
	number, id, requesterID := aMainCerrable(t, tx)
	support := accountOfTheBase(t, tx, auth.RoleSupport, true)
	requester := accountOfTheBaseByID(t, tx, requesterID)
	accounts[support.ID], accounts[requester.ID] = support, requester
	servicio.SetAccounts(accounts)
	servicio.SetMailer(&emailPriority{failure: errors.New("smtp caído")})
	if err := tx.Model(&repositories.Ticket{}).Where("id = ?", id).
		Updates(map[string]any{"priority": repositories.PriorityMedium, "critical_notified_at": nil}).Error; err != nil {
		t.Fatal(err)
	}

	ticket, notice, err := servicio.ChangePriority(number, repositories.PriorityCritical, auth.Identity{ID: support.ID, Role: auth.RoleSupport})
	if err != nil || ticket.Priority != repositories.PriorityCritical {
		t.Fatalf("el correo no debe revertir el cambio: ticket=%+v err=%v", ticket, err)
	}
	if notice != "tickets.priority.notificationFailed" {
		t.Fatalf("se esperaba el aviso del fallo SMTP y salió %q", notice)
	}
}

func TestAClosedTicketFreezesThePriority(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)
	number, id, _ := aMainCerrable(t, tx)
	support := accountOfTheBase(t, tx, auth.RoleSupport, true)
	if err := tx.Model(&repositories.Ticket{}).Where("id = ?", id).
		Update("state", repositories.StateClosed).Error; err != nil {
		t.Fatal(err)
	}

	if _, _, err := servicio.ChangePriority(number, repositories.PriorityHigh, auth.Identity{ID: support.ID, Role: auth.RoleSupport}); !errors.Is(err, ErrClosed) {
		t.Fatalf("se esperaba %v y salió %v", ErrClosed, err)
	}
}
