package services

import (
	"errors"
	"testing"

	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// These tests cover decision 85: **both teams set tags, and the tags belong to the main ticket**.
// They are checked against the **real** database —inside a transaction that is undone at
// the end— because what matters is where they end up: on the main ticket, even if the number that arrives is the
// internal ticket's. Without a database at hand, they are skipped like the others of this style.

// TestDevelopmentChangesTheTagsFromTheInternal is the assignment: Development sends the tags **to
// the internal ticket's number** and they stay on **the main ticket**, which is whose they are (decisions 67 and 85). The
// ticket view it responds with is also read, so that what is shown is what actually exists.
func TestDevelopmentChangesTheTagsFromTheInternal(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)

	internal, main := internalOpen(t, tx)
	development1 := accountOfTheBase(t, tx, auth.RoleDevelopment, true)
	before := tagsOf(t, servicio, main.ID)
	catalog := tagsOfCatalogThatNoCarries(t, tx, before, 2)

	// The internal ticket's view brings what hangs from it: the ticket owner and little else are needed.
	servicio.SetAccounts(accountsStub{development1.ID: development1})

	actor := auth.Identity{ID: development1.ID, Role: auth.RoleDevelopment}

	detail, err := servicio.UpdateTags(internal.Number, catalog, actor)
	if err != nil {
		t.Fatalf("Desarrollo debería poder etiquetar desde el interno: %v", err)
	}
	if !detail.Internal || detail.Number != internal.Number {
		t.Fatalf("la ficha devuelta debería ser el interno %q: %+v", internal.Number, detail)
	}

	// **On the main ticket**, which is where the tags live: the internal ticket has no table of its own.
	inTheMain := tagsOf(t, servicio, main.ID)
	if !sameTags(inTheMain, catalog) {
		t.Fatalf("el principal debería llevar %v y lleva %v", catalog, inTheMain)
	}
	if !sameTags(detail.Tags, catalog) {
		t.Fatalf("la ficha del interno debería heredar %v y enseña %v", catalog, detail.Tags)
	}
}

// TestDevelopmentDoesNotTouchTheMain: Development does not write the main ticket's text —neither the subject, nor the
// description, nor the category— and **neither its tags through the main ticket's number**: decision 85 lets it
// tag *from the internal ticket*, not change the main ticket. Both doors respond `403`.
func TestDevelopmentDoesNotTouchTheMain(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)

	_, main := internalOpen(t, tx)
	development1 := accountOfTheBase(t, tx, auth.RoleDevelopment, true)
	servicio.SetAccounts(accountsStub{development1.ID: development1})

	actor := auth.Identity{ID: development1.ID, Role: auth.RoleDevelopment}

	// The text and category `PATCH`, as usual.
	_, err := servicio.Update(main.Number, UpdateInput{
		Subject:     "otro asunto",
		Description: "<p>otra descripción</p>",
	}, actor)
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("Desarrollo debería recibir %v al editar el principal y recibió %v", ErrForbidden, err)
	}

	// And the tags-only `PATCH` against the main ticket's number: neither.
	_, err = servicio.UpdateTags(main.Number, tagsOfCatalog(t, tx, 1), actor)
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("Desarrollo debería recibir %v al etiquetar el principal y recibió %v", ErrForbidden, err)
	}
}

// TestSupportKeepsTaggingTheMain: the usual rule is not touched. Support tags the
// main ticket —by its number— and the requester can still tag their own ticket.
func TestSupportKeepsTaggingTheMain(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)

	_, main := internalOpen(t, tx)
	support1 := accountOfTheBase(t, tx, auth.RoleSupport, true)
	requester := accountByID(t, tx, main.RequesterID)
	catalog := tagsOfCatalog(t, tx, 1)
	servicio.SetAccounts(accountsStub{support1.ID: support1, requester.ID: requester})

	ofSupport := auth.Identity{ID: support1.ID, Role: auth.RoleSupport}
	if _, err := servicio.UpdateTags(main.Number, catalog, ofSupport); err != nil {
		t.Fatalf("Soporte debería poder etiquetar el principal: %v", err)
	}
	if inTheMain := tagsOf(t, servicio, main.ID); !sameTags(inTheMain, catalog) {
		t.Fatalf("Soporte dejó %v y debería dejar %v", inTheMain, catalog)
	}

	// And the text, which is what it could already do: the subject and description remain theirs.
	if _, err := servicio.Update(main.Number, UpdateInput{
		Subject:     "asunto corregido",
		Description: "<p>descripción corregida</p>",
	}, ofSupport); err != nil {
		t.Fatalf("Soporte debería poder editar el texto del principal: %v", err)
	}

	// And the requester, with their own ticket.
	ofRequester := auth.Identity{ID: requester.ID, Role: auth.RoleUser}
	if _, err := servicio.UpdateTags(main.Number, nil, ofRequester); err != nil {
		t.Fatalf("el solicitante debería poder cambiar las etiquetas de su ticket: %v", err)
	}
	if inTheMain := tagsOf(t, servicio, main.ID); len(inTheMain) != 0 {
		t.Fatalf("quitar todas las etiquetas debería dejarlas en cero y quedaron %v", inTheMain)
	}
}

// TestTagThatIsNotInTheCatalog: the catalog is curated (decision 84), so **whoever tags chooses
// from the ones that exist** —Development from the internal ticket just like Support— and a tag that does not exist
// responds `422` (`tickets.etiqueta.desconocida`).
func TestTagThatIsNotInTheCatalog(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)

	internal, main := internalOpen(t, tx)
	development1 := accountOfTheBase(t, tx, auth.RoleDevelopment, true)
	support1 := accountOfTheBase(t, tx, auth.RoleSupport, true)
	servicio.SetAccounts(accountsStub{development1.ID: development1, support1.ID: support1})

	const inventada = "etiqueta-que-no-existe-catalina"

	var exists int64
	if err := tx.Raw(`SELECT count(*) FROM ticket_tag_names WHERE normalized = ?`, inventada).Scan(&exists).Error; err != nil {
		t.Fatalf("no se pudo comprobar el catálogo: %v", err)
	}
	if exists != 0 {
		t.Skipf("la etiqueta %q ya existe en el catálogo de desarrollo", inventada)
	}

	if _, err := servicio.UpdateTags(internal.Number, []string{inventada}, auth.Identity{ID: development1.ID, Role: auth.RoleDevelopment}); !errors.Is(err, ErrTagDesconocida) {
		t.Fatalf("Desarrollo debería recibir %v y recibió %v", ErrTagDesconocida, err)
	}
	if _, err := servicio.UpdateTags(main.Number, []string{inventada}, auth.Identity{ID: support1.ID, Role: auth.RoleSupport}); !errors.Is(err, ErrTagDesconocida) {
		t.Fatalf("Soporte debería recibir %v y recibió %v", ErrTagDesconocida, err)
	}
}

// ============================================================================
// Utilities
// ============================================================================

// internalOpen returns an internal ticket that is not closed together with its main ticket, which is not closed either: it is what
// is needed to test a tag change without hitting the closed-ticket gate.
func internalOpen(t *testing.T, tx *gorm.DB) (repositories.InternalTicket, repositories.Ticket) {
	t.Helper()

	var internal repositories.InternalTicket
	if err := tx.Raw(`
		SELECT i.id, i.ticket_id, i.number, i.state
		FROM internal_tickets i
		JOIN tickets t ON t.id = i.ticket_id
		WHERE i.state <> 'closed' AND t.state <> 'closed'
		ORDER BY i.id LIMIT 1`).Scan(&internal).Error; err != nil {
		t.Fatalf("no se pudo leer un interno: %v", err)
	}
	if internal.ID == 0 {
		t.Skip("no hay ningún interno abierto: aplica backend/migrations/v1.0_seed_es.sql")
	}

	return internal, mainOfID(t, tx, internal.TicketID)
}

// mainOfID reads the main ticket with what these tests need.
func mainOfID(t *testing.T, tx *gorm.DB, id int64) repositories.Ticket {
	t.Helper()

	var main repositories.Ticket
	if err := tx.Raw(`SELECT id, number, requester_id, category_id, state FROM tickets WHERE id = ?`, id).
		Scan(&main).Error; err != nil {
		t.Fatalf("no se pudo leer el principal %d: %v", id, err)
	}

	return main
}

// tagsOfCatalog brings the first catalog tags, by name. If there are not enough, it skips.
func tagsOfCatalog(t *testing.T, tx *gorm.DB, cuantas int) []string {
	t.Helper()

	var tags []string
	if err := tx.Raw(`SELECT tag FROM ticket_tag_names WHERE system_id IS NULL ORDER BY tag ASC LIMIT ?`, cuantas).
		Scan(&tags).Error; err != nil {
		t.Fatalf("no se pudo leer el catálogo: %v", err)
	}
	if len(tags) < cuantas {
		t.Skip("el catálogo de desarrollo no tiene etiquetas suficientes: aplica backend/migrations/v1.0_seed_es.sql")
	}

	return tags
}

// tagsOfCatalogThatNoCarries brings from the catalog the first ones that **that ticket does not already carry**, so
// that the test checks a real change and not a no-op. If there are not enough, it skips.
func tagsOfCatalogThatNoCarries(t *testing.T, tx *gorm.DB, carries []string, cuantas int) []string {
	t.Helper()

	var all []string
	if err := tx.Raw(`SELECT tag FROM ticket_tag_names WHERE system_id IS NULL ORDER BY tag ASC`).Scan(&all).Error; err != nil {
		t.Fatalf("no se pudo leer el catálogo: %v", err)
	}

	already := map[string]bool{}
	for _, tag := range carries {
		already[tag] = true
	}

	elegidas := make([]string, 0, cuantas)
	for _, tag := range all {
		if already[tag] {
			continue
		}

		elegidas = append(elegidas, tag)
		if len(elegidas) == cuantas {
			return elegidas
		}
	}

	t.Skip("el catálogo no tiene etiquetas libres suficientes: aplica backend/migrations/v1.0_seed_es.sql")

	return nil
}

// accountByID reads the account that is needed —for example, the ticket requester—. Without it, it
// skips: `users` belongs to another module and this test limits itself to bringing what the service would see.
func accountByID(t *testing.T, tx *gorm.DB, id int64) auth.Account {
	t.Helper()

	var account auth.Account
	if err := tx.Raw(
		`SELECT id, name, last_name, email, role, is_active FROM users WHERE id = ?`, id,
	).Scan(&account).Error; err != nil {
		t.Fatalf("no se pudo leer la cuenta %d: %v", id, err)
	}
	if account.ID == 0 {
		t.Skipf("la cuenta %d no está en la base: aplica backend/migrations/v1.0_seed_es.sql", id)
	}

	return account
}

// tagsOf reads a ticket's tags by its identifier.
func tagsOf(t *testing.T, servicio *Service, ticketID int64) []string {
	t.Helper()

	tags, err := servicio.categories.TagsByTicket(ticketID)
	if err != nil {
		t.Fatalf("no se pudieron leer las etiquetas del ticket %d: %v", ticketID, err)
	}

	return tags
}

// sameTags compares two lists regardless of order: `TagsByTicket` returns them by name.
func sameTags(a, other []string) bool {
	if len(a) != len(other) {
		return false
	}

	views := map[string]int{}
	for _, tag := range a {
		views[tag]++
	}
	for _, tag := range other {
		views[tag]--
		if views[tag] < 0 {
			return false
		}
	}

	return true
}
