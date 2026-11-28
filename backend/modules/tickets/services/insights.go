package services

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/juanky-estevez/go-logs"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// The two fields written by the AI engine (`docs/modules/ai.md`). They are the same names its
// table uses, and they are declared here to avoid writing them two ways.
const (
	KindSummary           = "summary"
	KindLastAction        = "last_action"
	sufijoInsightInternal = "::internal"
)

// Summary is an engine text in the global language, with its state and the error key.
type Summary struct {
	State    string
	Text     string
	Language string
	ErrorKey string
}

// Summaries are the two fields of a ticket.
type Summaries struct {
	Summary    Summary
	LastAction Summary
}

// SummaryInput is the assignment given to the engine: a ticket, a field, and the already assembled text.
type SummaryInput struct {
	Number string
	// Kind is `summary` or `last_action`.
	Kind string
	// Text is assembled by this module, which is the one that has the ticket: subject, description, attachments, and
	// conversation, already in plain text (`textToEngine`).
	Text string
}

// Insights is what this module needs from the AI engine.
//
// It is declared here, where it is used, and the `ai` module fulfills it without knowing it exists: thus neither of
// the two imports the other and `main.go` joins them (`docs/arquitectura.md`, section 4). The same
// shape that `Accounts` and `Mailer` have.
type Insights interface {
	// Request records a summary and **returns immediately**: it does not wait for the engine (decision 2).
	Request(SummaryInput)
	// Of returns what exists for those tickets, **in bulk**: one query per page, not one per row
	// (decision 9).
	Of(numbers []string) (map[string]Summaries, error)
}

// SetInsights hooks up the AI engine. If it is not called —or called with nothing—, the two fields remain
// without text and **everything else works the same**: the help desk does not depend on the engine.
func (s *Service) SetInsights(insights Insights) {
	s.insights = insights
}

// requestToEngine asks the engine for that ticket's summaries, with the text already assembled.
//
// **It deliberately returns no error**: whoever creates a ticket, comments, or moves it cannot stay
// waiting for a container that may be down. If the text cannot be assembled, or the engine is not there,
// it is recorded in the log and the field stays as it was (decision 2).
func (s *Service) requestToEngine(number string, kinds ...string) {
	if s.insights == nil {
		return
	}

	text, err := s.textToTheEngineWithPrivates(number, false)
	if err != nil {
		logs.LogWarning("no se pudo armar el texto para el resumen del ticket " + number)
		return
	}

	for _, kind := range kinds {
		s.insights.Request(SummaryInput{Number: number, Kind: kind, Text: text})
	}

	// A main ticket also keeps an internal version that does include private notes. The
	// suffix is an opaque technical key: it never leaves through the API or changes the ticket's number.
	if !strings.HasPrefix(number, "INT-") {
		textInternal, errorInternal := s.textToTheEngineWithPrivates(number, true)
		if errorInternal == nil {
			for _, kind := range kinds {
				s.insights.Request(SummaryInput{Number: number + sufijoInsightInternal, Kind: kind, Text: textInternal})
			}
		}
	}
}

// TextToEngine assembles a ticket's text, and the `ai` module uses it to **re-request** a
// summary that was left halfway when the backend restarted: the queue lives in memory and the text is not
// stored, so it must be rebuilt (docs/modules/ai.md, decision 10).
//
// It is declared here and `ai` fulfills it on its own: neither module imports the other.
func (s *Service) TextToEngine(number string) (string, error) {
	internal := strings.HasSuffix(number, sufijoInsightInternal)
	number = strings.TrimSuffix(number, sufijoInsightInternal)
	return s.textToTheEngineWithPrivates(number, internal)
}

// NumbersToRegenerateInsights enumerates the two types without crossing the data boundary: `ai`
// decides versions, but `tickets` is still the one that knows where its numbers live.
func (s *Service) NumbersToRegenerateInsights() ([]string, error) {
	type fila struct{ Number string }
	var filas []fila
	err := s.tickets.DB().Raw(`
		SELECT number FROM tickets
		UNION ALL
		SELECT number FROM internal_tickets
		ORDER BY number
	`).Scan(&filas).Error
	if err != nil {
		return nil, err
	}
	numbers := make([]string, 0, len(filas))
	for _, current := range filas {
		numbers = append(numbers, current.Number)
		if !strings.HasPrefix(current.Number, "INT-") {
			numbers = append(numbers, current.Number+sufijoInsightInternal)
		}
	}
	return numbers, nil
}

// textToEngine assembles what the engine reads: **the ticket in plain text**.
//
// What is sent and why is in `docs/modules/ai.md`, section 3: the subject, the description, and the
// conversation —comments and history, from oldest to newest—, **the HTML converted to
// text** and **the attachments by their name**, never their content. Trimming long text is done
// by the `ai` module (decision 6), which is the one that knows the limit: here what exists is sent.
func (s *Service) textToEngine(number string) (string, error) {
	return s.textToTheEngineWithPrivates(number, true)
}

func (s *Service) textToTheEngineWithPrivates(number string, incluirPrivates bool) (string, error) {
	language := "es"
	if s.language != nil {
		if current, err := s.language.Language(); err == nil && current == "en" {
			language = "en"
		}
	}
	main, isInternal, there_is, err := s.byNumber(number)
	if err != nil {
		return "", err
	}

	internal, hasInternal, err := s.tickets.InternalByTicket(main.ID)
	if err != nil {
		return "", err
	}

	destinationMain := repositories.DestinationOfMain(main.ID)
	commentsMain, attachmentsMain, historyMain, err := s.conversacionOf(destinationMain)
	if err != nil {
		return "", err
	}
	if !incluirPrivates {
		privates := make(map[int64]struct{})
		publics := commentsMain[:0]
		for _, comment := range commentsMain {
			if comment.Visibility == VisibilityPrivate {
				privates[comment.ID] = struct{}{}
				continue
			}
			publics = append(publics, comment)
		}
		commentsMain = publics
		attachmentsPublics := attachmentsMain[:0]
		for _, attachment := range attachmentsMain {
			if attachment.CommentID != nil {
				if _, private := privates[*attachment.CommentID]; private {
					continue
				}
			}
			attachmentsPublics = append(attachmentsPublics, attachment)
		}
		attachmentsMain = attachmentsPublics
		historyPublic := historyMain[:0]
		for _, input := range historyMain {
			if input.Event != "comment_visibility_changed" {
				historyPublic = append(historyPublic, input)
			}
		}
		historyMain = historyPublic
	}

	var commentsInternal []repositories.Comment
	var attachmentsInternal []repositories.Attachment
	var historyInternal []repositories.HistoryEntry
	if hasInternal {
		commentsInternal, attachmentsInternal, historyInternal, err = s.conversacionOf(repositories.DestinationOfInternal(internal.ID))
		if err != nil {
			return "", err
		}
	}
	observersMain, err := s.conversation.Observers(s.tickets.DB(), destinationMain)
	if err != nil {
		return "", err
	}
	var observersInternal []repositories.TicketObserver
	if hasInternal {
		observersInternal, err = s.conversation.Observers(s.tickets.DB(), repositories.DestinationOfInternal(internal.ID))
		if err != nil {
			return "", err
		}
	}

	comments := commentsMain
	attachments := attachmentsMain
	history := historyMain
	stateObjetivo := main.State
	razonObjetivo := TextPlano(main.Description)
	if isInternal {
		comments = commentsInternal
		attachments = attachmentsInternal
		history = historyInternal
		stateObjetivo = internal.State
		razonObjetivo = TextPlano(internal.EscalationReason)
	}

	// The names of the people who appear: for the engine, “Support asked for a screenshot” says more than
	// “account 42 asked for a screenshot”. They are the same data already seen in the ticket.
	ids := []int64{main.RequesterID, main.CreatedByID}
	if main.AssigneeID != nil {
		ids = append(ids, *main.AssigneeID)
	}
	if hasInternal {
		ids = append(ids, internal.CreatedByID)
		if internal.AssigneeID != nil {
			ids = append(ids, *internal.AssigneeID)
		}
	}
	for _, grupo := range [][]repositories.Comment{commentsMain, commentsInternal} {
		for i := range grupo {
			ids = append(ids, grupo[i].AuthorID)
		}
	}
	for _, grupo := range [][]repositories.HistoryEntry{historyMain, historyInternal} {
		for i := range grupo {
			if grupo[i].ActorID != nil {
				ids = append(ids, *grupo[i].ActorID)
			}
		}
	}
	for _, grupo := range [][]repositories.TicketObserver{observersMain, observersInternal} {
		for _, observer := range grupo {
			ids = append(ids, observer.AccountID, observer.AddedByID)
		}
	}

	byID, err := s.accounts.ByIDs(ids)
	if err != nil {
		return "", err
	}

	last := lastDone(comments, history, byID, language)
	var text strings.Builder
	fmt.Fprintf(&text, "[TARGET_NUMBER] %s\n", number)
	fmt.Fprintf(&text, "[TARGET_STATE] %s\n", stateObjetivo)
	fmt.Fprintf(&text, "[TARGET_REASON] %s\n", razonObjetivo)
	fmt.Fprintf(&text, "[TARGET_LAST_EVENT] %s\n", last.evento)
	fmt.Fprintf(&text, "[TARGET_LAST_ACTOR] %s\n", last.actor)
	fmt.Fprintf(&text, "[TARGET_LAST_STATE] %s\n", last.state)
	fmt.Fprintf(&text, "[TARGET_LAST_COMMENT] %s\n\n", last.comment)
	fmt.Fprintf(&text, "Requester: %s\nCreated by: %s\n", nameOfAccount(main.RequesterID, byID), nameOfAccount(main.CreatedByID, byID))
	if main.AssigneeID != nil {
		fmt.Fprintf(&text, "Main assignee: %s\n", nameOfAccount(*main.AssigneeID, byID))
	}
	if hasInternal {
		fmt.Fprintf(&text, "Internal created by: %s\n", nameOfAccount(internal.CreatedByID, byID))
		if internal.AssigneeID != nil {
			fmt.Fprintf(&text, "Internal assignee: %s\n", nameOfAccount(*internal.AssigneeID, byID))
		}
	}

	if isInternal {
		writeContext(&text, "INTERNAL", internal.Number, internal.State, main.Subject,
			"", internal.EscalationReason, commentsInternal, attachmentsInternal, historyInternal, byID, language)
		writeDates(&text, internal.CreatedAt, internal.UpdatedAt, internal.ResolvedAt, internal.ClosedAt)
		writeObservers(&text, observersInternal, byID)
	}
	writeContext(&text, "MAIN", main.Number, main.State, main.Subject,
		main.Description, "", commentsMain, attachmentsMain, historyMain, byID, language)
	writeDates(&text, main.CreatedAt, main.UpdatedAt, main.ResolvedAt, main.ClosedAt)
	writeObservers(&text, observersMain, byID)
	if hasInternal && !isInternal {
		writeContext(&text, "INTERNAL", internal.Number, internal.State, main.Subject,
			"", internal.EscalationReason, commentsInternal, attachmentsInternal, historyInternal, byID, language)
		writeDates(&text, internal.CreatedAt, internal.UpdatedAt, internal.ResolvedAt, internal.ClosedAt)
		writeObservers(&text, observersInternal, byID)
	}

	if s.categories != nil {
		if main.CategoryID != nil {
			if category, e := s.categories.CategoryByID(*main.CategoryID); e == nil {
				fmt.Fprintf(&text, "\nCategory: %s\n", category.Name)
			}
		}
		if main.SystemID != nil {
			if system, e := s.tickets.SystemByID(*main.SystemID); e == nil {
				fmt.Fprintf(&text, "\nSystem: %s\n", system.Name)
			}
		}
		if tags, e := s.categories.TagsByTicket(main.ID); e == nil && len(tags) > 0 {
			fmt.Fprintf(&text, "Tags: %s\n", strings.Join(tags, ", "))
		}
	}
	fmt.Fprintf(&text, "Priority: %s\n", main.Priority)
	_ = there_is
	_ = attachments

	return text.String(), nil
}

func writeDates(text *strings.Builder, created, updated time.Time, resolved, closed *time.Time) {
	fmt.Fprintf(text, "Created at: %s\nUpdated at: %s\n", created.Format(time.RFC3339), updated.Format(time.RFC3339))
	if resolved != nil {
		fmt.Fprintf(text, "Resolved at: %s\n", resolved.Format(time.RFC3339))
	}
	if closed != nil {
		fmt.Fprintf(text, "Closed at: %s\n", closed.Format(time.RFC3339))
	}
}

func nameOfAccount(id int64, byID map[int64]auth.Account) string {
	if account, ok := byID[id]; ok {
		return account.FullName()
	}
	return ""
}

func writeObservers(text *strings.Builder, observers []repositories.TicketObserver, byID map[int64]auth.Account) {
	names := make([]string, 0, len(observers))
	for _, observer := range observers {
		if account, ok := byID[observer.AccountID]; ok {
			names = append(names, account.FullName())
		}
	}
	if len(names) > 0 {
		fmt.Fprintf(text, "Observers: %s\n", strings.Join(names, ", "))
	}
}

type doneObjetivo struct{ evento, actor, state, comment string }

func lastDone(comments []repositories.Comment, history []repositories.HistoryEntry, byID map[int64]auth.Account, language string) doneObjetivo {
	last := doneObjetivo{}
	var when time.Time
	byComment := make(map[int64]repositories.Comment, len(comments))
	for _, comment := range comments {
		byComment[comment.ID] = comment
		if comment.CreatedAt.After(when) {
			when = comment.CreatedAt
			last = doneObjetivo{"comentario", whoIs(&comment.AuthorID, byID, language), "", TextPlano(comment.Body)}
		}
	}
	for _, input := range history {
		if input.CreatedAt.Before(when) {
			continue
		}
		when = input.CreatedAt
		last = doneObjetivo{input.Event, whoIs(input.ActorID, byID, language), textOfPointer(input.ToState), ""}
		if input.CommentID != nil {
			if comment, ok := byComment[*input.CommentID]; ok && comment.DeletedAt == nil {
				last.comment = TextPlano(comment.Body)
			}
		}
	}
	return last
}

func textOfPointer(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func writeContext(text *strings.Builder, kind, number, state, subject, description, reason string,
	comments []repositories.Comment, attachments []repositories.Attachment, history []repositories.HistoryEntry,
	byID map[int64]auth.Account, language string) {
	labels := tagsOfContext(language)
	fmt.Fprintf(text, "[%s TICKET]\nNumber: %s\n%s: %s\n%s: %s\n", kind, number, labels.state, state, labels.subject, subject)
	if description != "" {
		fmt.Fprintf(text, "%s: %s\n", labels.description, TextPlano(description))
	}
	if reason != "" {
		fmt.Fprintf(text, "%s: %s\n", labels.escalated, TextPlano(reason))
	}
	if names := namesOf(attachments); names != "" {
		fmt.Fprintf(text, "%s: %s\n", labels.attachments, names)
	}
	fmt.Fprintf(text, "%s:\n", labels.conversacion)
	for _, renglon := range linesOf(comments, history, byID, language) {
		fmt.Fprintf(text, "- %s\n", renglon)
	}
}

type contextTags struct{ subject, description, state, escalated, attachments, conversacion string }

func tagsOfContext(language string) contextTags {
	if language == "en" {
		return contextTags{"Subject", "Description", "State", "Escalation reason", "Attachments", "Conversation (oldest to newest)"}
	}
	return contextTags{"Asunto", "Descripción", "Estado", "Summary del escalado", "Adjuntos", "Conversación (de lo más antiguo a lo más reciente)"}
}

// namesOf gathers the attachment names, without repetition and in the order they were uploaded.
func namesOf(attachments []repositories.Attachment) string {
	vistos := make(map[string]bool, len(attachments))
	names := make([]string, 0, len(attachments))

	for _, attachment := range attachments {
		if attachment.Filename == "" || vistos[attachment.Filename] {
			continue
		}

		vistos[attachment.Filename] = true
		names = append(names, attachment.Filename)
	}

	return strings.Join(names, ", ")
}

// linesOf interleaves the comments and what the system did, like the screen's timeline.
func linesOf(
	comments []repositories.Comment,
	history []repositories.HistoryEntry,
	byID map[int64]auth.Account,
	language string,
) []string {
	type withDate struct {
		when time.Time
		text string
	}

	renglones := make([]withDate, 0, len(comments)+len(history))

	for i := range comments {
		comment := comments[i]
		body := TextPlano(comment.Body)
		if comment.DeletedAt != nil {
			body = "(comentario borrado)"
			if language == "en" {
				body = "(deleted comment)"
			}
		}

		renglones = append(renglones, withDate{
			when: comment.CreatedAt,
			text: fmt.Sprintf("%s (%s): %s", whoIs(&comment.AuthorID, byID, language), map[bool]string{true: "comment", false: "comentario"}[language == "en"], body),
		})
	}

	for i := range history {
		input := history[i]

		detail := ""
		if input.Detail != nil {
			detail = *input.Detail
		}

		renglones = append(renglones, withDate{
			when: input.CreatedAt,
			text: fmt.Sprintf("%s (%s): %s", whoIs(input.ActorID, byID, language), nameOfEvento(input.Event, language), detail),
		})
	}

	sort.SliceStable(renglones, func(i, j int) bool { return renglones[i].when.Before(renglones[j].when) })

	lines := make([]string, 0, len(renglones))
	for _, renglon := range renglones {
		lines = append(lines, strings.TrimSpace(renglon.text))
	}

	return lines
}

func nameOfEvento(evento, language string) string {
	if language != "en" {
		return evento
	}
	traducidos := map[string]string{
		"state": "state changed", "resolved": "resolved", "closed": "closed", "reopened": "reopened",
		"created": "created", "assigned": "assigned", "escalated": "escalated", "returned": "returned",
		"observador_agregado": "watcher added", "observador_eliminado": "watcher removed",
	}
	if traducido, ok := traducidos[evento]; ok {
		return traducido
	}
	return evento
}

// whoIs is that account's name, or “the system” when the entry has no author.
func whoIs(id *int64, byID map[int64]auth.Account, language string) string {
	if id == nil {
		if language == "en" {
			return "the system"
		}
		return "el sistema"
	}

	account, there_is := byID[*id]
	if !there_is {
		if language == "en" {
			return "someone"
		}
		return "alguien"
	}

	return account.FullName()
}

// attachSummaries writes the two fields into a ticket list, **with a single query**.
//
// It receives the list by its place in memory —a `[]Ticket`— and not a copy: that is what makes the same
// work valid for a whole page and for a single ticket.
func (s *Service) attachSummaries(tickets []Ticket, internals bool) {
	if len(tickets) == 0 {
		return
	}

	numbers := make([]string, 0, len(tickets))
	for i := range tickets {
		numbers = append(numbers, tickets[i].Number)
	}

	summaries := s.summariesOf(numbers, internals)
	for i := range tickets {
		if summary, there_is := summaries[tickets[i].Number]; there_is {
			tickets[i].Summary = summary
		}
	}
}

// summariesOf reads the two fields of a ticket list, **in a single query**.
//
// It is separate from `toTicket` because the list is assembled in two passes: first the tickets and then their
// summaries, so as not to ask once per row (decision 9). If the engine is not there, it returns the empty map
// and the fields are left without text.
func (s *Service) summariesOf(numbers []string, internals bool) map[string]Summaries {
	if s.insights == nil || len(numbers) == 0 {
		return nil
	}

	keys := numbers
	if internals {
		keys = make([]string, len(numbers))
		for i, number := range numbers {
			if strings.HasPrefix(number, "INT-") {
				keys[i] = number
			} else {
				keys[i] = number + sufijoInsightInternal
			}
		}
	}
	summariesLeidos, err := s.insights.Of(keys)
	if err != nil {
		logs.LogWarning("no se pudieron leer los resúmenes de los tickets")
		return nil
	}

	if !internals {
		return summariesLeidos
	}
	summaries := make(map[string]Summaries, len(numbers))
	for i, number := range numbers {
		if summary, there_is := summariesLeidos[keys[i]]; there_is {
			summaries[number] = summary
		}
	}
	return summaries
}
