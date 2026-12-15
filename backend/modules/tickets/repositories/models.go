// Package repositories is the tickets module's data access: the two ticket types and what
// hangs from them (docs/modules/tickets.md, section 2).
package repositories

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// Data access errors. The service translates them into API keys.
var (
	ErrTicketNotFound         = errors.New("tickets.notFound")
	ErrCommentNotFound        = errors.New("tickets.comment.notFound")
	ErrAttachmentNotFound     = errors.New("tickets.attachment.notFound")
	ErrObserverNotFound       = errors.New("tickets.observer.notFound")
	ErrCategoryNotFound       = errors.New("tickets.category.notFound")
	ErrCategoryDuplicate      = errors.New("tickets.category.duplicate")
	ErrSubcategoryNotFound    = errors.New("tickets.subcategory.notFound")
	ErrSubcategoryDuplicate   = errors.New("tickets.subcategory.duplicate")
	ErrTagNotFound            = errors.New("tickets.tag.notFound")
	ErrTagDuplicate           = errors.New("tickets.tag.duplicate")
	ErrStoryNotFound          = errors.New("tickets.story.notFound")
	ErrStoryDocumentNotFound  = errors.New("tickets.story.document.notFound")
	ErrStorySignatureNotFound = errors.New("tickets.story.signature.notFound")
)

// Ticket is a main ticket.
type Ticket struct {
	ID                 int64      `gorm:"primaryKey"`
	Number             string     `gorm:"column:number"`
	RequestType        string     `gorm:"column:request_type"`
	PreviousTicketID   *int64     `gorm:"column:previous_ticket_id"`
	NumberYear         int        `gorm:"column:number_year"`
	NumberSeq          int        `gorm:"column:number_seq"`
	Subject            string     `gorm:"column:subject"`
	Description        string     `gorm:"column:description"`
	State              string     `gorm:"column:state"`
	Priority           string     `gorm:"column:priority"`
	CriticalNotifiedAt *time.Time `gorm:"column:critical_notified_at"`
	// The category is mandatory on both types; on Development it must carry the development mark.
	CategoryID *int64 `gorm:"column:category_id"`
	// The subcategory is optional: nil when the category has no subcategories. The composite
	// foreign key guarantees that it belongs to `CategoryID` (docs/modules/tickets.md, section 2.3.2).
	SubcategoryID *int64 `gorm:"column:subcategory_id"`
	RequesterID   int64  `gorm:"column:requester_id"`
	CreatedByID   int64  `gorm:"column:created_by_id"`
	// Nil only if there was no active technician at distribution time.
	AssigneeID *int64 `gorm:"column:assignee_id"`
	// One mark per field: it says **what** was edited, without having to read the history.
	SubjectEditedAt     *time.Time `gorm:"column:subject_edited_at"`
	DescriptionEditedAt *time.Time `gorm:"column:description_edited_at"`
	ResolvedAt          *time.Time `gorm:"column:resolved_at"`
	ClosedAt            *time.Time `gorm:"column:closed_at"`
	CreatedAt           time.Time  `gorm:"column:created_at"`
	UpdatedAt           time.Time  `gorm:"column:updated_at"`
}

// TableName fixes the table name, which is not inferred from the type.
func (Ticket) TableName() string { return "tickets" }

// InternalTicket is an internal ticket: one per main ticket, and its content is the escalation reason.
type InternalTicket struct {
	ID               int64      `gorm:"primaryKey"`
	TicketID         int64      `gorm:"column:ticket_id"`
	Number           string     `gorm:"column:number"`
	State            string     `gorm:"column:state"`
	EscalationReason string     `gorm:"column:escalation_reason"`
	CreatedByID      int64      `gorm:"column:created_by_id"`
	AssigneeID       *int64     `gorm:"column:assignee_id"`
	ResolvedAt       *time.Time `gorm:"column:resolved_at"`
	ClosedAt         *time.Time `gorm:"column:closed_at"`
	ResolutionKind   *string    `gorm:"column:resolution_kind"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	UpdatedAt        time.Time  `gorm:"column:updated_at"`
}

// TableName fixes the table name, which is not inferred from the type.
func (InternalTicket) TableName() string { return "internal_tickets" }

// Comment is a comment, from a main or an internal ticket: exactly one of the two.
type Comment struct {
	ID               int64  `gorm:"primaryKey"`
	TicketID         *int64 `gorm:"column:ticket_id"`
	InternalTicketID *int64 `gorm:"column:internal_ticket_id"`
	AuthorID         int64  `gorm:"column:author_id"`
	Visibility       string `gorm:"column:visibility"`
	// Empty when the comment is deleted: the text is really emptied.
	Body      string     `gorm:"column:body"`
	EditedAt  *time.Time `gorm:"column:edited_at"`
	DeletedAt *time.Time `gorm:"column:deleted_at"`
	CreatedAt time.Time  `gorm:"column:created_at"`
}

// TableName fixes the table name, which is not inferred from the type.
func (Comment) TableName() string { return "ticket_comments" }

// Attachment is an attachment. The file lives on disk; here is what is needed to serve it.
type Attachment struct {
	ID               int64  `gorm:"primaryKey"`
	TicketID         *int64 `gorm:"column:ticket_id"`
	InternalTicketID *int64 `gorm:"column:internal_ticket_id"`
	// Nil when the attachment goes in the initial description and not in a comment.
	CommentID    *int64    `gorm:"column:comment_id"`
	UploadedByID int64     `gorm:"column:uploaded_by_id"`
	Filename     string    `gorm:"column:filename"`
	StoredName   string    `gorm:"column:stored_name"`
	ContentType  string    `gorm:"column:content_type"`
	SizeBytes    int64     `gorm:"column:size_bytes"`
	CreatedAt    time.Time `gorm:"column:created_at"`
}

// TableName fixes the table name, which is not inferred from the type.
func (Attachment) TableName() string { return "ticket_attachments" }

// HistoryEntry is what the system did. Nobody writes it by hand: each transition generates it.
type HistoryEntry struct {
	ID               int64  `gorm:"primaryKey"`
	TicketID         *int64 `gorm:"column:ticket_id"`
	InternalTicketID *int64 `gorm:"column:internal_ticket_id"`
	CommentID        *int64 `gorm:"column:comment_id"`
	// Nil when the system did it.
	ActorID   *int64    `gorm:"column:actor_id"`
	Event     string    `gorm:"column:event"`
	FromState *string   `gorm:"column:from_state"`
	ToState   *string   `gorm:"column:to_state"`
	Detail    *string   `gorm:"column:detail"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

// TableName fixes the table name, which is not inferred from the type.
func (HistoryEntry) TableName() string { return "ticket_history" }

// TicketObserver is an observer: **who follows the ticket without handling it**, which is not the same as the
// assignee (docs/modules/tickets.md, section 2.3.1). It lives in its table and is not inferred from the text on
// the fly, because **any technician or developer can remove an observer** and whoever
// removes them is not the author of the comment that named them (decision 63).
type TicketObserver struct {
	ID int64 `gorm:"primaryKey"`
	// One of the two, and only one: each thread has its observers, like its comments.
	TicketID         *int64 `gorm:"column:ticket_id"`
	InternalTicketID *int64 `gorm:"column:internal_ticket_id"`
	// The account that observes, and who added it —the author of the mention—.
	AccountID int64     `gorm:"column:account_id"`
	AddedByID int64     `gorm:"column:added_by_id"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

// TableName fixes the table name, which is not inferred from the type.
func (TicketObserver) TableName() string { return "ticket_observers" }

// TicketCategory is a catalog category: **the “what it is” of a ticket**
// (docs/modules/tickets.md, section 2.3.2). Retiring a category means deactivating it, not deleting it, and that is why
// the row keeps its mark and the tickets that have it keep it (decision 66).
type TicketCategory struct {
	ID   int64  `gorm:"primaryKey"`
	Name string `gorm:"column:name"`
	// DevelopmentOnly hides the category from the creation of a main Incident ticket.
	DevelopmentOnly bool `gorm:"column:development_only"`
	// The name in lowercase and without accents: unique, and what prevents “Red” and “red” in the same catalog.
	Normalized string `gorm:"column:normalized"`
	// Retired means it stops being offered; the tickets that have it still show it.
	Active bool `gorm:"column:active"`
	// Nil on the factory category (“General”), which nobody creates.
	CreatedByID *int64    `gorm:"column:created_by_id"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	// When it was retired. Reactivating it clears it.
	DeactivatedAt *time.Time `gorm:"column:deactivated_at"`
}

// TableName fixes the table name, which is not inferred from the type.
func (TicketCategory) TableName() string { return "ticket_categories" }

// TicketSubcategory is a catalog subcategory: **the second level of a ticket's “what it is”**
// (docs/modules/tickets.md, section 2.3.2). It hangs from a category; a category without subcategories
// is valid. Retiring a subcategory means deactivating it, not deleting it.
type TicketSubcategory struct {
	ID         int64  `gorm:"primaryKey"`
	CategoryID int64  `gorm:"column:category_id"`
	Name       string `gorm:"column:name"`
	// The name in lowercase and without accents: unique within its category.
	Normalized string `gorm:"column:normalized"`
	// Retired means it stops being offered; the tickets that have it still show it.
	Active bool `gorm:"column:active"`
	// Nil when nobody created it (sample data).
	CreatedByID *int64    `gorm:"column:created_by_id"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	// When it was retired. Reactivating it clears it.
	DeactivatedAt *time.Time `gorm:"column:deactivated_at"`
}

// TableName fixes the table name, which is not inferred from the type.
func (TicketSubcategory) TableName() string { return "ticket_subcategories" }

// TicketTagName is a **catalog** tag: the name lives here and not in the tickets, so that
// a tag can exist without any ticket carrying it and so that renaming it applies to all those that
// carry it (docs/modules/tickets.md, decision 72). It is the single source of truth for the name.
type TicketTagName struct {
	ID int64 `gorm:"primaryKey"`
	// The name as it is read. Normalizing a tag already leaves it lowercase and hyphenated
	// , so today it matches `normalized`; the column exists to always compare the same way.
	Tag string `gorm:"column:tag"`
	// In lowercase and without accents: unique, and what prevents `red-wifi` and `Red-Wifi` in the catalog.
	Normalized string `gorm:"column:normalized"`
	// The system category that owns the tag. It is never null.
	CategoryID *int64 `gorm:"column:category_id"`
	// **Nil can remain**: a tag can exist without anyone having created it by hand.
	CreatedByID *int64    `gorm:"column:created_by_id"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

// TableName fixes the table name, which is not inferred from the type.
func (TicketTagName) TableName() string { return "ticket_tag_names" }

// TicketTag is **which ticket carries which tag**: only the foreign key to the catalog, because the name
// lives there (docs/modules/tickets.md, decision 72).
type TicketTag struct {
	ID       int64 `gorm:"primaryKey"`
	TicketID int64 `gorm:"column:ticket_id"`
	TagID    int64 `gorm:"column:tag_id"`
	// Who put it on the ticket. It is a real account: setting a tag is someone's decision.
	CreatedByID int64     `gorm:"column:created_by_id"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

// TableName fixes the table name, which is not inferred from the type.
func (TicketTag) TableName() string { return "ticket_tags" }

// NumberCounter is the last number issued in a year.
type NumberCounter struct {
	Year       int `gorm:"primaryKey"`
	LastNumber int `gorm:"column:last_number"`
}

// TableName fixes the table name, which is not inferred from the type.
func (NumberCounter) TableName() string { return "ticket_number_counters" }

// TicketRepository reads and writes tickets and their numbering.
type TicketRepository struct {
	db *gorm.DB
}

// NewTicketRepository builds the repository.
func NewTicketRepository(db *gorm.DB) *TicketRepository {
	return &TicketRepository{db: db}
}

// DB leaves the connection to whoever needs a transaction spanning more than one table.
func (r *TicketRepository) DB() *gorm.DB { return r.db }

// TicketType is one of the configurable request types.
type TicketType struct {
	Code      string    `gorm:"primaryKey;column:code"`
	Prefix    string    `gorm:"column:prefix"`
	Active    bool      `gorm:"column:active"`
	IsDefault bool      `gorm:"column:is_default"`
	CreatedAt time.Time `gorm:"column:created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

func (TicketType) TableName() string { return "ticket_types" }

// System is a Development system, with its own tags.

// Story is a user story of a Development ticket. Its content is plain text; `done` is the only
// workflow state. A story is locked while it has any current signature.
type Story struct {
	ID                 int64     `gorm:"primaryKey"`
	TicketID           int64     `gorm:"column:ticket_id"`
	Sequence           int       `gorm:"column:sequence"`
	Title              string    `gorm:"column:title"`
	Role               string    `gorm:"column:role"`
	Want               string    `gorm:"column:want"`
	Reason             string    `gorm:"column:reason"`
	AcceptanceCriteria string    `gorm:"column:acceptance_criteria"`
	Done               bool      `gorm:"column:done"`
	CreatedByID        *int64    `gorm:"column:created_by_id"`
	UpdatedByID        *int64    `gorm:"column:updated_by_id"`
	CreatedAt          time.Time `gorm:"column:created_at"`
	UpdatedAt          time.Time `gorm:"column:updated_at"`
}

// TableName fixes the table name, which is not inferred from the type.
func (Story) TableName() string { return "ticket_stories" }

// StoryDocument is one generated PDF version of a story. It keeps the exact content snapshot
// that the signatures attest to.
type StoryDocument struct {
	ID                int64     `gorm:"primaryKey"`
	StoryID           int64     `gorm:"column:story_id"`
	Version           int       `gorm:"column:version"`
	ContentSnapshot   string    `gorm:"column:content_snapshot"`
	ContentHash       string    `gorm:"column:content_hash"`
	BasePDFStoredName string    `gorm:"column:base_pdf_stored_name"`
	BasePDFHash       string    `gorm:"column:base_pdf_hash"`
	SignaturePage     int       `gorm:"column:signature_page"`
	SignatureTop      float64   `gorm:"column:signature_top"`
	CreatedAt         time.Time `gorm:"column:created_at"`
}

// TableName fixes the table name, which is not inferred from the type.
func (StoryDocument) TableName() string { return "ticket_story_documents" }

// StorySignature is one electronic signature on a story document. `SignedPDFStoredName` is the
// cumulative PDF as of this signature; the second signature contains the first one.
type StorySignature struct {
	ID                    int64      `gorm:"primaryKey"`
	DocumentID            int64      `gorm:"column:document_id"`
	SignerID              int64      `gorm:"column:signer_id"`
	SignerRole            string     `gorm:"column:signer_role"`
	CertificateSubject    string     `gorm:"column:certificate_subject"`
	CertificateIssuer     string     `gorm:"column:certificate_issuer"`
	CertificateSerial     string     `gorm:"column:certificate_serial"`
	CertificateThumbprint string     `gorm:"column:certificate_thumbprint"`
	CertificateValidFrom  time.Time  `gorm:"column:certificate_valid_from"`
	CertificateValidTo    time.Time  `gorm:"column:certificate_valid_to"`
	SignedPDFStoredName   string     `gorm:"column:signed_pdf_stored_name"`
	SignedPDFHash         string     `gorm:"column:signed_pdf_hash"`
	SignedAt              time.Time  `gorm:"column:signed_at"`
	RevokedAt             *time.Time `gorm:"column:revoked_at"`
	RevokedByID           *int64     `gorm:"column:revoked_by_id"`
	RevocationComment     *string    `gorm:"column:revocation_comment"`
}

// TableName fixes the table name, which is not inferred from the type.
func (StorySignature) TableName() string { return "ticket_story_signatures" }
