package services

import (
	"context"
	"fmt"
	"time"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
	"github.com/juanky-estevez/go-logs"
)

type SLAStatus struct {
	TotalSeconds     int64
	RemainingSeconds int64
	Notice1Seconds   int64
	Notice2Seconds   int64
	Notice1Sent      bool
	Notice2Sent      bool
	Paused           bool
	Finalized        bool
	PausedReason     string
}

const (
	EmailSlaNotice1 = "ticket.slaNotice1"
	EmailSlaNotice2 = "ticket.slaNotice2"
	EmailSlaExpired = "ticket.slaExpired"
)

func slaConfig(config TicketSettings, priority string) (SLAConfig, bool) {
	c, ok := config.SLA[priority]
	return c, ok && c.Hours > 0
}

// SLAStatusFor computes the visible SLA status of an Incident main ticket.
func (s *Service) SLAStatusFor(ticket repositories.Ticket, now time.Time) (*SLAStatus, error) {
	if s.config == nil || ticket.RequestType != "incident" {
		return nil, nil
	}
	config, err := s.config.TicketSettings()
	if err != nil {
		return nil, err
	}
	c, ok := slaConfig(config, ticket.Priority)
	if !ok {
		return nil, nil
	}
	active, err := s.tickets.ActiveSeconds(ticket.ID, now)
	if err != nil {
		return nil, err
	}
	notices, err := s.tickets.SLANotifications(ticket.ID)
	if err != nil {
		return nil, err
	}
	return &SLAStatus{
		TotalSeconds:     int64(c.Hours) * 3600,
		RemainingSeconds: int64(c.Hours)*3600 - active,
		Notice1Seconds:   int64(c.Notice1) * 3600,
		Notice2Seconds:   int64(c.Notice2) * 3600,
		Notice1Sent:      notices[1] == "sent",
		Notice2Sent:      notices[2] == "sent",
		Paused:           pausedSLA(ticket.State),
		Finalized:        finalizedSLA(ticket.State),
		PausedReason:     pausedReason(ticket.State),
	}, nil
}

func pausedSLA(state string) bool {
	return state == repositories.StateWaiting || finalizedSLA(state)
}

func finalizedSLA(state string) bool {
	return state == repositories.StateResolved || state == repositories.StateClosed
}

func pausedReason(state string) string {
	if pausedSLA(state) {
		return state
	}
	return ""
}

// ProcessSLA walks the open Incident main tickets and sends the pending notices.
// It is meant to run from the internal worker every minute.
func (s *Service) ProcessSLA(now time.Time) error {
	if s.config == nil || s.mailer == nil || s.accounts == nil {
		return nil
	}
	config, err := s.config.TicketSettings()
	if err != nil {
		return err
	}
	tickets, err := s.tickets.OpenIncidentMains()
	if err != nil {
		return err
	}
	for _, ticket := range tickets {
		c, ok := slaConfig(config, ticket.Priority)
		if !ok {
			continue
		}
		active, err := s.tickets.ActiveSeconds(ticket.ID, now)
		if err != nil {
			return err
		}
		restante := int64(c.Hours)*3600 - active
		notices, err := s.tickets.SLANotifications(ticket.ID)
		if err != nil {
			return err
		}
		notice2 := restante <= int64(c.Notice2)*3600
		notice1 := restante <= int64(c.Notice1)*3600

		// Expiry is the most urgent notice: if the worker arrives late and the previous ones were not sent,
		// only this one is sent and the previous ones are marked as skipped.
		if restante <= 0 {
			if notices[3] == "sent" {
				continue
			}
			enviado, err := s.sendNoticeSLA(ticket, 3, restante)
			if err != nil {
				logs.LogWarning("no se pudo enviar el aviso de caducidad SLA de " + ticket.Number + ": " + err.Error())
				continue
			}
			if !enviado {
				continue
			}
			if notices[1] != "sent" {
				_ = s.tickets.SetSLANotification(ticket.ID, 1, "skipped", "")
			}
			if notices[2] != "sent" {
				_ = s.tickets.SetSLANotification(ticket.ID, 2, "skipped", "")
			}
			if err := s.tickets.SetSLANotification(ticket.ID, 3, "sent", ""); err != nil {
				return err
			}
			continue
		}

		if notice2 && notices[2] != "sent" {
			enviado, err := s.sendNoticeSLA(ticket, 2, restante)
			if err != nil {
				logs.LogWarning("no se pudo enviar el segundo aviso SLA de " + ticket.Number + ": " + err.Error())
				continue
			}
			if !enviado {
				continue
			}
			if notices[1] != "sent" {
				_ = s.tickets.SetSLANotification(ticket.ID, 1, "skipped", "")
			}
			if err := s.tickets.SetSLANotification(ticket.ID, 2, "sent", ""); err != nil {
				return err
			}
			continue
		}
		if notice1 && notices[1] == "" {
			enviado, err := s.sendNoticeSLA(ticket, 1, restante)
			if err != nil {
				logs.LogWarning("no se pudo enviar el primer aviso SLA de " + ticket.Number + ": " + err.Error())
				continue
			}
			if enviado {
				if err := s.tickets.SetSLANotification(ticket.ID, 1, "sent", ""); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *Service) sendNoticeSLA(ticket repositories.Ticket, notice int, restante int64) (bool, error) {
	people := s.recipientsSLA(ticket, notice)
	addresses := addressesOfAccounts(people)
	if len(addresses) == 0 {
		return false, nil
	}
	template := EmailSlaNotice1
	switch notice {
	case 2:
		template = EmailSlaNotice2
	case 3:
		template = EmailSlaExpired
	}
	hours := restante / 3600
	minutos := (restante % 3600) / 60
	if hours < 0 {
		hours, minutos = 0, 0
	}
	data := map[string]string{
		"number":    ticket.Number,
		"subject":   ticket.Subject,
		"priority":  ticket.Priority,
		"remaining": fmt.Sprintf("%dh %02dm", hours, minutos),
		"link":      s.enlaceOfTicket(ticket.Number),
	}
	if err := s.mailer.Send(template, s.languageGlobal(), addresses, data); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) recipientsSLA(ticket repositories.Ticket, notice int) []auth.Account {
	people := make([]auth.Account, 0)
	if notice == 1 {
		if ticket.AssigneeID != nil {
			if account, err := s.accounts.ByID(*ticket.AssigneeID); err == nil {
				people = append(people, account)
			}
		}
		return append(people, s.observersOf(repositories.DestinationOfMain(ticket.ID))...)
	}

	if equipo, err := s.accounts.ActiveByRole(auth.RoleSupport); err == nil {
		people = append(people, equipo...)
	} else {
		logs.LogWarning("no se pudo leer el equipo de Soporte para el aviso SLA de " + ticket.Number)
	}
	people = append(people, s.observersOf(repositories.DestinationOfMain(ticket.ID))...)

	internal, there_isInternal, err := s.tickets.InternalByTicket(ticket.ID)
	if err == nil && there_isInternal && internal.State != repositories.StateResolved && internal.State != repositories.StateClosed && internal.AssigneeID != nil {
		if account, err := s.accounts.ByID(*internal.AssigneeID); err == nil {
			people = append(people, account)
		}
	}
	return people
}

func addressesOfAccounts(people []auth.Account) []string {
	addresses := make([]string, 0, len(people))
	visto := map[int64]bool{}
	for _, person := range people {
		if visto[person.ID] || !person.IsActive {
			continue
		}
		visto[person.ID] = true
		addresses = append(addresses, person.Email)
	}
	return addresses
}

// StartSLAWorker starts the internal worker. It is a single process; the single notices table
// prevents repeating a normal notice even if the backend restarts.
func (s *Service) StartSLAWorker(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = time.Minute
	}
	_ = s.ProcessSLA(time.Now())
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case momento := <-ticker.C:
			_ = s.ProcessSLA(momento)
		}
	}
}
