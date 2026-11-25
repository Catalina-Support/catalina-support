package services

import (
	"testing"

	"catalina-support/backend/shared/auth"
)

// TestCambiarVisibilidadDeComentarioDejaHistorial reproduce el fallo de la 1.0.2: el evento
// comment_visibility_changed no estaba admitido por la restricción de ticket_history y PostgreSQL
// abortaba la transacción. Con la migración v1.0.3 el cambio de público a privado se guarda, deja
// su entrada de auditoría y no copia el texto.
func TestCambiarVisibilidadDeComentarioDejaHistorial(t *testing.T) {
	servicio, tx, _ := servicioDeObservadores(t)
	numero, _, _ := crearPrincipalDeUsuario(t, tx)
	soporte := crearCuentaParaComentario(t, tx, auth.RoleSoporte)
	servicio.SetAccounts(cuentasStub{soporte.ID: soporte})
	actor := auth.Identity{ID: soporte.ID, Role: soporte.Role}

	comentario, err := servicio.CommentWithVisibility(numero, "Nota que pasa a privada", VisibilityPublic, actor)
	if err != nil {
		t.Fatalf("no se pudo crear el comentario público: %v", err)
	}

	editado, err := servicio.EditCommentWithVisibility(numero, comentario.ID, "Nota que pasa a privada", VisibilityPrivate, actor)
	if err != nil {
		t.Fatalf("cambiar de público a privado falló: %v", err)
	}
	if editado.Visibility != VisibilityPrivate {
		t.Fatalf("la visibilidad quedó en %q; se esperaba %q", editado.Visibility, VisibilityPrivate)
	}

	var detalle string
	if err := tx.Raw(`SELECT detail FROM ticket_history
		WHERE comment_id = ? AND event = 'comment_visibility_changed'
		ORDER BY id DESC LIMIT 1`, comentario.ID).Scan(&detalle).Error; err != nil {
		t.Fatalf("no se pudo leer el historial de visibilidad: %v", err)
	}
	if detalle != "public -> private" {
		t.Fatalf("el detalle del historial es %q", detalle)
	}

	var texto string
	if err := tx.Raw(`SELECT body FROM ticket_comments WHERE id = ?`, comentario.ID).Scan(&texto).Error; err != nil {
		t.Fatalf("no se pudo leer el comentario: %v", err)
	}
	if texto != "Nota que pasa a privada" {
		t.Fatalf("el texto del comentario cambió a %q", texto)
	}
}
