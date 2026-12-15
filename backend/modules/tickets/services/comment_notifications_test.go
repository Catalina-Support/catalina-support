package services

import (
	"fmt"
	"testing"

	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// commentMailCall is one asynchronous mail request captured by the comment notification tests.
type commentMailCall struct {
	template string
	language string
	to       []string
	data     map[string]string
}

type commentMail struct {
	calls []commentMailCall
}

func (m *commentMail) Send(string, string, []string, map[string]string) error { return nil }

func (m *commentMail) SendAsync(template, language string, to []string, data map[string]string) {
	recipients := append([]string(nil), to...)
	values := make(map[string]string, len(data))
	for key, value := range data {
		values[key] = value
	}
	m.calls = append(m.calls, commentMailCall{
		template: template,
		language: language,
		to:       recipients,
		data:     values,
	})
}

func (m *commentMail) Link(path string) string { return "https://test.example" + path }

func (m *commentMail) reset() { m.calls = nil }

func commentCallsFor(mail *commentMail, template string) []commentMailCall {
	var calls []commentMailCall
	for _, call := range mail.calls {
		if call.template == template {
			calls = append(calls, call)
		}
	}
	return calls
}

func oneCommentCall(t *testing.T, mail *commentMail, template string) commentMailCall {
	t.Helper()
	calls := commentCallsFor(mail, template)
	if len(calls) != 1 {
		t.Fatalf("se esperaba un envío de %s y hubo %d: %+v", template, len(calls), mail.calls)
	}
	return calls[0]
}

func assertCommentRecipients(t *testing.T, call commentMailCall, want ...string) {
	t.Helper()
	got := map[string]int{}
	for _, address := range call.to {
		got[address]++
	}
	wantSet := map[string]bool{}
	for _, address := range want {
		wantSet[address] = true
		if got[address] != 1 {
			t.Fatalf("se esperaba un envío a %q y hubo %d: %v", address, got[address], call.to)
		}
	}
	if len(call.to) != len(wantSet) {
		t.Fatalf("destinatarios inesperados; se esperaban %v y llegaron %v", want, call.to)
	}
}

func identityOf(account auth.Account) auth.Identity {
	return auth.Identity{
		ID:       account.ID,
		Name:     account.Name,
		LastName: account.LastName,
		Email:    account.Email,
		Role:     account.Role,
		IsAdmin:  account.IsAdmin,
		Origin:   account.Origin,
		IsActive: account.IsActive,
	}
}

// createCommentTicket inserts a controlled main ticket. Development tickets use a real
// development category because the database trigger requires it.
func createCommentTicket(t *testing.T, tx *gorm.DB, requestType string, assignee *auth.Account) (string, int64, auth.Account) {
	t.Helper()

	requester := createAccountToComment(t, tx, auth.RoleUser)

	query := `SELECT id FROM ticket_categories WHERE normalized = 'general'`
	if requestType == "development" {
		query = `SELECT id FROM ticket_categories WHERE development_only = true AND active = true ORDER BY id LIMIT 1`
	}
	var categoryID int64
	if err := tx.Raw(query).Scan(&categoryID).Error; err != nil {
		t.Fatalf("no se pudo leer la categoría del ticket de prueba: %v", err)
	}
	if categoryID == 0 {
		t.Skip("no hay una categoría de Desarrollo para el ticket de prueba")
	}

	var sequence int
	if err := tx.Raw(`SELECT COALESCE(MAX(number_seq), 0) + 1 FROM tickets WHERE number_year = 2099`).Scan(&sequence).Error; err != nil {
		t.Fatalf("no se pudo reservar el número del ticket de prueba: %v", err)
	}
	number := fmt.Sprintf("TEST-2099-%04d", sequence)

	var assigneeID any
	if assignee != nil {
		assigneeID = assignee.ID
	}
	var mainID int64
	if err := tx.Raw(`INSERT INTO tickets
		(number, number_year, number_seq, request_type, subject, description, state, priority, category_id, requester_id, created_by_id, assignee_id)
		VALUES (?, 2099, ?, ?, 'Comentario de prueba', 'Contrato aislado de prueba', 'new', 'medium', ?, ?, ?, ?)
		RETURNING id`, number, sequence, requestType, categoryID, requester.ID, requester.ID, assigneeID).Scan(&mainID).Error; err != nil {
		t.Fatalf("no se pudo crear el ticket %s de prueba: %v", requestType, err)
	}

	return number, mainID, requester
}

func createCommentInternal(t *testing.T, tx *gorm.DB, mainNumber string, mainID int64, creator auth.Account, assignee *auth.Account) string {
	t.Helper()

	var assigneeID any
	if assignee != nil {
		assigneeID = assignee.ID
	}
	number := repositories.NumberOfInternal(mainNumber)
	if err := tx.Exec(`INSERT INTO internal_tickets
		(ticket_id, number, state, escalation_reason, created_by_id, assignee_id)
		VALUES (?, ?, ?, 'Motivo de prueba', ?, ?)`, mainID, number, repositories.StateInProgreso, creator.ID, assigneeID).Error; err != nil {
		t.Fatalf("no se pudo crear el interno de prueba: %v", err)
	}
	return number
}

// seedCommentMention makes an observer look like one added by an earlier mention. The comment
// row matters: synchronizeObservers removes observers that no current body mentions, so the
// fixture keeps the observer through the write under test.
func seedCommentMention(t *testing.T, tx *gorm.DB, column string, destinationID int64, author, observer auth.Account) {
	t.Helper()
	body := fmt.Sprintf(`<p>Contexto <span data-mencion="%d">%s</span></p>`, observer.ID, observer.Name)
	if err := tx.Exec(`INSERT INTO ticket_comments (`+column+`, author_id, visibility, body) VALUES (?, ?, 'public', ?)`,
		destinationID, author.ID, body).Error; err != nil {
		t.Fatalf("no se pudo sembrar el comentario con mención: %v", err)
	}
	if err := tx.Exec(`INSERT INTO ticket_observers (`+column+`, account_id, added_by_id) VALUES (?, ?, ?)
		ON CONFLICT DO NOTHING`, destinationID, observer.ID, observer.ID).Error; err != nil {
		t.Fatalf("no se pudo sembrar el observador de prueba: %v", err)
	}
}

func TestCommentNoticeRequesterToDevelopmentAssignee(t *testing.T) {
	service, tx, accounts := servicioOfObservers(t)
	developer := createAccountToComment(t, tx, auth.RoleDevelopment)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	number, _, requester := createCommentTicket(t, tx, "development", &developer)
	accounts[developer.ID], accounts[support.ID], accounts[requester.ID] = developer, support, requester
	service.SetAccounts(accounts)

	mail := &commentMail{}
	service.SetMailer(mail)

	if _, err := service.Comment(number, "<p>Necesito el cambio</p>", identityOf(requester)); err != nil {
		t.Fatalf("el comentario del solicitante falló: %v", err)
	}

	call := oneCommentCall(t, mail, EmailTicketCommented)
	assertCommentRecipients(t, call, developer.Email)
	if call.data["comment"] != "Necesito el cambio" {
		t.Fatalf("el aviso no llevó el comentario: %q", call.data["comment"])
	}
	if call.data["number"] != number {
		t.Fatalf("el número del aviso es %q y se esperaba %q", call.data["number"], number)
	}
}

func TestCommentNoticeRequesterToIncidentAssignee(t *testing.T) {
	service, tx, accounts := servicioOfObservers(t)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	number, _, requester := createCommentTicket(t, tx, "incident", &support)
	accounts[support.ID], accounts[requester.ID] = support, requester
	service.SetAccounts(accounts)

	mail := &commentMail{}
	service.SetMailer(mail)

	if _, err := service.Comment(number, "<p>Falta un dato</p>", identityOf(requester)); err != nil {
		t.Fatalf("el comentario del solicitante falló: %v", err)
	}

	call := oneCommentCall(t, mail, EmailTicketCommented)
	assertCommentRecipients(t, call, support.Email)
	if call.data["comment"] != "Falta un dato" {
		t.Fatalf("el aviso no llevó el comentario: %q", call.data["comment"])
	}
}

func TestCommentNoticeFallsBackToDevelopmentTeam(t *testing.T) {
	service, tx, accounts := servicioOfObservers(t)
	first := createAccountToComment(t, tx, auth.RoleDevelopment)
	second := createAccountToComment(t, tx, auth.RoleDevelopment)
	inactive := createAccountToComment(t, tx, auth.RoleDevelopment)
	inactive.IsActive = false
	support := createAccountToComment(t, tx, auth.RoleSupport)
	number, _, requester := createCommentTicket(t, tx, "development", nil)
	accounts[first.ID], accounts[second.ID], accounts[inactive.ID] = first, second, inactive
	accounts[support.ID], accounts[requester.ID] = support, requester
	service.SetAccounts(accounts)

	mail := &commentMail{}
	service.SetMailer(mail)

	if _, err := service.Comment(number, "<p>Sin responsable</p>", identityOf(requester)); err != nil {
		t.Fatalf("el comentario del solicitante falló: %v", err)
	}

	call := oneCommentCall(t, mail, EmailTicketCommented)
	assertCommentRecipients(t, call, first.Email, second.Email)
	if call.data["comment"] != "Sin responsable" {
		t.Fatalf("el aviso no llevó el comentario: %q", call.data["comment"])
	}
}

func TestCommentNoticeStaffToRequesterAndDeveloper(t *testing.T) {
	service, tx, accounts := servicioOfObservers(t)
	developer := createAccountToComment(t, tx, auth.RoleDevelopment)
	author := createAccountToComment(t, tx, auth.RoleSupport)
	observer := createAccountToComment(t, tx, auth.RoleSupport)
	uninvolved := createAccountToComment(t, tx, auth.RoleSupport)
	number, mainID, requester := createCommentTicket(t, tx, "development", &developer)
	seedCommentMention(t, tx, "ticket_id", mainID, author, developer)
	seedCommentMention(t, tx, "ticket_id", mainID, author, observer)
	accounts[developer.ID], accounts[author.ID], accounts[observer.ID] = developer, author, observer
	accounts[uninvolved.ID], accounts[requester.ID] = uninvolved, requester
	service.SetAccounts(accounts)

	mail := &commentMail{}
	service.SetMailer(mail)

	if _, err := service.Comment(number, "<p>Ya lo revisamos</p>", identityOf(author)); err != nil {
		t.Fatalf("el comentario del personal falló: %v", err)
	}

	call := oneCommentCall(t, mail, EmailTicketCommented)
	assertCommentRecipients(t, call, requester.Email, developer.Email, observer.Email)
	if call.data["comment"] != "Ya lo revisamos" {
		t.Fatalf("el aviso no llevó el comentario: %q", call.data["comment"])
	}
}

func TestPrivateCommentNoticeExcludesRequesterAndUserObservers(t *testing.T) {
	service, tx, accounts := servicioOfObservers(t)
	developer := createAccountToComment(t, tx, auth.RoleDevelopment)
	observer := createAccountToComment(t, tx, auth.RoleSupport)
	otherUser := createAccountToComment(t, tx, auth.RoleUser)
	number, mainID, requester := createCommentTicket(t, tx, "development", &developer)
	seedCommentMention(t, tx, "ticket_id", mainID, developer, requester)
	seedCommentMention(t, tx, "ticket_id", mainID, developer, observer)
	seedCommentMention(t, tx, "ticket_id", mainID, developer, otherUser)
	accounts[developer.ID], accounts[observer.ID], accounts[requester.ID] = developer, observer, requester
	accounts[otherUser.ID] = otherUser
	service.SetAccounts(accounts)

	mail := &commentMail{}
	service.SetMailer(mail)

	if _, err := service.CommentWithVisibility(number, "<p>Nota interna</p>", VisibilityPrivate, identityOf(developer)); err != nil {
		t.Fatalf("la nota privada falló: %v", err)
	}

	if len(commentCallsFor(mail, EmailTicketCommented)) != 0 {
		t.Fatalf("la nota privada envió el aviso público: %+v", mail.calls)
	}
	call := oneCommentCall(t, mail, EmailCommentPrivate)
	assertCommentRecipients(t, call, observer.Email)
	if call.data["comment"] != "Nota interna" {
		t.Fatalf("la nota privada no llevó el comentario: %q", call.data["comment"])
	}
}

func TestInternalCommentNoticeOnlyOtherAssigneeAndObservers(t *testing.T) {
	service, tx, accounts := servicioOfObservers(t)
	developer := createAccountToComment(t, tx, auth.RoleDevelopment)
	uninvolvedDeveloper := createAccountToComment(t, tx, auth.RoleDevelopment)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	observer := createAccountToComment(t, tx, auth.RoleSupport)
	uninvolvedSupport := createAccountToComment(t, tx, auth.RoleSupport)
	mainNumber, mainID, requester := createCommentTicket(t, tx, "incident", &support)
	internalNumber := createCommentInternal(t, tx, mainNumber, mainID, support, &developer)

	var internalID int64
	if err := tx.Raw(`SELECT id FROM internal_tickets WHERE number = ?`, internalNumber).Scan(&internalID).Error; err != nil {
		t.Fatalf("no se pudo leer el interno creado: %v", err)
	}
	seedCommentMention(t, tx, "internal_ticket_id", internalID, support, observer)

	accounts[developer.ID], accounts[uninvolvedDeveloper.ID] = developer, uninvolvedDeveloper
	accounts[support.ID], accounts[observer.ID], accounts[uninvolvedSupport.ID] = support, observer, uninvolvedSupport
	accounts[requester.ID] = requester
	service.SetAccounts(accounts)

	mail := &commentMail{}
	service.SetMailer(mail)

	if _, err := service.Comment(internalNumber, "<p>Revisa esto</p>", identityOf(support)); err != nil {
		t.Fatalf("el comentario interno falló: %v", err)
	}

	call := oneCommentCall(t, mail, EmailTicketCommented)
	assertCommentRecipients(t, call, developer.Email, observer.Email)
	if call.data["number"] != internalNumber {
		t.Fatalf("el aviso interno usó %q en vez de %q", call.data["number"], internalNumber)
	}
	if call.data["comment"] != "Revisa esto" {
		t.Fatalf("el aviso interno no llevó el comentario: %q", call.data["comment"])
	}
}

func TestInternalDevelopmentCommentNotifiesSupportAssignee(t *testing.T) {
	service, tx, accounts := servicioOfObservers(t)
	developer := createAccountToComment(t, tx, auth.RoleDevelopment)
	otherDeveloper := createAccountToComment(t, tx, auth.RoleDevelopment)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	observer := createAccountToComment(t, tx, auth.RoleDevelopment)
	mainNumber, mainID, requester := createCommentTicket(t, tx, "incident", &support)
	internalNumber := createCommentInternal(t, tx, mainNumber, mainID, support, &developer)

	var internalID int64
	if err := tx.Raw(`SELECT id FROM internal_tickets WHERE number = ?`, internalNumber).Scan(&internalID).Error; err != nil {
		t.Fatalf("no se pudo leer el interno creado: %v", err)
	}
	seedCommentMention(t, tx, "internal_ticket_id", internalID, support, observer)

	accounts[developer.ID], accounts[otherDeveloper.ID], accounts[observer.ID] = developer, otherDeveloper, observer
	accounts[support.ID], accounts[requester.ID] = support, requester
	service.SetAccounts(accounts)

	mail := &commentMail{}
	service.SetMailer(mail)

	if _, err := service.Comment(internalNumber, "<p>Listo el cambio</p>", identityOf(developer)); err != nil {
		t.Fatalf("el comentario interno de Desarrollo falló: %v", err)
	}

	call := oneCommentCall(t, mail, EmailTicketCommented)
	assertCommentRecipients(t, call, support.Email, observer.Email)
	if call.data["comment"] != "Listo el cambio" {
		t.Fatalf("el aviso interno no llevó el comentario: %q", call.data["comment"])
	}
}

func TestInternalCommentWithoutAssigneeDoesNotNotifyWholeTeam(t *testing.T) {
	service, tx, accounts := servicioOfObservers(t)
	firstDeveloper := createAccountToComment(t, tx, auth.RoleDevelopment)
	secondDeveloper := createAccountToComment(t, tx, auth.RoleDevelopment)
	support := createAccountToComment(t, tx, auth.RoleSupport)
	observer := createAccountToComment(t, tx, auth.RoleSupport)
	mainNumber, mainID, requester := createCommentTicket(t, tx, "incident", &support)
	internalNumber := createCommentInternal(t, tx, mainNumber, mainID, support, nil)

	var internalID int64
	if err := tx.Raw(`SELECT id FROM internal_tickets WHERE number = ?`, internalNumber).Scan(&internalID).Error; err != nil {
		t.Fatalf("no se pudo leer el interno creado: %v", err)
	}
	seedCommentMention(t, tx, "internal_ticket_id", internalID, support, observer)

	accounts[firstDeveloper.ID], accounts[secondDeveloper.ID] = firstDeveloper, secondDeveloper
	accounts[support.ID], accounts[observer.ID], accounts[requester.ID] = support, observer, requester
	service.SetAccounts(accounts)

	mail := &commentMail{}
	service.SetMailer(mail)

	if _, err := service.Comment(internalNumber, "<p>Sin asignado</p>", identityOf(support)); err != nil {
		t.Fatalf("el comentario interno falló: %v", err)
	}

	call := oneCommentCall(t, mail, EmailTicketCommented)
	assertCommentRecipients(t, call, observer.Email)
}

func TestCommentNoticeAttachmentOnlyUsesFallback(t *testing.T) {
	service, tx, accounts := servicioOfObservers(t)
	developer := createAccountToComment(t, tx, auth.RoleDevelopment)
	number, _, requester := createCommentTicket(t, tx, "development", &developer)
	accounts[developer.ID], accounts[requester.ID] = developer, requester
	service.SetAccounts(accounts)

	mail := &commentMail{}
	service.SetMailer(mail)

	if _, err := service.Comment(number, "", identityOf(requester)); err != nil {
		t.Fatalf("el comentario sin texto falló: %v", err)
	}

	call := oneCommentCall(t, mail, EmailTicketCommented)
	assertCommentRecipients(t, call, developer.Email)
	if call.data["comment"] != "(sin texto)" {
		t.Fatalf("el aviso sin texto usó %q", call.data["comment"])
	}
}

func TestCommentNoticeIsNotSentForEdit(t *testing.T) {
	service, tx, accounts := servicioOfObservers(t)
	developer := createAccountToComment(t, tx, auth.RoleDevelopment)
	number, _, requester := createCommentTicket(t, tx, "development", &developer)
	accounts[developer.ID], accounts[requester.ID] = developer, requester
	service.SetAccounts(accounts)

	mail := &commentMail{}
	service.SetMailer(mail)

	comment, err := service.Comment(number, "<p>Texto original</p>", identityOf(requester))
	if err != nil {
		t.Fatalf("el comentario original falló: %v", err)
	}
	mail.reset()

	if _, err := service.EditComment(number, comment.ID, "<p>Texto editado</p>", identityOf(requester)); err != nil {
		t.Fatalf("la edición del comentario falló: %v", err)
	}
	if len(mail.calls) != 0 {
		t.Fatalf("la edición envió un aviso nuevo: %+v", mail.calls)
	}
}

func TestCommentNoticeWithoutMailerDoesNotFail(t *testing.T) {
	service, tx, accounts := servicioOfObservers(t)
	developer := createAccountToComment(t, tx, auth.RoleDevelopment)
	number, _, requester := createCommentTicket(t, tx, "development", &developer)
	accounts[developer.ID], accounts[requester.ID] = developer, requester
	service.SetAccounts(accounts)

	if _, err := service.Comment(number, "<p>Sin mailer</p>", identityOf(requester)); err != nil {
		t.Fatalf("el comentario sin mailer falló: %v", err)
	}
}
