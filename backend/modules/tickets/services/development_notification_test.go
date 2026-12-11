package services

import (
	"testing"

	"catalina-support/backend/shared/auth"
)

type developmentMail struct {
	recipients [][]string
}

func (m *developmentMail) Send(string, string, []string, map[string]string) error { return nil }
func (m *developmentMail) SendAsync(_ string, _ string, to []string, _ map[string]string) {
	copied := append([]string(nil), to...)
	m.recipients = append(m.recipients, copied)
}
func (*developmentMail) Link(path string) string { return path }

func TestDevelopmentCreationNotificationModes(t *testing.T) {
	service, tx, accounts := servicioOfCierre(t)
	_, mainID, _ := aMainCerrable(t, tx)
	first := accountOfTheBase(t, tx, auth.RoleDevelopment, true)
	second := auth.Account{ID: first.ID + 100000, Name: "Second", LastName: "Developer",
		Email: "second-development@example.invalid", Role: auth.RoleDevelopment, IsActive: true}
	accounts[first.ID] = first
	accounts[second.ID] = second
	service.SetAccounts(accounts)

	cases := []struct {
		name          string
		notification  string
		assignee      *auth.Account
		wantRecipient string
		wantOther     bool
		wantNone      bool
	}{
		{"nobody", NotifyNobody, &first, "", false, true},
		{"assigned", NotifyAssigned, &first, first.Email, false, false},
		{"whole team", NotifyWholeTeam, &first, first.Email, true, false},
		{"assigned without assignee", NotifyAssigned, nil, "", false, true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			mail := &developmentMail{}
			service.SetMailer(mail)
			service.avisarCreacionDevelopment(TicketSettings{DevelopmentNotification: test.notification},
				"DEV-2026-9999", "Development request", first, test.assignee, mainID)
			if test.wantNone {
				if len(mail.recipients) != 0 {
					t.Fatalf("no debía avisar y avisó a %v", mail.recipients)
				}
				return
			}
			if len(mail.recipients) != 1 {
				t.Fatalf("se esperaba un envío y hubo %d: %v", len(mail.recipients), mail.recipients)
			}
			got := mail.recipients[0]
			found := false
			for _, address := range got {
				if address == test.wantRecipient {
					found = true
				}
				if address == second.Email && !test.wantOther {
					t.Fatalf("el aviso incluyó al equipo sin corresponder: %v", got)
				}
			}
			if !found {
				t.Fatalf("falta %q en los destinatarios %v", test.wantRecipient, got)
			}
		})
	}
}
