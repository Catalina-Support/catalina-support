package services

import (
	"testing"

	"catalina-support/backend/shared/auth"
)

func TestDesarrolloPublicaEnSuFlujoYReservaElIncidente(t *testing.T) {
	desarrollo := auth.Identity{Role: auth.RoleDesarrollo}

	if got := visibilidadEfectivaDe(desarrollo, false, "desarrollo", VisibilityPublic); got != VisibilityPublic {
		t.Fatalf("en Desarrollo el comentario debe ser público y salió %q", got)
	}
	if got := visibilidadEfectivaDe(desarrollo, false, "incidente", VisibilityPublic); got != VisibilityPrivate {
		t.Fatalf("en un principal de Incidente debe ser privado y salió %q", got)
	}
}

func TestSolicitanteComentaEnDesarrollo(t *testing.T) {
	ticket := Ticket{RequestType: "desarrollo", Requester: &auth.Account{ID: 7}}
	solicitante := auth.Identity{ID: 7, Role: auth.RoleUsuario}

	if !puedeComentar(solicitante, ticket) {
		t.Fatal("el solicitante tiene que poder comentar en su ticket de Desarrollo")
	}
	if puedeComentar(auth.Identity{ID: 8, Role: auth.RoleUsuario}, ticket) {
		t.Fatal("otro usuario no puede comentar en un ticket ajeno")
	}
	if got := visibilidadEfectivaDe(solicitante, false, "desarrollo", VisibilityPublic); got != VisibilityPublic {
		t.Fatalf("el comentario del solicitante debe ser público y salió %q", got)
	}
}
