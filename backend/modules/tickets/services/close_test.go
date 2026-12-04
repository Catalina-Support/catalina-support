package services

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// These tests cover decision 81: **a ticket is not closed without saying why**. First, the
// preparation of the comment —which is where it is rejected— without a database; then, the whole
// movement against the **real** database, inside a transaction that is undone at the end, to
// check what really matters: that the comment stays in the conversation, that the requester's
// close goes through the same path, and that a rejected close does not leave the ticket half done.

// emailOfTest is a `Mailer` that sends nothing. It is needed because moving a ticket sends email and
// the service does not accept a nil mailer —unlike tagging, which does check it—: without it, the
// test does not even reach the transaction.
type emailOfTest struct{}

func (emailOfTest) Send(string, string, []string, map[string]string) error { return nil }

func (emailOfTest) SendAsync(string, string, []string, map[string]string) {}

func (emailOfTest) Link(path string) string { return path }

// TestPrepareMovementComment is the assignment's rule, without a database: closing requires a
// comment that is not only spaces, the other states accept it as optional, and a body that does not pass
// sanitization or an invalid mention are rejected as in a normal comment.
func TestPrepareMovementComment(t *testing.T) {
	servicio := &Service{accounts: accountsStub{
		2: {ID: 2, Role: auth.RoleDevelopment, IsActive: true},
	}}

	mencion := `<p>Cerrado porque <span data-mencion="2">Ana</span> lo confirmó.</p>`

	cases := []struct {
		name      string
		who       auth.Identity
		state     string
		comment   string
		quiereErr error
		quiereMsj bool
	}{
		{"cerrar sin comentario", support, repositories.StateClosed, "", ErrCierreWithoutComment, false},
		{"cerrar con espacios", support, repositories.StateClosed, "   \n ", ErrCierreWithoutComment, false},
		{"cerrar con comentario", support, repositories.StateClosed, "<p>Ya funciona.</p>", nil, true},
		{"resolver sin comentario", support, repositories.StateResolved, "", nil, false},
		{"resolver con comentario", support, repositories.StateResolved, "<p>Hecho.</p>", nil, true},
		// A text that does not pass the allowlist is rejected, whether closing or not.
		{"comentario con HTML que no vale", support, repositories.StateResolved, "<script>x</script>", ErrBodyNotAllowed, false},
		// Tagging follows the same rules: Support can, the requester does not introduce new mentions.
		{"cierre con mención de Soporte", support, repositories.StateClosed, mencion, nil, true},
		{"cierre con mención del solicitante", user, repositories.StateClosed, mencion, ErrMentionNotAllowed, false},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			text, menciones, err := servicio.prepararCommentOfMovimiento(caso.state, caso.comment, caso.who)

			if !errors.Is(err, caso.quiereErr) {
				t.Fatalf("se esperaba %v y salió %v", caso.quiereErr, err)
			}
			if caso.quiereErr != nil {
				return
			}
			if caso.quiereMsj && strings.TrimSpace(text) == "" {
				t.Fatal("se esperaba un comentario y salió vacío")
			}
			if !caso.quiereMsj && text != "" {
				t.Fatalf("no se esperaba comentario y salió %q", text)
			}
			if caso.name == "cierre con mención de Soporte" && len(menciones) != 1 {
				t.Fatalf("se esperaba una mención y salieron %v", menciones)
			}
		})
	}
}

// TestCloseWithCommentStoresItInTheConversation is the central case: a close with a comment leaves the
// ticket closed **and the comment in the conversation**, written by whoever closes and with the text
// they sent (decision 81).
func TestCloseWithCommentStoresItInTheConversation(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)

	number, _, _ := aMainCerrable(t, tx)
	support1 := accountOfTheBase(t, tx, auth.RoleSupport, true)
	servicio.SetAccounts(accountsStub{support1.ID: support1})

	actor := auth.Identity{ID: support1.ID, Role: auth.RoleSupport}
	body := "<p>Se cierra porque el usuario confirmó que ya le funciona.</p>"

	closed, err := servicio.Move(number, repositories.StateClosed, body, actor)
	if err != nil {
		t.Fatalf("el cierre falló: %v", err)
	}
	if closed.State != repositories.StateClosed {
		t.Fatalf("el ticket quedó en %q y se esperaba cerrado", closed.State)
	}

	// It is read through the API, which is what the screen will see: the comment is in the conversation and its
	// author is whoever closed.
	record, err := servicio.ByNumber(number, actor)
	if err != nil {
		t.Fatalf("no se pudo leer la ficha: %v", err)
	}

	comment := searchComment(record.Comments, support1.ID, body)
	if comment == nil {
		t.Fatalf("el comentario del cierre no está en la conversación: %+v", record.Comments)
	}
	if comment.Author == nil || comment.Author.ID != support1.ID {
		t.Fatalf("el comentario quedó sin autor o con otro: %+v", comment.Author)
	}
	var commentVinculado *int64
	if err := tx.Raw(`SELECT comment_id FROM ticket_history WHERE ticket_id = (SELECT id FROM tickets WHERE number = ?) AND event = 'closed' ORDER BY created_at DESC LIMIT 1`, number).Scan(&commentVinculado).Error; err != nil {
		t.Fatalf("no se pudo leer el vínculo del cierre: %v", err)
	}
	if commentVinculado == nil || *commentVinculado != comment.ID {
		t.Fatalf("el cierre no quedó vinculado a su comentario: historia=%v comentario=%d", commentVinculado, comment.ID)
	}
}

// TestCloseAsRequester: **the requester closes their ticket through the same path** and with the
// same requirement: they close with a comment and the comment stays in the conversation (decision 81).
func TestCloseAsRequester(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)

	number, _, requesterID := aMainCerrableOfUser(t, tx)
	requester := accountOfTheBaseByID(t, tx, requesterID)
	if requester.Role != auth.RoleUser {
		t.Skip("el ticket más antiguo cerrable no lo abrió un usuario")
	}

	servicio.SetAccounts(accountsStub{requester.ID: requester})

	actor := auth.Identity{ID: requester.ID, Role: auth.RoleUser}
	body := "<p>Ya no me hace falta, lo cierro.</p>"

	// And **without a comment it does not close**, also for the requester: the rule belongs to whoever closes.
	if _, err := servicio.Move(number, repositories.StateClosed, "  ", actor); !errors.Is(err, ErrCierreWithoutComment) {
		t.Fatalf("el solicitante debería recibir %v y recibió %v", ErrCierreWithoutComment, err)
	}

	closed, err := servicio.Move(number, repositories.StateClosed, body, actor)
	if err != nil {
		t.Fatalf("el cierre del solicitante falló: %v", err)
	}
	if closed.State != repositories.StateClosed {
		t.Fatalf("el ticket quedó en %q y se esperaba cerrado", closed.State)
	}

	record, err := servicio.ByNumber(number, actor)
	if err != nil {
		t.Fatalf("no se pudo leer la ficha: %v", err)
	}
	if comment := searchComment(record.Comments, requester.ID, body); comment == nil {
		t.Fatalf("el comentario del solicitante no está en la conversación: %+v", record.Comments)
	}
}

// TestCloseWithMentionNotifiesAndObserves: a closing comment with a mention **behaves like any
// comment** (decision 81): it is stored with its tag and whoever is named becomes an observer of the ticket.
// It is the decision taken to the report: the normal-comment rule is kept, a different
// door is not invented for closing.
func TestCloseWithMentionNotifiesAndObserves(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)

	number, mainID, _ := aMainCerrable(t, tx)
	support1 := accountOfTheBase(t, tx, auth.RoleSupport, true)
	dev1 := accountOfTheBase(t, tx, auth.RoleDevelopment, true)
	servicio.SetAccounts(accountsStub{support1.ID: support1, dev1.ID: dev1})

	// The test starts from zero for that ticket: observers it brought are removed.
	cleanObservers(t, tx, "ticket_id", mainID)

	name := strings.TrimSpace(dev1.FullName())
	body := `<p>Cerrado porque <span data-mencion="` + strconv.FormatInt(dev1.ID, 10) + `">` + name + `</span> ya lo revisó.</p>`

	closed, err := servicio.Move(number, repositories.StateClosed, body, auth.Identity{ID: support1.ID, Role: auth.RoleSupport})
	if err != nil {
		t.Fatalf("el cierre con mención falló: %v", err)
	}
	if closed.State != repositories.StateClosed {
		t.Fatalf("el ticket quedó en %q y se esperaba cerrado", closed.State)
	}

	// The mention is read in the body and whoever carries it becomes an observer, as in a comment.
	record, err := servicio.ByNumber(number, auth.Identity{ID: support1.ID, Role: auth.RoleSupport})
	if err != nil {
		t.Fatalf("no se pudo leer la ficha: %v", err)
	}
	if comment := searchComment(record.Comments, support1.ID, body); comment == nil {
		t.Fatalf("el comentario con la mención no está en la conversación: %+v", record.Comments)
	}
	if !hasObserver(record, dev1.ID) {
		t.Fatalf("quien se mencionó al cerrar no quedó como observador: %+v", record.Observers)
	}
}

// TestResolveWithoutCommentStaysTheSame: in the other states the comment is optional, and without it **nothing
// changes compared to today** (decision 81).
func TestResolveWithoutCommentStaysTheSame(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)

	number, mainID, _ := aMainResoluble(t, tx)
	support1 := accountOfTheBase(t, tx, auth.RoleSupport, true)
	servicio.SetAccounts(accountsStub{support1.ID: support1})

	commentsBefore := countComments(t, tx, "ticket_id", mainID)

	resolved, err := servicio.Move(number, repositories.StateResolved, "", auth.Identity{ID: support1.ID, Role: auth.RoleSupport})
	if err != nil {
		t.Fatalf("resolver sin comentario falló: %v", err)
	}
	if resolved.State != repositories.StateResolved {
		t.Fatalf("el ticket quedó en %q y se esperaba resuelto", resolved.State)
	}
	if after := countComments(t, tx, "ticket_id", mainID); after != commentsBefore {
		t.Fatalf("resolver sin comentario escribió un comentario: %d antes y %d después", commentsBefore, after)
	}
}

// TestRejectedCloseLeavesNothingHalfDone: closing without a comment is rejected **without touching anything** —neither the
// state, nor the history, nor the conversation— (decision 81).
func TestRejectedCloseLeavesNothingHalfDone(t *testing.T) {
	servicio, tx, _ := servicioOfCierre(t)

	number, mainID, _ := aMainCerrable(t, tx)
	support1 := accountOfTheBase(t, tx, auth.RoleSupport, true)
	servicio.SetAccounts(accountsStub{support1.ID: support1})

	stateBefore := stateOfMain(t, tx, mainID)
	commentsBefore := countComments(t, tx, "ticket_id", mainID)
	historyBefore := countHistoryOfState(t, tx, "ticket_id", mainID)

	_, err := servicio.Move(number, repositories.StateClosed, "", auth.Identity{ID: support1.ID, Role: auth.RoleSupport})
	if !errors.Is(err, ErrCierreWithoutComment) {
		t.Fatalf("se esperaba %v y salió %v", ErrCierreWithoutComment, err)
	}

	if state := stateOfMain(t, tx, mainID); state != stateBefore {
		t.Fatalf("el estado cambió con un cierre rechazado: %q y antes %q", state, stateBefore)
	}
	if after := countComments(t, tx, "ticket_id", mainID); after != commentsBefore {
		t.Fatalf("un cierre rechazado dejó comentario: %d antes y %d después", commentsBefore, after)
	}
	if after := countHistoryOfState(t, tx, "ticket_id", mainID); after != historyBefore {
		t.Fatalf("un cierre rechazado dejó historial: %d antes y %d después", historyBefore, after)
	}
}

// ============================================================================
// Utilities
// ============================================================================

// servicioOfCierre assembles the service like the observer tests, but **with mail**: moving a
// ticket notifies, and without a `Mailer` the service does not reach the transaction.
func servicioOfCierre(t *testing.T) (*Service, *gorm.DB, accountsStub) {
	t.Helper()

	servicio, tx, accounts := servicioOfObservers(t)
	servicio.SetMailer(emailOfTest{})

	return servicio, tx, accounts
}

// aMainCerrable returns the first main ticket that the table allows to be closed (section
// 3.1): its number, its identifier, and its requester's.
func aMainCerrable(t *testing.T, tx *gorm.DB) (string, int64, int64) {
	t.Helper()

	var fila struct {
		ID          int64
		Number      string
		RequesterID int64
	}

	err := tx.Raw(
		`SELECT id, number, requester_id FROM tickets
		 WHERE state IN ('new', 'in_progress', 'waiting', 'resolved')
		 ORDER BY id LIMIT 1`,
	).Scan(&fila).Error
	if err != nil {
		t.Fatalf("no se pudo leer un ticket cerrable: %v", err)
	}
	if fila.ID == 0 {
		t.Skip("no hay ningún ticket principal cerrable: aplica backend/migrations/v1.0_seed_es.sql")
	}

	return fila.Number, fila.ID, fila.RequesterID
}

// aMainCerrableOfUser is the same, but **for a ticket opened by a user**: it is the one needed
// to test that the requester closes their own through the same path.
func aMainCerrableOfUser(t *testing.T, tx *gorm.DB) (string, int64, int64) {
	t.Helper()

	var fila struct {
		ID          int64
		Number      string
		RequesterID int64
	}

	err := tx.Raw(
		`SELECT t.id, t.number, t.requester_id FROM tickets t
		 JOIN users u ON u.id = t.requester_id
		 WHERE t.state IN ('new', 'in_progress', 'waiting', 'resolved') AND u.role = 'user'
		 ORDER BY t.id LIMIT 1`,
	).Scan(&fila).Error
	if err != nil {
		t.Fatalf("no se pudo leer un ticket cerrable de un usuario: %v", err)
	}
	if fila.ID == 0 {
		t.Skip("no hay ningún ticket de usuario cerrable: aplica backend/migrations/v1.0_seed_es.sql")
	}

	return fila.Number, fila.ID, fila.RequesterID
}

// aMainResoluble returns a main ticket that can be resolved without going through another state first.
func aMainResoluble(t *testing.T, tx *gorm.DB) (string, int64, int64) {
	t.Helper()

	var fila struct {
		ID          int64
		Number      string
		RequesterID int64
	}

	err := tx.Raw(
		`SELECT id, number, requester_id FROM tickets
		 WHERE state IN ('in_progress', 'waiting')
		 ORDER BY id LIMIT 1`,
	).Scan(&fila).Error
	if err != nil {
		t.Fatalf("no se pudo leer un ticket resoluble: %v", err)
	}
	if fila.ID == 0 {
		t.Skip("no hay ningún ticket principal resoluble: aplica backend/migrations/v1.0_seed_es.sql")
	}

	return fila.Number, fila.ID, fila.RequesterID
}

// accountOfTheBaseByID brings a specific account, whatever its role.
func accountOfTheBaseByID(t *testing.T, tx *gorm.DB, id int64) auth.Account {
	t.Helper()

	var account auth.Account
	if err := tx.Raw(
		`SELECT id, name, last_name, email, role, is_active FROM users WHERE id = ?`, id,
	).Scan(&account).Error; err != nil {
		t.Fatalf("no se pudo leer la cuenta %d: %v", id, err)
	}
	if account.ID == 0 {
		t.Skipf("la cuenta %d no está: aplica backend/migrations/v1.0_seed_es.sql", id)
	}

	return account
}

// searchComment finds, in the conversation read through the API, that person's comment with
// that text. Returns nil if it is not there.
func searchComment(comments []Comment, authorID int64, body string) *Comment {
	for i := range comments {
		if comments[i].Author == nil || comments[i].Author.ID != authorID {
			continue
		}
		if comments[i].Body == body {
			return &comments[i]
		}
	}

	return nil
}

// stateOfMain reads the row's state, **from the database**, not from what the service returned.
func stateOfMain(t *testing.T, tx *gorm.DB, id int64) string {
	t.Helper()

	var state string
	if err := tx.Raw(`SELECT state FROM tickets WHERE id = ?`, id).Scan(&state).Error; err != nil {
		t.Fatalf("no se pudo leer el estado: %v", err)
	}

	return state
}

// countComments counts the comments of a thread.
func countComments(t *testing.T, tx *gorm.DB, columna string, id int64) int64 {
	t.Helper()

	var total int64
	if err := tx.Raw("SELECT count(*) FROM ticket_comments WHERE "+columna+" = ?", id).Scan(&total).Error; err != nil {
		t.Fatalf("no se pudieron contar los comentarios: %v", err)
	}

	return total
}

// countHistoryOfState counts the state-change entries of a thread.
func countHistoryOfState(t *testing.T, tx *gorm.DB, columna string, id int64) int64 {
	t.Helper()

	var total int64
	consulta := "SELECT count(*) FROM ticket_history WHERE " + columna + " = ? AND event IN ('state', 'resolved', 'closed', 'reopened')"
	if err := tx.Raw(consulta, id).Scan(&total).Error; err != nil {
		t.Fatalf("no se pudo contar el historial: %v", err)
	}

	return total
}
