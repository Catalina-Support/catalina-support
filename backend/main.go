// Catalina-Support: backend for a two-tier help desk.
//
// Startup does, in this order: load configuration, check that the log can be written,
// connect to the database, verify the schema, mount the routes and listen.
// Without a schema only operational health remains available until it is migrated and restarted.
//
// Module routes are registered under the /api/<module>/... prefix and nginx passes them
// through unchanged (it does not rewrite them), so the backend owns that prefix.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/juanky-estevez/go-logs"

	airepositories "catalina-support/backend/modules/ai/repositories"
	aiservices "catalina-support/backend/modules/ai/services"
	authcontrollers "catalina-support/backend/modules/auth/controllers"
	authrepositories "catalina-support/backend/modules/auth/repositories"
	authservices "catalina-support/backend/modules/auth/services"
	dashboardcontrollers "catalina-support/backend/modules/dashboard/controllers"
	dashboardservices "catalina-support/backend/modules/dashboard/services"
	kanbancontrollers "catalina-support/backend/modules/kanban/controllers"
	kanbanservices "catalina-support/backend/modules/kanban/services"
	"catalina-support/backend/modules/mail/controllers"
	"catalina-support/backend/modules/mail/repositories"
	"catalina-support/backend/modules/mail/services"
	settingscontrollers "catalina-support/backend/modules/settings/controllers"
	settingsrepositories "catalina-support/backend/modules/settings/repositories"
	settingsservices "catalina-support/backend/modules/settings/services"
	ticketcontrollers "catalina-support/backend/modules/tickets/controllers"
	ticketrepositories "catalina-support/backend/modules/tickets/repositories"
	ticketservices "catalina-support/backend/modules/tickets/services"
	usercontrollers "catalina-support/backend/modules/users/controllers"
	userrepositories "catalina-support/backend/modules/users/repositories"
	userservices "catalina-support/backend/modules/users/services"
	"catalina-support/backend/shared/auth"
	"catalina-support/backend/shared/authz"
	"catalina-support/backend/shared/config"
	"catalina-support/backend/shared/database"
	"catalina-support/backend/shared/httpx"
	"catalina-support/backend/shared/middleware"
	// **The time zone database is embedded in the binary**: so `America/Guayaquil` can be
	// loaded in any container, even one without `/usr/share/zoneinfo` (decision 15).
	_ "time/tzdata"
)

const shutdownTimeout = 15 * time.Second

// ticketSettings translates the installation settings into what `tickets` needs.
//
// The prefix and assignment live in `settings` —they belong to the installation, not to tickets— and
// `tickets` reads them for every new ticket. The adapter lives here, in the only place where the two
// modules know each other, so neither imports the other (docs/architecture.md, section 4).
type ticketSettings struct {
	settings *settingsservices.Service
}

// TicketSettings returns the prefix and the assignment as the tickets module sees them.
func (a ticketSettings) TicketSettings() (ticketservices.TicketSettings, error) {
	config, err := a.settings.Config()
	if err != nil {
		return ticketservices.TicketSettings{}, err
	}

	return ticketservices.TicketSettings{
		NumberPrefix:            config.NumberPrefix,
		MainAssignment:          config.MainAssignment,
		MainNotification:        config.MainNotification,
		InternalAssignment:      config.InternalAssignment,
		InternalNotification:    config.InternalNotification,
		DevelopmentAssignment:   config.DevelopmentAssignment,
		DevelopmentNotification: config.DevelopmentNotification,
		SLA: map[string]ticketservices.SLAConfig{
			"critical": {Hours: config.ReportOverdueCriticalHours, Notice1: config.SLANotice1CriticalHours, Notice2: config.SLANotice2CriticalHours},
			"high":     {Hours: config.ReportOverdueHighHours, Notice1: config.SLANotice1HighHours, Notice2: config.SLANotice2HighHours},
			"medium":   {Hours: config.ReportOverdueMediumHours, Notice1: config.SLANotice1MediumHours, Notice2: config.SLANotice2MediumHours},
			"low":      {Hours: config.ReportOverdueLowHours, Notice1: config.SLANotice1LowHours, Notice2: config.SLANotice2LowHours},
		},
	}, nil
}

// proberOfEmail translates the outgoing-mail test requested by the settings module into what
// the mail module offers. It lives here, in the only place where the two modules know each other,
// so **neither imports the other** (docs/architecture.md, section 4).
type proberOfEmail struct {
	mail *services.Service
}

// ProbarEmail delivers the technical message with the data that has not been saved yet.
func (p proberOfEmail) ProbarEmail(email settingsservices.EmailSaliente, recipient, language, installation string) error {
	return p.mail.ProbarEnvio(services.EmailSaliente{
		Host:             email.Host,
		Port:             email.Port,
		SecurityMode:     email.SecurityMode,
		InsecureAccepted: email.InsecureAccepted,
		User:             email.User,
		Password:         email.Password,
		FromName:         email.FromName,
		FromEmail:        email.FromEmail,
	}, recipient, language, installation)
}

// aiSummarizer translates what `tickets` requests into what the `ai` module offers.
//
// It lives here, in the only place where the two modules know each other, so **neither imports
// the other** —the same shape as `ticketSettings`— (docs/architecture.md, section 4 and
// docs/modules/ai.md, section 5).
type aiSummarizer struct {
	ai *aiservices.Service
}

func (r aiSummarizer) Configured() bool { return r.ai.Configurado() }

func (r aiSummarizer) ImproveDraft(draft, previousSuggestion, recipient, ticketType, language string) (ticketservices.WritingSuggestion, error) {
	result, err := r.ai.ImproveWriting(draft, previousSuggestion, recipient, ticketType, language)
	if errors.Is(err, aiservices.ErrWithoutEngine) {
		return ticketservices.WritingSuggestion{}, ticketservices.ErrWritingUnavailable
	}
	if errors.Is(err, aiservices.ErrResponseInvalid) {
		return ticketservices.WritingSuggestion{}, ticketservices.ErrWritingInvalid
	}
	return ticketservices.WritingSuggestion{Text: result.Text}, err
}

// Request enqueues a summary. **It does not wait for the engine**: whoever creates a ticket cannot be
// left waiting for a container (docs/modules/ai.md, decision 2).
func (r aiSummarizer) Request(input ticketservices.SummaryInput) {
	r.ai.Request(aiservices.Input{
		Number: input.Number,
		Kind:   aiservices.Kind(input.Kind),
		Text:   input.Text,
	})
}

// Of returns both fields for those tickets, in bulk.
func (r aiSummarizer) Of(numbers []string) (map[string]ticketservices.Summaries, error) {
	summaries, err := r.ai.Of(numbers)
	if err != nil {
		return nil, err
	}

	convertidos := make(map[string]ticketservices.Summaries, len(summaries))
	for number, two := range summaries {
		convertidos[number] = ticketservices.Summaries{
			Summary:    summaryOfEngine(two.Summary),
			LastAction: summaryOfEngine(two.LastAction),
		}
	}

	return convertidos, nil
}

// ticketTexts gives the `ai` module the text of a ticket, which `tickets` builds.
//
// It is the return path of the adapter: `ai` declares that it needs a text and here it is provided,
// without the two modules knowing each other (docs/architecture.md, section 4).
type ticketTexts struct {
	tickets *ticketservices.Service
}

// TextToEngine builds the text of that ticket again.
func (t ticketTexts) TextToEngine(number string) (string, error) {
	return t.tickets.TextToEngine(number)
}

func (t ticketTexts) NumbersToRegenerateInsights() ([]string, error) {
	return t.tickets.NumbersToRegenerateInsights()
}

// summaryOfEngine translates a summary from the `ai` module into the one `tickets` expects.
func summaryOfEngine(summary aiservices.Summary) ticketservices.Summary {
	return ticketservices.Summary{
		State:    string(summary.State),
		Text:     summary.Text,
		Language: summary.Language,
		ErrorKey: summary.ErrorKey,
	}
}

// kanbanTickets is the adapter between the Kanban board and the tickets module. It is the only
// place where the two know each other; the Kanban service declares an interface and this type
// implements it without the module importing tickets.
type kanbanTickets struct {
	tickets *ticketservices.Service
}

func (k kanbanTickets) List(filters kanbanservices.ListFilters, actor auth.Identity) (kanbanservices.Page, error) {
	query := ticketrepositories.Filters{
		Type:          ticketservices.TypeMain,
		State:         filters.State,
		RequestType:   filters.RequestType,
		AssigneeID:    filters.AssigneeID,
		Query:         filters.Search,
		Order:         "board",
		SkipSummaries: true,
		Page:          1,
		PerPage:       filters.Limit,
	}
	if filters.Internal {
		query.Type = ticketservices.TypeInternal
	}
	if filters.Priority != "" {
		query.Priorities = []string{filters.Priority}
	}

	page, err := k.tickets.List(query, actor)
	if err != nil {
		return kanbanservices.Page{}, kanbanError(err)
	}

	cards, err := k.cards(page.Tickets, actor)
	if err != nil {
		return kanbanservices.Page{}, err
	}
	return kanbanservices.Page{Cards: cards, Total: page.Total}, nil
}

func (k kanbanTickets) Closed(filters kanbanservices.ListFilters, actor auth.Identity) (kanbanservices.Page, error) {
	query := ticketrepositories.Filters{
		AssigneeID:    filters.AssigneeID,
		Query:         filters.Search,
		Order:         "board",
		SkipSummaries: true,
		Page:          1,
		PerPage:       filters.Limit,
	}
	switch filters.Scope {
	case "development":
		query.Type = ticketservices.TypeMain
	case "internal":
		query.Type = ticketservices.TypeInternal
	}
	if filters.Priority != "" {
		query.Priorities = []string{filters.Priority}
	}

	page, err := k.tickets.KanbanClosed(query, actor)
	if err != nil {
		return kanbanservices.Page{}, kanbanError(err)
	}

	cards, err := k.cards(page.Tickets, actor)
	if err != nil {
		return kanbanservices.Page{}, err
	}
	return kanbanservices.Page{Cards: cards, Total: page.Total}, nil
}

func (k kanbanTickets) Assignees(actor auth.Identity) ([]kanbanservices.Person, error) {
	all, err := k.tickets.Assignees(actor)
	if err != nil {
		return nil, kanbanError(err)
	}

	accounts := all["interno"]
	people := make([]kanbanservices.Person, 0, len(accounts))
	for _, account := range accounts {
		people = append(people, kanbanservices.Person{ID: account.ID, Name: account.Name, LastName: account.LastName})
	}
	return people, nil
}

func (k kanbanTickets) Move(number string, input kanbanservices.MoveInput, actor auth.Identity) (kanbanservices.Card, error) {
	if _, err := k.boardTicket(number, actor); err != nil {
		return kanbanservices.Card{}, err
	}
	ticket, err := k.tickets.MoveWithResolution(number, input.To, input.Comment, input.Resolution, actor)
	if err != nil {
		return kanbanservices.Card{}, kanbanError(err)
	}
	return k.card(ticket, actor)
}

func (k kanbanTickets) Reopen(number string, actor auth.Identity) (kanbanservices.Card, error) {
	if _, err := k.boardTicket(number, actor); err != nil {
		return kanbanservices.Card{}, err
	}
	ticket, err := k.tickets.Reopen(number, actor)
	if err != nil {
		return kanbanservices.Card{}, kanbanError(err)
	}
	return k.card(ticket, actor)
}

func (k kanbanTickets) Assign(number string, assigneeID int64, actor auth.Identity) (kanbanservices.Card, error) {
	if _, err := k.boardTicket(number, actor); err != nil {
		return kanbanservices.Card{}, err
	}
	ticket, err := k.tickets.Assign(number, assigneeID, actor)
	if err != nil {
		return kanbanservices.Card{}, kanbanError(err)
	}
	return k.card(ticket, actor)
}

func (k kanbanTickets) Actions(number string, actor auth.Identity) (kanbanservices.QuickActions, error) {
	detail, err := k.tickets.ByNumber(number, actor)
	if err != nil {
		return kanbanservices.QuickActions{}, kanbanError(err)
	}
	if !isBoardTicket(detail.Ticket) {
		return kanbanservices.QuickActions{}, kanbanservices.ErrForbidden
	}
	card, err := k.card(detail.Ticket, actor)
	if err != nil {
		return kanbanservices.QuickActions{}, err
	}

	accounts, err := k.tickets.Assignees(actor)
	if err != nil {
		return kanbanservices.QuickActions{}, kanbanError(err)
	}
	assignees := make([]kanbanservices.Person, 0, len(accounts["interno"]))
	for _, account := range accounts["interno"] {
		assignees = append(assignees, kanbanservices.Person{ID: account.ID, Name: account.Name, LastName: account.LastName})
	}
	people := make([]kanbanservices.Watcher, 0, len(accounts["principal"])+len(accounts["interno"]))
	for _, group := range []string{"principal", "interno"} {
		for _, account := range accounts[group] {
			people = append(people, kanbanWatcher(account))
		}
	}
	observers := make([]kanbanservices.Watcher, 0, len(detail.Observers))
	for _, observer := range detail.Observers {
		if observer.Account != nil {
			observers = append(observers, kanbanWatcher(*observer.Account))
		}
	}
	tags := []kanbanservices.Tag{}
	if detail.Ticket.Category != nil {
		catalog, err := k.tickets.CategoryTags(detail.Ticket.Category.ID)
		if err != nil {
			return kanbanservices.QuickActions{}, kanbanError(err)
		}
		for _, tag := range catalog {
			tags = append(tags, kanbanservices.Tag{Tag: tag.Tag, Tickets: tag.Tickets})
		}
	}

	closed := detail.Ticket.State == ticketrepositories.StateClosed
	capabilities := kanbanservices.QuickCapabilities{
		Assign:    detail.Capabilities.CanAssign && !closed,
		Priority:  detail.Capabilities.CanChangePriority && !closed,
		Tags:      detail.Capabilities.CanManageTags && !closed,
		Observers: !closed && (actor.Role == auth.RoleSupport || actor.Role == auth.RoleDevelopment),
	}
	return kanbanservices.QuickActions{
		Card:         card,
		Capabilities: capabilities,
		Assignees:    assignees,
		Observers:    observers,
		People:       people,
		Tags:         tags,
	}, nil
}

func (k kanbanTickets) Priority(number, priority string, actor auth.Identity) (kanbanservices.Card, string, error) {
	if _, err := k.boardTicket(number, actor); err != nil {
		return kanbanservices.Card{}, "", err
	}
	ticket, warning, err := k.tickets.ChangePriority(number, priority, actor)
	if err != nil {
		return kanbanservices.Card{}, "", kanbanError(err)
	}
	card, err := k.card(ticket, actor)
	return card, warning, err
}

func (k kanbanTickets) Tags(number string, tags []string, actor auth.Identity) (kanbanservices.Card, error) {
	if _, err := k.boardTicket(number, actor); err != nil {
		return kanbanservices.Card{}, err
	}
	ticket, err := k.tickets.UpdateTags(number, tags, actor)
	if err != nil {
		return kanbanservices.Card{}, kanbanError(err)
	}
	return k.card(ticket, actor)
}

func (k kanbanTickets) AddObserver(number string, accountID int64, actor auth.Identity) error {
	if _, err := k.boardTicket(number, actor); err != nil {
		return err
	}
	_, err := k.tickets.AddObserver(number, accountID, actor)
	return kanbanError(err)
}

func (k kanbanTickets) RemoveObserver(number string, accountID int64, actor auth.Identity) error {
	if _, err := k.boardTicket(number, actor); err != nil {
		return err
	}
	return kanbanError(k.tickets.RemoveObserver(number, accountID, actor))
}

func kanbanWatcher(account auth.Account) kanbanservices.Watcher {
	return kanbanservices.Watcher{
		ID:       account.ID,
		Name:     account.Name,
		LastName: account.LastName,
		Email:    account.Email,
		Role:     account.Role,
	}
}

func isBoardTicket(ticket ticketservices.Ticket) bool {
	if ticket.Internal {
		return ticket.RequestType == "incident"
	}
	return ticket.RequestType == "development"
}

// boardTicket rejects a number that is not part of the board: a Development main ticket or an
// internal Incident ticket. Without this, a Support+Admin could use /api/kanban to operate an
// Incident main ticket that the board does not show.
func (k kanbanTickets) boardTicket(number string, actor auth.Identity) (ticketservices.Ticket, error) {
	detail, err := k.tickets.ByNumber(number, actor)
	if err != nil {
		return ticketservices.Ticket{}, kanbanError(err)
	}
	ticket := detail.Ticket
	if !isBoardTicket(ticket) {
		return ticketservices.Ticket{}, kanbanservices.ErrForbidden
	}
	return ticket, nil
}

func (k kanbanTickets) cards(tickets []ticketservices.Ticket, actor auth.Identity) ([]kanbanservices.Card, error) {
	numbers := make([]string, 0, len(tickets))
	for _, ticket := range tickets {
		numbers = append(numbers, ticket.Number)
	}
	progress, err := k.tickets.StoryProgress(numbers)
	if err != nil {
		return nil, err
	}

	cards := make([]kanbanservices.Card, 0, len(tickets))
	for _, ticket := range tickets {
		var story *ticketservices.StoryProgress
		if value, exists := progress[ticket.Number]; exists {
			copy := value
			story = &copy
		}
		cards = append(cards, kanbanCard(ticket, actor, story))
	}

	return cards, nil
}

func (k kanbanTickets) card(ticket ticketservices.Ticket, actor auth.Identity) (kanbanservices.Card, error) {
	progress, err := k.tickets.StoryProgress([]string{ticket.Number})
	if err != nil {
		return kanbanservices.Card{}, err
	}
	var story *ticketservices.StoryProgress
	if value, exists := progress[ticket.Number]; exists {
		copy := value
		story = &copy
	}

	return kanbanCard(ticket, actor, story), nil
}

func kanbanCard(ticket ticketservices.Ticket, actor auth.Identity, story *ticketservices.StoryProgress) kanbanservices.Card {
	card := kanbanservices.Card{
		Number:      ticket.Number,
		Internal:    ticket.Internal,
		RequestType: ticket.RequestType,
		Subject:     ticket.Subject,
		State:       ticket.State,
		Priority:    ticket.Priority,
		Tags:        append([]string{}, ticket.Tags...),
		Parent:      ticket.Parent,
		UpdatedAt:   ticket.UpdatedAt,
	}
	if ticket.Assignee != nil {
		card.Assignee = &kanbanservices.Person{ID: ticket.Assignee.ID, Name: ticket.Assignee.Name, LastName: ticket.Assignee.LastName}
	}
	if story != nil && story.Total > 0 {
		card.StoryProgress = &kanbanservices.StoryProgress{Done: story.Done, Total: story.Total}
	}
	if ticket.SLA != nil {
		card.SLA = &kanbanservices.SLA{
			TotalSeconds:     ticket.SLA.TotalSeconds,
			RemainingSeconds: ticket.SLA.RemainingSeconds,
			Notice1Seconds:   ticket.SLA.Notice1Seconds,
			Notice2Seconds:   ticket.SLA.Notice2Seconds,
			Notice1Sent:      ticket.SLA.Notice1Sent,
			Notice2Sent:      ticket.SLA.Notice2Sent,
			Paused:           ticket.SLA.Paused,
			Finalized:        ticket.SLA.Finalized,
			PausedReason:     ticket.SLA.PausedReason,
		}
	}
	for _, move := range ticketservices.BoardMoves(ticket, actor) {
		card.Moves = append(card.Moves, kanbanservices.Move{
			To:              move.State,
			RequiresComment: move.RequiresComment,
			Resolutions:     append([]string{}, move.Resolutions...),
			Reopen:          move.Reopen,
		})
	}
	return card
}

func kanbanError(err error) error {
	switch {
	case errors.Is(err, ticketservices.ErrTicketNotFound), errors.Is(err, ticketrepositories.ErrTicketNotFound):
		return kanbanservices.ErrNotFound
	case errors.Is(err, ticketservices.ErrForbidden):
		return kanbanservices.ErrForbidden
	case errors.Is(err, ticketservices.ErrTransitionNotAllowed):
		return kanbanservices.ErrTransition
	case errors.Is(err, ticketservices.ErrStateUnknown):
		return kanbanservices.ErrState
	case errors.Is(err, ticketservices.ErrClosed):
		return kanbanservices.ErrClosed
	case errors.Is(err, ticketservices.ErrCierreWithoutComment):
		return kanbanservices.ErrClosingComment
	case errors.Is(err, ticketservices.ErrCommentRequired):
		return kanbanservices.ErrComment
	case errors.Is(err, ticketservices.ErrDevolucionWithoutComment):
		return kanbanservices.ErrReturnComment
	case errors.Is(err, ticketservices.ErrResolutionUnknown):
		return kanbanservices.ErrResolution
	case errors.Is(err, ticketservices.ErrAssigneeUnknown):
		return kanbanservices.ErrAssignee
	case errors.Is(err, ticketservices.ErrPriorityUnknown):
		return kanbanservices.ErrPriority
	case errors.Is(err, ticketservices.ErrTagRequired):
		return kanbanservices.ErrTagRequired
	case errors.Is(err, ticketservices.ErrTagTooLong):
		return kanbanservices.ErrTagTooLong
	case errors.Is(err, ticketservices.ErrTagDesconocida):
		return kanbanservices.ErrTagUnknown
	case errors.Is(err, ticketservices.ErrTagForbidden):
		return kanbanservices.ErrTagForbidden
	case errors.Is(err, ticketservices.ErrTagCategory):
		return kanbanservices.ErrTagCategory
	case errors.Is(err, ticketservices.ErrMentionNotAllowed):
		return kanbanservices.ErrMentionNotAllowed
	case errors.Is(err, ticketservices.ErrObserverNotFound), errors.Is(err, ticketrepositories.ErrObserverNotFound):
		return kanbanservices.ErrObserverNotFound
	default:
		return kanbanservices.ErrUnavailable
	}
}

func main() {
	if err := run(); err != nil {
		logs.LogError(err.Error())
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// go-logs creates the folder on its own and, if it cannot write, does NOT fail: it warns in
	// red and keeps writing only to the terminal. A wrong LOGS_FOLDER would lose the
	// log without stopping anything, so it is checked for real here.
	if err := os.MkdirAll(cfg.LogsFolder, 0o755); err != nil {
		return fmt.Errorf("no se puede escribir en LOGS_FOLDER (%s): %w", cfg.LogsFolder, err)
	}
	if probe, err := os.CreateTemp(cfg.LogsFolder, ".probe-*"); err != nil {
		return fmt.Errorf("no se puede escribir en LOGS_FOLDER (%s): %w", cfg.LogsFolder, err)
	} else {
		probe.Close()
		os.Remove(probe.Name())
	}

	logs.LogInfo("arrancando el backend en el entorno " + cfg.Environment)

	db, err := database.Connect(cfg)
	if err != nil {
		return fmt.Errorf("no se pudo conectar a la base de datos: %w", err)
	}
	logs.LogSuccess("conexión a la base de datos establecida")

	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("no se pudo obtener la conexión a la base de datos: %w", err)
	}
	schemaReady, err := database.SchemaReady(context.Background(), db)
	if err != nil {
		return fmt.Errorf("no se pudo comprobar el esquema de la base de datos: %w", err)
	}
	if !schemaReady {
		logs.LogWarning("la migración de la base de datos está pendiente")
		handler := pendingSchemaHandler(sqlDB, func(ctx context.Context) (bool, error) {
			return database.SchemaReady(ctx, db)
		})
		return serve(cfg, middleware.Chain(handler, middleware.Recover), func() error {
			return sqlDB.Close()
		})
	}

	// The session token: without a secret nothing is signed, and in production startup does not continue.
	tokens, err := auth.NewTokenManager(cfg.TokenSecret)
	if err != nil {
		return fmt.Errorf("no se puede firmar la sesión: %w", err)
	}

	// The services, before the routes: the middlewares that protect each route need to know how to read
	// who is calling, and that lives in the accounts module.
	//
	// The `users` and `auth` modules need each other —`users` asks `auth` for the sign-up
	// link, and `auth` asks `users` for the account—, so the cycle is broken **here**, in a single
	// place and in plain sight: the accounts one is built and the passwords one is wired to it afterwards. It
	// is broken with an interface declared by the consumer, so neither module
	// imports the other (docs/architecture.md, section 4).
	mailService := services.NewService(repositories.NewTemplateRepository(db), services.NewSender(), cfg.PublicAppURL)

	settingsService := settingsservices.NewService(settingsrepositories.NewSettingsRepository(db), cfg.FilesPath)
	settingsService.SetPublicEnvironment(settingsservices.PublicEnvironment{
		Shared: cfg.SharedEnvironment, Notice: cfg.SharedEnvironmentNotice, Reset: cfg.SharedEnvironmentReset,
		Development: cfg.Environment != "prod",
	})
	settingsService.SetAICredentialKey(cfg.AICredentialKey)
	settingsService.SetAIManager("http://ai:8081", cfg.AIManagerToken)
	settingsService.SetEmailInicial(settingsservices.MailInput{
		Host:             cfg.SetupMailHost,
		Port:             cfg.SetupMailPort,
		SecurityMode:     cfg.SetupMailSecurityMode,
		InsecureAccepted: cfg.SetupMailInsecureAccepted,
		User:             cfg.SetupMailUser,
		FromName:         cfg.SetupMailFromName,
		FromEmail:        cfg.SetupMailFromEmail,
	})

	usersService := userservices.NewService(userrepositories.NewUserRepository(db))
	authService := authservices.NewService(
		usersService,
		authrepositories.NewPasswordTokenRepository(db),
		mailService,
		tokens,
		authservices.Config{
			AdminPassword:        cfg.AdminPassword,
			PublicAppURL:         cfg.PublicAppURL,
			TokenSecret:          cfg.TokenSecret,
			ProtectedEmailSuffix: cfg.ProtectedEmailSuffix,
		},
	)
	usersService.SetPasswordLinks(authService)
	usersService.SetWelcome(authService)
	// **The links, the Keycloak callback and the time zone come from the settings** (decisions 14
	// and 15), with the environment variable as fallback: changing them in Settings takes effect without restarting anything.
	mailService.SetInstallation(installationsOfTheSettings{settings: settingsService})
	settingsService.SetMailLanguageFinalizer(mailService.RetainOnly)
	authService.SetEnlaces(installationsOfTheSettings{settings: settingsService})
	authService.SetLanguageGlobal(installationsOfTheSettings{settings: settingsService})

	// **How this installation is entered comes from the database, not the environment**: the method, the directory and
	// the realm are saved from Settings and read on every attempt, so changing them takes effect without
	// restarting anything (docs/modules/settings.md, section 5.8). Both interfaces are declared by their
	// consumers and wired here, which is the only place where the modules know each other.
	authService.SetAccess(settingsService)

	// The two connection tests in Settings are answered by `auth`, which is the one that knows how to talk to a
	// directory and a realm: testing a connection means speaking the protocol, and that is not duplicated.
	settingsService.SetProber(authService)

	// And the outgoing-mail test is answered by `mail`, with the same transaction it uses to send
	// the technical message to the ephemeral recipient written on the screen.
	// (docs/first-start.md, section 3).
	settingsService.SetProberOfEmail(proberOfEmail{mail: mailService})

	// Reactivating an AD account asks the directory whether that person is still there, and the question is
	// answered by `auth` **with the saved settings**: the same search and the same service
	// account used to sign in (docs/modules/users.md, section 5, point 4).
	usersService.SetDirectory(authService)
	usersService.SetKeycloak(authService)
	// Creating a requester from a ticket needs to know how the installation is entered:
	// local accounts, AD or Keycloak (docs/modules/users.md, section 18).
	usersService.SetAccess(settingsService)

	// The installation language is the one given to an account when nobody chooses one for it.

	// Tickets: the shift and the names come from `users`, the settings from `settings` and the notices
	// from `mail`. All three are wired here, which is the only place where the modules know each other
	// (docs/architecture.md, section 4).
	ticketsService := ticketservices.NewService(
		ticketrepositories.NewTicketRepository(db),
		ticketrepositories.NewConversationRepository(db),
		ticketrepositories.NewCategoryRepository(db),
		cfg.FilesPath,
	)
	ticketsService.SetStories(ticketrepositories.NewStoryRepository(db))
	ticketsService.SetAccounts(usersService)
	ticketsService.SetMailer(mailService)
	ticketsService.SetConfiguration(ticketSettings{settings: settingsService})
	ticketsService.SetGlobalLanguage(installationsOfTheSettings{settings: settingsService})
	ticketsService.SetTimeZone(installationsOfTheSettings{settings: settingsService})
	ticketsService.SetStoryLogo(installationsOfTheSettings{settings: settingsService})
	if cfg.AntivirusAddress != "" {
		ticketsService.SetAttachmentScanner(ticketservices.ClamAVScanner{Address: cfg.AntivirusAddress})
	}
	dashboardService := dashboardservices.NewService(ticketrepositories.NewReportRepository(db))
	dashboardController := dashboardcontrollers.NewDashboardController(dashboardService, settingsService.TimeZone, settingsService.Language)

	// Kanban reads and moves through the tickets service; it has no tables of its own.
	kanbanService := kanbanservices.NewService(kanbanTickets{tickets: ticketsService})
	kanbanController := kanbancontrollers.NewKanbanController(kanbanService)

	// The AI engine writes the reason and the last action of each ticket. The installation requires a
	// tested configuration; a later outage does not prevent viewing or working with tickets.
	aiService := aiservices.NewService(
		airepositories.NewAIRepository(db),
		aiservices.Settings{
			URL:      cfg.AIURL,
			Modelo:   cfg.AIModel,
			Context:  4096,
			Palabras: cfg.AIPalabras,
			Timeout:  cfg.AITimeout,
		},
	)
	ticketsService.SetInsights(aiSummarizer{ai: aiService})
	ticketsService.SetWritingAssistant(aiSummarizer{ai: aiService})

	// **The engine comes from the settings, not the environment**: its address and model are saved
	// from Settings and read on every request, so changing them takes effect without restarting anything. The
	// environment value remains as a fallback for an installation that already had it that way
	// (docs/modules/ai.md).
	aiService.SetSettings(installationsOfTheSettings{settings: settingsService})

	// The engine also needs to be able to **rebuild the text** of a ticket: that is what the
	// startup catch-up does, when the queue has been lost and there are half-written summaries
	// (docs/modules/ai.md, decision 10).
	aiService.SetFuente(ticketTexts{tickets: ticketsService})

	// On startup, whatever was left half done is requested again: the queue lives in memory and was lost when
	// stopping (docs/modules/ai.md, decision 10).
	aiService.Retomar()

	// Who is calling, on every request: the loader reads the account from the database.
	whoIsCalling := loadIdentity(usersService)
	globalSettingsHeaders := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if global, err := settingsService.PublicBrand(); err == nil {
				w.Header().Set("X-Catalina-Language", global.Language)
				w.Header().Set("X-Catalina-Settings-Version", strconv.FormatInt(global.SettingsVersion, 10))
			}
			next.ServeHTTP(w, r)
		})
	}

	// The permission wrappers used today: `admin` for administrator capability, `authenticated` for
	// anyone who has signed in, and `authenticatedLimited` for the same plus a rate limit.
	admin := func(handler http.Handler) http.Handler {
		return middleware.Chain(handler,
			middleware.Auth(tokens, whoIsCalling),
			authz.RequireAdmin,
			globalSettingsHeaders,
		)
	}
	authenticated := func(handler http.Handler) http.Handler {
		return middleware.Chain(handler, middleware.Auth(tokens, whoIsCalling), globalSettingsHeaders)
	}
	rateLimiter := middleware.NewLimiter()
	authenticatedLimited := func(handler http.Handler, limit func(http.Handler) http.Handler) http.Handler {
		return middleware.Chain(handler, middleware.Auth(tokens, whoIsCalling), limit, globalSettingsHeaders)
	}
	aiConfigured := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			required, err := settingsService.AIConfigurationRequired()
			if err != nil {
				httpx.WriteError(w, http.StatusServiceUnavailable, "settings.unavailable")
				return
			}
			if required && !aiConfigurationRoute(r.URL.Path) {
				httpx.WriteError(w, http.StatusServiceUnavailable, "settings.ai.required")
				return
			}
			next.ServeHTTP(w, r)
		})
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", health(sqlDB, func(ctx context.Context) (bool, error) {
		return database.SchemaReady(ctx, db)
	}))

	// The mail template editor: the endpoints are administrator-only
	// (docs/modules/mail.md, section 7).
	mailController := controllers.NewTemplateController(mailService)
	mailController.SetTranslator(aiService)

	mux.Handle("GET /api/mail/templates", admin(http.HandlerFunc(mailController.List)))
	mux.Handle("PUT /api/mail/templates/{key}", admin(http.HandlerFunc(mailController.Update)))
	mux.Handle("POST /api/mail/templates/{key}/reset", admin(http.HandlerFunc(mailController.Reset)))
	mux.Handle("POST /api/mail/templates/{key}/test", admin(http.HandlerFunc(mailController.Test)))
	// The preview is rendered by the backend, with the same sample data as the test
	// (docs/modules/mail.md, decision 17).
	mux.Handle("POST /api/mail/templates/{key}/preview", admin(http.HandlerFunc(mailController.Preview)))

	usersController := usercontrollers.NewUserController(usersService)
	authController := authcontrollers.NewAuthController(authService)
	// The wizard requires testing and activating the engine; this wiring gives the settings module
	// the artificial generation with which it validates the chosen option.
	settingsService.SetProberOfIA(aiService)
	setupController := settingscontrollers.NewSetupController(settingsService)
	settingsController := settingscontrollers.NewSettingsController(settingsService)

	// Signing in and requesting the link are public: they are exactly the places used before
	// signing in (docs/modules/auth.md, section 8).
	// The entry methods, which the screen reads before anyone has signed in: this is public and
	// carries no data about anyone.
	mux.HandleFunc("GET /api/auth/methods", authController.Methods)
	mux.Handle("POST /api/auth/login", rateLimiter.Middleware("login", int64(cfg.LoginPerMinute), time.Minute, middleware.IPKey, nil)(http.HandlerFunc(authController.Login)))
	mux.HandleFunc("POST /api/auth/password/forgot", authController.Forgot)
	mux.HandleFunc("POST /api/auth/password/reset", authController.Reset)

	// The Keycloak path: both are deliberately public. The first because the browser requests it
	// before signing in, and the second because it is called by **Keycloak**, which does not carry our session
	// header: what protects the callback is the signed `state`, not a token
	// (docs/modules/auth.md, sections 5.3 and 8).
	mux.HandleFunc("GET /api/auth/keycloak/start", authController.KeycloakStart)
	mux.HandleFunc("GET /api/auth/keycloak/callback", authController.KeycloakCallback)

	// **The first-run view**: it carries no session —there is no door to enter through yet— and what
	// protects it is the seal: once the installation is sealed, they all answer 409
	// (docs/first-start.md, section 6).
	mux.HandleFunc("GET /api/setup", setupController.Show)
	mux.HandleFunc("POST /api/setup/installation", setupController.SaveInstallation)
	mux.HandleFunc("POST /api/setup/entry", setupController.SaveEntry)
	mux.HandleFunc("POST /api/setup/location", setupController.SaveLocation)
	mux.HandleFunc("POST /api/setup/mail", setupController.SaveMail)
	mux.HandleFunc("POST /api/setup/ai", setupController.SaveAI)
	mux.HandleFunc("GET /api/setup/ai/models", setupController.AIModels)
	mux.HandleFunc("POST /api/setup/ai/models/{id}/download", setupController.DownloadAIModel)
	mux.HandleFunc("DELETE /api/setup/ai/models/{id}/download", setupController.CancelAIModelDownload)
	mux.HandleFunc("DELETE /api/setup/ai/models/{id}/partial", setupController.DeleteAIModelPartial)
	mux.HandleFunc("POST /api/setup/ai/models/active/test", setupController.TestActiveAIModel)
	mux.HandleFunc("POST /api/setup/ai/models/{id}/activate", setupController.ActivateAIModel)
	mux.HandleFunc("POST /api/setup/ai/models/{id}/deactivate", setupController.DeactivateAIModel)
	mux.HandleFunc("DELETE /api/setup/ai/models/{id}", setupController.DeleteAIModel)
	mux.HandleFunc("POST /api/setup/brand/logo", setupController.UploadLogo)
	mux.HandleFunc("DELETE /api/setup/brand/logo", setupController.DeleteLogo)
	mux.HandleFunc("POST /api/setup/brand/site-icon", setupController.UploadSiteIcon)
	mux.HandleFunc("DELETE /api/setup/brand/site-icon", setupController.DeleteSiteIcon)
	// The wizard's two connection tests: **what is on screen** is tested, before
	// saving it, which is why they use `POST` with the data in the body and do not touch the database. The lock is
	// the same as the rest of the wizard: once the installation is sealed, they answer **409**
	// (docs/first-start.md, section 6).
	mux.HandleFunc("POST /api/setup/entry/test", setupController.TestEntry)
	mux.HandleFunc("POST /api/setup/mail/test", setupController.TestMail)
	mux.HandleFunc("POST /api/setup/finish", setupController.Finish)

	// The rest of the session requires having signed in, regardless of role.
	mux.Handle("GET /api/auth/me", authenticated(http.HandlerFunc(authController.Me)))
	mux.Handle("POST /api/auth/logout", authenticated(http.HandlerFunc(authController.Logout)))
	mux.Handle("POST /api/auth/password/change", authenticated(http.HandlerFunc(authController.Change)))

	// Account administration, including the AD lookup, requires Admin capability. The
	// operational people searches belong to tickets and do not go through these routes.
	mux.Handle("POST /api/users", admin(http.HandlerFunc(usersController.Create)))
	mux.Handle("GET /api/users/directory", admin(http.HandlerFunc(usersController.SearchDirectory)))
	mux.Handle("POST /api/users/directory", admin(http.HandlerFunc(usersController.CreateDirectory)))
	mux.Handle("POST /api/users/{id}/reset-password", admin(http.HandlerFunc(usersController.ResetPassword)))
	mux.Handle("GET /api/users", admin(http.HandlerFunc(usersController.List)))
	mux.Handle("GET /api/users/{id}", admin(http.HandlerFunc(usersController.Show)))
	mux.Handle("PATCH /api/users/{id}", admin(http.HandlerFunc(usersController.Update)))
	mux.Handle("POST /api/users/{id}/deactivate", admin(http.HandlerFunc(usersController.Deactivate)))
	mux.Handle("POST /api/users/{id}/activate", admin(http.HandlerFunc(usersController.Activate)))
	mux.Handle("POST /api/users/{id}/origin", admin(http.HandlerFunc(usersController.ChangeOrigin)))

	// The user's own profile can be changed by anyone who has signed in, and only their own.
	mux.Handle("PATCH /api/users/me", authenticated(http.HandlerFunc(usersController.UpdateProfile)))
	mux.Handle("GET /api/users/me/admin-events", authenticated(http.HandlerFunc(usersController.PendingAdminEvents)))
	mux.Handle("POST /api/users/me/admin-events/{id}/acknowledge", authenticated(http.HandlerFunc(usersController.AcknowledgeAdminEvent)))

	// Tickets. Here the route only requires having signed in: **who can do what depends on the ticket** —a
	// user sees their own and not someone else's, and sees no internal ticket—, and that is decided by the service,
	// which sees the ticket and who is asking for it (docs/users-and-permissions.md, section 3).
	ticketsController := ticketcontrollers.NewTicketController(ticketsService)

	mux.Handle("GET /api/tickets", authenticated(http.HandlerFunc(ticketsController.List)))
	mux.Handle("GET /api/tickets/count", authenticated(http.HandlerFunc(ticketsController.Count)))
	mux.Handle("GET /api/dashboard/summary", authenticated(http.HandlerFunc(dashboardController.Summary)))
	mux.Handle("GET /api/dashboard/export", rateLimiter.Middleware("export", int64(cfg.ExportsPerHour), time.Hour, middleware.IPKey, nil)(authenticated(http.HandlerFunc(dashboardController.Export))))
	mux.Handle("POST /api/tickets", authenticated(http.HandlerFunc(ticketsController.Create)))
	// The list of possible assignees: provided by `tickets` so the screen does not have to call
	// `/api/users` (docs/architecture.md, section 4).
	mux.Handle("GET /api/tickets/requesters", authenticated(http.HandlerFunc(ticketsController.SearchRequesters)))
	mux.Handle("GET /api/tickets/assignees", authenticated(http.HandlerFunc(ticketsController.Assignees)))
	mux.Handle("GET /api/tickets/types", authenticated(http.HandlerFunc(ticketsController.TicketTypes)))
	mux.Handle("PUT /api/tickets/types", admin(http.HandlerFunc(ticketsController.UpdateTicketTypes)))
	mux.Handle("GET /api/tickets/{number}", authenticated(http.HandlerFunc(ticketsController.Show)))
	mux.Handle("PATCH /api/tickets/{number}", authenticated(http.HandlerFunc(ticketsController.Update)))
	mux.Handle("PATCH /api/tickets/{number}/actions/priority", authenticated(http.HandlerFunc(ticketsController.Priority)))
	mux.Handle("POST /api/tickets/{number}/assign", authenticated(http.HandlerFunc(ticketsController.Assign)))
	mux.Handle("POST /api/tickets/{number}/state", authenticated(http.HandlerFunc(ticketsController.State)))
	mux.Handle("POST /api/tickets/{number}/escalate", authenticated(http.HandlerFunc(ticketsController.Escalate)))
	mux.Handle("POST /api/tickets/{number}/reopen", authenticated(http.HandlerFunc(ticketsController.Reopen)))
	mux.Handle("POST /api/tickets/{number}/reclassify", admin(http.HandlerFunc(ticketsController.Reclassify)))
	// The improvement of drafts belongs to `tickets`, not `ai`: the screen only talks to its
	// module's API, and `tickets` enforces permissions and builds the authorized context.
	aiMinuteLimit := rateLimiter.Middleware("ai-minute", int64(cfg.AIPerMinute), time.Minute, middleware.AccountKey, nil)
	aiDayLimit := rateLimiter.Middleware("ai-day", int64(cfg.AIPerDay), 24*time.Hour, middleware.AccountKey, nil)
	mux.Handle("POST /api/tickets/{number}/writing/improve", authenticatedLimited(aiDayLimit(http.HandlerFunc(ticketsController.ImproveWriting)), aiMinuteLimit))
	// The category and tag catalog (docs/modules/tickets.md, decisions 64 to 68). The
	// literal paths `categories` and `tags` **do not clash with `{number}`**: the Go 1.22 router
	// picks the most specific pattern, and a literal segment beats a wildcard.
	mux.Handle("GET /api/tickets/categories", authenticated(http.HandlerFunc(ticketsController.ListCategories)))
	mux.Handle("POST /api/tickets/categories", admin(http.HandlerFunc(ticketsController.CreateCategory)))
	mux.Handle("PATCH /api/tickets/categories/{id}", admin(http.HandlerFunc(ticketsController.RenameCategory)))
	mux.Handle("POST /api/tickets/categories/{id}/state", admin(http.HandlerFunc(ticketsController.CategoryState)))
	// Subcategories: the second level of the catalog. They are created inside their category and
	// renamed/retired by their own identifier. All maintenance is Administrator-only.
	mux.Handle("POST /api/tickets/categories/{id}/subcategories", admin(http.HandlerFunc(ticketsController.CreateSubcategory)))
	mux.Handle("PATCH /api/tickets/subcategories/{id}", admin(http.HandlerFunc(ticketsController.RenameSubcategory)))
	mux.Handle("POST /api/tickets/subcategories/{id}/state", admin(http.HandlerFunc(ticketsController.SubcategoryState)))
	mux.Handle("GET /api/tickets/tags", authenticated(http.HandlerFunc(ticketsController.Tags)))
	mux.Handle("POST /api/tickets/tags", authenticated(authz.RequireTagManager(http.HandlerFunc(ticketsController.CreateTag))))
	// Tag maintenance: renamed —the change applies to every ticket that carries it— and retired
	// —removed from them—. Tags belong to one system category.
	mux.Handle("PATCH /api/tickets/tags/{id}", authenticated(authz.RequireTagManager(http.HandlerFunc(ticketsController.RenameTag))))
	mux.Handle("DELETE /api/tickets/tags/{id}", authenticated(authz.RequireTagManager(http.HandlerFunc(ticketsController.DeleteTag))))
	// Observers are added in two ways —a mention in a comment or the button on the ticket
	// panel since 2026-09-28— and both leave the same result. Adding and removing are for Support and Development
	// (decision 63), and the service checks both: who is asking and whether the account is valid.
	// **The `{id}` in the remove route is the account identifier**, not the row identifier in the
	// table: the person removed from the ticket is a person, and the row is an internal detail
	// (`docs/modules/tickets.md`, decisions 63 and 74).
	mux.Handle("POST /api/tickets/{number}/observers", authenticated(http.HandlerFunc(ticketsController.AddObserver)))
	mux.Handle("DELETE /api/tickets/{number}/observers/{id}", authenticated(http.HandlerFunc(ticketsController.RemoveObserver)))
	commentLimit := rateLimiter.Middleware("comment", int64(cfg.CommentsPerMinute), time.Minute, middleware.AccountKey, nil)
	mux.Handle("POST /api/tickets/{number}/comments", authenticatedLimited(http.HandlerFunc(ticketsController.Comment), commentLimit))
	mux.Handle("PATCH /api/tickets/{number}/comments/{id}", authenticated(http.HandlerFunc(ticketsController.EditComment)))
	mux.Handle("DELETE /api/tickets/{number}/comments/{id}", authenticated(http.HandlerFunc(ticketsController.DeleteComment)))
	attachmentLimit := rateLimiter.Middleware("attachment-bytes", int64(cfg.AttachmentBytesPerDay), 24*time.Hour, middleware.IPKey, middleware.ContentLengthCost)
	mux.Handle("POST /api/tickets/{number}/attachments", attachmentLimit(authenticated(http.HandlerFunc(ticketsController.Upload))))
	mux.Handle("GET /api/tickets/{number}/attachments/{id}", authenticated(http.HandlerFunc(ticketsController.Download)))
	// User stories of Development tickets. The story rules, signatures and PDF evidence live in
	// `tickets`; the routes only require a session and the service checks the ticket and the actor.
	mux.Handle("GET /api/tickets/{number}/stories", authenticated(http.HandlerFunc(ticketsController.Stories)))
	mux.Handle("POST /api/tickets/{number}/stories", authenticated(http.HandlerFunc(ticketsController.CreateStory)))
	mux.Handle("PATCH /api/tickets/{number}/stories/{id}", authenticated(http.HandlerFunc(ticketsController.EditStory)))
	mux.Handle("DELETE /api/tickets/{number}/stories/{id}", authenticated(http.HandlerFunc(ticketsController.DeleteStory)))
	mux.Handle("POST /api/tickets/{number}/stories/{id}/done", authenticated(http.HandlerFunc(ticketsController.StoryDone)))
	mux.Handle("GET /api/tickets/{number}/stories/{id}/pdf", authenticated(http.HandlerFunc(ticketsController.StoryPDFPreview)))
	mux.Handle("GET /api/tickets/{number}/stories/{id}/signatures/{signatureId}/file", authenticated(http.HandlerFunc(ticketsController.StorySignatureFile)))
	signatureLimit := rateLimiter.Middleware("story-signature", 10, time.Minute, middleware.AccountKey, nil)
	mux.Handle("POST /api/tickets/{number}/stories/{id}/sign", authenticatedLimited(http.HandlerFunc(ticketsController.SignStory), signatureLimit))
	mux.Handle("POST /api/tickets/{number}/stories/{id}/signatures/revoke", authenticated(http.HandlerFunc(ticketsController.RevokeStorySignatures)))

	// Kanban. The service checks the role; the tickets service still checks every movement.
	mux.Handle("GET /api/kanban/board", authenticated(http.HandlerFunc(kanbanController.Board)))
	mux.Handle("GET /api/kanban/closed", authenticated(http.HandlerFunc(kanbanController.Closed)))
	mux.Handle("GET /api/kanban/assignees", authenticated(http.HandlerFunc(kanbanController.Assignees)))
	mux.Handle("GET /api/kanban/{number}/actions", authenticated(http.HandlerFunc(kanbanController.Actions)))
	mux.Handle("POST /api/kanban/{number}/move", authenticated(http.HandlerFunc(kanbanController.Move)))
	mux.Handle("POST /api/kanban/{number}/assign", authenticated(http.HandlerFunc(kanbanController.Assign)))
	mux.Handle("POST /api/kanban/{number}/reopen", authenticated(http.HandlerFunc(kanbanController.Reopen)))
	mux.Handle("PATCH /api/kanban/{number}/priority", authenticated(http.HandlerFunc(kanbanController.Priority)))
	mux.Handle("PATCH /api/kanban/{number}/tags", authenticated(http.HandlerFunc(kanbanController.Tags)))
	mux.Handle("POST /api/kanban/{number}/observers", authenticated(http.HandlerFunc(kanbanController.AddObserver)))
	mux.Handle("DELETE /api/kanban/{number}/observers/{accountId}", authenticated(http.HandlerFunc(kanbanController.RemoveObserver)))

	// The installation settings and its brand. What an administrator sees goes behind `admin`.
	mux.Handle("GET /api/settings", admin(http.HandlerFunc(settingsController.Show)))
	mux.Handle("PUT /api/settings", admin(http.HandlerFunc(settingsController.Update)))
	mux.Handle("POST /api/settings/brand/logo", admin(http.HandlerFunc(settingsController.UploadLogo)))
	mux.Handle("POST /api/settings/brand/site-icon", admin(http.HandlerFunc(settingsController.UploadSiteIcon)))
	// The two connection tests: **what is on screen** is tested, before saving it, which is why
	// they use `POST` with the settings in the body and read nothing from the database
	// (docs/modules/settings.md, section 5.8).
	mux.Handle("POST /api/settings/directory/test", admin(http.HandlerFunc(settingsController.TestDirectory)))
	mux.Handle("POST /api/settings/keycloak/test", admin(http.HandlerFunc(settingsController.TestKeycloak)))
	mux.Handle("POST /api/settings/mail/test", admin(http.HandlerFunc(settingsController.TestMail)))
	// The AI engine test: it asks the health check at the address it is given, or
	// the saved one if none is provided (docs/modules/ai.md).
	mux.Handle("POST /api/settings/ai/test", admin(http.HandlerFunc(settingsController.TestAI)))
	mux.Handle("GET /api/settings/ai", admin(http.HandlerFunc(settingsController.AIConfiguration)))
	mux.Handle("POST /api/settings/ai/activate", admin(http.HandlerFunc(settingsController.ActivateAI)))
	mux.Handle("GET /api/settings/ai/models", admin(http.HandlerFunc(settingsController.AIModels)))
	mux.Handle("POST /api/settings/ai/models/{id}/download", admin(http.HandlerFunc(settingsController.DownloadAIModel)))
	mux.Handle("DELETE /api/settings/ai/models/{id}/download", admin(http.HandlerFunc(settingsController.CancelAIModelDownload)))
	mux.Handle("DELETE /api/settings/ai/models/{id}/partial", admin(http.HandlerFunc(settingsController.DeleteAIModelPartial)))
	mux.Handle("POST /api/settings/ai/models/active/test", admin(http.HandlerFunc(settingsController.TestActiveAIModel)))
	mux.Handle("POST /api/settings/ai/models/{id}/activate", admin(http.HandlerFunc(settingsController.ActivateAIModel)))
	mux.Handle("POST /api/settings/ai/models/{id}/deactivate", admin(http.HandlerFunc(settingsController.DeactivateAIModel)))
	mux.Handle("DELETE /api/settings/ai/models/{id}", admin(http.HandlerFunc(settingsController.DeleteAIModel)))
	mux.Handle("DELETE /api/settings/brand/logo", admin(http.HandlerFunc(settingsController.DeleteLogo)))
	mux.Handle("DELETE /api/settings/brand/site-icon", admin(http.HandlerFunc(settingsController.DeleteSiteIcon)))

	// And the brand the application needs **before anyone signs in**: the institutional color and the
	// logo. They are deliberately public, and only return the institution's brand
	// (docs/modules/settings.md, section 5.4).
	mux.HandleFunc("GET /api/settings/brand", settingsController.Brand)
	mux.HandleFunc("GET /api/settings/manifest.webmanifest", settingsController.Manifest)
	mux.HandleFunc("GET /api/settings/brand/logo", settingsController.LogoFile)
	mux.HandleFunc("GET /api/settings/brand/site-icon", settingsController.SiteIconFile)

	// **The SLA worker runs inside the backend**: it does not need a separate container while there is
	// a single instance. The notice table and its unique key prevent repeating a notice on restart.
	workerCtx, stopWorker := context.WithCancel(context.Background())
	go ticketsService.StartSLAWorker(workerCtx, time.Minute)

	return serve(cfg, middleware.Chain(mux, aiConfigured, middleware.Recover), func() error {
		stopWorker()
		// The engine queue is stopped before closing the database: a half-done job would write to a closed
		// connection.
		aiService.Stop()
		return sqlDB.Close()
	})
}

func serve(cfg config.Config, handler http.Handler, cleanup func() error) error {
	server := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// The server listens in a goroutine so main can wait for the stop signal.
	serverErrors := make(chan error, 1)
	go func() {
		logs.LogSuccess("escuchando en el puerto " + cfg.AppPort)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErrors:
		return fmt.Errorf("el servidor se detuvo: %w", err)
	case signalReceived := <-stop:
		logs.LogWarning("señal recibida (" + signalReceived.String() + "): cerrando")
	}

	// In-flight requests are allowed to finish before exiting.
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		return fmt.Errorf("no se pudo cerrar el servidor con orden: %w", err)
	}

	if err := cleanup(); err != nil {
		return fmt.Errorf("no se pudo cerrar la conexión a la base de datos: %w", err)
	}

	logs.LogSuccess("backend detenido")
	return nil
}

// aiConfigurationRoute is the minimal surface that remains available while a sealed installation
// is being upgraded to the mandatory AI configuration.
func aiConfigurationRoute(path string) bool {
	return path == "/api/health" || path == "/api/setup" ||
		strings.HasPrefix(path, "/api/auth/") || strings.HasPrefix(path, "/api/settings")
}

// loadIdentity resolves the `sub` of a token into the account behind it.
//
// The account is read **on every request**, which is what makes deactivating someone or changing their
// role take effect immediately, without waiting for their token to expire
// (docs/users-and-permissions.md, section 6).
//
// The factory account is not looked up in the database: it is not there. Its token carries the subject `admin` and its
// identity comes from the settings (docs/users-and-permissions.md, section 8).
func loadIdentity(users *userservices.Service) auth.IdentityLoader {
	return func(_ context.Context, subject string) (auth.Identity, error) {
		if subject == auth.FactorySubject {
			return auth.FactoryIdentity(), nil
		}

		id, err := strconv.ParseInt(subject, 10, 64)
		if err != nil {
			// A subject that is neither an identifier nor the factory account: the token is not valid.
			return auth.Identity{}, auth.ErrIdentityNotFound
		}

		account, err := users.ByID(id)
		if errors.Is(err, auth.ErrAccountNotFound) {
			return auth.Identity{}, auth.ErrIdentityNotFound
		}
		if err != nil {
			return auth.Identity{}, err
		}

		// Deactivated is the same as not existing: for the person using it, their session is no longer valid.
		if !account.IsActive {
			return auth.Identity{}, auth.ErrIdentityNotFound
		}

		identity := account.Identity()
		events, err := users.AdminEvents(account.ID, true)
		if err != nil {
			return auth.Identity{}, err
		}
		if len(events) > 0 {
			event := events[len(events)-1]
			identity.AdminEvent = &auth.AdminNotice{
				ID: event.ID, Action: event.Action, Actor: event.ActorLabel,
				CreatedAt: event.CreatedAt.UTC().Format(time.RFC3339),
			}
		}
		return identity, nil
	}
}

type databasePinger interface {
	PingContext(context.Context) error
}

type schemaProbe func(context.Context) (bool, error)

func pendingSchemaHandler(db databasePinger, schema schemaProbe) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", health(db, schema))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "error", "errorKey": "database.schema_pending"})
	})
	return mux
}

// health checks that the process responds, that PostgreSQL accepts connections and that
// it already has the minimum schema. The absence of the schema has its own response to
// distinguish a pending migration from a database outage.
func health(db databasePinger, schema schemaProbe) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		// The check ends on its own deadline. A monitoring client may close
		// the connection when sending the request; that must not cancel or damage the SQL connection.
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		if err := db.PingContext(ctx); err != nil {
			logs.LogError("health: la base de datos no responde: " + err.Error())
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "error", "database": "error"})
			return
		}
		ready, err := schema(ctx)
		if err != nil {
			logs.LogError("health: no se pudo comprobar el esquema: " + err.Error())
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "error", "database": "error"})
			return
		}
		if !ready {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "error", "errorKey": "database.schema_pending"})
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "database": "ok"})
	}
}

// installationsOfTheSettings is the wiring between the settings module and the modules that
// need to know **what this installation is like**: its public address and its time zone. Each module
// declares what it needs (`Installation`, `Enlaces`) and here it is provided, without any of them importing the
// other (docs/architecture.md, section 4).
type installationsOfTheSettings struct {
	settings *settingsservices.Service
}

func (i installationsOfTheSettings) AddressPublic() string {
	return i.settings.AddressPublic()
}

func (i installationsOfTheSettings) TimeZone() string { return i.settings.TimeZone() }

func (i installationsOfTheSettings) LogoForPDF() ([]byte, error) { return i.settings.LogoForPDF() }

func (i installationsOfTheSettings) Language() (string, error) { return i.settings.Language() }

// AI translates the engine from the settings into the type declared by the AI module, and **says
// whether one is configured**: if false, the AI module uses the environment fallback, which is how it
// worked before (docs/modules/ai.md).
func (i installationsOfTheSettings) AI() (aiservices.AIData, error) {
	engine, err := i.settings.AI()
	if err != nil {
		return aiservices.AIData{}, err
	}

	return aiservices.AIData{
		URL: engine.URL, Modelo: engine.Modelo, There_is: engine.There_is, Mode: engine.Mode, Provider: engine.Provider,
		AuthType: engine.AuthType, AuthHeader: engine.AuthHeader, Credential: engine.Credential,
		Language: engine.Language,
	}, nil
}

// SMTP translates the outgoing mail from the settings into the type declared by the mail module, and
// **says whether any is configured**: if false, the sender uses the environment one.
func (i installationsOfTheSettings) SMTP() (services.EmailSaliente, bool) {
	email, err := i.settings.SMTP()
	if err != nil || !email.Set {
		return services.EmailSaliente{}, false
	}

	return services.EmailSaliente{
		Host:             email.Host,
		Port:             email.Port,
		SecurityMode:     email.SecurityMode,
		InsecureAccepted: email.InsecureAccepted,
		User:             email.User,
		Password:         email.Password,
		FromName:         email.FromName,
		FromEmail:        email.FromEmail,
	}, true
}
