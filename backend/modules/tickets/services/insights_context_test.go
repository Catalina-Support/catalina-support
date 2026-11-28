package services

import (
	"testing"
	"time"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

func TestLastDoneUsesTheFinalEventAndItsLinkedComment(t *testing.T) {
	before := time.Date(2026, 9, 8, 10, 0, 0, 0, time.UTC)
	after := before.Add(time.Minute)
	comments := []repositories.Comment{{ID: 7, AuthorID: 6, Body: "El incidente quedó solucionado.", CreatedAt: before}}
	history := []repositories.HistoryEntry{{ActorID: punteroInt64(6), Event: "closed", ToState: punteroText("closed"), CommentID: punteroInt64(7), CreatedAt: after}}
	accounts := map[int64]auth.Account{6: {ID: 6, Name: "Soporte", LastName: "Uno"}}

	done := lastDone(comments, history, accounts, "es")
	if done.evento != "closed" || done.actor != "Soporte Uno" || done.state != "closed" || done.comment != "El incidente quedó solucionado." {
		t.Fatalf("hecho final incorrecto: %+v", done)
	}
}

func punteroInt64(value int64) *int64  { return &value }
func punteroText(value string) *string { return &value }
