package services

import (
	"errors"
	"testing"

	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/config"
	"catalina-support/backend/shared/database"
)

// These tests run **against the real database**, because adding an observer writes two
// tables —`ticket_observers` and `ticket_history`— and what must be checked is exactly that: that the
// second time leaves no new row or history entry, and that the internal ticket keeps its own separately. Everything is
// done **inside a transaction that is undone at the end**, so nothing remains in the database, and
// without a database at hand the tests **are skipped**: `go test ./...` must keep serving what
// does not need containers.

// TestAddObserver is the assignment's test: a developer is added to a main ticket, they appear in
// the list, and **adding them again is not an error nor does it leave extra traces** —neither a duplicate row nor a
// second history entry— (docs/modules/tickets.md, sections 2.3.1 and 5, decision 74).
func TestAddObserver(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)

	main := primerNumberOfMain(t, tx)
	development1 := accountOfTheBase(t, tx, auth.RoleDevelopment, true)
	support1 := accountOfTheBase(t, tx, auth.RoleSupport, true)

	// The service only sees accounts through its interface: the double carries the two that are needed.
	servicio.SetAccounts(accountsStub{development1.ID: development1, support1.ID: support1})

	// The test starts from zero for that ticket: observers it brought are removed.
	cleanObservers(t, tx, "ticket_id", idOfMain(t, tx, main))

	actor := auth.Identity{ID: support1.ID, Role: auth.RoleSupport}

	detail, err := servicio.AddObserver(main, development1.ID, actor)
	if err != nil {
		t.Fatalf("AddObserver falló: %v", err)
	}
	if detail.Ticket.Number != main || detail.Ticket.Internal {
		t.Fatalf("la ficha devuelta no es el principal %q: %+v", main, detail.Ticket)
	}
	if !hasObserver(detail, development1.ID) {
		t.Fatalf("el desarrollador %d no aparece en los observadores: %+v", development1.ID, detail.Observers)
	}

	// **Again**: it responds the same, the list stays the same, and nothing extra is recorded.
	repetido, err := servicio.AddObserver(main, development1.ID, actor)
	if err != nil {
		t.Fatalf("añadir a quien ya observa no debería fallar: %v", err)
	}
	if !hasObserver(repetido, development1.ID) {
		t.Fatal("la lista perdió al observador al añadirlo otra vez")
	}
	if filas := countObservers(t, tx, "ticket_id", idOfMain(t, tx, main)); filas != 1 {
		t.Fatalf("se esperaba una sola fila de observador y hay %d", filas)
	}
	if inputs := countHistory(t, tx, "ticket_id", idOfMain(t, tx, main)); inputs != 1 {
		t.Fatalf("se esperaba una sola entrada de historial y hay %d", inputs)
	}
}

// TestAddObserverPermissions: adding is for **Support and Development**, like removing; the user and the
// Administrator receive `tickets.forbidden` (docs/modules/tickets.md, decision 63).
//
// These two are checked without a database: the permission is decided **before** touching the ticket, so
// there is nothing to read.
func TestAddObserverPermissions(t *testing.T) {
	servicio := &Service{}

	if _, err := servicio.AddObserver("CS-2026-0001", 2, user); !errors.Is(err, ErrForbidden) {
		t.Fatalf("el usuario debería recibir %v y recibió %v", ErrForbidden, err)
	}
	if _, err := servicio.AddObserver("CS-2026-0001", 2, administrator); !errors.Is(err, ErrForbidden) {
		t.Fatalf("el administrador debería recibir %v y recibió %v", ErrForbidden, err)
	}
}

// TestAddObserverThatIsNotValid: the account being added must be an **active technician or developer**,
// which is the tagging rule (decision 59). A user account, a deactivated one, and
// one that does not exist are rejected with the **same key** (`tickets.mention.notAllowed`), because it is the
// same rule.
func TestAddObserverThatIsNotValid(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)

	main := primerNumberOfMain(t, tx)
	support1 := accountOfTheBase(t, tx, auth.RoleSupport, true)
	aUser := accountOfTheBase(t, tx, auth.RoleUser, true)
	aDesactivado := accountOfTheBase(t, tx, auth.RoleDevelopment, true)

	// It is deactivated inside the transaction —and undone at the end—: that way the test distinguishes “not
	// valid because of the role” from “not valid because it is disabled”.
	if err := tx.Exec(`UPDATE users SET is_active = false WHERE id = ?`, aDesactivado.ID).Error; err != nil {
		t.Fatalf("no se pudo desactivar la cuenta de prueba: %v", err)
	}
	aDesactivado.IsActive = false

	// The accounts double returns what is in the database, with the third one already deactivated.
	servicio.SetAccounts(accountsStub{
		support1.ID:     support1,
		aUser.ID:        aUser,
		aDesactivado.ID: aDesactivado,
	})

	actor := auth.Identity{ID: support1.ID, Role: auth.RoleSupport}

	cases := []struct {
		name      string
		accountID int64
	}{
		{"una cuenta de usuario", aUser.ID},
		{"una cuenta desactivada", aDesactivado.ID},
		{"una cuenta que no existe", 999999999},
	}

	for _, caso := range cases {
		if _, err := servicio.AddObserver(main, caso.accountID, actor); !errors.Is(err, ErrMentionNotAllowed) {
			t.Fatalf("%s debería rechazarse con %v y salió %v", caso.name, ErrMentionNotAllowed, err)
		}
	}
}

// TestAddObserverToAnInternal: the ticket can be an **internal** one, and its observers are the
// internal ticket's —not the main ticket's— (docs/modules/tickets.md, section 2.3.1). Development can also do it,
// which is the other role that observes.
func TestAddObserverToAnInternal(t *testing.T) {
	servicio, tx, _ := servicioOfObservers(t)

	internal, main := aInternal(t, tx)
	dev1 := accountOfTheBase(t, tx, auth.RoleDevelopment, true)
	dev2 := accountOfTheBase(t, tx, auth.RoleDevelopment, true)
	support1 := accountOfTheBase(t, tx, auth.RoleSupport, true)

	servicio.SetAccounts(accountsStub{dev2.ID: dev2, support1.ID: support1})

	cleanObservers(t, tx, "internal_ticket_id", internal.ID)
	beforeOfMain := countObservers(t, tx, "ticket_id", main.ID)

	detail, err := servicio.AddObserver(internal.Number, dev2.ID, auth.Identity{ID: dev1.ID, Role: auth.RoleDevelopment})
	if err != nil {
		t.Fatalf("AddObserver sobre un interno falló: %v", err)
	}
	if !detail.Ticket.Internal || detail.Ticket.Number != internal.Number {
		t.Fatalf("la ficha devuelta no es el interno %q: %+v", internal.Number, detail.Ticket)
	}
	if !hasObserver(detail, dev2.ID) {
		t.Fatalf("el observador %d no aparece en la ficha del interno: %+v", dev2.ID, detail.Observers)
	}

	// The row belongs to the internal ticket, not the main ticket, and the main ticket's list has not been touched.
	var ofInternal int64
	if err := tx.Raw(`SELECT count(*) FROM ticket_observers WHERE internal_ticket_id = ? AND account_id = ?`,
		internal.ID, dev2.ID).Scan(&ofInternal).Error; err != nil {
		t.Fatalf("no se pudo leer la fila del interno: %v", err)
	}
	if ofInternal != 1 {
		t.Fatalf("se esperaba una fila del observador en el interno y hay %d", ofInternal)
	}
	if after := countObservers(t, tx, "ticket_id", main.ID); after != beforeOfMain {
		t.Fatalf("los observadores del principal cambiaron: %d antes y %d después", beforeOfMain, after)
	}
}

// TestMyTicketsFollowsCurrentAssignmentAndObservation checks the approved strict membership:
// requesting the ticket is not enough; assigning or observing it is, and removing the observation takes it out of the
// inbox when it is no longer assigned (docs/modules/tickets.md, section 29).
func TestMyTicketsFollowsCurrentAssignmentAndObservation(t *testing.T) {
	_, tx, _ := servicioOfObservers(t)
	repo := repositories.NewTicketRepository(tx)
	number := primerNumberOfMain(t, tx)
	ticketID := idOfMain(t, tx, number)
	account := accountOfTheBase(t, tx, auth.RoleSupport, true)

	cleanObservers(t, tx, "ticket_id", ticketID)
	if err := tx.Exec(`UPDATE tickets SET requester_id = ?, assignee_id = NULL WHERE id = ?`, account.ID, ticketID).Error; err != nil {
		t.Fatalf("no se pudo preparar el ticket: %v", err)
	}

	list := func() bool {
		filas, _, err := repo.List(repositories.Filters{Mine: &account.ID, Page: 1, PerPage: 100})
		if err != nil {
			t.Fatalf("no se pudo listar Mis tickets: %v", err)
		}
		for _, fila := range filas {
			if fila.Number == number {
				return true
			}
		}
		return false
	}

	if list() {
		t.Fatal("ser solicitante no debe incorporar el ticket a Mis tickets")
	}
	if err := tx.Exec(`UPDATE tickets SET assignee_id = ? WHERE id = ?`, account.ID, ticketID).Error; err != nil {
		t.Fatalf("no se pudo asignar el ticket: %v", err)
	}
	if !list() {
		t.Fatal("el ticket asignado debe aparecer en Mis tickets")
	}
	if err := tx.Exec(`UPDATE tickets SET assignee_id = NULL WHERE id = ?`, ticketID).Error; err != nil {
		t.Fatalf("no se pudo desasignar el ticket: %v", err)
	}
	if err := tx.Exec(`INSERT INTO ticket_observers (ticket_id, account_id, added_by_id) VALUES (?, ?, ?)`, ticketID, account.ID, account.ID).Error; err != nil {
		t.Fatalf("no se pudo añadir el observador: %v", err)
	}
	if !list() {
		t.Fatal("el ticket observado debe aparecer en Mis tickets")
	}
	cleanObservers(t, tx, "ticket_id", ticketID)
	if list() {
		t.Fatal("al dejar de observar un ticket no asignado debe desaparecer de Mis tickets")
	}
}

// ============================================================================
// Utilities
// ============================================================================

// servicioOfObservers assembles the service over a **real** database transaction and leaves an
// empty accounts double, which each test fills with what it needs. Without a database at hand, it
// skips.
func servicioOfObservers(t *testing.T) (*Service, *gorm.DB, accountsStub) {
	t.Helper()

	cfg, err := config.Load()
	if err != nil {
		t.Skip("sin configuración de base de datos: " + err.Error())
	}

	db, err := database.Connect(cfg)
	if err != nil {
		t.Skip("la base de datos no responde: " + err.Error())
	}

	tx := db.Begin()
	if tx.Error != nil {
		t.Skip("no se pudo abrir la transacción: " + tx.Error.Error())
	}

	if !tx.Migrator().HasTable(&repositories.TicketObserver{}) ||
		!tx.Migrator().HasTable(&repositories.HistoryEntry{}) {
		_ = tx.Rollback()
		t.Skip("faltan ticket_observers o ticket_history: aplica backend/migrations/v1.0.sql")
	}

	t.Cleanup(func() {
		_ = tx.Rollback()

		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	accounts := accountsStub{}
	servicio := NewService(
		repositories.NewTicketRepository(tx),
		repositories.NewConversationRepository(tx),
		repositories.NewCategoryRepository(tx),
		"",
	)
	servicio.SetAccounts(accounts)

	return servicio, tx, accounts
}

// accountOfTheBase reads a real account with that role and that state. `users` belongs to another module and is not
// imported: the test limits itself to bringing the data the service would see through its interface. Without any
// account that matches, it skips.
func accountOfTheBase(t *testing.T, tx *gorm.DB, rol string, active bool) auth.Account {
	t.Helper()

	var account auth.Account
	if err := tx.Raw(
		`SELECT id, name, last_name, email, role, is_active FROM users
		 WHERE role = ? AND is_active = ? ORDER BY id LIMIT 1`, rol, active,
	).Scan(&account).Error; err != nil {
		t.Fatalf("no se pudo leer una cuenta %s: %v", rol, err)
	}
	if account.ID == 0 {
		t.Skipf("no hay ninguna cuenta %s activa=%v: aplica backend/migrations/v1.0_seed_es.sql", rol, active)
	}

	return account
}

// primerNumberOfMain returns the number of the first main ticket in the database.
func primerNumberOfMain(t *testing.T, tx *gorm.DB) string {
	t.Helper()

	var number string
	if err := tx.Raw(`SELECT number FROM tickets ORDER BY id LIMIT 1`).Scan(&number).Error; err != nil {
		t.Fatalf("no se pudo leer un ticket: %v", err)
	}
	if number == "" {
		t.Skip("no hay ningún ticket: aplica backend/migrations/v1.0_seed_es.sql")
	}

	return number
}

// idOfMain translates the number to its identifier, which is what the hanging tables use.
func idOfMain(t *testing.T, tx *gorm.DB, number string) int64 {
	t.Helper()

	var id int64
	if err := tx.Raw(`SELECT id FROM tickets WHERE number = ?`, number).Scan(&id).Error; err != nil {
		t.Fatalf("no se pudo leer el identificador de %q: %v", number, err)
	}

	return id
}

// aInternal returns an internal ticket from the database with its main ticket. Without any, it skips.
func aInternal(t *testing.T, tx *gorm.DB) (repositories.InternalTicket, repositories.Ticket) {
	t.Helper()

	var internal repositories.InternalTicket
	if err := tx.Raw(`SELECT id, ticket_id, number FROM internal_tickets ORDER BY id LIMIT 1`).Scan(&internal).Error; err != nil {
		t.Fatalf("no se pudo leer un interno: %v", err)
	}
	if internal.ID == 0 {
		t.Skip("no hay ningún ticket interno: aplica backend/migrations/v1.0_seed_es.sql")
	}

	var main repositories.Ticket
	if err := tx.Raw(`SELECT id, number FROM tickets WHERE id = ?`, internal.TicketID).Scan(&main).Error; err != nil {
		t.Fatalf("no se pudo leer el principal del interno: %v", err)
	}

	return internal, main
}

// cleanObservers leaves the thread without observers inside the transaction, so that the test
// counts from zero. The column is `ticket_id` or `internal_ticket_id`.
func cleanObservers(t *testing.T, tx *gorm.DB, columna string, id int64) {
	t.Helper()

	if err := tx.Exec("DELETE FROM ticket_observers WHERE "+columna+" = ?", id).Error; err != nil {
		t.Fatalf("no se pudieron limpiar los observadores: %v", err)
	}
}

// countObservers counts the rows of a thread.
func countObservers(t *testing.T, tx *gorm.DB, columna string, id int64) int64 {
	t.Helper()

	var total int64
	if err := tx.Raw("SELECT count(*) FROM ticket_observers WHERE "+columna+" = ?", id).Scan(&total).Error; err != nil {
		t.Fatalf("no se pudieron contar los observadores: %v", err)
	}

	return total
}

// countHistory counts the “observer added” entries of a thread: it is what must come out
// **only once** even if the observer is added twice.
func countHistory(t *testing.T, tx *gorm.DB, columna string, id int64) int64 {
	t.Helper()

	var total int64
	if err := tx.Raw("SELECT count(*) FROM ticket_history WHERE "+columna+" = ? AND event = 'observer_added'", id).
		Scan(&total).Error; err != nil {
		t.Fatalf("no se pudo contar el historial: %v", err)
	}

	return total
}

// hasObserver says whether that account is in the ticket view's list.
func hasObserver(detail Detail, accountID int64) bool {
	for _, observer := range detail.Observers {
		if observer.Account != nil && observer.Account.ID == accountID {
			return true
		}
	}

	return false
}
