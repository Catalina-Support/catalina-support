package repositories

import (
	"time"

	"gorm.io/gorm"
)

// SLANotification is the durable record of one SLA warning. The unique key is (ticket_id, notice).
type SLANotification struct {
	ID         int64      `gorm:"primaryKey"`
	TicketID   int64      `gorm:"column:ticket_id"`
	Notice     int        `gorm:"column:notice"`
	Status     string     `gorm:"column:status"`
	Recipients string     `gorm:"column:recipients"`
	SentAt     *time.Time `gorm:"column:sent_at"`
	CreatedAt  time.Time  `gorm:"column:created_at"`
	UpdatedAt  time.Time  `gorm:"column:updated_at"`
}

func (SLANotification) TableName() string { return "ticket_sla_notifications" }

func (r *TicketRepository) OpenIncidentMains() ([]Ticket, error) {
	var tickets []Ticket
	err := r.db.Where("request_type = ? AND state NOT IN ?", "incident", []string{StateWaiting, StateResolved, StateClosed}).Find(&tickets).Error
	return tickets, err
}

// ActiveSeconds returns the accumulated seconds in non-terminal states, excluding waiting, resolved and
// closed intervals. It is the same active-time definition used by the Dashboard.
func (r *TicketRepository) ActiveSeconds(ticketID int64, now time.Time) (int64, error) {
	return activeSeconds(r.db, ticketID, now)
}

// ActiveSecondsInTx calculates the active time inside an open transaction so a
// snapshot can include the state history being written by the same movement.
func (r *TicketRepository) ActiveSecondsInTx(tx *gorm.DB, ticketID int64, now time.Time) (int64, error) {
	return activeSeconds(tx, ticketID, now)
}

func activeSeconds(db *gorm.DB, ticketID int64, now time.Time) (int64, error) {
	var seconds float64
	err := db.Raw(`
		WITH state_events AS (
			SELECT created_at AS event_at, 'new' AS state FROM tickets WHERE id = ?
			UNION ALL
			SELECT created_at, to_state FROM ticket_history
			WHERE ticket_id = ? AND to_state IS NOT NULL AND event <> 'created'
		), spans AS (
			SELECT event_at, state,
			       lead(event_at, 1, ?) OVER (ORDER BY event_at) AS next_at
			FROM state_events
			WHERE event_at <= ?
		)
		SELECT coalesce(sum(extract(epoch FROM (next_at - event_at)))
			FILTER (WHERE state NOT IN ('waiting','resolved','closed') AND next_at > event_at), 0)
		FROM spans`, ticketID, ticketID, now, now).Scan(&seconds).Error
	return int64(seconds), err
}

func (r *TicketRepository) SLANotifications(ticketID int64) (map[int]string, error) {
	var filas []SLANotification
	if err := r.db.Where("ticket_id = ?", ticketID).Find(&filas).Error; err != nil {
		return nil, err
	}
	state := map[int]string{}
	for _, fila := range filas {
		state[fila.Notice] = fila.Status
	}
	return state, nil
}

func (r *TicketRepository) SetSLANotification(ticketID int64, notice int, status, recipients string) error {
	now := time.Now()
	var enviado *time.Time
	if status == "sent" {
		enviado = &now
	}
	return r.db.Exec(`
		INSERT INTO ticket_sla_notifications (ticket_id, notice, status, recipients, sent_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, now(), now())
		ON CONFLICT (ticket_id, notice) DO UPDATE SET
			status = EXCLUDED.status,
			recipients = EXCLUDED.recipients,
			sent_at = EXCLUDED.sent_at,
			updated_at = now()`,
		ticketID, notice, status, recipients, enviado).Error
}
