package services

import (
	"time"

	"catalina-support/backend/modules/tickets/repositories"
	"gorm.io/gorm"
)

// recordSLAMilestone persists the SLA numbers at the first resolution and at
// closure. The two milestones are independent: reopening keeps the first one
// and invalidates only the closure one.
func (s *Service) recordSLAMilestone(tx *gorm.DB, ticket repositories.Ticket, to string, now time.Time) error {
	if s.config == nil || ticket.RequestType != "incident" {
		return nil
	}
	config, err := s.config.TicketSettings()
	if err != nil {
		return err
	}
	priority, ok := slaConfig(config, ticket.Priority)
	if !ok {
		return nil
	}

	active, err := s.tickets.ActiveSecondsInTx(tx, ticket.ID, now)
	if err != nil {
		return err
	}
	wall := int64(now.Sub(ticket.CreatedAt).Seconds())
	if wall < 0 {
		wall = 0
	}
	total := int64(priority.Hours) * 3600
	met := active <= total

	switch to {
	case repositories.StateResolved:
		return s.tickets.RecordFirstSLA(tx, ticket.ID, now, wall, active, total, met)
	case repositories.StateClosed:
		return s.tickets.RecordClosure(tx, ticket.ID, now, wall, active, total, met)
	default:
		return nil
	}
}
