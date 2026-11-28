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

var prefijoOfKind = regexp.MustCompile(`^[A-Z0-9]{2,8}$`)

// TicketTypeInfo is what travels to the settings screen and to the creation form.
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

func kindInfo(t repositories.TicketType) TicketTypeInfo {
	return TicketTypeInfo{Code: t.Code, Prefix: t.Prefix, Active: t.Active, IsDefault: t.IsDefault}
}

// TicketTypes returns the types that actor can see. The Administrator also sees the inactive ones.
func (s *Service) TicketTypes(actor auth.Identity) ([]TicketTypeInfo, error) {
	var kinds []repositories.TicketType
	var err error
	if actor.IsAdministrator() {
		kinds, err = s.tickets.Types()
	} else {
		kinds, err = s.tickets.ActiveTypes()
	}
	if err != nil {
		return nil, err
	}
	out := make([]TicketTypeInfo, 0, len(kinds))
	for _, t := range kinds {
		out = append(out, kindInfo(t))
	}
	return out, nil
}

func (s *Service) UpdateTicketTypes(input []TicketTypeInput, actor auth.Identity) ([]TicketTypeInfo, error) {
	if !actor.IsAdministrator() {
		return nil, ErrReclassifyForbidden
	}
	if len(input) == 0 {
		return nil, ErrTicketTypesEmpty
	}

	active := 0
	defectos := 0
	vistos := map[string]bool{}
	prefijos := map[string]bool{}
	var kinds []repositories.TicketType
	for _, item := range input {
		code := strings.TrimSpace(item.Code)
		prefix := strings.ToUpper(strings.TrimSpace(item.Prefix))
		if code != "incident" && code != "development" {
			return nil, ErrTicketTypeInvalid
		}
		if vistos[code] {
			return nil, ErrTicketTypeConflict
		}
		vistos[code] = true
		if !prefijoOfKind.MatchString(prefix) || prefix == "INT" {
			return nil, ErrTicketTypeInvalid
		}
		if prefijos[prefix] {
			return nil, ErrTicketPrefixDup
		}
		prefijos[prefix] = true
		if item.Active {
			active++
			if item.IsDefault {
				defectos++
			}
		} else if item.IsDefault {
			return nil, ErrTicketTypeDefault
		}
		kinds = append(kinds, repositories.TicketType{
			Code: code, Prefix: prefix, Active: item.Active, IsDefault: item.IsDefault,
		})
	}
	if active == 0 {
		return nil, ErrTicketTypesEmpty
	}
	if defectos != 1 {
		return nil, ErrTicketTypeDefault
	}

	err := s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		return s.tickets.UpdateTicketTypes(tx, kinds)
	})
	if err != nil {
		return nil, err
	}
	return s.TicketTypes(actor)
}

// resolveKindOfCreation chooses the effective type and checks that the actor can create that flow.
func (s *Service) resolveKindOfCreation(pedido string, actor auth.Identity) (repositories.TicketType, error) {
	kinds, err := s.tickets.ActiveTypes()
	if err != nil {
		return repositories.TicketType{}, err
	}
	if len(kinds) == 0 {
		return repositories.TicketType{}, ErrTicketTypesEmpty
	}

	pedido = strings.TrimSpace(pedido)
	var elegido repositories.TicketType
	if pedido == "" {
		for _, t := range kinds {
			if t.IsDefault {
				elegido = t
				break
			}
		}
		if elegido.Code == "" {
			elegido = kinds[0]
		}
	} else {
		for _, t := range kinds {
			if t.Code == pedido {
				elegido = t
				break
			}
		}
		if elegido.Code == "" {
			var exists repositories.TicketType
			exists, err = s.tickets.TicketTypeByCode(pedido)
			if err != nil {
				return repositories.TicketType{}, ErrTicketTypeInvalid
			}
			if !exists.Active {
				return repositories.TicketType{}, ErrTicketTypeInactive
			}
			return repositories.TicketType{}, ErrTicketTypeInvalid
		}
	}

	switch actor.Role {
	case auth.RoleUser:
		// Can open any of the active flows.
	case auth.RoleSupport:
		if elegido.Code != "incident" {
			return repositories.TicketType{}, ErrForbidden
		}
	case auth.RoleDevelopment:
		if elegido.Code != "development" {
			return repositories.TicketType{}, ErrForbidden
		}
	default:
		return repositories.TicketType{}, ErrForbidden
	}
	return elegido, nil
}

// TicketTypeByCode exposes the already validated type for reclassification.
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
func kindError(code string) error { return fmt.Errorf("%w: %s", ErrTicketTypeInvalid, code) }
