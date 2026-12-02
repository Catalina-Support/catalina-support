package repositories

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

var ErrSystemNotFound = errors.New("tickets.system.notFound")
var ErrSystemDuplicate = errors.New("tickets.system.duplicate")

type SystemWithCount struct {
	System
	CategoryID   *int64 `gorm:"column:category_id"`
	CategoryName string `gorm:"column:category_name"`
	Tickets      int64  `gorm:"column:tickets"`
	Tags         int64  `gorm:"column:tags"`
}

func (r *TicketRepository) Systems() ([]SystemWithCount, error) {
	var filas []SystemWithCount
	err := r.db.Raw(`
		SELECT s.*, c.id AS category_id, c.name AS category_name,
		       (SELECT count(*) FROM tickets t WHERE t.system_id = s.id) AS tickets,
		       (SELECT count(*) FROM ticket_tag_names n WHERE n.system_id = s.id) AS tags
		FROM systems s
		LEFT JOIN ticket_categories c ON c.system_id = s.id
		ORDER BY s.name ASC`).Scan(&filas).Error
	return filas, err
}

func (r *TicketRepository) SystemByID(id int64) (System, error) {
	var system System
	err := r.db.Where("id = ?", id).First(&system).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return System{}, ErrSystemNotFound
	}
	return system, err
}

func (r *TicketRepository) SystemByNormalized(normalized string) (System, error) {
	var system System
	err := r.db.Where("normalized = ?", normalized).First(&system).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return System{}, ErrSystemNotFound
	}
	return system, err
}

func (r *TicketRepository) CreateSystem(tx *gorm.DB, name System) (System, error) {
	now := time.Now()
	name.CreatedAt = now
	name.UpdatedAt = now
	if err := tx.Create(&name).Error; err != nil {
		return System{}, err
	}
	return name, nil
}

func (r *TicketRepository) UpdateSystem(tx *gorm.DB, system System) error {
	system.UpdatedAt = time.Now()
	return tx.Save(&system).Error
}
