package services

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

var prefijoDeTipo = regexp.MustCompile(`^[A-Z0-9]{2,8}$`)

// TicketTypeInfo es lo que viaja a la pantalla de configuración y al alta.
type TicketTypeInfo struct {
	Code      string
	Prefix    string
	Active    bool
	IsDefault bool
}

type TicketTypeInput struct {
	Code      string
	Prefix    string
	Active    bool
	IsDefault bool
}

func tipoInfo(t repositories.TicketType) TicketTypeInfo {
	return TicketTypeInfo{Code: t.Code, Prefix: t.Prefix, Active: t.Active, IsDefault: t.IsDefault}
}

// TicketTypes devuelve los tipos que ese actor puede ver. El Administrador ve también los inactivos.
func (s *Service) TicketTypes(actor auth.Identity) ([]TicketTypeInfo, error) {
	var tipos []repositories.TicketType
	var err error
	if actor.IsAdministrator() {
		tipos, err = s.tickets.Types()
	} else {
		tipos, err = s.tickets.ActiveTypes()
	}
	if err != nil {
		return nil, err
	}
	out := make([]TicketTypeInfo, 0, len(tipos))
	for _, t := range tipos {
		out = append(out, tipoInfo(t))
	}
	return out, nil
}

func (s *Service) UpdateTicketTypes(entrada []TicketTypeInput, actor auth.Identity) ([]TicketTypeInfo, error) {
	if !actor.IsAdministrator() {
		return nil, ErrReclassifyForbidden
	}
	if len(entrada) == 0 {
		return nil, ErrTicketTypesEmpty
	}

	activos := 0
	defectos := 0
	vistos := map[string]bool{}
	prefijos := map[string]bool{}
	var tipos []repositories.TicketType
	for _, item := range entrada {
		code := strings.TrimSpace(item.Code)
		prefix := strings.ToUpper(strings.TrimSpace(item.Prefix))
		if code != "incidente" && code != "desarrollo" {
			return nil, ErrTicketTypeInvalid
		}
		if vistos[code] {
			return nil, ErrTicketTypeConflict
		}
		vistos[code] = true
		if !prefijoDeTipo.MatchString(prefix) || prefix == "INT" {
			return nil, ErrTicketTypeInvalid
		}
		if prefijos[prefix] {
			return nil, ErrTicketPrefixDup
		}
		prefijos[prefix] = true
		if item.Active {
			activos++
			if item.IsDefault {
				defectos++
			}
		} else if item.IsDefault {
			return nil, ErrTicketTypeDefault
		}
		tipos = append(tipos, repositories.TicketType{
			Code: code, Prefix: prefix, Active: item.Active, IsDefault: item.IsDefault,
		})
	}
	if activos == 0 {
		return nil, ErrTicketTypesEmpty
	}
	if defectos != 1 {
		return nil, ErrTicketTypeDefault
	}

	err := s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		return s.tickets.UpdateTicketTypes(tx, tipos)
	})
	if err != nil {
		return nil, err
	}
	return s.TicketTypes(actor)
}

// resolverTipoDeAlta elige el tipo efectivo y comprueba que el actor pueda crear ese flujo.
func (s *Service) resolverTipoDeAlta(pedido string, actor auth.Identity) (repositories.TicketType, error) {
	tipos, err := s.tickets.ActiveTypes()
	if err != nil {
		return repositories.TicketType{}, err
	}
	if len(tipos) == 0 {
		return repositories.TicketType{}, ErrTicketTypesEmpty
	}

	pedido = strings.TrimSpace(pedido)
	var elegido repositories.TicketType
	if pedido == "" {
		for _, t := range tipos {
			if t.IsDefault {
				elegido = t
				break
			}
		}
		if elegido.Code == "" {
			elegido = tipos[0]
		}
	} else {
		for _, t := range tipos {
			if t.Code == pedido {
				elegido = t
				break
			}
		}
		if elegido.Code == "" {
			var existe repositories.TicketType
			existe, err = s.tickets.TicketTypeByCode(pedido)
			if err != nil {
				return repositories.TicketType{}, ErrTicketTypeInvalid
			}
			if !existe.Active {
				return repositories.TicketType{}, ErrTicketTypeInactive
			}
			return repositories.TicketType{}, ErrTicketTypeInvalid
		}
	}

	switch actor.Role {
	case auth.RoleUsuario:
		// Puede abrir cualquiera de los flujos activos.
	case auth.RoleSoporte:
		if elegido.Code != "incidente" {
			return repositories.TicketType{}, ErrForbidden
		}
	case auth.RoleDesarrollo:
		if elegido.Code != "desarrollo" {
			return repositories.TicketType{}, ErrForbidden
		}
	default:
		return repositories.TicketType{}, ErrForbidden
	}
	return elegido, nil
}

// TicketTypeByCode expone el tipo ya validado para la reclasificación.
func (s *Service) TicketTypeByCode(code string) (repositories.TicketType, error) {
	t, err := s.tickets.TicketTypeByCode(code)
	if errors.Is(err, repositories.ErrTicketTypeNotFound) {
		return repositories.TicketType{}, ErrTicketTypeInvalid
	}
	return t, err
}

func (s *Service) requireAdmin(actor auth.Identity) error {
	if !actor.IsAdministrator() {
		return ErrReclassifyForbidden
	}
	return nil
}

// small helper for the error text without leaking SQL details.
func tipoError(code string) error { return fmt.Errorf("%w: %s", ErrTicketTypeInvalid, code) }
