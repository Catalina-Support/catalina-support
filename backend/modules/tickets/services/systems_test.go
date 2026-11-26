package services

import (
	"errors"
	"testing"

	"catalina-support/backend/shared/auth"
)

func TestSistemasSoloAdministradorYDesarrollo(t *testing.T) {
	servicio := &Service{}

	for _, actor := range []auth.Identity{
		{Role: auth.RoleUsuario},
		{Role: auth.RoleSoporte},
	} {
		if _, err := servicio.Systems(actor); !errors.Is(err, ErrSystemForbidden) {
			t.Fatalf("%s no debería poder mantener sistemas: %v", actor.Role, err)
		}
		if _, err := servicio.CreateSystem("Web", actor); !errors.Is(err, ErrSystemForbidden) {
			t.Fatalf("%s no debería poder crear sistemas: %v", actor.Role, err)
		}
	}
}
