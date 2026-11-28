package services

import (
	"testing"

	"catalina-support/backend/shared/auth"
)

// TestChangeVisibilityOfCommentLeavesHistory reproduces the 1.0.2 bug: the event
// comment_visibility_changed was not accepted by the ticket_history constraint and PostgreSQL
// aborted the transaction. With the v1.0 migration, the change from public to private is saved, leaves
// its audit entry, and does not copy the text.
func TestChangeVisibilityOfCommentLeavesHistory(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)
	number, _, _ := createMainOfUser(t, tx)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	servicio.SetAccounts(accountsStub{support.ID: support})
	actor := auth.Identity{ID: support.ID, Role: support.Role}

	comment, err := servicio.CommentWithVisibility(number, "Nota que pasa a privada", VisibilityPublic, actor)
	if err != nil {
		t.Fatalf("no se pudo crear el comentario público: %v", err)
	}

	editado, err := servicio.EditCommentWithVisibility(number, comment.ID, "Nota que pasa a privada", VisibilityPrivate, actor)
	if err != nil {
		t.Fatalf("cambiar de público a privado falló: %v", err)
	}
	if editado.Visibility != VisibilityPrivate {
		t.Fatalf("la visibilidad quedó en %q; se esperaba %q", editado.Visibility, VisibilityPrivate)
	}

	var detail string
	if err := tx.Raw(`SELECT detail FROM ticket_history
		WHERE comment_id = ? AND event = 'comment_visibility_changed'
		ORDER BY id DESC LIMIT 1`, comment.ID).Scan(&detail).Error; err != nil {
		t.Fatalf("no se pudo leer el historial de visibilidad: %v", err)
	}
	if detail != "public -> private" {
		t.Fatalf("el detalle del historial es %q", detail)
	}

	var text string
	if err := tx.Raw(`SELECT body FROM ticket_comments WHERE id = ?`, comment.ID).Scan(&text).Error; err != nil {
		t.Fatalf("no se pudo leer el comentario: %v", err)
	}
	if text != "Nota que pasa a privada" {
		t.Fatalf("el texto del comentario cambió a %q", text)
	}
}
