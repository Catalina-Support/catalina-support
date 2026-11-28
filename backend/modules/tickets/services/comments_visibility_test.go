package services

import (
	"testing"

	"catalina-support/backend/shared/auth"
)

func TestDevelopmentOnlyWritesPrivateCommentsInTheMain(t *testing.T) {
	development := auth.Identity{Role: auth.RoleDevelopment}
	if got := visibilityEffective(development, false, VisibilityPublic); got != VisibilityPrivate {
		t.Fatalf("Desarrollo pidió public en el principal y quedó %q", got)
	}
	if got := visibilityEffective(development, false, VisibilityPrivate); got != VisibilityPrivate {
		t.Fatalf("la nota privada de Desarrollo cambió a %q", got)
	}
	if got := visibilityEffective(development, true, VisibilityPublic); got != VisibilityPublic {
		t.Fatalf("el comentario del ticket interno cambió a %q", got)
	}
	support := auth.Identity{Role: auth.RoleSupport}
	if got := visibilityEffective(support, false, VisibilityPublic); got != VisibilityPublic {
		t.Fatalf("el comentario público de Soporte cambió a %q", got)
	}
}
