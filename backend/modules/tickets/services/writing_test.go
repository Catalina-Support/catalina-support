package services

import (
	"errors"
	"testing"

	"catalina-support/backend/shared/auth"
)

func TestImproveDraftRejectsRolesWithoutPermissionBeforeReadingTheTicket(t *testing.T) {
	servicio := &Service{}
	for _, actor := range []auth.Identity{
		{Role: auth.RoleUser},
		{Role: auth.RoleAdministrator},
	} {
		_, err := servicio.ImproveDraft("CS-2026-0001", "comment", "borrador", "", actor)
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("el papel %s debía recibir forbidden y obtuvo %v", actor.Role, err)
		}
	}
}

func TestImproveDraftValidatesDraftAndEditorBeforeEngine(t *testing.T) {
	servicio := &Service{}
	actor := auth.Identity{Role: auth.RoleSupport}
	cases := []struct {
		editor, draft string
		expected      error
	}{
		{"comment", "   ", ErrWritingDraftRequired},
		{"subject", "texto", ErrWritingEditorInvalid},
	}
	for _, caso := range cases {
		_, err := servicio.ImproveDraft("CS-2026-0001", caso.editor, caso.draft, "", actor)
		if !errors.Is(err, caso.expected) {
			t.Fatalf("editor=%q borrador=%q: se esperaba %v y llegó %v",
				caso.editor, caso.draft, caso.expected, err)
		}
	}
}
