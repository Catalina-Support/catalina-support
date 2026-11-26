package repositories

import (
	"errors"

	"gorm.io/gorm"
)

var ErrTicketTypeNotFound = errors.New("tickets.type.notFound")

func (r *TicketRepository) Types() ([]TicketType, error) {
	var tipos []TicketType
	err := r.db.Order("CASE WHEN code = 'incidente' THEN 0 ELSE 1 END, code").Find(&tipos).Error
	return tipos, err
}

func (r *TicketRepository) ActiveTypes() ([]TicketType, error) {
	var tipos []TicketType
	err := r.db.Where("active = true").Order("CASE WHEN code = 'incidente' THEN 0 ELSE 1 END, code").Find(&tipos).Error
	return tipos, err
}

func (r *TicketRepository) TicketTypeByCode(code string) (TicketType, error) {
	var tipo TicketType
	err := r.db.Where("code = ?", code).First(&tipo).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return TicketType{}, ErrTicketTypeNotFound
	}
	return tipo, err
}

func (r *TicketRepository) UpdateTicketTypes(tx *gorm.DB, tipos []TicketType) error {
	for _, tipo := range tipos {
		if err := tx.Model(&TicketType{}).Where("code = ?", tipo.Code).Updates(map[string]any{
			"prefix": tipo.Prefix, "active": tipo.Active, "is_default": tipo.IsDefault,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}
