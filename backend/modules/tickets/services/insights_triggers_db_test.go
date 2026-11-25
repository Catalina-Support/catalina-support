package services

import (
	"testing"

	"catalina-support/backend/shared/auth"
)

// insightsDoble apunta lo que el módulo de tickets pidió al motor, sin motor ni cola.
type insightsDoble struct {
	pedidos []EntradaDeResumen
}

func (i *insightsDoble) Pedir(entrada EntradaDeResumen) {
	i.pedidos = append(i.pedidos, entrada)
}

func (i *insightsDoble) De([]string) (map[string]Resumenes, error) {
	return map[string]Resumenes{}, nil
}

func tiposPedidos(doble *insightsDoble) []string {
	tipos := make([]string, 0, len(doble.pedidos))
	for _, pedido := range doble.pedidos {
		tipos = append(tipos, pedido.Tipo)
	}
	return tipos
}

func contarTipo(doble *insightsDoble, tipo string) int {
	total := 0
	for _, pedido := range doble.pedidos {
		if pedido.Tipo == tipo {
			total++
		}
	}
	return total
}

// TestComentarioNoPideSummaryFija la regla de la 1.0.3: un comentario sólo mueve la última acción.
// Las dos versiones del principal —pública e interna— siguen pidiendo su Last action.
func TestComentarioNoPideSummaryFija(t *testing.T) {
	servicio, tx, _ := servicioDeObservadores(t)
	numero, _, solicitante := crearPrincipalDeUsuario(t, tx)
	servicio.SetAccounts(cuentasStub{solicitante.ID: solicitante})
	doble := &insightsDoble{}
	servicio.SetInsights(doble)

	if _, err := servicio.Comment(numero, "Comentario que no cambia el motivo", auth.Identity{ID: solicitante.ID, Role: solicitante.Role}); err != nil {
		t.Fatalf("el comentario falló: %v", err)
	}

	if got := contarTipo(doble, TipoSummary); got != 0 {
		t.Fatalf("un comentario pidió %d Summary; se esperaba ninguno (%v)", got, tiposPedidos(doble))
	}
	if got := contarTipo(doble, TipoUltimaAccion); got != 2 {
		t.Fatalf("un comentario pidió %d Last action; se esperaban las dos versiones (%v)", got, tiposPedidos(doble))
	}
}

// TestEditarComentarioNoPideSummary cubre la edición y el borrado: cambian la conversación, no el
// motivo del ticket.
func TestEditarComentarioNoPideSummary(t *testing.T) {
	servicio, tx, _ := servicioDeObservadores(t)
	numero, _, solicitante := crearPrincipalDeUsuario(t, tx)
	servicio.SetAccounts(cuentasStub{solicitante.ID: solicitante})
	actor := auth.Identity{ID: solicitante.ID, Role: solicitante.Role}

	comentario, err := servicio.Comment(numero, "Texto original", actor)
	if err != nil {
		t.Fatalf("no se pudo crear el comentario: %v", err)
	}

	doble := &insightsDoble{}
	servicio.SetInsights(doble)
	if _, err := servicio.EditComment(numero, comentario.ID, "Texto corregido", actor); err != nil {
		t.Fatalf("no se pudo editar el comentario: %v", err)
	}
	if got := contarTipo(doble, TipoSummary); got != 0 {
		t.Fatalf("editar un comentario pidió %d Summary (%v)", got, tiposPedidos(doble))
	}

	doble.pedidos = nil
	if err := servicio.DeleteComment(numero, comentario.ID, actor); err != nil {
		t.Fatalf("no se pudo borrar el comentario: %v", err)
	}
	if got := contarTipo(doble, TipoSummary); got != 0 {
		t.Fatalf("borrar un comentario pidió %d Summary (%v)", got, tiposPedidos(doble))
	}
}

// TestEditarSoloCategoriaNoPideSummary separa la edición del texto de la clasificación: cambiar la
// categoría actualiza la última acción, pero no vuelve a redactar el motivo.
func TestEditarSoloCategoriaNoPideSummary(t *testing.T) {
	servicio, tx, _ := servicioDeObservadores(t)
	numero, principalID, solicitante := crearPrincipalDeUsuario(t, tx)
	servicio.SetAccounts(cuentasStub{solicitante.ID: solicitante})

	var actual, otra int64
	if err := tx.Raw(`SELECT category_id FROM tickets WHERE id = ?`, principalID).Scan(&actual).Error; err != nil {
		t.Fatalf("no se pudo leer la categoría actual: %v", err)
	}
	if err := tx.Raw(`SELECT c.id FROM ticket_categories c
		WHERE c.active AND c.id <> ? AND NOT EXISTS (
			SELECT 1 FROM ticket_subcategories s WHERE s.category_id = c.id AND s.active
		) ORDER BY c.id LIMIT 1`, actual).Scan(&otra).Error; err != nil {
		t.Fatalf("no se pudo elegir otra categoría: %v", err)
	}
	if otra == 0 {
		t.Skip("no hay otra categoría sin subcategorías activas")
	}

	var fila struct {
		Subject     string
		Description string
	}
	if err := tx.Raw(`SELECT subject, description FROM tickets WHERE id = ?`, principalID).Scan(&fila).Error; err != nil {
		t.Fatalf("no se pudo leer el texto del ticket: %v", err)
	}
	asunto, descripcion := fila.Subject, fila.Description

	doble := &insightsDoble{}
	servicio.SetInsights(doble)
	if _, err := servicio.Update(numero, UpdateInput{
		Subject:     asunto,
		Description: descripcion,
		CategoryID:  &otra,
	}, auth.Identity{ID: solicitante.ID, Role: solicitante.Role}); err != nil {
		t.Fatalf("cambiar sólo la categoría falló: %v", err)
	}

	if got := contarTipo(doble, TipoSummary); got != 0 {
		t.Fatalf("cambiar sólo la categoría pidió %d Summary (%v)", got, tiposPedidos(doble))
	}
	if got := contarTipo(doble, TipoUltimaAccion); got != 2 {
		t.Fatalf("cambiar sólo la categoría pidió %d Last action; se esperaban dos (%v)", got, tiposPedidos(doble))
	}
}

// TestEditarAsuntoPideSummary conserva el disparador correcto: el texto que alimenta el motivo sí
// cambia.
func TestEditarAsuntoPideSummary(t *testing.T) {
	servicio, tx, _ := servicioDeObservadores(t)
	numero, principalID, solicitante := crearPrincipalDeUsuario(t, tx)
	servicio.SetAccounts(cuentasStub{solicitante.ID: solicitante})

	var descripcion string
	if err := tx.Raw(`SELECT description FROM tickets WHERE id = ?`, principalID).Scan(&descripcion).Error; err != nil {
		t.Fatalf("no se pudo leer la descripción: %v", err)
	}

	doble := &insightsDoble{}
	servicio.SetInsights(doble)
	if _, err := servicio.Update(numero, UpdateInput{
		Subject:     "Asunto corregido para el motor",
		Description: descripcion,
	}, auth.Identity{ID: solicitante.ID, Role: solicitante.Role}); err != nil {
		t.Fatalf("editar el asunto falló: %v", err)
	}

	if got := contarTipo(doble, TipoSummary); got != 2 {
		t.Fatalf("editar el asunto pidió %d Summary; se esperaban las dos versiones (%v)", got, tiposPedidos(doble))
	}
	if got := contarTipo(doble, TipoUltimaAccion); got != 2 {
		t.Fatalf("editar el asunto pidió %d Last action; se esperaban dos (%v)", got, tiposPedidos(doble))
	}
}
