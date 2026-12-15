package services

import (
	"github.com/juanky-estevez/go-logs"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// The ticket email notices (docs/incident-flow.md and docs/purpose-and-scope.md, section 5).
//
// **Email is a notice, not the action**: if a notice does not go out, what the flow records has already happened.
// That is why they all run in the background and none can bring down the action that triggers them
// (docs/architecture.md, section 9).
//
// **Observers receive the same staff emails as the assignee** (decision 61): the distribution one,
// the escalation one, the “Development needs something” one, and the “the ticket returns to Support” one. The
// notices that go **to the requester** are not duplicated to them: they belong to whoever opened the ticket.

// avisarCreacion sends the new-ticket notice, depending on what the Administrator has configured.
//
// With `al_asignado` and no assignee —there was no active technician— **nobody is notified**: there is
// no one to notify, and the ticket stays in the inbox so someone can take it. It is recorded in the log.
func (s *Service) avisarCreacion(config TicketSettings, number, subject string, requester auth.Account, responsable *auth.Account, mainID int64) {
	data := map[string]string{
		"number":    number,
		"subject":   subject,
		"requester": requester.FullName(),
		"link":      s.enlaceOfTicket(number),
	}

	// The main ticket's observers —those tagged in the description— receive the same staff
	// notice as the assignee (decision 61).
	observers := s.observersOf(repositories.DestinationOfMain(mainID))

	switch config.MainNotification {
	case NotifyNobody:
		return

	case NotifyAssigned:
		people := observers
		if responsable != nil {
			people = append([]auth.Account{*responsable}, observers...)
		}
		if len(people) == 0 {
			logs.LogWarning("el ticket " + number + " se ha creado sin responsable y sin aviso: no hay ningún técnico activo")
			return
		}

		s.avisarPersonal(EmailTicketCreated, data, people)

	default:
		equipo, err := s.accounts.ActiveByRole(auth.RoleSupport)
		if err != nil {
			logs.LogWarning("no se ha podido leer el equipo al que avisar: " + err.Error())
			return
		}

		s.avisarPersonal(EmailTicketCreated, data, append(equipo, observers...))
	}
}

// avisarEscalated tells Development that work has arrived. It also goes out on re-escalation: the
// work has reappeared, and that is what the notice means.
func (s *Service) avisarEscalated(numberInternal string, main repositories.Ticket, reason string, internal repositories.InternalTicket) {
	data := map[string]string{
		"number":  numberInternal,
		"subject": main.Subject,
		"reason":  reason,
		"link":    s.enlaceOfTicket(numberInternal),
	}

	// The internal ticket's observers receive the same as its assignee.
	observers := s.observersOf(repositories.DestinationOfInternal(internal.ID))

	if internal.AssigneeID != nil {
		if responsable, err := s.accounts.ByID(*internal.AssigneeID); err == nil {
			s.avisarPersonal(EmailTicketEscalated, data, append([]auth.Account{responsable}, observers...))
			return
		}
	}

	equipo, err := s.accounts.ActiveByRole(auth.RoleDevelopment)
	if err != nil {
		logs.LogWarning("no se ha podido leer el equipo al que avisar: " + err.Error())
		return
	}

	s.avisarPersonal(EmailTicketEscalated, data, append(equipo, observers...))
}

// avisarMovimiento sends the notice that corresponds to the movement just made.
//
// `from` matters: closing the internal ticket **after resolving it** is a housekeeping task and notifies no
// one, while closing it without resolving it is the return to Support and does notify
// (docs/modules/tickets.md, section 3.2).
func (s *Service) avisarMovimiento(main repositories.Ticket, internal repositories.InternalTicket, isInternal bool, from, to string) {
	switch {
	// The main ticket awaits the user: it is the only notice that exists to ask them for something.
	case !isInternal && to == repositories.StateWaiting:
		s.avisarToUser(main, EmailTicketEsperaUser)

	case !isInternal && to == repositories.StateResolved:
		s.avisarToUser(main, EmailTicketResolved)

	case !isInternal && to == repositories.StateClosed:
		s.avisarToUser(main, EmailTicketClosed)

	// Development needs something from Support: the notice goes to whoever escalated, which is who asked, and to the
	// internal ticket's observers, who follow that thread.
	case isInternal && to == repositories.StateWaiting:
		whoEscalo := internal.CreatedByID
		s.avisarTOSupport(EmailTicketEsperaSupport, internal.Number, main, &whoEscalo, s.observersOf(repositories.DestinationOfInternal(internal.ID)))

	// The case returns to Support: Development resolved it or returned it with “this is not a code change”.
	// The notice goes to the main ticket's assignee, so the observers who receive it are **the main ticket's**.
	// Closing the internal ticket is no longer a movement of its own.
	case isInternal && to == repositories.StateResolved:
		s.avisarTOSupport(EmailTicketVuelveTOSupport, main.Number, main, main.AssigneeID, s.observersOf(repositories.DestinationOfMain(main.ID)))
	}
}

// avisarToUser sends the notice to the requester, in the global language.
//
// **Observers are not sent it**: they are notices for whoever opened the ticket, and duplicating them would be
// noise (decision 61).
func (s *Service) avisarToUser(main repositories.Ticket, template string) {
	requester, err := s.accounts.ByID(main.RequesterID)
	if err != nil {
		logs.LogWarning("no se ha podido avisar del ticket " + main.Number + ": su solicitante no está")
		return
	}

	s.mailer.SendAsync(template, s.languageGlobal(), []string{requester.Email}, map[string]string{
		"number":  main.Number,
		"subject": main.Subject,
		"name":    requester.FullName(),
		"link":    s.enlaceOfTicket(main.Number),
	})
}

// avisarTOSupport notifies inward to level 2.
//
// It goes to **one person** and not the whole team: “it has returned to your inbox” is for whoever handles it —the
// main ticket's assignee, or whoever escalated— and an email to everyone turns the notice into noise
// (decision 32). If that account is no longer active, the whole team is notified instead: it is worse that
// nobody finds out than receiving one extra email.
func (s *Service) avisarTOSupport(template, number string, main repositories.Ticket, personID *int64, observers []auth.Account) {
	data := map[string]string{
		"number":  number,
		"subject": main.Subject,
		"link":    s.enlaceOfTicket(number),
	}

	if personID != nil {
		person, err := s.accounts.ByID(*personID)
		if err == nil && person.IsActive {
			s.avisarPersonal(template, data, append([]auth.Account{person}, observers...))
			return
		}
	}

	equipo, err := s.accounts.ActiveByRole(auth.RoleSupport)
	if err != nil {
		logs.LogWarning("no se ha podido leer el equipo al que avisar: " + err.Error())
		return
	}

	s.avisarPersonal(template, data, append(equipo, observers...))
}

// avisarPersonal sends a template in the global language and **without repeating anyone**: the assignee can
// also be an observer, and cannot receive the same
// email twice (docs/modules/tickets.md, decision 61).
func (s *Service) avisarPersonal(template string, data map[string]string, people []auth.Account) {
	if s.mailer == nil {
		return
	}

	addresses := []string{}
	visto := map[int64]bool{}

	for i := range people {
		person := people[i]
		if visto[person.ID] || !person.IsActive {
			continue
		}
		visto[person.ID] = true

		addresses = append(addresses, person.Email)
	}

	if len(addresses) > 0 {
		s.mailer.SendAsync(template, s.languageGlobal(), addresses, data)
	}
}

// avisarCommentPrivate notifies the staff following the main ticket. The requester, the author and
// every account with the User role are explicitly left out, even if one appears in the assignee or
// observer sets. The email carries the comment text but never attachments.
func (s *Service) avisarCommentPrivate(main repositories.Ticket, actor auth.Identity, body string) {
	if s.mailer == nil {
		return
	}

	people := s.observersOf(repositories.DestinationOfMain(main.ID))
	if main.AssigneeID != nil {
		if responsable, err := s.accounts.ByID(*main.AssigneeID); err == nil {
			people = append([]auth.Account{responsable}, people...)
		}
	}

	recipients := make([]auth.Account, 0, len(people))
	for _, person := range people {
		if person.ID != actor.ID && person.ID != main.RequesterID && person.Role != auth.RoleUser {
			recipients = append(recipients, person)
		}
	}
	s.avisarPersonal(EmailCommentPrivate, s.commentNoticeData(main.Number, main.Subject, actor, body), recipients)
}

// avisarCommentPublic notifies the counterpart of a new public comment. On a main ticket it
// reaches the requester and the responsible staff plus observers; on an internal ticket it
// reaches only the other-side assignee and the internal observers. There is no team fallback
// for internal comments. The author and duplicate accounts are removed by avisarPersonal.
func (s *Service) avisarCommentPublic(main repositories.Ticket, internal repositories.InternalTicket, isInternal bool, actor auth.Identity, body string) {
	if s.mailer == nil {
		return
	}

	number := main.Number
	people := []auth.Account{}

	if isInternal {
		number = internal.Number
		people = append(people, s.internalCommentAssignees(main, internal, actor)...)
		people = append(people, s.observersOf(repositories.DestinationOfInternal(internal.ID))...)
	} else {
		if requester, err := s.accounts.ByID(main.RequesterID); err == nil {
			people = append(people, requester)
		} else {
			logs.LogWarning("no se ha podido avisar del comentario del ticket " + number + ": su solicitante no está")
		}
		people = append(people, s.commentResponsibleStaff(main)...)
		people = append(people, s.observersOf(repositories.DestinationOfMain(main.ID))...)
	}

	recipients := make([]auth.Account, 0, len(people))
	for _, person := range people {
		if person.ID != actor.ID {
			recipients = append(recipients, person)
		}
	}
	s.avisarPersonal(EmailTicketCommented, s.commentNoticeData(number, main.Subject, actor, body), recipients)
}

// commentResponsibleStaff returns the active assignee or, when there is none, the active team
// of the main ticket's flow. That team fallback is only for main tickets.
func (s *Service) commentResponsibleStaff(main repositories.Ticket) []auth.Account {
	if main.AssigneeID != nil {
		if person, err := s.accounts.ByID(*main.AssigneeID); err == nil && person.IsActive {
			return []auth.Account{person}
		} else if err != nil {
			logs.LogWarning("no se ha podido leer al responsable del ticket " + main.Number + ": " + err.Error())
		}
	}

	role := auth.RoleSupport
	if main.RequestType == "development" {
		role = auth.RoleDevelopment
	}
	team, err := s.accounts.ActiveByRole(role)
	if err != nil {
		logs.LogWarning("no se ha podido leer al equipo para avisar del comentario del ticket " + main.Number + ": " + err.Error())
		return nil
	}
	return team
}

// internalCommentAssignees returns only the other-side assignee for an internal comment.
// It never expands to a team and never adds the internal creator unless that person is the
// assignee or an observer.
func (s *Service) internalCommentAssignees(main repositories.Ticket, internal repositories.InternalTicket, actor auth.Identity) []auth.Account {
	var ids []*int64
	switch actor.Role {
	case auth.RoleSupport:
		ids = []*int64{internal.AssigneeID}
	case auth.RoleDevelopment:
		ids = []*int64{main.AssigneeID}
	case auth.RoleAdministrator:
		ids = []*int64{internal.AssigneeID, main.AssigneeID}
	}

	people := make([]auth.Account, 0, len(ids))
	for _, id := range ids {
		if id == nil {
			continue
		}
		person, err := s.accounts.ByID(*id)
		if err != nil {
			logs.LogWarning("no se ha podido leer al asignado para avisar del comentario interno: " + err.Error())
			continue
		}
		people = append(people, person)
	}
	return people
}

// commentNoticeData builds the markers shared by the public and private comment templates.
func (s *Service) commentNoticeData(number, subject string, actor auth.Identity, body string) map[string]string {
	comment := CommentTextForEmail(body)
	if comment == "" {
		comment = "(sin texto)"
		if s.languageGlobal() == "en" {
			comment = "(no text)"
		}
	}

	return map[string]string{
		"number":  number,
		"subject": subject,
		"author":  actor.FullName(),
		"comment": comment,
		"link":    s.enlaceOfTicket(number),
	}
}

func (s *Service) languageGlobal() string {
	if s.language != nil {
		if language, err := s.language.Language(); err == nil && language == "en" {
			return "en"
		}
	}
	return "es"
}

// enlaceOfTicket builds the address that goes in the email: it is what is pasted to open the ticket.
func (s *Service) enlaceOfTicket(number string) string {
	return s.mailer.Link("/tickets/" + number)
}

// avisarCreacionDevelopment notifies the Development team of a ticket created directly in their flow.
// It does not notify Support: they do not participate in these tickets.
func (s *Service) avisarCreacionDevelopment(config TicketSettings, number, subject string, requester auth.Account, responsable *auth.Account, mainID int64) {
	data := map[string]string{
		"number":    number,
		"subject":   subject,
		"requester": requester.FullName(),
		"link":      s.enlaceOfTicket(number),
	}
	observers := s.observersOf(repositories.DestinationOfMain(mainID))

	switch config.DevelopmentNotification {
	case NotifyNobody:
		return
	case NotifyAssigned:
		people := observers
		if responsable != nil {
			people = append([]auth.Account{*responsable}, observers...)
		}
		if len(people) == 0 {
			logs.LogWarning("el ticket " + number + " se ha creado sin responsable y sin aviso: no hay ningún desarrollador activo")
			return
		}
		s.avisarPersonal(EmailTicketCreated, data, people)
	default:
		equipo, err := s.accounts.ActiveByRole(auth.RoleDevelopment)
		if err != nil {
			logs.LogWarning("no se ha podido leer el equipo de Desarrollo al avisar el ticket " + number)
			return
		}
		s.avisarPersonal(EmailTicketCreated, data, append(equipo, observers...))
	}
}

func (s *Service) avisarReclasificacion(previous, nuevo repositories.Ticket) {
	data := map[string]string{
		"number":   nuevo.Number,
		"anterior": previous.Number,
		"subject":  nuevo.Subject,
		"link":     s.enlaceOfTicket(nuevo.Number),
	}
	if user, err := s.accounts.ByID(nuevo.RequesterID); err == nil {
		s.avisarPersonal(EmailTicketCreated, data, []auth.Account{user})
	}
}
