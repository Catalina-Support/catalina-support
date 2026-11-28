package services

import (
	"errors"
	"testing"

	"catalina-support/backend/shared/auth"
)

func TestSystemsOnlyAdministratorAndDevelopment(t *testing.T) {
	servicio := &Service{}

	for _, actor := range []auth.Identity{
		{Role: auth.RoleUser},
		{Role: auth.RoleSupport},
	} {
		if _, err := servicio.Systems(actor); !errors.Is(err, ErrSystemForbidden) {
			t.Fatalf("%s no debería poder mantener sistemas: %v", actor.Role, err)
		}
		if _, err := servicio.CreateSystem("Web", actor); !errors.Is(err, ErrSystemForbidden) {
			t.Fatalf("%s no debería poder crear sistemas: %v", actor.Role, err)
		}
	}
}
