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
	Tickets int64 `gorm:"column:tickets"`
	Tags    int64 `gorm:"column:tags"`
}

func (r *TicketRepository) Systems() ([]SystemWithCount, error) {
	var filas []SystemWithCount
	err := r.db.Raw(`
		SELECT s.*,
		       (SELECT count(*) FROM tickets t WHERE t.system_id = s.id) AS tickets,
		       (SELECT count(*) FROM ticket_tag_names n WHERE n.system_id = s.id) AS tags
		FROM systems s
		ORDER BY s.name ASC`).Scan(&filas).Error
	return filas, err
}

func (r *TicketRepository) SystemByID(id int64) (System, error) {
	var sistema System
	err := r.db.Where("id = ?", id).First(&sistema).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return System{}, ErrSystemNotFound
	}
	return sistema, err
}

func (r *TicketRepository) SystemByNormalized(normalized string) (System, error) {
	var sistema System
	err := r.db.Where("normalized = ?", normalized).First(&sistema).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return System{}, ErrSystemNotFound
	}
	return sistema, err
}

func (r *TicketRepository) CreateSystem(tx *gorm.DB, nombre System) (System, error) {
	ahora := time.Now()
	nombre.CreatedAt = ahora
	nombre.UpdatedAt = ahora
	if err := tx.Create(&nombre).Error; err != nil {
		return System{}, err
	}
	return nombre, nil
}

func (r *TicketRepository) UpdateSystem(tx *gorm.DB, sistema System) error {
	sistema.UpdatedAt = time.Now()
	return tx.Save(&sistema).Error
}
