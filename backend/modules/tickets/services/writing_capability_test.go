package services

import (
	"testing"

	"catalina-support/backend/shared/auth"
)

type asistenteOfWritingOfTest struct{ configurado bool }

func (a asistenteOfWritingOfTest) Configured() bool { return a.configurado }
func (a asistenteOfWritingOfTest) ImproveDraft(string, string, string, string, string) (WritingSuggestion, error) {
	return WritingSuggestion{}, nil
}

func TestCanImproveWritingPreservesRoleEditorAndClosure(t *testing.T) {
	main := Ticket{State: "in_progress"}
	internal := Ticket{Internal: true, State: "in_progress"}

	cases := []struct {
		name   string
		actor  auth.Identity
		ticket Ticket
		quiere bool
	}{
		{"Soporte en principal", auth.Identity{Role: auth.RoleSupport}, main, true},
		{"Desarrollo en principal", auth.Identity{Role: auth.RoleDevelopment}, main, true},
		{"Soporte en interno", auth.Identity{Role: auth.RoleSupport}, internal, true},
		{"Desarrollo en interno", auth.Identity{Role: auth.RoleDevelopment}, internal, true},
		{"Usuario", auth.Identity{Role: auth.RoleUser}, main, false},
		{"Administrador", auth.Identity{Role: auth.RoleAdministrator}, main, false},
		{"Cerrado", auth.Identity{Role: auth.RoleSupport}, Ticket{State: "closed"}, false},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			if obtenido := canImproveWriting(caso.actor, caso.ticket); obtenido != caso.quiere {
				t.Fatalf("puedeMejorarRedaccion() = %v; se esperaba %v", obtenido, caso.quiere)
			}
		})
	}
}

func TestWritingCapabilityRequiresSettings(t *testing.T) {
	actor := auth.Identity{Role: auth.RoleSupport}
	ticket := Ticket{State: "in_progress"}
	for _, caso := range []struct {
		name      string
		asistente WritingAssistant
		quiere    bool
	}{
		{"sin adaptador", nil, false},
		{"sin configuración", asistenteOfWritingOfTest{configurado: false}, false},
		{"configurada", asistenteOfWritingOfTest{configurado: true}, true},
	} {
		t.Run(caso.name, func(t *testing.T) {
			servicio := &Service{writing: caso.asistente}
			if obtenido := servicio.capacidadOfWriting(actor, ticket); obtenido != caso.quiere {
				t.Fatalf("capacidadDeRedaccion() = %v; se esperaba %v", obtenido, caso.quiere)
			}
		})
	}
}
