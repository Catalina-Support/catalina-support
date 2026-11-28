package services

import (
	"testing"
	"time"

	"catalina-support/backend/shared/auth"
)

type settingsSLA struct {
	sla TicketSettings
}

func (c settingsSLA) TicketSettings() (TicketSettings, error) { return c.sla, nil }

type emailSLA struct {
	keys []string
	to   [][]string
}

func (c *emailSLA) Send(key, _ string, to []string, _ map[string]string) error {
	c.keys = append(c.keys, key)
	c.to = append(c.to, to)
	return nil
}
func (c *emailSLA) SendAsync(string, string, []string, map[string]string) {}
func (c *emailSLA) Link(path string) string                               { return path }

func settingsWithSLA() settingsSLA {
	return settingsSLA{sla: TicketSettings{SLA: map[string]SLAConfig{
		"critical": {Hours: 4, Notice1: 2, Notice2: 1},
		"high":     {Hours: 24, Notice1: 8, Notice2: 2},
		"medium":   {Hours: 72, Notice1: 36, Notice2: 18},
		"low":      {Hours: 168, Notice1: 72, Notice2: 24},
	}}}
}

func TestProcessSLASendsNotice1OnlyOnce(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)
	number, id, requester := createMainOfUser(t, tx)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	servicio.SetAccounts(accountsStub{requester.ID: requester, support.ID: support})
	servicio.SetConfiguration(settingsWithSLA())
	email := &emailSLA{}
	servicio.SetMailer(email)
	if err := tx.Exec(`UPDATE tickets SET state='closed' WHERE id <> ? AND request_type='incident'`, id).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec(`UPDATE tickets SET priority='critical', assignee_id=?, created_at=now()-interval '2 hours 10 minutes' WHERE id=?`, support.ID, id).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := servicio.ProcessSLA(now); err != nil {
		t.Fatal(err)
	}
	if len(email.keys) != 1 || email.keys[0] != EmailSlaNotice1 {
		t.Fatalf("avisos = %v", email.keys)
	}
	if len(email.to[0]) != 1 || email.to[0][0] != support.Email {
		t.Fatalf("destinatarios = %v", email.to)
	}
	state, err := servicio.tickets.SLANotifications(id)
	if err != nil || state[1] != "sent" {
		t.Fatalf("estado = %v, %v", state, err)
	}
	if err := servicio.ProcessSLA(now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if len(email.keys) != 1 {
		t.Fatalf("el aviso se repitió: %v", email.keys)
	}
	if number == "" {
		t.Fatal("ticket sin número")
	}
}

func TestProcessSLAIfTheFirstNoticeAlreadyPassedSendsOnlyTheSecond(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)
	_, id, requester := createMainOfUser(t, tx)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	servicio.SetAccounts(accountsStub{requester.ID: requester, support.ID: support})
	servicio.SetConfiguration(settingsWithSLA())
	email := &emailSLA{}
	servicio.SetMailer(email)
	if err := tx.Exec(`UPDATE tickets SET state='closed' WHERE id <> ? AND request_type='incident'`, id).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec(`UPDATE tickets SET priority='critical', assignee_id=?, created_at=now()-interval '3 hours 10 minutes' WHERE id=?`, support.ID, id).Error; err != nil {
		t.Fatal(err)
	}
	if err := servicio.ProcessSLA(time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(email.keys) != 1 || email.keys[0] != EmailSlaNotice2 {
		t.Fatalf("avisos = %v; se esperaba sólo el aviso 2", email.keys)
	}
	state, err := servicio.tickets.SLANotifications(id)
	if err != nil {
		t.Fatal(err)
	}
	if state[1] != "skipped" || state[2] != "sent" {
		t.Fatalf("estado = %v", state)
	}
}

func TestProcessSLASendsExpiryOnlyOnce(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)
	_, id, requester := createMainOfUser(t, tx)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	servicio.SetAccounts(accountsStub{requester.ID: requester, support.ID: support})
	servicio.SetConfiguration(settingsWithSLA())
	email := &emailSLA{}
	servicio.SetMailer(email)
	if err := tx.Exec(`UPDATE tickets SET state='closed' WHERE id <> ? AND request_type='incident'`, id).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec(`UPDATE tickets SET priority='critical', assignee_id=?, created_at=now()-interval '4 hours 10 minutes' WHERE id=?`, support.ID, id).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := servicio.ProcessSLA(now); err != nil {
		t.Fatal(err)
	}
	if len(email.keys) != 1 || email.keys[0] != EmailSlaExpired {
		t.Fatalf("avisos = %v; se esperaba sólo la caducidad", email.keys)
	}
	if len(email.to[0]) == 0 {
		t.Fatal("la caducidad no tuvo destinatarios")
	}
	state, err := servicio.tickets.SLANotifications(id)
	if err != nil {
		t.Fatal(err)
	}
	if state[1] != "skipped" || state[2] != "skipped" || state[3] != "sent" {
		t.Fatalf("estado = %v", state)
	}
	if err := servicio.ProcessSLA(now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if len(email.keys) != 1 {
		t.Fatalf("la caducidad se repitió: %v", email.keys)
	}
}

func TestProcessSLAWithNotice2SentAlsoSendsExpiry(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)
	_, id, requester := createMainOfUser(t, tx)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	servicio.SetAccounts(accountsStub{requester.ID: requester, support.ID: support})
	servicio.SetConfiguration(settingsWithSLA())
	email := &emailSLA{}
	servicio.SetMailer(email)
	if err := tx.Exec(`UPDATE tickets SET state='closed' WHERE id <> ? AND request_type='incident'`, id).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec(`UPDATE tickets SET priority='critical', assignee_id=?, created_at=now()-interval '3 hours 10 minutes' WHERE id=?`, support.ID, id).Error; err != nil {
		t.Fatal(err)
	}
	if err := servicio.ProcessSLA(time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec(`UPDATE tickets SET created_at=now()-interval '4 hours 10 minutes' WHERE id=?`, id).Error; err != nil {
		t.Fatal(err)
	}
	if err := servicio.ProcessSLA(time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(email.keys) != 2 || email.keys[0] != EmailSlaNotice2 || email.keys[1] != EmailSlaExpired {
		t.Fatalf("avisos = %v", email.keys)
	}
	state, err := servicio.tickets.SLANotifications(id)
	if err != nil {
		t.Fatal(err)
	}
	if state[2] != "sent" || state[3] != "sent" {
		t.Fatalf("estado = %v", state)
	}
}
