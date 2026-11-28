package services

import (
	"testing"

	"catalina-support/backend/shared/auth"
)

func TestDevelopmentPublishesInItsFlowAndReservesTheIncident(t *testing.T) {
	development := auth.Identity{Role: auth.RoleDevelopment}

	if got := visibilityEffectiveOf(development, false, "development", VisibilityPublic); got != VisibilityPublic {
		t.Fatalf("en Desarrollo el comentario debe ser público y salió %q", got)
	}
	if got := visibilityEffectiveOf(development, false, "incident", VisibilityPublic); got != VisibilityPrivate {
		t.Fatalf("en un principal de Incidente debe ser privado y salió %q", got)
	}
}

func TestRequesterCommentsInDevelopment(t *testing.T) {
	ticket := Ticket{RequestType: "development", Requester: &auth.Account{ID: 7}}
	requester := auth.Identity{ID: 7, Role: auth.RoleUser}

	if !canComment(requester, ticket) {
		t.Fatal("el solicitante tiene que poder comentar en su ticket de Desarrollo")
	}
	if canComment(auth.Identity{ID: 8, Role: auth.RoleUser}, ticket) {
		t.Fatal("otro usuario no puede comentar en un ticket ajeno")
	}
	if got := visibilityEffectiveOf(requester, false, "development", VisibilityPublic); got != VisibilityPublic {
		t.Fatalf("el comentario del solicitante debe ser público y salió %q", got)
	}
}
