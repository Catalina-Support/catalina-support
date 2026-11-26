package services

import (
	"testing"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

func TestUsuarioNoCierraDesarrollo(t *testing.T) {
	servicio := &Service{}
	ticket := repositories.Ticket{
		RequestType: "desarrollo",
		State:       repositories.StateEnProgreso,
		RequesterID: 7,
	}

	usuario := auth.Identity{ID: 7, Role: auth.RoleUsuario}
	if servicio.puedeMoverPrincipal(usuario, ticket, repositories.StateEnProgreso, repositories.StateCerrado) {
		t.Fatal("el solicitante no puede cerrar un ticket de Desarrollo")
	}
	if !servicio.puedeMoverPrincipal(auth.Identity{ID: 9, Role: auth.RoleDesarrollo}, ticket, repositories.StateEnProgreso, repositories.StateCerrado) {
		t.Fatal("Desarrollo tiene que poder cerrar su ticket")
	}
}
