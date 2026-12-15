package services

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

func TestStoryLifecycleAndSignatures(t *testing.T) {
	servicio, tx, accounts := servicioOfObservers(t)
	if !tx.Migrator().HasTable(&repositories.Story{}) ||
		!tx.Migrator().HasTable(&repositories.StoryDocument{}) ||
		!tx.Migrator().HasTable(&repositories.StorySignature{}) {
		t.Skip("faltan las tablas de historias: aplica backend/migrations/v2.0.sql")
	}

	var ticket struct {
		Number      string `gorm:"column:number"`
		ID          int64  `gorm:"column:id"`
		RequesterID int64  `gorm:"column:requester_id"`
		AssigneeID  int64  `gorm:"column:assignee_id"`
	}
	if err := tx.Raw(`
		SELECT number, id, requester_id, assignee_id
		FROM tickets
		WHERE request_type = 'development' AND state <> 'closed' AND assignee_id IS NOT NULL
		ORDER BY id LIMIT 1
	`).Scan(&ticket).Error; err != nil {
		t.Fatalf("could not read a Development ticket: %v", err)
	}
	if ticket.ID == 0 {
		t.Skip("no open Development ticket with an assignee")
	}

	requester := accountOfIDInBase(t, tx, ticket.RequesterID)
	assignee := accountOfIDInBase(t, tx, ticket.AssigneeID)
	accounts[ticket.RequesterID] = requester
	accounts[ticket.AssigneeID] = assignee
	servicio.SetAccounts(accounts)
	servicio.SetStories(repositories.NewStoryRepository(tx))
	servicio.filesPath = t.TempDir()

	developer := auth.Identity{ID: assignee.ID, Name: assignee.Name, LastName: assignee.LastName, Email: assignee.Email, Role: auth.RoleDevelopment, IsActive: true}
	requesterActor := auth.Identity{ID: requester.ID, Name: requester.Name, LastName: requester.LastName, Email: requester.Email, Role: auth.RoleUser, IsActive: true}
	administrator := auth.Identity{ID: assignee.ID, Name: assignee.Name, LastName: assignee.LastName, Email: assignee.Email, Role: auth.RoleDevelopment, IsAdmin: true, IsActive: true}

	existing, err := servicio.stories.ListByTicket(ticket.ID)
	if err != nil {
		t.Fatalf("ListByTicket failed: %v", err)
	}
	maxSequence := 0
	for _, item := range existing {
		if item.Sequence > maxSequence {
			maxSequence = item.Sequence
		}
	}

	story, err := servicio.CreateStory(ticket.Number, StoryInput{
		Title:              "Documentar la exportación",
		Role:               "Analista",
		Want:               "Descargar el reporte con acentos: ñandú.",
		Reason:             "Necesito revisar los datos mensualmente.",
		AcceptanceCriteria: "El archivo se descarga y contiene el reporte.",
	}, developer)
	if err != nil {
		t.Fatalf("CreateStory failed: %v", err)
	}
	if story.Locked || !story.Capabilities.CanSign {
		t.Fatalf("new story capabilities = %+v, locked = %v", story.Capabilities, story.Locked)
	}
	firstCode := fmt.Sprintf("%s-%02d", ticket.Number, maxSequence+1)
	if story.Code != firstCode {
		t.Fatalf("story code = %q, want %q", story.Code, firstCode)
	}
	second, err := servicio.CreateStory(ticket.Number, StoryInput{Title: "Segunda historia"}, developer)
	if err != nil {
		t.Fatalf("second CreateStory failed: %v", err)
	}
	secondCode := fmt.Sprintf("%s-%02d", ticket.Number, maxSequence+2)
	if second.Code != secondCode {
		t.Fatalf("second story code = %q, want %q", second.Code, secondCode)
	}
	if err := servicio.DeleteStory(ticket.Number, second.ID, developer); err != nil {
		t.Fatalf("delete second story failed: %v", err)
	}
	third, err := servicio.CreateStory(ticket.Number, StoryInput{Title: "Tercera historia"}, developer)
	if err != nil {
		t.Fatalf("third CreateStory failed: %v", err)
	}
	thirdCode := fmt.Sprintf("%s-%02d", ticket.Number, maxSequence+3)
	if third.Code != thirdCode {
		t.Fatalf("third story code = %q, want %q", third.Code, thirdCode)
	}

	if _, err := servicio.SetStoryDone(ticket.Number, story.ID, true, developer); err != nil {
		t.Fatalf("SetStoryDone failed: %v", err)
	}
	progress, err := servicio.StoryProgress([]string{ticket.Number})
	if err != nil {
		t.Fatalf("StoryProgress failed: %v", err)
	}
	if progress[ticket.Number].Total < 1 || progress[ticket.Number].Done < 1 {
		t.Fatalf("story progress = %+v", progress[ticket.Number])
	}

	p12, password := testStoryCertificate(t)
	if _, err := servicio.SignStory(ticket.Number, story.ID, bytes.NewReader(p12), "firma.p12", password, developer); err != nil {
		t.Fatalf("developer signature failed: %v", err)
	}
	if err := filepath.WalkDir(servicio.filesPath, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || strings.EqualFold(filepath.Ext(entry.Name()), ".p12") {
			if entry.IsDir() {
				return nil
			}
			t.Fatalf("the PKCS#12 file was stored on disk: %s", path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := servicio.SignStory(ticket.Number, story.ID, bytes.NewReader(p12), "firma.p12", password, requesterActor); err != nil {
		t.Fatalf("requester signature failed: %v", err)
	}

	list, err := servicio.Stories(ticket.Number, developer)
	if err != nil {
		t.Fatal(err)
	}
	var signed *Story
	for index := range list.Stories {
		if list.Stories[index].ID == story.ID {
			signed = &list.Stories[index]
			break
		}
	}
	if signed == nil || !signed.Locked || !signed.SignedByRequester || !signed.SignedByDeveloper {
		t.Fatalf("signed story = %+v", signed)
	}
	if len(signed.Signatures) != 2 {
		t.Fatalf("signature count = %d", len(signed.Signatures))
	}

	if _, err := servicio.EditStory(ticket.Number, story.ID, StoryInput{Title: "No se debe guardar"}, developer); !errors.Is(err, ErrStoryLocked) {
		t.Fatalf("editing a locked story = %v, want %v", err, ErrStoryLocked)
	}

	if _, err := servicio.RevokeStorySignatures(ticket.Number, story.ID, "Corrección solicitada", administrator); err != nil {
		t.Fatalf("revoke failed: %v", err)
	}
	if _, err := servicio.EditStory(ticket.Number, story.ID, StoryInput{Title: "Exportación corregida"}, developer); err != nil {
		t.Fatalf("edit after revoke failed: %v", err)
	}
	if _, err := servicio.SignStory(ticket.Number, story.ID, bytes.NewReader(p12), "firma.p12", password, developer); err != nil {
		t.Fatalf("sign after revoke failed: %v", err)
	}

	documents, err := servicio.stories.DocumentsByStoryIDs([]int64{story.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(documents) != 2 || documents[1].Version != 2 {
		t.Fatalf("document versions = %+v", documents)
	}
}

func accountOfIDInBase(t *testing.T, tx *gorm.DB, id int64) auth.Account {
	t.Helper()

	var account auth.Account
	if err := tx.Raw(
		`SELECT id, name, last_name, email, role, is_active FROM users WHERE id = ?`, id,
	).Scan(&account).Error; err != nil {
		t.Fatalf("could not read account %d: %v", id, err)
	}
	if account.ID == 0 {
		t.Skipf("account %d does not exist", id)
	}

	return account
}
