package services

import (
	"errors"
	"strings"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

type SystemInfo struct {
	ID      int64
	Name    string
	Active  bool
	Tickets int64
	Tags    int64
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

func puedeMantenerSistemas(actor auth.Identity) bool {
	return actor.IsAdministrator() || actor.Role == auth.RoleDesarrollo
}

func systemInfo(s repositories.SystemWithCount) SystemInfo {
	return SystemInfo{ID: s.ID, Name: s.Name, Active: s.Active, Tickets: s.Tickets, Tags: s.Tags}
}

func (s *Service) Systems(actor auth.Identity) ([]SystemInfo, error) {
	if !puedeMantenerSistemas(actor) {
		return nil, ErrSystemForbidden
	}
	filas, err := s.tickets.Systems()
	if err != nil {
		return nil, err
	}
	salida := make([]SystemInfo, 0, len(filas))
	for _, fila := range filas {
		salida = append(salida, systemInfo(fila))
	}
	return salida, nil
}

func (s *Service) CreateSystem(nombre string, actor auth.Identity) (SystemInfo, error) {
	if !puedeMantenerSistemas(actor) {
		return SystemInfo{}, ErrSystemForbidden
	}
	limpio := strings.TrimSpace(nombre)
	if limpio == "" {
		return SystemInfo{}, ErrSystemNameRequired
	}
	normalizado := NormalizarCategoria(limpio)
	if _, err := s.tickets.SystemByNormalized(normalizado); err == nil {
		return SystemInfo{}, ErrSystemDuplicate
	} else if !errors.Is(err, repositories.ErrSystemNotFound) {
		return SystemInfo{}, err
	}
	creado, err := s.tickets.CreateSystem(s.tickets.DB(), repositories.System{
		Name: limpio, Normalized: normalizado, Active: true, CreatedByID: &actor.ID,
	})
	if err != nil {
		return SystemInfo{}, err
	}
	return SystemInfo{ID: creado.ID, Name: creado.Name, Active: creado.Active}, nil
}

func (s *Service) UpdateSystem(id int64, nombre string, activo bool, actor auth.Identity) (SystemInfo, error) {
	if !puedeMantenerSistemas(actor) {
		return SystemInfo{}, ErrSystemForbidden
	}
	sistema, err := s.tickets.SystemByID(id)
	if err != nil {
		return SystemInfo{}, err
	}
	limpio := strings.TrimSpace(nombre)
	if limpio == "" {
		return SystemInfo{}, ErrSystemNameRequired
	}
	normalizado := NormalizarCategoria(limpio)
	if otro, err := s.tickets.SystemByNormalized(normalizado); err == nil && otro.ID != id {
		return SystemInfo{}, ErrSystemDuplicate
	} else if err != nil && !errors.Is(err, repositories.ErrSystemNotFound) {
		return SystemInfo{}, err
	}
	sistema.Name = limpio
	sistema.Normalized = normalizado
	sistema.Active = activo
	if err := s.tickets.UpdateSystem(s.tickets.DB(), sistema); err != nil {
		return SystemInfo{}, err
	}
	return SystemInfo{ID: sistema.ID, Name: sistema.Name, Active: sistema.Active}, nil
}

func (s *Service) SystemTags(systemID int64, actor auth.Identity) ([]SystemTag, error) {
	if !puedeMantenerSistemas(actor) {
		return nil, ErrSystemForbidden
	}
	if _, err := s.tickets.SystemByID(systemID); err != nil {
		return nil, err
	}
	filas, err := s.categories.ListSystemTags(systemID)
	if err != nil {
		return nil, err
	}
	salida := make([]SystemTag, 0, len(filas))
	for _, fila := range filas {
		salida = append(salida, SystemTag{ID: fila.ID, Name: fila.Tag, Tickets: fila.Tickets})
	}
	return salida, nil
}

func (s *Service) CreateSystemTag(systemID int64, nombre string, actor auth.Identity) (SystemTag, error) {
	if !puedeMantenerSistemas(actor) {
		return SystemTag{}, ErrSystemForbidden
	}
	if _, err := s.tickets.SystemByID(systemID); err != nil {
		return SystemTag{}, err
	}
	normalizada, err := NormalizarEtiqueta(nombre)
	if err != nil || normalizada == "" {
		return SystemTag{}, ErrBodyRequired
	}
	if _, err := s.categories.TagNameBySystemNormalized(systemID, normalizada); err == nil {
		return SystemTag{}, ErrTagDuplicate
	} else if !errors.Is(err, repositories.ErrTagNotFound) {
		return SystemTag{}, err
	}
	nombreTag := repositories.TicketTagName{Tag: normalizada, Normalized: normalizada, SystemID: &systemID, CreatedByID: &actor.ID}
	creada, err := s.categories.CreateTagName(nombreTag)
	if err != nil {
		if errors.Is(err, repositories.ErrTagDuplicate) {
			return SystemTag{}, ErrTagDuplicate
		}
		return SystemTag{}, err
	}
	return SystemTag{ID: creada.ID, Name: creada.Tag}, nil
}

func (s *Service) RenameSystemTag(tagID int64, nombre string, actor auth.Identity) error {
	if !puedeMantenerSistemas(actor) {
		return ErrSystemForbidden
	}
	actual, err := s.categories.TagNameByID(tagID)
	if err != nil {
		return err
	}
	if actual.SystemID == nil {
		return ErrSystemForbidden
	}
	normalizada, err := NormalizarEtiqueta(nombre)
	if err != nil || normalizada == "" {
		return ErrBodyRequired
	}
	if otro, err := s.categories.TagNameBySystemNormalized(*actual.SystemID, normalizada); err == nil && otro.ID != tagID {
		return ErrTagDuplicate
	} else if err != nil && !errors.Is(err, repositories.ErrTagNotFound) {
		return err
	}
	actual.Tag = normalizada
	actual.Normalized = normalizada
	return s.categories.UpdateTagName(actual)
}

func (s *Service) DeleteSystemTag(tagID int64, actor auth.Identity) error {
	if !puedeMantenerSistemas(actor) {
		return ErrSystemForbidden
	}
	actual, err := s.categories.TagNameByID(tagID)
	if err != nil {
		return err
	}
	if actual.SystemID == nil {
		return ErrSystemForbidden
	}
	return s.categories.DeleteTagName(tagID)
}

// SystemForTicket devuelve el sistema de un ticket de Desarrollo.
func (s *Service) SystemForTicket(ticket repositories.Ticket) *repositories.System {
	if ticket.SystemID == nil {
		return nil
	}
	sistema, err := s.tickets.SystemByID(*ticket.SystemID)
	if err != nil {
		return nil
	}
	return &sistema
}


func (s *Service) sistemaActivo(id int64) (repositories.System, error) {
	sistema, err := s.tickets.SystemByID(id)
	if err != nil {
		return repositories.System{}, ErrSystemRequired
	}
	if !sistema.Active {
		return repositories.System{}, ErrSystemInactive
	}
	return sistema, nil
}
