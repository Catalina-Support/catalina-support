// Package services is the tickets module's logic: numbering, distribution, the transitions of
// the two lifecycles, and email notices (docs/modules/tickets.md).
package services

import (
	"errors"
	"io"
	"strings"
	"time"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// The module's error keys, with the code they get in the controller
// (docs/interface-and-experience.md, section 8: errors travel as keys).
var (
	ErrTicketNotFound           = errors.New("tickets.notFound")
	ErrSubjectRequired          = errors.New("tickets.subject.required")
	ErrBodyRequired             = errors.New("tickets.description.required")
	ErrEscalationReasonRequired = errors.New("tickets.escalationReason.required")
	// ErrCommentRequired: an **edited** comment is left without text. When writing a new one, the text
	// can be empty —a comment can be only an attachment—, but leaving blank one that was already
	// written is not the same, and that is what deletion is for (docs/modules/tickets.md, decision 42).
	ErrCommentRequired = errors.New("tickets.comment.required")
	ErrStateUnknown    = errors.New("tickets.state.unknown")
	ErrPriorityUnknown = errors.New("tickets.priority.unknown")
	// ErrCierreWithoutComment: **a ticket is not closed without saying why** (decision 81). Closing —whether
	// Support, Development, or the requester does it— requires a comment, and the server requires it, not
	// the screen: what cannot be missing is guaranteed by the backend, like the mandatory category.
	ErrCierreWithoutComment = errors.New("tickets.cierre.sinComentario")
	// ErrCierreWithInternalPending: the main ticket is not closed while its internal ticket is not resolved.
	ErrCierreWithInternalPending = errors.New("tickets.close.internalPending")
	// ErrDevolucionWithoutComment: returning the internal ticket to Support requires explaining why.
	ErrDevolucionWithoutComment = errors.New("tickets.devolution.commentRequired")
	// ErrResolutionUnknown: the internal ticket's resolution result is not valid.
	ErrResolutionUnknown = errors.New("tickets.resolution.unknown")
	// Request type errors.
	ErrTicketTypeInactive  = errors.New("tickets.type.inactive")
	ErrTicketTypeInvalid   = errors.New("tickets.type.invalid")
	ErrTicketTypeNotFound  = errors.New("tickets.type.notFound")
	ErrTicketTypeConflict  = errors.New("tickets.type.conflict")
	ErrReclassifyForbidden = errors.New("tickets.reclassify.forbidden")
	ErrReclassifySameType  = errors.New("tickets.reclassify.sameType")
	ErrReclassifyClosed    = errors.New("tickets.reclassify.closed")
	ErrReclassifyReason    = errors.New("tickets.reclassify.reasonRequired")
	ErrTicketTypesEmpty    = errors.New("settings.ticketTypes.atLeastOne")
	ErrTicketTypeDefault   = errors.New("settings.ticketTypes.defaultRequired")
	ErrTicketPrefixDup     = errors.New("settings.ticketTypes.prefixDuplicate")
	// ErrTransitionNotAllowed: the movement does not exist in the transition table.
	ErrTransitionNotAllowed = errors.New("tickets.transition.notAllowed")
	// ErrForbidden: the movement exists, but it is not for whoever requests it. It is a permission and not a typo.
	ErrForbidden = errors.New("tickets.forbidden")
	// ErrClosed: the ticket is closed. To write, it must first be reopened (decisions 19 and 31).
	ErrClosed = errors.New("tickets.closed")
	// ErrBodyNotAllowed: a ticket's or comment's text brings HTML that is not in the
	// allowlist. **It is not cleaned silently**: it is reported, because a text stored halfway is worse than one
	// that is rejected (docs/modules/tickets.md, section 2.3).
	ErrBodyNotAllowed    = errors.New("tickets.body.notAllowed")
	ErrCommentNotYours   = errors.New("tickets.comment.notYours")
	ErrCommentNotFound   = errors.New("tickets.comment.notFound")
	ErrAssigneeUnknown   = errors.New("tickets.assignee.unknown")
	ErrRequesterUnknown  = errors.New("tickets.requester.unknown")
	ErrRequesterNotYours = errors.New("tickets.requester.notAllowed")
	// Creation errors for a requester without an account (docs/modules/tickets.md, section 35).
	ErrRequesterEmailInvalid   = errors.New("tickets.requester.emailInvalid")
	ErrRequesterNameRequired   = errors.New("tickets.requester.nameRequired")
	ErrRequesterInactive       = errors.New("tickets.requester.inactive")
	ErrRequesterNotInDirectory = errors.New("tickets.requester.notInDirectory")
	ErrRequesterAccountExists  = errors.New("tickets.requester.accountRequired")
	ErrRequesterDirectoryDown  = errors.New("tickets.requester.directoryUnavailable")
	ErrRequesterNotInKeycloak  = errors.New("tickets.requester.notInKeycloak")
	ErrRequesterKeycloakDown   = errors.New("tickets.requester.keycloakUnavailable")
	// ErrMentionNotAllowed: the body tags someone invalid —whoever writes is not Support or Development
	// , or the identifier is not an active account of those two roles—. **The entire body is
	// rejected**, like the sanitizer: a text stored halfway is worse than one that is rejected
	// (docs/modules/tickets.md, decision 59).
	ErrMentionNotAllowed = errors.New("tickets.mention.notAllowed")
	// ErrObserverNotFound: someone who does not observe that thread is being removed.
	ErrObserverNotFound          = errors.New("tickets.observer.notFound")
	ErrAttachmentFormat          = errors.New("tickets.attachment.extension")
	ErrAttachmentTooBig          = errors.New("tickets.attachment.tooBig")
	ErrAttachmentInvalid         = errors.New("tickets.attachment.invalid")
	ErrAttachmentUnsafe          = errors.New("tickets.attachment.unsafe")
	ErrAttachmentScanUnavailable = errors.New("tickets.attachment.scanUnavailable")
	ErrWritingDraftRequired      = errors.New("tickets.writing.draft.required")
	ErrWritingEditorInvalid      = errors.New("tickets.writing.editor.invalid")
	ErrWritingUnavailable        = errors.New("tickets.writing.unavailable")
	ErrWritingInvalid            = errors.New("tickets.writing.invalid")
	ErrAttachmentMissing         = errors.New("tickets.attachment.notFound")
	ErrStoryUnavailable          = errors.New("tickets.story.unavailable")
	ErrStoryNotFound             = errors.New("tickets.story.notFound")
	ErrStorySignatureNotFound    = errors.New("tickets.story.signature.notFound")
	ErrStoryTitleRequired        = errors.New("tickets.story.title.required")
	ErrStoryTitleTooLong         = errors.New("tickets.story.title.tooLong")
	ErrStoryContentTooLong       = errors.New("tickets.story.content.tooLong")
	ErrStoryLocked               = errors.New("tickets.story.locked")
	ErrStoryHasSignatures        = errors.New("tickets.story.hasSignatures")
	ErrStorySignatureInvalid     = errors.New("tickets.story.signature.invalid")
	ErrStorySignaturePassword    = errors.New("tickets.story.signature.password")
	ErrStorySignatureExpired     = errors.New("tickets.story.signature.expired")
	ErrStorySignatureUnsupported = errors.New("tickets.story.signature.unsupported")
	ErrStorySignatureTooBig      = errors.New("tickets.story.signature.tooBig")
	ErrStorySignatureAlready     = errors.New("tickets.story.signature.alreadySigned")
	ErrStorySignatureNone        = errors.New("tickets.story.signature.none")
	ErrStorySignatureBlank       = errors.New("tickets.story.signature.passwordRequired")
	ErrStorySignatureUnsafe      = errors.New("tickets.story.signature.unsafe")
	ErrStorySignatureScan        = errors.New("tickets.story.signature.scanUnavailable")
	ErrStoryRevocationComment    = errors.New("tickets.story.revocation.commentRequired")
	// Categories and tags (docs/modules/tickets.md, section 2.3.2, decisions 64 to 68).
	// `required` is a ticket that arrives without a category —it cannot exist—, `notFound` a category that
	// is not in the catalog, and `inactive` a retired one, which already-created tickets keep but
	// creation cannot choose again.
	ErrCategoryRequired       = errors.New("tickets.category.required")
	ErrCategoryNotFound       = errors.New("tickets.category.notFound")
	ErrCategoryInactive       = errors.New("tickets.category.inactive")
	ErrCategoryNameRequired   = errors.New("tickets.category.name.required")
	ErrCategoryDuplicate      = errors.New("tickets.category.duplicate")
	ErrCategoryLastActive     = errors.New("tickets.category.lastActive")
	ErrCategoryForbidden      = errors.New("tickets.category.forbidden")
	ErrCategoryLinkedToSystem = errors.New("tickets.category.linkedToSystem")
	ErrCategoryInUse          = errors.New("tickets.category.inUse")
	ErrCategoryHasTags        = errors.New("tickets.category.hasTags")
	ErrCategoryDevelopment    = errors.New("tickets.category.development")
	// Subcategories (docs/modules/tickets.md, section 2.3.2): `required` is a ticket whose
	// category has active subcategories and brings none; `notAvailable`, a subcategory that is
	// sent when the category has none active; `mismatch`, one that belongs to another category.
	ErrSubcategoryRequired     = errors.New("tickets.subcategory.required")
	ErrSubcategoryNotFound     = errors.New("tickets.subcategory.notFound")
	ErrSubcategoryInactive     = errors.New("tickets.subcategory.inactive")
	ErrSubcategoryMismatch     = errors.New("tickets.subcategory.mismatch")
	ErrSubcategoryNotAvailable = errors.New("tickets.subcategory.notAvailable")
	ErrSubcategoryNameRequired = errors.New("tickets.subcategory.name.required")
	ErrSubcategoryDuplicate    = errors.New("tickets.subcategory.duplicate")
	ErrSubcategoryForbidden    = errors.New("tickets.subcategory.forbidden")
	// ErrTagRequired: a tag that becomes empty on normalization —only signs, or spaces— is not
	// a tag. It is rejected instead of storing the empty string, which would say nothing.
	ErrTagRequired = errors.New("tickets.tag.required")
	ErrTagTooLong  = errors.New("tickets.tag.tooLong")
	// Catalog tags (docs/modules/tickets.md, decision 72): `notFound` is a tag
	// that is not in the catalog, `duplicate` a new name that already exists, and `forbidden` whoever does not
	// maintain the catalog. Retiring is **Administrator-only** (decision 73).
	ErrTagNotFound = errors.New("tickets.tag.notFound")
	// ErrTagDesconocida: someone tried to put a tag **that is not in the catalog** on a ticket
	// and whoever tries is not the Administrator (decision 84): the catalog is curated, and whoever tags
	// chooses from the ones that exist.
	ErrTagDesconocida = errors.New("tickets.etiqueta.desconocida")
	ErrTagDuplicate   = errors.New("tickets.tag.duplicate")
	ErrTagForbidden   = errors.New("tickets.tag.forbidden")
	ErrTagCategory    = errors.New("tickets.tag.category")
	// ErrTagInUse: Development cannot retire a tag that still has tickets; an Administrator can.
	ErrTagInUse = errors.New("tickets.tag.inUse")
)

// The notice templates. They are the `mail_templates` keys and are not written in two
// places: if one changes its name, it is changed here (docs/modules/mail.md).
const (
	EmailTicketCreated         = "ticket.created"
	EmailTicketEscalated       = "ticket.escalated"
	EmailTicketEsperaUser      = "ticket.waitingUser"
	EmailTicketEsperaSupport   = "ticket.waitingSupport"
	EmailTicketVuelveTOSupport = "ticket.backToSupport"
	EmailTicketResolved        = "ticket.resolved"
	EmailTicketClosed          = "ticket.closed"
	// EmailTicketEtiquetado is the notice that you have been tagged: template number eleven
	// (docs/modules/tickets.md, section 5).
	EmailTicketEtiquetado      = "ticket.mentioned"
	EmailTicketPriorityCritica = "ticket.priorityCritical"
	EmailTicketCommented       = "ticket.commented"
	EmailCommentPrivate        = "ticket.privateComment"
)

// Maximum attachments and allowed extensions. The closed list is in
// docs/modules/tickets.md, section 2.3: what is not there is rejected **before** storing it.
const MaxAttachmentBytes = 25 << 20

var extensionesAdmitidas = map[string]bool{
	"pdf": true,
	"png": true, "jpg": true, "jpeg": true, "gif": true, "webp": true,
	// The four video ones, added on 2026-09-26 (decision 47). `mov` and `avi` are camera formats and
	// many browsers **cannot play them**: they are accepted anyway, and if the browser cannot, the
	// player does not start and the download button remains.
	"mp4": true, "webm": true, "mov": true, "avi": true,
	"doc": true, "docx": true, "xls": true, "xlsx": true, "ppt": true, "pptx": true,
	"odt": true, "ods": true, "odp": true,
	"txt": true, "csv": true, "log": true, "md": true, "css": true,
	// **Text and code**, added on 2026-09-26 (decision 54): it is what is attached when the case is
	// a query that fails or a deployment that does not start, and without this there was no way to send it.
	// **They are never rendered inline** —only image, video, and PDF are previewed—, so it does not matter
	// what they carry inside: they are downloaded.
	"sql": true, "json": true, "xml": true, "yml": true, "yaml": true,
	"ini": true, "conf": true, "cnf": true, "sh": true, "bash": true, "bat": true, "ps1": true,
	"py": true, "js": true, "ts": true, "java": true, "php": true, "go": true, "cs": true,
	"rb": true, "pl": true, "kt": true, "rs": true, "swift": true,
	"c": true, "h": true, "cpp": true, "hpp": true, "vue": true, "jsx": true, "tsx": true,
	"htaccess": true, "env": true, "properties": true, "diff": true, "patch": true,
	"bak": true, "old": true,
	"zip": true, "rar": true, "tar": true, "gz": true, "tgz": true, "7z": true,
	// `svg` is **not** there: it can carry code inside and the browser executes it when opening it inline.
}

// Accounts is what this module needs from `users`: the accounts that appear in a ticket.
//
// It is declared here, where it is used, and `users` fulfills it without knowing it exists: thus neither of the two
// imports the other and there is no cycle that does not compile. `main.go` joins them
// (docs/architecture.md, section 4).
type Accounts interface {
	ByID(id int64) (auth.Account, error)
	// ByEmail is how whoever Support sets as requester is identified: email is the
	// identifier of people in this product.
	ByEmail(email string) (auth.Account, error)
	// ByIDs brings several at once: it is what avoids asking one by one when rendering a list.
	ByIDs(ids []int64) (map[int64]auth.Account, error)
	// ActiveByRole are the active accounts with that role: the shift technicians and the assignees
	// that can be chosen.
	ActiveByRole(role string) ([]auth.Account, error)
	// SearchRequesters finds people for the operational requester picker. Origin local searches
	// the database; ad and keycloak only read the external source.
	SearchRequesters(query, origin string, limit int) ([]auth.RequesterCandidate, error)
	// EnsureRequester is the creation of a requester without an account, with their name and last names. It returns whether
	// the account has just been created (docs/modules/tickets.md, section 35).
	EnsureRequester(email, name, lastName, origin string, actor auth.Identity) (auth.Account, bool, error)
}

// Mailer is what this module needs from mail: send a notice —in the background— and build the
// address that goes inside, which is the same base as the account emails.
type Mailer interface {
	Send(key, language string, to []string, data map[string]string) error
	SendAsync(key, language string, to []string, data map[string]string)
	Link(path string) string
}

// Configuration is what this module needs from `settings`: the prefix and the distribution.
//
// It is read **on every new ticket** and not at startup: the Administrator can change the prefix or
// turn distribution off without restarting anything.
type Configuration interface {
	TicketSettings() (TicketSettings, error)
}

type GlobalLanguage interface {
	Language() (string, error)
}

// TimeZoneProvider is the installation time zone, used by generated PDFs and QR stamps.
type TimeZoneProvider interface {
	TimeZone() string
}

// StoryLogoProvider is the installation logo used in generated story PDFs.
type StoryLogoProvider interface {
	LogoForPDF() ([]byte, error)
}

// WritingAssistant is the ai module's generator as seen from tickets. Tickets keeps the permission and
// the case data; the engine only receives the minimum context already authorized.
type WritingAssistant interface {
	Configured() bool
	ImproveDraft(draft, previousSuggestion, recipient, ticketType, language string) (WritingSuggestion, error)
}

type WritingSuggestion struct {
	Text string
}

type Capabilities struct {
	AIWriting         bool
	CanComment        bool
	CanEdit           bool
	CanAssign         bool
	CanChangeState    bool
	CanChangePriority bool
	CanManageTags     bool
}

// TicketSettings is the tickets configuration, as this module needs it.
type SLAConfig struct {
	Hours   int
	Notice1 int
	Notice2 int
}

type TicketSettings struct {
	NumberPrefix            string
	MainAssignment          string
	MainNotification        string
	InternalAssignment      string
	InternalNotification    string
	DevelopmentAssignment   string
	DevelopmentNotification string
	SLA                     map[string]SLAConfig
}

// The configuration values, which are the same ones the database accepts.
const (
	AssignmentNone       = "none"
	AssignmentRoundRobin = "round_robin"

	NotifyNobody    = "nobody"
	NotifyWholeTeam = "whole_team"
	NotifyAssigned  = "assignee"
)

// Ticket is a ticket —main or internal— with what is needed to render it.
//
// Internal tickets **do not repeat anything from the main ticket** (docs/modules/tickets.md, section 2.1): their subject and
// description are the main ticket's, and here they travel already resolved so the screen does not have to
// cross anything.
func idOfCategoryPtr(c repositories.TicketCategory, there_is bool) *int64 {
	if !there_is {
		return nil
	}
	id := c.ID
	return &id
}

type Ticket struct {
	ID       int64
	Number   string
	Internal bool

	// RequestType is incident or development. On an internal ticket it is read from the main ticket.
	RequestType string
	// PreviousTicket and ReclassifiedTo link the reclassification chain.
	PreviousTicket *TicketLink
	ReclassifiedTo *TicketLink

	Subject     string
	Description string
	State       string
	Priority    string

	// **The category and tags are the case's** (docs/modules/tickets.md, decision 67): they are stored
	// on the main ticket and **the internal ticket inherits them when read**, as it inherits the subject.
	Category *Category
	// SLA contains the countdown of an Incident main ticket.
	SLA *SLAStatus
	// Subcategory is the second level of the classification. Nil when the category has no
	// subcategories; the internal ticket inherits the main ticket's.
	Subcategory *Subcategory
	Tags        []string

	// EscalationReason is the escalation reason. Only on internal tickets.
	EscalationReason string
	// Parent is the main ticket's number, on internal tickets.
	Parent string
	// Child is the internal ticket's number, on main tickets that have one.
	Child string

	Requester *auth.Account
	CreatedBy *auth.Account
	Assignee  *auth.Account

	SubjectEditedAt     *time.Time
	DescriptionEditedAt *time.Time
	ResolvedAt          *time.Time
	ClosedAt            *time.Time
	// ResolutionKind is the resolved internal ticket's result: work, returned, or main_closure.
	ResolutionKind string
	CreatedAt      time.Time
	UpdatedAt      time.Time

	// Summary are the two fields written by the AI engine: the **reason** and the **last action**
	// (docs/modules/ai.md). If the engine is not there, they are empty and carry their state.
	Summary Summaries
}

// The resolution results of an internal ticket.
const (
	ResolutionTrabajo    = "work"
	ResolutionReturned   = "returned"
	ResolutionCierreMain = "main_closure"
)

// TicketLink is the minimal reference to another linked ticket.
type TicketLink struct {
	ID     int64
	Number string
}

// Comment is a conversation comment.
type Comment struct {
	ID         int64
	Author     *auth.Account
	Body       string
	Visibility string
	Edited     bool
	Deleted    bool
	CreatedAt  time.Time
}

// Attachment is an attachment. The file does not travel here: this is what the screen shows.
type Attachment struct {
	ID          int64
	Filename    string
	ContentType string
	Size        int64
	// CommentID says whether it goes with a comment or with the initial description.
	CommentID  *int64
	UploadedBy *auth.Account
	CreatedAt  time.Time
}

// HistoryEntry is what the system did, for the timeline.
type HistoryEntry struct {
	ID        int64
	Event     string
	FromState string
	ToState   string
	Detail    string
	// A nil Actor is “the system did it”.
	Actor     *auth.Account
	CreatedAt time.Time
}

// Observer is a ticket observer: the person and who added them.
//
// **Being an observer grants no permissions** (docs/modules/tickets.md, decision 60): it only makes the ticket
// be in their inbox. That is why there is nothing about the ticket here, only who follows it and since when.
type Observer struct {
	ID        int64
	Account   *auth.Account
	AddedBy   *auth.Account
	CreatedAt time.Time
}

// Detail is a ticket with everything hanging from it.
type Detail struct {
	Ticket      Ticket
	Comments    []Comment
	Attachments []Attachment
	History     []HistoryEntry
	// Observers only travels in the view: in paginated lists it would be one query per page for a
	// datum not used there (docs/modules/tickets.md, section 5).
	Observers    []Observer
	Capabilities Capabilities
}

// Page is an inbox page.
type Page struct {
	Tickets []Ticket
	Total   int64
	Page    int
	PerPage int
}

// Service is the module.
type Service struct {
	tickets      *repositories.TicketRepository
	conversation *repositories.ConversationRepository
	stories      *repositories.StoryRepository
	// categories is the category catalog and the tags: it is declared through an interface so that the
	// service tests can fake it without a database, like `Accounts`.
	categories Catalog
	accounts   Accounts
	mailer     Mailer
	config     Configuration
	language   GlobalLanguage
	timeZone   TimeZoneProvider
	logo       StoryLogoProvider
	// insights is the AI engine, and **it can be nil**: without it the two summaries remain without text
	// and everything else works the same (docs/modules/ai.md, decision 2).
	insights          Insights
	writing           WritingAssistant
	filesPath         string
	attachmentScanner AttachmentScanner
	now               func() time.Time
}

type AttachmentScanner interface{ Scan(io.Reader) error }

func (s *Service) SetAttachmentScanner(scanner AttachmentScanner) { s.attachmentScanner = scanner }

// NewService builds the service.
func NewService(
	tickets *repositories.TicketRepository,
	conversation *repositories.ConversationRepository,
	categories Catalog,
	filesPath string,
) *Service {
	return &Service{
		tickets:      tickets,
		conversation: conversation,
		categories:   categories,
		filesPath:    filesPath,
		now:          time.Now,
	}
}

// SetAccounts connects the accounts module, from which the shift technicians and names come.
func (s *Service) SetAccounts(accounts Accounts) { s.accounts = accounts }

// SetMailer connects mail: the seven notices go out through here.
func (s *Service) SetMailer(mailer Mailer) { s.mailer = mailer }

// SetConfiguration connects the installation configuration: the prefix and the distribution.
func (s *Service) SetConfiguration(config Configuration) { s.config = config }

func (s *Service) SetGlobalLanguage(language GlobalLanguage) { s.language = language }

// SetTimeZone connects the installation time zone used by generated PDFs and QR stamps.
func (s *Service) SetTimeZone(timeZone TimeZoneProvider) { s.timeZone = timeZone }

// SetStoryLogo connects the installation logo used by generated story PDFs.
func (s *Service) SetStoryLogo(logo StoryLogoProvider) { s.logo = logo }

// SetStories connects the story repository. Tests that do not exercise stories can leave it nil.
func (s *Service) SetStories(stories *repositories.StoryRepository) { s.stories = stories }

func (s *Service) SetWritingAssistant(writing WritingAssistant) { s.writing = writing }

// isSuyo says whether the ticket belongs to that person: it is what makes a user see “their own”.
func isSuyo(actor auth.Identity, ticket Ticket) bool {
	return ticket.Requester != nil && ticket.Requester.ID == actor.ID
}

// canView applies the matrix (docs/users-and-permissions.md, section 3).
//
// **The user only sees their own and never an internal ticket**: that is the read rule, and that is why it lives here
// and not in the route, which does not know whose each ticket is.
func canView(actor auth.Identity, ticket Ticket) bool {
	if actor.IsAdministrator() {
		return true
	}
	if ticket.RequestType == "development" && !ticket.Internal {
		switch actor.Role {
		case auth.RoleAdministrator, auth.RoleSupport, auth.RoleDevelopment:
			return true
		case auth.RoleUser:
			return isSuyo(actor, ticket)
		default:
			return false
		}
	}
	switch actor.Role {
	case auth.RoleAdministrator, auth.RoleSupport, auth.RoleDevelopment:
		return true
	default:
		return !ticket.Internal && isSuyo(actor, ticket)
	}
}

// canComment: “if you can comment on a ticket, you can attach to it”.
//
// Read-only access is still read-only with comments: Support sees the internal Incident and
// Development tickets without editing them, and Development sees the Incident main ticket without
// editing it. Everyone operational can comment, and that is the only write those cases allow.
func canComment(actor auth.Identity, ticket Ticket) bool {
	if actor.IsAdministrator() {
		return true
	}
	if ticket.Internal {
		return actor.Role == auth.RoleSupport || actor.Role == auth.RoleDevelopment
	}
	if actor.Role == auth.RoleSupport || actor.Role == auth.RoleDevelopment {
		return true
	}
	return actor.Role == auth.RoleUser && isSuyo(actor, ticket)
}

// canEdit: the subject and description belong to the requester and to the team that owns the flow.
func canEdit(actor auth.Identity, ticket Ticket) bool {
	if ticket.Internal {
		return false
	}
	if actor.IsAdministrator() {
		return true
	}
	if ticket.RequestType == "development" {
		return actor.Role == auth.RoleDevelopment || (actor.Role == auth.RoleUser && isSuyo(actor, ticket))
	}

	switch actor.Role {
	case auth.RoleSupport:
		return true
	case auth.RoleUser:
		return isSuyo(actor, ticket)
	default:
		return false
	}
}

// canChangePriority follows the same ownership as editing: Support on the Incident main ticket and
// Development on the internal Incident and Development tickets. The Administrator can change any.
func canChangePriority(actor auth.Identity, ticket Ticket) bool {
	if actor.IsAdministrator() {
		return true
	}
	if ticket.Internal {
		return actor.Role == auth.RoleDevelopment
	}
	if ticket.RequestType == "development" {
		return actor.Role == auth.RoleDevelopment
	}
	return actor.Role == auth.RoleSupport
}

// canChangeState says whether the ticket can move at all. The exact transition is checked by the
// transition table and by canRelocate; this only drives the UI capability.
func canChangeState(actor auth.Identity, ticket Ticket) bool {
	if actor.IsAdministrator() {
		return true
	}
	if ticket.Internal {
		return actor.Role == auth.RoleDevelopment
	}
	if ticket.RequestType == "development" {
		return actor.Role == auth.RoleDevelopment
	}
	return actor.Role == auth.RoleSupport || (actor.Role == auth.RoleUser && isSuyo(actor, ticket))
}

// canManageTicketTags: the internal ticket allows Development to tag, and the main ticket follows
// editing, plus the Administrator everywhere.
func canManageTicketTags(actor auth.Identity, ticket Ticket) bool {
	if actor.IsAdministrator() {
		return true
	}
	if ticket.Internal {
		return actor.Role == auth.RoleDevelopment
	}
	return canEdit(actor, ticket)
}

func canImproveWriting(actor auth.Identity, ticket Ticket) bool {
	if ticket.State == "closed" || !actor.Can(auth.RoleSupport, auth.RoleDevelopment, auth.RoleAdministrator) {
		return false
	}
	return canEdit(actor, ticket) || canComment(actor, ticket)
}

// capabilitiesOf is the single source the screen uses to decide which controls to show. The
// backend still authorizes every request; these flags are a view of the same rules.
func (s *Service) capabilitiesOf(actor auth.Identity, ticket Ticket) Capabilities {
	return Capabilities{
		AIWriting:         s.capacidadOfWriting(actor, ticket),
		CanComment:        canComment(actor, ticket),
		CanEdit:           canEdit(actor, ticket),
		CanAssign:         s.canAssign(actor, ticket),
		CanChangeState:    canChangeState(actor, ticket),
		CanChangePriority: canChangePriority(actor, ticket),
		CanManageTags:     canManageTicketTags(actor, ticket),
	}
}

func (s *Service) capacidadOfWriting(actor auth.Identity, ticket Ticket) bool {
	return s.writing != nil && s.writing.Configured() && canImproveWriting(actor, ticket)
}

// NormalizeFilters leaves the filters in something the database understands: page from 1 and a page
// limit, so that a request with `perPage=100000` does not take the whole table.
func NormalizeFilters(filters repositories.Filters) repositories.Filters {
	if filters.Page < 1 {
		filters.Page = 1
	}
	if filters.PerPage < 1 || filters.PerPage > 100 {
		filters.PerPage = 25
	}
	valids := make([]string, 0, len(filters.Priorities))
	views := map[string]bool{}
	for _, priority := range filters.Priorities {
		if normalizada, err := normalizePriority(priority); err == nil && !views[normalizada] {
			valids = append(valids, normalizada)
			views[normalizada] = true
		}
	}
	filters.Priorities = valids
	switch filters.Order {
	case "updated", "board":
	default:
		filters.Order = "priority"
	}

	return filters
}

func normalizePriority(value string) (string, error) {
	priority := strings.ToLower(strings.TrimSpace(value))
	if priority == "" {
		return repositories.PriorityMedium, nil
	}
	switch priority {
	case repositories.PriorityLow, repositories.PriorityMedium, repositories.PriorityHigh, repositories.PriorityCritical:
		return priority, nil
	default:
		return "", ErrPriorityUnknown
	}
}
