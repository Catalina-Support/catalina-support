package repositories

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// StoryRepository reads and writes user stories and their signed PDF evidence.
type StoryRepository struct {
	db *gorm.DB
}

// NewStoryRepository builds the repository.
func NewStoryRepository(db *gorm.DB) *StoryRepository {
	return &StoryRepository{db: db}
}

// DB leaves the connection to whoever needs a transaction spanning more than one table.
func (r *StoryRepository) DB() *gorm.DB { return r.db }

// StoryProgress is the done/total count of a ticket's stories. It is what the Kanban card shows.
type StoryProgress struct {
	Done  int `gorm:"column:done"`
	Total int `gorm:"column:total"`
}

// ListByTicket returns the stories of a ticket in their stable order.
func (r *StoryRepository) ListByTicket(ticketID int64) ([]Story, error) {
	var stories []Story

	err := r.db.Where("ticket_id = ?", ticketID).Order("id ASC").Find(&stories).Error
	if err != nil {
		return nil, err
	}

	return stories, nil
}

// StoryByID finds one story.
func (r *StoryRepository) StoryByID(id int64) (Story, error) {
	return r.storyByID(r.db, id, false)
}

// StoryForUpdate locks a story for the rest of the transaction.
func (r *StoryRepository) StoryForUpdate(tx *gorm.DB, id int64) (Story, error) {
	return r.storyByID(tx, id, true)
}

func (r *StoryRepository) storyByID(db *gorm.DB, id int64, lock bool) (Story, error) {
	var story Story

	query := db.Where("id = ?", id).Limit(1)
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}

	result := query.Find(&story)
	if result.Error != nil {
		return Story{}, result.Error
	}
	if result.RowsAffected == 0 {
		return Story{}, ErrStoryNotFound
	}

	return story, nil
}

// NextSequence returns the next per-ticket story sequence.
func (r *StoryRepository) NextSequence(tx *gorm.DB, ticketID int64) (int, error) {
	var last int
	if err := tx.Raw(
		`SELECT GREATEST(
			COALESCE((SELECT last_sequence FROM ticket_story_counters WHERE ticket_id = ?), 0),
			COALESCE((SELECT MAX(sequence) FROM ticket_stories WHERE ticket_id = ?), 0)
		)`, ticketID, ticketID,
	).Scan(&last).Error; err != nil {
		return 0, err
	}

	next := last + 1
	if err := tx.Exec(
		`INSERT INTO ticket_story_counters (ticket_id, last_sequence) VALUES (?, ?)
		 ON CONFLICT (ticket_id) DO UPDATE SET last_sequence = EXCLUDED.last_sequence`,
		ticketID, next,
	).Error; err != nil {
		return 0, err
	}

	return next, nil
}

// CreateStory inserts a story.
func (r *StoryRepository) CreateStory(tx *gorm.DB, story *Story) error {
	return tx.Create(story).Error
}

// SaveStory stores a story's content, done flag and audit columns.
func (r *StoryRepository) SaveStory(tx *gorm.DB, story *Story) error {
	return tx.Save(story).Error
}

// DeleteStory removes a story row. The service checks that it has no evidence first.
func (r *StoryRepository) DeleteStory(tx *gorm.DB, id int64) error {
	return tx.Delete(&Story{}, id).Error
}

// DocumentsByStoryIDs returns every document version of the stories, in story and version order.
func (r *StoryRepository) DocumentsByStoryIDs(storyIDs []int64) ([]StoryDocument, error) {
	if len(storyIDs) == 0 {
		return nil, nil
	}

	var documents []StoryDocument

	err := r.db.Where("story_id IN ?", storyIDs).Order("story_id ASC, version ASC").Find(&documents).Error
	if err != nil {
		return nil, err
	}

	return documents, nil
}

// LatestDocument returns the current document version, if any.
func (r *StoryRepository) LatestDocument(tx *gorm.DB, storyID int64) (StoryDocument, bool, error) {
	var document StoryDocument

	result := tx.Where("story_id = ?", storyID).Order("version DESC").Limit(1).Find(&document)
	if result.Error != nil {
		return StoryDocument{}, false, result.Error
	}
	if result.RowsAffected == 0 {
		return StoryDocument{}, false, nil
	}

	return document, true, nil
}

// CreateDocument inserts a document version.
func (r *StoryRepository) CreateDocument(tx *gorm.DB, document *StoryDocument) error {
	return tx.Create(document).Error
}

// DocumentByID finds one document version.
func (r *StoryRepository) DocumentByID(id int64) (StoryDocument, error) {
	var document StoryDocument

	result := r.db.Where("id = ?", id).Limit(1).Find(&document)
	if result.Error != nil {
		return StoryDocument{}, result.Error
	}
	if result.RowsAffected == 0 {
		return StoryDocument{}, ErrStoryDocumentNotFound
	}

	return document, nil
}

// SignaturesByDocumentIDs returns every signature of the documents, including revoked ones.
func (r *StoryRepository) SignaturesByDocumentIDs(documentIDs []int64) ([]StorySignature, error) {
	if len(documentIDs) == 0 {
		return nil, nil
	}

	var signatures []StorySignature

	err := r.db.Where("document_id IN ?", documentIDs).Order("document_id ASC, signed_at ASC, id ASC").Find(&signatures).Error
	if err != nil {
		return nil, err
	}

	return signatures, nil
}

// CurrentSignatures returns the signatures still in force for one document.
func (r *StoryRepository) CurrentSignatures(tx *gorm.DB, documentID int64) ([]StorySignature, error) {
	var signatures []StorySignature

	err := tx.Where("document_id = ? AND revoked_at IS NULL", documentID).
		Order("signed_at ASC, id ASC").
		Find(&signatures).Error
	if err != nil {
		return nil, err
	}

	return signatures, nil
}

// CreateSignature inserts one signature.
func (r *StoryRepository) CreateSignature(tx *gorm.DB, signature *StorySignature) error {
	return tx.Create(signature).Error
}

// SignatureByID finds one signature.
func (r *StoryRepository) SignatureByID(id int64) (StorySignature, error) {
	var signature StorySignature

	result := r.db.Where("id = ?", id).Limit(1).Find(&signature)
	if result.Error != nil {
		return StorySignature{}, result.Error
	}
	if result.RowsAffected == 0 {
		return StorySignature{}, ErrStorySignatureNotFound
	}

	return signature, nil
}

// RevokeCurrentSignatures marks every current signature of a story as revoked. It returns how many
// rows changed. The signed PDFs and the rows themselves stay in place.
func (r *StoryRepository) RevokeCurrentSignatures(tx *gorm.DB, storyID int64, at time.Time, byID *int64, comment string) (int64, error) {
	documents := tx.Model(&StoryDocument{}).Select("id").Where("story_id = ?", storyID)
	result := tx.Model(&StorySignature{}).
		Where("revoked_at IS NULL AND document_id IN (?)", documents).
		Updates(map[string]any{
			"revoked_at":         at,
			"revoked_by_id":      byID,
			"revocation_comment": comment,
		})

	return result.RowsAffected, result.Error
}

// HasCurrentSignatures says whether the story has a signature still in force.
func (r *StoryRepository) HasCurrentSignatures(tx *gorm.DB, storyID int64) (bool, error) {
	documents := tx.Model(&StoryDocument{}).Select("id").Where("story_id = ?", storyID)
	var count int64

	err := tx.Model(&StorySignature{}).
		Where("revoked_at IS NULL AND document_id IN (?)", documents).
		Count(&count).Error
	if err != nil {
		return false, err
	}

	return count > 0, nil
}

// HasAnyDocument says whether the story was ever prepared for signature.
func (r *StoryRepository) HasAnyDocument(tx *gorm.DB, storyID int64) (bool, error) {
	var count int64

	err := tx.Model(&StoryDocument{}).Where("story_id = ?", storyID).Count(&count).Error
	if err != nil {
		return false, err
	}

	return count > 0, nil
}

// HasAnySignature says whether the story ever had a signature, current or revoked.
func (r *StoryRepository) HasAnySignature(tx *gorm.DB, storyID int64) (bool, error) {
	documents := tx.Model(&StoryDocument{}).Select("id").Where("story_id = ?", storyID)
	var count int64

	err := tx.Model(&StorySignature{}).Where("document_id IN (?)", documents).Count(&count).Error
	if err != nil {
		return false, err
	}

	return count > 0, nil
}

// Progress returns the done/total count for the requested ticket numbers. Tickets without stories
// do not appear in the map.
func (r *StoryRepository) Progress(numbers []string) (map[string]StoryProgress, error) {
	if len(numbers) == 0 {
		return map[string]StoryProgress{}, nil
	}

	var rows []struct {
		Number string `gorm:"column:number"`
		Done   int    `gorm:"column:done"`
		Total  int    `gorm:"column:total"`
	}

	err := r.db.Raw(`
		SELECT t.number AS number,
		       COUNT(s.id) FILTER (WHERE s.done) AS done,
		       COUNT(s.id) AS total
		FROM tickets t
		JOIN ticket_stories s ON s.ticket_id = t.id
		WHERE t.number IN ?
		GROUP BY t.number
	`, numbers).Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	progress := make(map[string]StoryProgress, len(rows))
	for _, row := range rows {
		progress[row.Number] = StoryProgress{Done: row.Done, Total: row.Total}
	}

	return progress, nil
}
