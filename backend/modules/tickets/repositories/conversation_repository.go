package repositories

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ConversationRepository is what hangs from a ticket: comments, attachments, and history.
//
// The three tables point to **a main ticket or an internal ticket**, so they all begin the same way: one says
// which of the two destinations is wanted and looks it up by that column. It is the price of having two ticket
// tables, and it is paid here and only here (docs/modules/tickets.md, section 2.3).
type ConversationRepository struct {
	db *gorm.DB
}

// NewConversationRepository builds the repository.
func NewConversationRepository(db *gorm.DB) *ConversationRepository {
	return &ConversationRepository{db: db}
}

// Destination says which ticket something belongs to: one of the two, never both.
type Destination struct {
	TicketID         *int64
	InternalTicketID *int64
}

// DestinationOfMain is what hangs from a main ticket.
func DestinationOfMain(ticketID int64) Destination {
	return Destination{TicketID: &ticketID}
}

// DestinationOfInternal is what hangs from an internal ticket.
func DestinationOfInternal(internalID int64) Destination {
	return Destination{InternalTicketID: &internalID}
}

// where applies the destination to a query.
func (d Destination) where(consulta *gorm.DB) *gorm.DB {
	if d.TicketID != nil {
		return consulta.Where("ticket_id = ?", *d.TicketID)
	}

	return consulta.Where("internal_ticket_id = ?", *d.InternalTicketID)
}

// Comments returns the conversation in order, including deleted ones: the one that was deleted still
// counts as having been there.
func (r *ConversationRepository) Comments(destination Destination) ([]Comment, error) {
	return r.CommentsIn(r.db, destination)
}

// CommentsIn is the same, inside a transaction: whoever stores a body and readjusts the
// observers needs to read the thread **with the new body already written** (decision 63).
func (r *ConversationRepository) CommentsIn(tx *gorm.DB, destination Destination) ([]Comment, error) {
	var comments []Comment

	err := destination.where(tx.Model(&Comment{})).Order("created_at ASC").Find(&comments).Error
	if err != nil {
		return nil, err
	}

	return comments, nil
}

// CommentByID looks for a comment.
func (r *ConversationRepository) CommentByID(id int64) (Comment, error) {
	var comment Comment

	result := r.db.Where("id = ?", id).Limit(1).Find(&comment)
	if result.Error != nil {
		return Comment{}, result.Error
	}
	if result.RowsAffected == 0 {
		return Comment{}, ErrCommentNotFound
	}

	return comment, nil
}

// CreateComment writes a comment.
func (r *ConversationRepository) CreateComment(tx *gorm.DB, comment Comment) (Comment, error) {
	if err := tx.Create(&comment).Error; err != nil {
		return Comment{}, err
	}

	return comment, nil
}

// UpdateComment stores a comment's changes: the edited text or the deletion.
func (r *ConversationRepository) UpdateComment(tx *gorm.DB, comment Comment) error {
	return tx.Save(&comment).Error
}

// Attachments returns a ticket's attachments in order.
func (r *ConversationRepository) Attachments(destination Destination) ([]Attachment, error) {
	var attachments []Attachment

	err := destination.where(r.db.Model(&Attachment{})).Order("created_at ASC").Find(&attachments).Error
	if err != nil {
		return nil, err
	}

	return attachments, nil
}

// AttachmentByID looks for an attachment.
func (r *ConversationRepository) AttachmentByID(id int64) (Attachment, error) {
	var attachment Attachment

	result := r.db.Where("id = ?", id).Limit(1).Find(&attachment)
	if result.Error != nil {
		return Attachment{}, result.Error
	}
	if result.RowsAffected == 0 {
		return Attachment{}, ErrAttachmentNotFound
	}

	return attachment, nil
}

// CreateAttachment stores an attachment.
func (r *ConversationRepository) CreateAttachment(tx *gorm.DB, attachment Attachment) (Attachment, error) {
	if err := tx.Create(&attachment).Error; err != nil {
		return Attachment{}, err
	}

	return attachment, nil
}

// History returns what the system did, in order.
func (r *ConversationRepository) History(destination Destination) ([]HistoryEntry, error) {
	var history []HistoryEntry

	err := destination.where(r.db.Model(&HistoryEntry{})).Order("created_at ASC").Find(&history).Error
	if err != nil {
		return nil, err
	}

	return history, nil
}

// AddHistory records what just happened.
//
// It always goes inside the change's transaction: a state change without its history entry
// is a story that cannot be told, and it cannot be left halfway.
func (r *ConversationRepository) AddHistory(tx *gorm.DB, input HistoryEntry) error {
	return tx.Create(&input).Error
}

// Anotar is the AddHistory shortcut with half the fields.
func Anotar(destination Destination, actorID *int64, event, from, to, detail string) HistoryEntry {
	input := HistoryEntry{
		TicketID:         destination.TicketID,
		InternalTicketID: destination.InternalTicketID,
		ActorID:          actorID,
		Event:            event,
		CreatedAt:        time.Now(),
	}

	if from != "" {
		input.FromState = &from
	}
	if to != "" {
		input.ToState = &to
	}
	if detail != "" {
		input.Detail = &detail
	}

	return input
}

// Observers returns a thread's observers, in arrival order.
func (r *ConversationRepository) Observers(tx *gorm.DB, destination Destination) ([]TicketObserver, error) {
	var observers []TicketObserver

	err := destination.where(tx.Model(&TicketObserver{})).Order("created_at ASC").Find(&observers).Error
	if err != nil {
		return nil, err
	}

	return observers, nil
}

// AddObserver adds an observer **and does not fail if they were already there**: mentioning the same
// person twice does not put them twice (docs/modules/tickets.md, section 2.3.1).
//
// **It returns whether it really added them**: `false` means they already observed the thread. Whoever calls it
// needs it to avoid leaving the same history entry twice —the history counts what happened,
// and nothing happened—.
//
// The `ON CONFLICT DO NOTHING` without a target covers the **two partial unique indexes** —the main ticket's
// and the internal ticket's— without having to say which one, which is what makes idempotency not
// depend on getting the column right.
func (r *ConversationRepository) AddObserver(tx *gorm.DB, observer TicketObserver) (bool, error) {
	result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&observer)
	if result.Error != nil {
		return false, result.Error
	}

	// Zero rows touched means the unique conflict let it through: it was already there.
	return result.RowsAffected > 0, nil
}

// RemoveObserver removes a person from a thread's observers and says how many rows there were.
//
// **It really deletes**: there is no deletion mark. Removing an observer is removing them, and what remains
// —that they were removed, by whom, and when— is in the history (docs/modules/tickets.md, section 2.3.1).
func (r *ConversationRepository) RemoveObserver(tx *gorm.DB, accountID int64, destination Destination) (int64, error) {
	consulta := destination.where(tx.Model(&TicketObserver{})).Where("account_id = ?", accountID)

	result := consulta.Delete(&TicketObserver{})
	if result.Error != nil {
		return 0, result.Error
	}

	return result.RowsAffected, nil
}
