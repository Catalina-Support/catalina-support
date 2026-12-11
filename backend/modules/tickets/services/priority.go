package services

import (
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// ChangePriority changes the priority of the case. The value lives on the main ticket and the internal ticket inherits it.
func (s *Service) ChangePriority(number, value string, actor auth.Identity) (Ticket, string, error) {
	priority, err := normalizePriority(value)
	if err != nil {
		return Ticket{}, "", err
	}
	number = strings.TrimSpace(number)
	isInternal := strings.HasPrefix(number, "INT-")
	if isInternal {
		if actor.Role != auth.RoleDevelopment {
			return Ticket{}, "", ErrForbidden
		}
	} else if actor.Role != auth.RoleSupport {
		return Ticket{}, "", ErrForbidden
	}

	var main repositories.Ticket
	notify := false
	err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		if isInternal {
			var internal repositories.InternalTicket
			result := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("number = ?", number).Limit(1).Find(&internal)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return ErrTicketNotFound
			}
			if internal.ClosedAt != nil {
				return ErrClosed
			}
			result = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ?", internal.TicketID).Limit(1).Find(&main)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return ErrTicketNotFound
			}
		} else {
			result := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("number = ?", number).Limit(1).Find(&main)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return ErrTicketNotFound
			}
		}
		if main.State == repositories.StateClosed {
			return ErrClosed
		}
		if main.Priority == priority {
			return nil
		}

		before := main.Priority
		main.Priority = priority
		if priority == repositories.PriorityCritical && main.CriticalNotifiedAt == nil {
			now := s.now()
			main.CriticalNotifiedAt = &now
			notify = true
		}
		if err := s.tickets.UpdateTicket(tx, main); err != nil {
			return err
		}
		return s.conversation.AddHistory(tx, repositories.Anotar(
			repositories.DestinationOfMain(main.ID), &actor.ID, "priority", before, priority, "",
		))
	})
	if err != nil {
		return Ticket{}, "", err
	}

	warning := ""
	if notify {
		requester, accountErr := s.accounts.ByID(main.RequesterID)
		if accountErr != nil || s.notifyCriticalPriority(main, requester) != nil {
			warning = "tickets.priority.notificationFailed"
		}
	}
	detail, err := s.ByNumber(number, actor)
	if err != nil {
		return Ticket{}, warning, err
	}
	return detail.Ticket, warning, nil
}

// notifyCriticalPriority notifies the operational team once and reports the delivery failure.
func (s *Service) notifyCriticalPriority(ticket repositories.Ticket, requester auth.Account) error {
	role := auth.RoleSupport
	if ticket.RequestType == "development" {
		role = auth.RoleDevelopment
	}
	team, err := s.accounts.ActiveByRole(role)
	if err != nil {
		return err
	}
	to := make([]string, 0, len(team))
	for _, person := range team {
		if person.IsActive {
			to = append(to, person.Email)
		}
	}
	if len(to) == 0 {
		return nil
	}
	return s.mailer.Send(EmailTicketPriorityCritica, s.languageGlobal(), to, map[string]string{
		"number": ticket.Number, "subject": ticket.Subject, "requester": requester.FullName(),
		"priority": repositories.PriorityCritical, "link": s.enlaceOfTicket(ticket.Number),
	})
}
