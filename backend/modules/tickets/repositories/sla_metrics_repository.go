package repositories

import (
	"time"

	"gorm.io/gorm"
)

// SLA metrics snapshot for one ticket. The first-resolution and closure
// milestones are stored separately because a reopened ticket can have both.
type SLAMetrics struct {
	TicketID                       int64      `gorm:"column:ticket_id"`
	FirstResolvedAt                *time.Time `gorm:"column:first_resolved_at"`
	FirstResolutionWallSeconds     *int64     `gorm:"column:first_resolution_wall_seconds"`
	FirstResolutionActiveSeconds   *int64     `gorm:"column:first_resolution_active_seconds"`
	FirstResolutionSLASeconds      *int64     `gorm:"column:first_resolution_sla_seconds"`
	FirstResolutionOvertimeSeconds *int64     `gorm:"column:first_resolution_overtime_seconds"`
	FirstResolutionMet             *bool      `gorm:"column:first_resolution_met"`
	ClosedAt                       *time.Time `gorm:"column:closed_at"`
	ClosureWallSeconds             *int64     `gorm:"column:closure_wall_seconds"`
	ClosureActiveSeconds           *int64     `gorm:"column:closure_active_seconds"`
	ClosureSLASeconds              *int64     `gorm:"column:closure_sla_seconds"`
	ClosureOvertimeSeconds         *int64     `gorm:"column:closure_overtime_seconds"`
	ClosureMet                     *bool      `gorm:"column:closure_met"`
	CreatedAt                      time.Time  `gorm:"column:created_at"`
	UpdatedAt                      time.Time  `gorm:"column:updated_at"`
}

func (SLAMetrics) TableName() string { return "ticket_sla_metrics" }

// RecordFirstSLA stores the first resolution milestone and never overwrites it.
func (r *TicketRepository) RecordFirstSLA(tx *gorm.DB, ticketID int64, resolvedAt time.Time, wall, active, sla int64, met bool) error {
	overtime := active - sla
	if overtime < 0 {
		overtime = 0
	}
	return tx.Exec(`
		INSERT INTO ticket_sla_metrics
			(ticket_id, first_resolved_at, first_resolution_wall_seconds,
			 first_resolution_active_seconds, first_resolution_sla_seconds,
			 first_resolution_overtime_seconds, first_resolution_met,
			 created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, now(), now())
		ON CONFLICT (ticket_id) DO UPDATE SET
			first_resolved_at = EXCLUDED.first_resolved_at,
			first_resolution_wall_seconds = EXCLUDED.first_resolution_wall_seconds,
			first_resolution_active_seconds = EXCLUDED.first_resolution_active_seconds,
			first_resolution_sla_seconds = EXCLUDED.first_resolution_sla_seconds,
			first_resolution_overtime_seconds = EXCLUDED.first_resolution_overtime_seconds,
			first_resolution_met = EXCLUDED.first_resolution_met,
			updated_at = now()
		WHERE ticket_sla_metrics.first_resolved_at IS NULL`,
		ticketID, resolvedAt, wall, active, sla, overtime, met).Error
}

// RecordClosure stores or replaces the definitive closure milestone.
func (r *TicketRepository) RecordClosure(tx *gorm.DB, ticketID int64, closedAt time.Time, wall, active, sla int64, met bool) error {
	overtime := active - sla
	if overtime < 0 {
		overtime = 0
	}
	return tx.Exec(`
		INSERT INTO ticket_sla_metrics
			(ticket_id, closed_at, closure_wall_seconds, closure_active_seconds,
			 closure_sla_seconds, closure_overtime_seconds, closure_met,
			 created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, now(), now())
		ON CONFLICT (ticket_id) DO UPDATE SET
			closed_at = EXCLUDED.closed_at,
			closure_wall_seconds = EXCLUDED.closure_wall_seconds,
			closure_active_seconds = EXCLUDED.closure_active_seconds,
			closure_sla_seconds = EXCLUDED.closure_sla_seconds,
			closure_overtime_seconds = EXCLUDED.closure_overtime_seconds,
			closure_met = EXCLUDED.closure_met,
			updated_at = now()`,
		ticketID, closedAt, wall, active, sla, overtime, met).Error
}

// ClearClosure removes the definitive closure milestone when a ticket is reopened.
func (r *TicketRepository) ClearClosure(tx *gorm.DB, ticketID int64) error {
	return tx.Exec(`
		UPDATE ticket_sla_metrics
		SET closed_at = NULL,
		    closure_wall_seconds = NULL,
		    closure_active_seconds = NULL,
		    closure_sla_seconds = NULL,
		    closure_overtime_seconds = NULL,
		    closure_met = NULL,
		    updated_at = now()
		WHERE ticket_id = ?`, ticketID).Error
}
