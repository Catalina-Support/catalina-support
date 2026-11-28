package services

import (
	"testing"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

func TestUserDoesNotCloseDevelopment(t *testing.T) {
	servicio := &Service{}
	ticket := repositories.Ticket{
		RequestType: "development",
		State:       repositories.StateInProgreso,
		RequesterID: 7,
	}

	user := auth.Identity{ID: 7, Role: auth.RoleUser}
	if servicio.canRelocateMain(user, ticket, repositories.StateInProgreso, repositories.StateClosed) {
		t.Fatal("el solicitante no puede cerrar un ticket de Desarrollo")
	}
	if !servicio.canRelocateMain(auth.Identity{ID: 9, Role: auth.RoleDevelopment}, ticket, repositories.StateInProgreso, repositories.StateClosed) {
		t.Fatal("Desarrollo tiene que poder cerrar su ticket")
	}
}
