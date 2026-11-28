package services

import (
	"errors"
	"strconv"
	"strings"

	"github.com/juanky-estevez/go-logs"
	"golang.org/x/net/html"
	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// MencionesOfBody returns the identifiers of the people tagged in an HTML body, **without
// repeating and in the order in which they appear**.
//
// The mention is a `span` with its `data-mencion` (docs/modules/tickets.md, decision 58), and it is extracted with
// the same parser as the sanitizer and not with a regular expression: here the text has already passed the allowlist,
// but HTML has its rules and guessing where each attribute ends with patterns is
// exactly what lets through what it should not.
//
// It is kept separate from sanitization on purpose: the sanitizer says **whether the text can be stored**, and this says **to
// whom it refers**, which is what decides who becomes an observer of the ticket.
func MencionesOfBody(body string) []int64 {
	var (
		ids   []int64
		visto = map[int64]bool{}
	)

	analizador := html.NewTokenizer(strings.NewReader(body))

	for {
		switch analizador.Next() {
		case html.ErrorToken:
			return ids

		case html.StartTagToken, html.SelfClosingTagToken:
			name, there_isAtributos := analizador.TagName()
			isMencion := string(name) == "span"

			// Attributes are walked **always**, even if the tag is not a `span`: leaving the
			// parser halfway through a tag is what would make the next read start where
			// it should not.
			for there_isAtributos {
				var key, value []byte
				key, value, there_isAtributos = analizador.TagAttr()

				if !isMencion || string(key) != atributoOfTheMencion {
					continue
				}

				identificador := string(value)
				if !mencionValid.MatchString(identificador) {
					continue
				}

				id, err := strconv.ParseInt(identificador, 10, 64)
				if err != nil || visto[id] {
					continue
				}

				visto[id] = true
				ids = append(ids, id)
			}
		}
	}
}

// diferencia returns the identifiers in `nuevos` that **were not** in `previouss`: they are the new
// mentions of a body, and only those make someone observe again
// (docs/modules/tickets.md, decision 63). Both come without repetition.
func diferencia(nuevos, previouss []int64) []int64 {
	before := make(map[int64]bool, len(previouss))
	for _, id := range previouss {
		before[id] = true
	}

	var newIds []int64
	for _, id := range nuevos {
		if !before[id] {
			newIds = append(newIds, id)
		}
	}

	return newIds
}

// validateMenciones applies decision 59: **Support and Development tag, and only active technicians and
// developers**, and an invalid one rejects the entire body with `tickets.mention.notAllowed`
// —just as the sanitizer rejects HTML it does not accept—.
//
// The user does not tag: they do not see the technician list and have no reason to. **But a text they did not
// write is not rejected**: if they edit the description of a ticket that Support opened on their behalf, and that
// description **already carried a mention**, the body is stored —they have not tagged anyone, they have kept
// what was there—. What is rejected is that **a new mention appears** in a body of theirs.
func (s *Service) validateMenciones(menciones, previouss []int64, actor auth.Identity) error {
	if len(menciones) == 0 {
		return nil
	}

	if actor.Role != auth.RoleSupport && actor.Role != auth.RoleDevelopment {
		if len(diferencia(menciones, previouss)) > 0 {
			return ErrMentionNotAllowed
		}

		return nil
	}

	accounts, err := s.accounts.ByIDs(menciones)
	if err != nil {
		return err
	}

	for _, id := range menciones {
		account, there_is := accounts[id]
		if !there_is || !account.IsActive {
			return ErrMentionNotAllowed
		}
		if account.Role != auth.RoleSupport && account.Role != auth.RoleDevelopment {
			return ErrMentionNotAllowed
		}
	}

	return nil
}

// synchronizeObservers applies the distribution of decision 63, **inside the transaction that stores
// the body**:
//
//  1. the new mentions are added —the ones that were not in the previous body—;
//  2. the observers that **no body of the thread mentions anymore** are removed, reading the
//     main ticket's description and all its comments with the new body already written.
//
// The second is what makes both rules valid at the same time: **deleting the mention by editing the
// comment removes the observer**, and **removing by hand wins** —whoever was removed is not brought back by a
// later save, because their old mention is not new; they only return with a new mention, which is
// a deliberate call—.
//
// `previouss` is ignored for the readjustment: what decides who is left over is the text **now** in
// the thread, not what was before in that body.
func (s *Service) synchronizeObservers(tx *gorm.DB, destination repositories.Destination, description string, previouss, nuevos []int64, actorID int64) error {
	for _, id := range diferencia(nuevos, previouss) {
		if _, err := s.conversation.AddObserver(tx, repositories.TicketObserver{
			TicketID:         destination.TicketID,
			InternalTicketID: destination.InternalTicketID,
			AccountID:        id,
			AddedByID:        actorID,
		}); err != nil {
			return err
		}
	}

	currentItems := map[int64]bool{}
	if destination.TicketID != nil {
		// The description is a body of the main ticket's thread: a mention in it keeps the
		// observer even if **no comment** names them again.
		for _, id := range MencionesOfBody(description) {
			currentItems[id] = true
		}
	}

	comments, err := s.conversation.CommentsIn(tx, destination)
	if err != nil {
		return err
	}
	for _, comment := range comments {
		for _, id := range MencionesOfBody(comment.Body) {
			currentItems[id] = true
		}
	}

	observers, err := s.conversation.Observers(tx, destination)
	if err != nil {
		return err
	}

	for _, observer := range observers {
		if currentItems[observer.AccountID] {
			continue
		}

		if _, err := s.conversation.RemoveObserver(tx, observer.AccountID, destination); err != nil {
			return err
		}
	}

	return nil
}

// AddObserver adds **by hand** a person as an observer of a ticket.
//
// Until 2026-09-28 it was only reached through a mention in a comment; with this, the ticket view has its
// add button, and **whoever arrives this way is the same as whoever arrived through a mention**: they are all
// observers and the list does not distinguish where each one came from (docs/modules/tickets.md, section 2.3.1
// and decision 74). **Any technician or developer** can do it, the same rule as removing them
// (decision 63), and **the account added must be an active technician or developer**,
// as for tagging: it is the same rule and that is why it is rejected with the same key
// (`tickets.mention.notAllowed`, decision 59).
//
// **It is idempotent**: adding someone who already observes is not an error, the list stays the same, and **it does not leave a
// second history entry**. It is only recorded when the person is really added, with the event
// `observador_anadido` and the name of whoever enters in `detail` —the same style as removing, which uses
// “who removed whom”—.
//
// The ticket can be a main or an internal one, and the observers belong to that thread: the internal ticket's
// are the internal ticket's and the main ticket's are the main ticket's (section 2.3.1).
func (s *Service) AddObserver(number string, accountID int64, actor auth.Identity) (Detail, error) {
	if actor.Role != auth.RoleSupport && actor.Role != auth.RoleDevelopment {
		return Detail{}, ErrForbidden
	}

	main, isInternal, _, err := s.byNumber(number)
	if err != nil {
		return Detail{}, err
	}

	destination, err := s.destinationByTicket(main.ID, isInternal)
	if err != nil {
		return Detail{}, err
	}

	// The same check as tagging (decision 59): the account exists, is active, and has one of
	// the two roles that observe. Everything invalid returns the same key, because it is the same
	// rule —“does not exist” is not distinguished from “is not valid” for whoever requests it—.
	account, err := s.accounts.ByID(accountID)
	if err != nil || !account.IsActive ||
		(account.Role != auth.RoleSupport && account.Role != auth.RoleDevelopment) {
		return Detail{}, ErrMentionNotAllowed
	}

	err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		nuevo, err := s.conversation.AddObserver(tx, repositories.TicketObserver{
			TicketID:         destination.TicketID,
			InternalTicketID: destination.InternalTicketID,
			AccountID:        accountID,
			AddedByID:        actor.ID,
		})
		if err != nil {
			return err
		}

		// They already observed: nothing happened, so nothing is recorded.
		if !nuevo {
			return nil
		}

		return s.conversation.AddHistory(tx, repositories.Anotar(
			destination,
			&actor.ID,
			"observer_added",
			"",
			"",
			account.FullName(),
		))
	})
	if err != nil {
		return Detail{}, err
	}

	// The read ticket view is returned —with the observer list already in place— so that the controller
	// builds the response without reading anything again.
	return s.ByNumber(number, actor)
}

// RemoveObserver removes a person from a ticket's observers.
//
// **Any technician or developer** can do it, not only whoever tagged them, and it leaves its entry
// in the history (“who removed whom”, with the removed person's name in `detail`), like `Assign` with
// “assigned” (docs/modules/tickets.md, decision 63). The `{id}` is the **account's**, not the
// row's: whoever is removed from the ticket is a person.
//
// Whoever is removed **remains named in the comment**: no one's text is rewritten. The mention
// is read as what it is —a call that was made— and the observer list says who follows it now.
func (s *Service) RemoveObserver(number string, accountID int64, actor auth.Identity) error {
	if actor.Role != auth.RoleSupport && actor.Role != auth.RoleDevelopment {
		return ErrForbidden
	}

	main, isInternal, _, err := s.byNumber(number)
	if err != nil {
		return err
	}

	destination, err := s.destinationByTicket(main.ID, isInternal)
	if err != nil {
		return err
	}

	// The name is read before the transaction: it is what goes in the history, and an account that does not
	// exist observes nothing, so the identifier is not valid.
	account, err := s.accounts.ByID(accountID)
	if err != nil {
		return ErrObserverNotFound
	}

	err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		filas, err := s.conversation.RemoveObserver(tx, accountID, destination)
		if err != nil {
			return err
		}
		if filas == 0 {
			return repositories.ErrObserverNotFound
		}

		return s.conversation.AddHistory(tx, repositories.Anotar(
			destination,
			&actor.ID,
			"observer",
			"",
			"",
			account.FullName(),
		))
	})
	if errors.Is(err, repositories.ErrObserverNotFound) {
		return ErrObserverNotFound
	}

	return err
}

// observersOf reads a thread's observers for the notices: it is the list of people who receive
// the same staff emails as the assignee (docs/modules/tickets.md, decision 61).
func (s *Service) observersOf(destination repositories.Destination) []auth.Account {
	filas, err := s.conversation.Observers(s.tickets.DB(), destination)
	if err != nil {
		logs.LogWarning("no se han podido leer los observadores del ticket: " + err.Error())
		return nil
	}
	if len(filas) == 0 {
		return nil
	}

	ids := make([]int64, 0, len(filas))
	for _, fila := range filas {
		ids = append(ids, fila.AccountID)
	}

	byID, err := s.accounts.ByIDs(ids)
	if err != nil {
		logs.LogWarning("no se han podido leer las cuentas de los observadores: " + err.Error())
		return nil
	}

	accounts := make([]auth.Account, 0, len(filas))
	for _, fila := range filas {
		if account, there_is := byID[fila.AccountID]; there_is {
			accounts = append(accounts, account)
		}
	}

	return accounts
}

// notifyTagged sends the `ticket.mentioned` email **once per person** to whoever was just
// tagged.
//
// It carries the number, the subject, and the link —like the other notices— and **never the ticket's text nor the
// comment's** (docs/modules/tickets.md, section 5). The subject does go: the template carries it in its
// subject and its body, and it is not anyone's text.
func (s *Service) notifyTagged(number, subject string, ids []int64) {
	if len(ids) == 0 || s.mailer == nil {
		return
	}

	accounts, err := s.accounts.ByIDs(ids)
	if err != nil {
		logs.LogWarning("no se ha podido avisar del etiquetado del ticket " + number + ": " + err.Error())
		return
	}

	data := map[string]string{
		"number":  number,
		"subject": subject,
		"link":    s.enlaceOfTicket(number),
	}

	for _, id := range ids {
		account, there_is := accounts[id]
		if !there_is || !account.IsActive {
			continue
		}

		s.mailer.SendAsync(EmailTicketEtiquetado, s.languageGlobal(), []string{account.Email}, data)
	}
}
