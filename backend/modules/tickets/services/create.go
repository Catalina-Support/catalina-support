package services

import (
	"errors"
	"strings"

	"github.com/juanky-estevez/go-logs"
	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// CreateInput is what arrives to create a ticket.
type CreateInput struct {
	RequestType string
	Subject     string
	Description string
	Priority    string
	// **Every ticket is born with a category** (docs/modules/tickets.md, decision 65): it is mandatory, and
	// creation requires it before anything else. Tags are optional and arrive as they are written: the
	// service normalizes them when storing.
	CategoryID int64
	// SubcategoryID is optional: nil when the category has no subcategories. When it has them,
	// it is mandatory.
	SubcategoryID *int64
	Tags          []string
	// RequesterID and RequesterEmail are only used by Support, to create a ticket on behalf of another
	// person. The email is what they have at hand when someone calls, and it is the identifier of
	// people in this product.
	RequesterID    *int64
	RequesterEmail string
	// RequesterOrigin is the chosen origin for a new requester: local, ad or keycloak. Empty keeps
	// the installation's current access method for compatibility.
	RequesterOrigin string
	// RequesterName and RequesterLastName are used when the account does not exist and must be created
	// without a directory (docs/modules/tickets.md, section 35).
	RequesterName     string
	RequesterLastName string
}

// CreateResult is what creation returns: the ticket, the priority notice, and what happened with the
// requester's account.
type CreateResult struct {
	Ticket            Ticket
	Warning           string
	RequesterCreated  bool
	RequesterNotified bool
	RequesterOrigin   string
}

// Create creates a main ticket: assigns it a number, distributes it, and notifies.
//
// The number and the ticket are born **in the same transaction**: a ticket without a number cannot exist, and
// two tickets created at once cannot take the same one (docs/modules/tickets.md, section 2.2).
func (s *Service) Create(input CreateInput, actor auth.Identity) (CreateResult, error) {
	subject := strings.TrimSpace(input.Subject)
	if subject == "" {
		return CreateResult{}, ErrSubjectRequired
	}
	priority, err := normalizePriority(input.Priority)
	if err != nil {
		return CreateResult{}, err
	}

	// The description is **formatted text** (docs/modules/tickets.md, section 2.3): if it brings HTML that
	// is not in the allowlist, nothing is stored. The subject, on the other hand, remains plain text.
	description := strings.TrimSpace(input.Description)
	if description == "" {
		return CreateResult{}, ErrBodyRequired
	}

	description, err = SanitizeBody(description)
	if err != nil {
		return CreateResult{}, err
	}

	// **The mention is valid in any ticket body** (docs/modules/tickets.md, decision 58): the
	// description at creation is treated like a comment, because the backend cannot trust that
	// the editor only offers tagging in comments —a paste or a direct API call
	// puts the mention anywhere—. They are checked one by one, and if any is invalid, nothing is stored.
	menciones := MencionesOfBody(description)
	if err := s.validateMenciones(menciones, nil, actor); err != nil {
		return CreateResult{}, err
	}

	kind, err := s.resolveKindOfCreation(input.RequestType, actor)
	if err != nil {
		return CreateResult{}, err
	}

	var (
		category    repositories.TicketCategory
		subcategory *repositories.TicketSubcategory
	)
	var categoryID *int64
	if input.CategoryID > 0 {
		categoryID = &input.CategoryID
	}
	category, err = s.categoryForRequest(kind.Code, categoryID)
	if err != nil {
		return CreateResult{}, err
	}
	subcategory, err = s.subcategoryToTicket(category, input.SubcategoryID)
	if err != nil {
		return CreateResult{}, err
	}

	tags, err := NormalizeTags(input.Tags)
	if err != nil {
		return CreateResult{}, err
	}

	requester, createdNow, err := s.requester(
		input.RequesterID,
		input.RequesterEmail,
		input.RequesterName,
		input.RequesterLastName,
		input.RequesterOrigin,
		actor,
	)
	if err != nil {
		return CreateResult{}, err
	}

	config, err := s.config.TicketSettings()
	if err != nil {
		return CreateResult{}, err
	}

	// The shift is decided **before** opening the transaction: asking `users` with a transaction
	// open is leaving one connection waiting on another.
	asignacion := config.MainAssignment
	role := auth.RoleSupport
	internals := false
	if kind.Code == "development" {
		// Development has its own assignment setting, but it is still a main ticket: the rotation
		// reads the main ticket history, not the incident internal-ticket history.
		asignacion = config.DevelopmentAssignment
		role = auth.RoleDevelopment
		internals = false
	}
	responsable, err := s.repartir(asignacion, role, internals)
	if err != nil {
		return CreateResult{}, err
	}
	initialState := stateForAssignee(responsable)

	var (
		ticket        repositories.Ticket
		number        string
		avisarCritico bool
	)

	err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		year := s.now().Year()

		secuencia, compuesto, err := s.tickets.NextNumber(tx, kind.Code, year, kind.Prefix)
		if err != nil {
			return err
		}
		number = compuesto

		ticket, err = s.tickets.CreateTicket(tx, repositories.CreateTicketInput{
			Number:        compuesto,
			RequestType:   kind.Code,
			NumberYear:    year,
			NumberSeq:     secuencia,
			Subject:       subject,
			Description:   description,
			State:         initialState,
			Priority:      priority,
			CategoryID:    idOfCategoryPtr(category, true),
			SubcategoryID: idOfSubcategory(subcategory),
			RequesterID:   requester.ID,
			CreatedByID:   actor.ID,
			AssigneeID:    idOf(responsable),
		})
		if err != nil {
			return err
		}
		if priority == repositories.PriorityCritical {
			now := s.now()
			ticket.CriticalNotifiedAt = &now
			if err := s.tickets.UpdateTicket(tx, ticket); err != nil {
				return err
			}
			avisarCritico = true
		}

		// **Tags are stored with the ticket**, in the same transaction: a ticket with a
		// tag but without its row would be two truths.
		if err := s.categories.ReplaceTags(tx, ticket.ID, tags, idOfCategoryPtr(category, false), kind.Code, actor.ID); err != nil {
			return err
		}

		if err := s.conversation.AddHistory(tx, repositories.Anotar(
			repositories.DestinationOfMain(ticket.ID),
			&actor.ID,
			"created",
			"",
			initialState,
			"",
		)); err != nil {
			return err
		}

		// Those tagged in the description **are born as observers of the ticket**, in the same transaction
		// as the ticket: a ticket created with a mention but without its observer would be two truths.
		return s.synchronizeObservers(
			tx,
			repositories.DestinationOfMain(ticket.ID),
			ticket.Description,
			nil,
			menciones,
			actor.ID,
		)
	})
	if err != nil {
		return CreateResult{}, err
	}

	// The notice goes out **after** the ticket exists: email is a notice, not the action.
	if kind.Code == "development" {
		s.avisarCreacionDevelopment(config, number, subject, requester, responsable, ticket.ID)
	} else {
		s.avisarCreacion(config, number, subject, requester, responsable, ticket.ID)
	}
	notice := ""
	if avisarCritico {
		if err := s.notifyCriticalPriority(ticket, requester); err != nil {
			notice = "tickets.priority.notificationFailed"
		}
	}
	s.notifyTagged(number, subject, menciones)

	// Every newly created requester receives an account notice: AD and Keycloak through the
	// directory welcome, local through the invitation/link sent by the accounts module. The flags
	// describe the account; delivery itself is best effort.
	notificada := createdNow && requester.Email != ""

	// And the AI engine starts writing **without anyone waiting**: whoever opens a ticket cannot
	// stay staring at a container (docs/modules/ai.md, decision 2). The two fields are born here.
	s.requestToEngine(number, KindSummary, KindLastAction)

	return CreateResult{
		Ticket: Ticket{
			ID:          ticket.ID,
			Number:      ticket.Number,
			RequestType: kind.Code,
			Subject:     ticket.Subject,
			Description: ticket.Description,
			State:       ticket.State,
			Priority:    ticket.Priority,
			Category:    toCategory(category),
			Subcategory: toSubcategoryOf(subcategory),
			Tags:        tags,
			Requester:   &requester,
			CreatedBy:   accountOf(actor),
			Assignee:    responsable,
			CreatedAt:   ticket.CreatedAt,
			UpdatedAt:   ticket.UpdatedAt,
		},
		Warning:           notice,
		RequesterCreated:  createdNow,
		RequesterNotified: notificada,
		RequesterOrigin: func() string {
			if createdNow {
				return requester.Origin
			}
			return ""
		}(),
	}, nil
}

// SearchRequesters is the people search for creating a ticket on behalf of someone else.
// User, Support, Development and the Administrator can open a ticket; only the operational roles
// and the Administrator can choose another requester here.
func (s *Service) SearchRequesters(query, origin string, actor auth.Identity) ([]auth.RequesterCandidate, error) {
	if !actor.Can(auth.RoleSupport, auth.RoleDevelopment, auth.RoleAdministrator) {
		return nil, ErrForbidden
	}
	origin = strings.TrimSpace(origin)
	if origin == "" {
		origin = auth.OriginLocal
	}
	if !auth.OriginIsValid(origin) {
		return nil, ErrRequesterUnknown
	}
	people, err := s.accounts.SearchRequesters(strings.TrimSpace(query), origin, 10)
	if err != nil {
		return nil, translateErrorOfRequester(err)
	}
	return people, nil
}

// requester decides whose ticket it is: whoever creates it, or whoever Support or Development says.
//
// **Creating on behalf of someone else belongs to Support, Development and the Administrator**:
// a user without access can still have a ticket opened for them.
func (s *Service) requester(pedido *int64, email, name, last_names, origin string, actor auth.Identity) (auth.Account, bool, error) {
	// With nothing, or with oneself: the ticket belongs to whoever creates it.
	withoutPedido := (pedido == nil || *pedido == actor.ID) && strings.TrimSpace(email) == ""

	if withoutPedido {
		account, err := s.accounts.ByID(actor.ID)
		if err != nil {
			return auth.Account{}, false, ErrRequesterUnknown
		}

		return account, false, nil
	}

	// Creating on behalf of someone else belongs to Support, Development and the Administrator.
	if !actor.Can(auth.RoleSupport, auth.RoleDevelopment, auth.RoleAdministrator) {
		return auth.Account{}, false, ErrRequesterNotYours
	}

	if pedido != nil {
		account, err := s.accounts.ByID(*pedido)
		if err != nil || !account.IsActive {
			return auth.Account{}, false, ErrRequesterUnknown
		}

		return account, false, nil
	}

	account, created, err := s.accounts.EnsureRequester(strings.TrimSpace(email), name, last_names, strings.TrimSpace(origin), actor)
	if err != nil {
		return auth.Account{}, false, translateErrorOfRequester(err)
	}
	if !account.IsActive {
		return auth.Account{}, false, ErrRequesterInactive
	}

	return account, created, nil
}

// translateErrorOfRequester converts what `users` returns into the key that travels to the frontend.
func translateErrorOfRequester(err error) error {
	switch {
	case errors.Is(err, auth.ErrRequesterEmailInvalid):
		return ErrRequesterEmailInvalid
	case errors.Is(err, auth.ErrRequesterNameRequired):
		return ErrRequesterNameRequired
	case errors.Is(err, auth.ErrRequesterInactive):
		return ErrRequesterInactive
	case errors.Is(err, auth.ErrRequesterNotInDirectory):
		return ErrRequesterNotInDirectory
	case errors.Is(err, auth.ErrRequesterAccountExists):
		return ErrRequesterAccountExists
	case errors.Is(err, auth.ErrRequesterDirectoryDown):
		return ErrRequesterDirectoryDown
	case errors.Is(err, auth.ErrRequesterNotInKeycloak):
		return ErrRequesterNotInKeycloak
	case errors.Is(err, auth.ErrRequesterKeycloakDown):
		return ErrRequesterKeycloakDown
	case errors.Is(err, auth.ErrAccountNotFound):
		return ErrRequesterUnknown
	default:
		return err
	}
}

// Assignees are the people who can be responsible for each ticket type.
//
// It lives here, and not in `users`, because **the frontend screen can only talk to its own API**
// (docs/architecture.md, section 4): the module already asks `users` for active technicians for the
// shift, and this is the same question.
func (s *Service) Assignees(actor auth.Identity) (map[string][]auth.Account, error) {
	if actor.Role == auth.RoleUser {
		return nil, ErrForbidden
	}

	support, err := s.accounts.ActiveByRole(auth.RoleSupport)
	if err != nil {
		return nil, err
	}

	development, err := s.accounts.ActiveByRole(auth.RoleDevelopment)
	if err != nil {
		return nil, err
	}

	return map[string][]auth.Account{
		"principal": support,
		"interno":   development,
	}, nil
}

// repartir chooses who is next, or nothing if distribution is off or there is no one to distribute to.
//
// The shift is **whoever has gone the longest without receiving one of that type**, and whoever has received none
// goes first: thus there is no shift pointer to store or to desynchronize
// (docs/modules/tickets.md, section 3.3).
func (s *Service) repartir(asignacion, role string, internals bool) (*auth.Account, error) {
	if asignacion != AssignmentRoundRobin {
		return nil, nil
	}

	candidates, err := s.accounts.ActiveByRole(role)
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		// There is no one: the ticket is left without an assignee and in the inbox, so someone can take it.
		logs.LogWarning("no hay ninguna cuenta activa a la que repartir el ticket: se queda sin responsable")
		return nil, nil
	}

	lasts, err := s.tickets.LastAsignacion(internals)
	if err != nil {
		return nil, err
	}

	// The first in the list is the one ahead while no one proves otherwise, and the
	// list comes ordered by last name and name: two technicians who have never received one do not
	// depend on the chance of how the database returns them.
	mejor := candidates[0]
	mejorDate, haRecibido := lasts[mejor.ID]

	for _, candidato := range candidates[1:] {
		date, haRecibidoThis := lasts[candidato.ID]

		switch {
		case !haRecibidoThis && haRecibido:
			// Whoever has never received one goes ahead of whoever has.
			mejor, mejorDate, haRecibido = candidato, date, false
		case haRecibidoThis == haRecibido && haRecibido && date.Before(mejorDate):
			// And among those who have received one, the one who has gone the longest.
			mejor, mejorDate = candidato, date
		}
	}

	elegido := mejor
	return &elegido, nil
}

// accountOf builds the account of whoever is doing something, for the history and the ticket view.
func accountOf(actor auth.Identity) *auth.Account {
	account := auth.Account{
		ID:       actor.ID,
		Name:     actor.Name,
		LastName: actor.LastName,
		Email:    actor.Email,
		Role:     actor.Role,
		Origin:   actor.Origin,
		IsActive: actor.IsActive,
	}

	return &account
}

// idOf returns an account's identifier, or nothing: it is the database's `assignee_id`.
func idOf(account *auth.Account) *int64 {
	if account == nil {
		return nil
	}

	return &account.ID
}

// stateForAssignee chooses the starting state: a ticket with a responsible person is assigned but
// not started; without one it starts as new.
func stateForAssignee(assignee *auth.Account) string {
	if assignee == nil {
		return repositories.StateNew
	}
	return repositories.StateAssigned
}

// categoryForRequest resolves the category chosen by the requester. Development only accepts a
// category with the development mark; a main Incident accepts any active category.
func (s *Service) categoryForRequest(kind string, categoryID *int64) (repositories.TicketCategory, error) {
	if categoryID == nil {
		return repositories.TicketCategory{}, ErrCategoryRequired
	}

	category, err := s.categoryToTicket(*categoryID)
	if err != nil {
		return repositories.TicketCategory{}, err
	}

	if kind == "development" && !category.DevelopmentOnly {
		return repositories.TicketCategory{}, ErrCategoryDevelopment
	}

	return category, nil
}
