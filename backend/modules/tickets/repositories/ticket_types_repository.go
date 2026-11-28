package repositories

import (
	"errors"

	"gorm.io/gorm"
)

var ErrTicketTypeNotFound = errors.New("tickets.type.notFound")

func (r *TicketRepository) Types() ([]TicketType, error) {
	var kinds []TicketType
	err := r.db.Order("CASE WHEN code = 'incident' THEN 0 ELSE 1 END, code").Find(&kinds).Error
	return kinds, err
}

func (r *TicketRepository) ActiveTypes() ([]TicketType, error) {
	var kinds []TicketType
	err := r.db.Where("active = true").Order("CASE WHEN code = 'incident' THEN 0 ELSE 1 END, code").Find(&kinds).Error
	return kinds, err
}

func (r *TicketRepository) TicketTypeByCode(code string) (TicketType, error) {
	var kind TicketType
	err := r.db.Where("code = ?", code).First(&kind).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return TicketType{}, ErrTicketTypeNotFound
	}
	return kind, err
}

func (r *TicketRepository) UpdateTicketTypes(tx *gorm.DB, kinds []TicketType) error {
	for _, kind := range kinds {
		if err := tx.Model(&TicketType{}).Where("code = ?", kind.Code).Updates(map[string]any{
			"prefix": kind.Prefix, "active": kind.Active, "is_default": kind.IsDefault,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}
