package services

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

type SystemInfo struct {
	ID           int64
	Name         string
	Active       bool
	CategoryID   *int64
	CategoryName string
	Tickets      int64
	Tags         int64
}

type SystemTag struct {
	ID      int64
	Name    string
	Tickets int64
}

var (
	ErrSystemNameRequired = errors.New("systems.name.required")
	ErrSystemDuplicate    = errors.New("systems.duplicate")
	ErrSystemForbidden    = errors.New("systems.forbidden")
	ErrSystemHasTickets   = errors.New("systems.hasTickets")
)

func canMantenerSystems(actor auth.Identity) bool {
	return actor.IsAdministrator() || actor.Role == auth.RoleDevelopment
}

func systemInfo(s repositories.SystemWithCount) SystemInfo {
	return SystemInfo{
		ID: s.ID, Name: s.Name, Active: s.Active,
		CategoryID: s.CategoryID, CategoryName: s.CategoryName,
		Tickets: s.Tickets, Tags: s.Tags,
	}
}

func (s *Service) Systems(actor auth.Identity) ([]SystemInfo, error) {
	if !canMantenerSystems(actor) {
		return nil, ErrSystemForbidden
	}
	filas, err := s.tickets.Systems()
	if err != nil {
		return nil, err
	}
	output := make([]SystemInfo, 0, len(filas))
	for _, fila := range filas {
		output = append(output, systemInfo(fila))
	}
	return output, nil
}

func (s *Service) CreateSystem(name string, actor auth.Identity) (SystemInfo, error) {
	if !canMantenerSystems(actor) {
		return SystemInfo{}, ErrSystemForbidden
	}
	limpio := strings.TrimSpace(name)
	if limpio == "" {
		return SystemInfo{}, ErrSystemNameRequired
	}
	normalizado := NormalizeCategory(limpio)
	if _, err := s.tickets.SystemByNormalized(normalizado); err == nil {
		return SystemInfo{}, ErrSystemDuplicate
	} else if !errors.Is(err, repositories.ErrSystemNotFound) {
		return SystemInfo{}, err
	}

	var result SystemInfo
	err := s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		created, err := s.tickets.CreateSystem(tx, repositories.System{
			Name: limpio, Normalized: normalizado, Active: true, CreatedByID: creadorOfCatalog(actor),
		})
		if err != nil {
			return err
		}
		category, err := s.linkSystemCategory(tx, created, creadorOfCatalog(actor))
		if err != nil {
			return err
		}
		result = SystemInfo{
			ID: created.ID, Name: created.Name, Active: created.Active,
			CategoryID: &category.ID, CategoryName: category.Name,
		}
		return nil
	})
	if err != nil {
		return SystemInfo{}, err
	}
	return result, nil
}

// linkSystemCategory creates or adopts the only category that represents a system.
func (s *Service) linkSystemCategory(tx *gorm.DB, system repositories.System, createdByID *int64) (repositories.TicketCategory, error) {
	var category repositories.TicketCategory
	err := tx.Where("system_id = ?", system.ID).First(&category).Error
	if err == nil {
		category.Name = system.Name
		category.Normalized = system.Normalized
		category.Active = system.Active
		if system.Active {
			category.DeactivatedAt = nil
		} else {
			now := time.Now()
			category.DeactivatedAt = &now
		}
		if err := tx.Save(&category).Error; err != nil {
			return repositories.TicketCategory{}, err
		}
		return category, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return repositories.TicketCategory{}, err
	}

	err = tx.Where("normalized = ?", system.Normalized).First(&category).Error
	if err == nil {
		if category.SystemID != nil && *category.SystemID != system.ID {
			return repositories.TicketCategory{}, ErrCategoryDuplicate
		}
		category.SystemID = &system.ID
		category.Name = system.Name
		category.Normalized = system.Normalized
		category.Active = system.Active
		if system.Active {
			category.DeactivatedAt = nil
		} else {
			now := time.Now()
			category.DeactivatedAt = &now
		}
		if err := tx.Save(&category).Error; err != nil {
			return repositories.TicketCategory{}, err
		}
		return category, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return repositories.TicketCategory{}, err
	}

	category = repositories.TicketCategory{
		SystemID: &system.ID, Name: system.Name, Normalized: system.Normalized,
		Active: system.Active, CreatedByID: createdByID,
	}
	if err := tx.Create(&category).Error; err != nil {
		return repositories.TicketCategory{}, err
	}
	return category, nil
}

func (s *Service) UpdateSystem(id int64, name string, active bool, actor auth.Identity) (SystemInfo, error) {
	if !canMantenerSystems(actor) {
		return SystemInfo{}, ErrSystemForbidden
	}
	system, err := s.tickets.SystemByID(id)
	if err != nil {
		return SystemInfo{}, err
	}
	limpio := strings.TrimSpace(name)
	if limpio == "" {
		return SystemInfo{}, ErrSystemNameRequired
	}
	normalizado := NormalizeCategory(limpio)
	if other, err := s.tickets.SystemByNormalized(normalizado); err == nil && other.ID != id {
		return SystemInfo{}, ErrSystemDuplicate
	} else if err != nil && !errors.Is(err, repositories.ErrSystemNotFound) {
		return SystemInfo{}, err
	}
	system.Name = limpio
	system.Normalized = normalizado
	system.Active = active

	var category repositories.TicketCategory
	err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		if err := s.tickets.UpdateSystem(tx, system); err != nil {
			return err
		}
		var err error
		category, err = s.linkSystemCategory(tx, system, creadorOfCatalog(actor))
		return err
	})
	if err != nil {
		return SystemInfo{}, err
	}
	return SystemInfo{
		ID: system.ID, Name: system.Name, Active: system.Active,
		CategoryID: &category.ID, CategoryName: category.Name,
	}, nil
}

func (s *Service) SystemTags(systemID int64, actor auth.Identity) ([]SystemTag, error) {
	if !canMantenerSystems(actor) {
		return nil, ErrSystemForbidden
	}
	if _, err := s.tickets.SystemByID(systemID); err != nil {
		return nil, err
	}
	filas, err := s.categories.ListSystemTags(systemID)
	if err != nil {
		return nil, err
	}
	output := make([]SystemTag, 0, len(filas))
	for _, fila := range filas {
		output = append(output, SystemTag{ID: fila.ID, Name: fila.Tag, Tickets: fila.Tickets})
	}
	return output, nil
}

func (s *Service) CreateSystemTag(systemID int64, name string, actor auth.Identity) (SystemTag, error) {
	if !canMantenerSystems(actor) {
		return SystemTag{}, ErrSystemForbidden
	}
	if _, err := s.tickets.SystemByID(systemID); err != nil {
		return SystemTag{}, err
	}
	normalizada, err := NormalizeTag(name)
	if err != nil || normalizada == "" {
		return SystemTag{}, ErrBodyRequired
	}
	if _, err := s.categories.TagNameBySystemNormalized(systemID, normalizada); err == nil {
		return SystemTag{}, ErrTagDuplicate
	} else if !errors.Is(err, repositories.ErrTagNotFound) {
		return SystemTag{}, err
	}
	nameTag := repositories.TicketTagName{Tag: normalizada, Normalized: normalizada, SystemID: &systemID, Scope: repositories.TagScopeDevelopment, CreatedByID: &actor.ID}
	created, err := s.categories.CreateTagName(nameTag)
	if err != nil {
		if errors.Is(err, repositories.ErrTagDuplicate) {
			return SystemTag{}, ErrTagDuplicate
		}
		return SystemTag{}, err
	}
	return SystemTag{ID: created.ID, Name: created.Tag}, nil
}

func (s *Service) RenameSystemTag(tagID int64, name string, actor auth.Identity) error {
	if !canMantenerSystems(actor) {
		return ErrSystemForbidden
	}
	current, err := s.categories.TagNameByID(tagID)
	if err != nil {
		return err
	}
	if current.SystemID == nil {
		return ErrSystemForbidden
	}
	normalizada, err := NormalizeTag(name)
	if err != nil || normalizada == "" {
		return ErrBodyRequired
	}
	if other, err := s.categories.TagNameBySystemNormalized(*current.SystemID, normalizada); err == nil && other.ID != tagID {
		return ErrTagDuplicate
	} else if err != nil && !errors.Is(err, repositories.ErrTagNotFound) {
		return err
	}
	current.Tag = normalizada
	current.Normalized = normalizada
	return s.categories.UpdateTagName(current)
}

func (s *Service) DeleteSystemTag(tagID int64, actor auth.Identity) error {
	if !canMantenerSystems(actor) {
		return ErrSystemForbidden
	}
	current, err := s.categories.TagNameByID(tagID)
	if err != nil {
		return err
	}
	if current.SystemID == nil {
		return ErrSystemForbidden
	}
	return s.categories.DeleteTagName(tagID)
}

// SystemForTicket returns the system of a Development ticket.
func (s *Service) SystemForTicket(ticket repositories.Ticket) *repositories.System {
	if ticket.SystemID == nil {
		return nil
	}
	system, err := s.tickets.SystemByID(*ticket.SystemID)
	if err != nil {
		return nil
	}
	return &system
}

func (s *Service) systemActive(id int64) (repositories.System, error) {
	system, err := s.tickets.SystemByID(id)
	if err != nil {
		return repositories.System{}, ErrSystemRequired
	}
	if !system.Active {
		return repositories.System{}, ErrSystemInactive
	}
	return system, nil
}

func (s *Service) GlobalDevelopmentTags(actor auth.Identity) ([]SystemTag, error) {
	if !canMantenerSystems(actor) {
		return nil, ErrSystemForbidden
	}
	filas, err := s.categories.ListGlobalDevelopmentTags()
	if err != nil {
		return nil, err
	}
	output := make([]SystemTag, 0, len(filas))
	for _, fila := range filas {
		output = append(output, SystemTag{ID: fila.ID, Name: fila.Tag, Tickets: fila.Tickets})
	}
	return output, nil
}

func (s *Service) CreateGlobalDevelopmentTag(name string, actor auth.Identity) (SystemTag, error) {
	if !canMantenerSystems(actor) {
		return SystemTag{}, ErrSystemForbidden
	}
	normalizada, err := NormalizeTag(name)
	if err != nil || normalizada == "" {
		return SystemTag{}, ErrBodyRequired
	}
	if _, err := s.categories.TagNameByGlobalDevelopmentNormalized(normalizada); err == nil {
		return SystemTag{}, ErrTagDuplicate
	} else if !errors.Is(err, repositories.ErrTagNotFound) {
		return SystemTag{}, err
	}
	created, err := s.categories.CreateTagName(repositories.TicketTagName{
		Tag: normalizada, Normalized: normalizada, Scope: repositories.TagScopeDevelopment, CreatedByID: &actor.ID,
	})
	if err != nil {
		if errors.Is(err, repositories.ErrTagDuplicate) {
			return SystemTag{}, ErrTagDuplicate
		}
		return SystemTag{}, err
	}
	return SystemTag{ID: created.ID, Name: created.Tag}, nil
}

func (s *Service) RenameGlobalDevelopmentTag(tagID int64, name string, actor auth.Identity) error {
	if !canMantenerSystems(actor) {
		return ErrSystemForbidden
	}
	current, err := s.categories.TagNameByID(tagID)
	if err != nil {
		return err
	}
	if current.SystemID != nil || current.Scope != repositories.TagScopeDevelopment {
		return ErrSystemForbidden
	}
	normalizada, err := NormalizeTag(name)
	if err != nil || normalizada == "" {
		return ErrBodyRequired
	}
	if other, err := s.categories.TagNameByGlobalDevelopmentNormalized(normalizada); err == nil && other.ID != tagID {
		return ErrTagDuplicate
	} else if err != nil && !errors.Is(err, repositories.ErrTagNotFound) {
		return err
	}
	current.Tag = normalizada
	current.Normalized = normalizada
	return s.categories.UpdateTagName(current)
}

func (s *Service) DeleteGlobalDevelopmentTag(tagID int64, actor auth.Identity) error {
	if !canMantenerSystems(actor) {
		return ErrSystemForbidden
	}
	current, err := s.categories.TagNameByID(tagID)
	if err != nil {
		return err
	}
	if current.SystemID != nil || current.Scope != repositories.TagScopeDevelopment {
		return ErrSystemForbidden
	}
	return s.categories.DeleteTagName(tagID)
}
