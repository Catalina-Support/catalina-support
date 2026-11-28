// Package repositories provides data access for the ai module: the table of the two summaries
// written by the AI engine (docs/modules/ai.md, section 4).
//
// **It only writes to `ai_insights`**: this module does not write to anyone else's tables and no
// one writes to its own (docs/modules/ai.md, section 5).
package repositories

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The two fields requested from the engine. They are a closed value and live here so that the
// database and the code say the same thing, like ticket states.
const (
	KindSummary    = "summary"
	KindLastAction = "last_action"
)

const (
	SummaryContextVersion    = 2
	LastActionContextVersion = 2
)

func contextVersion(kind string) int {
	if kind == KindSummary {
		return SummaryContextVersion
	}
	return LastActionContextVersion
}

// The four states of a field.
//
// **The two failures are separate on purpose**: `error` is a response that was not valid —the
// model's fault— and `no_engine` means an engine is configured but does not answer. They do not
// mean the same thing and are not fixed the same way, so they cannot share a state
// (docs/modules/ai.md, decision 8).
const (
	StatePending       = "pending"
	StateReady         = "ready"
	StateError         = "error"
	StateWithoutEngine = "no_engine"
)

// AIInsight is a row of `ai_insights`: **one field of one ticket**, with its two texts.
//
// Columns the database allows to be null use a pointer, as in the rest of the project: that
// distinguishes "there is no text" from "the text is empty", and a `pending` field reads as what
// it is.
type AIInsight struct {
	ID           int64  `gorm:"primaryKey"`
	TicketNumber string `gorm:"column:ticket_number"`
	Kind         string `gorm:"column:kind"`
	State        string `gorm:"column:state"`
	// The two texts, in the same row: the engine returns them together (decision 3).
	TextIs   *string `gorm:"column:text_es"`
	TextIn   *string `gorm:"column:text_en"`
	Text     *string `gorm:"column:text"`
	Language *string `gorm:"column:language"`
	Provider *string `gorm:"column:provider"`
	// The error key (`ai.unavailable` or `ai.invalid`) when the state is not `ready`.
	ErrorKey *string `gorm:"column:error_key"`
	// The model that wrote it: it says what it was generated with.
	Model          *string    `gorm:"column:model"`
	Attempts       int        `gorm:"column:attempts"`
	RequestedAt    time.Time  `gorm:"column:requested_at"`
	GeneratedAt    *time.Time `gorm:"column:generated_at"`
	ContextVersion int        `gorm:"column:context_version"`
	Generation     int64      `gorm:"column:generation"`
	RecoveryCount  int        `gorm:"column:recovery_count"`
	RetryAt        *time.Time `gorm:"column:retry_at"`
}

func (r *AIRepository) SaveResultGlobal(number, kind, text, language, provider, model string, generatedAt time.Time) error {
	version := contextVersion(kind)
	row := AIInsight{TicketNumber: number, Kind: kind, State: StateReady, Text: &text, Language: &language, Provider: &provider, Model: &model, RequestedAt: generatedAt, GeneratedAt: &generatedAt, ContextVersion: version}
	return r.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "ticket_number"}, {Name: "kind"}}, DoUpdates: clause.Assignments(map[string]any{
		"state": StateReady, "text": text, "language": language, "provider": provider, "text_es": nil, "text_en": nil, "error_key": nil, "model": model, "generated_at": generatedAt, "context_version": version,
	})}).Create(&row).Error
}

// TableName fixes the table name, which is not inferred from the type.
func (AIInsight) TableName() string { return "ai_insights" }

// AIRepository reads and writes the engine summaries.
type AIRepository struct {
	db *gorm.DB
}

// NewAIRepository builds the repository.
func NewAIRepository(db *gorm.DB) *AIRepository {
	return &AIRepository{db: db}
}

// MarkPending records the field as `pending` before queueing it.
//
// It is an `INSERT ... ON CONFLICT`, not an `UPDATE`: the field row may not exist yet —this is the
// first time it is requested for that ticket— and requesting it again **rewrites the same row**
// instead of accumulating history, which is what the unique key `(ticket_number, kind)` fixes
// (section 4).
//
// The previous text may be kept in the row as diagnostic data, but it stops being current: the API
// does not deliver it while the state is pending or after an error.
func (r *AIRepository) MarkPending(number, kind string) error {
	_, err := r.MarkPendingWithGeneracion(number, kind)
	return err
}

// MarkPendingWithGeneracion opens a new revision and returns its number. The increment happens in
// the same write that marks the field pending, so two concurrent requests cannot receive the same
// revision.
func (r *AIRepository) MarkPendingWithGeneracion(number, kind string) (int64, error) {
	now := time.Now()
	var generacion int64
	err := r.db.Raw(`
		INSERT INTO ai_insights (ticket_number, kind, state, requested_at, generation, recovery_count)
		VALUES (?, ?, ?, ?, 1, 0)
		ON CONFLICT (ticket_number, kind) DO UPDATE SET
			state = EXCLUDED.state,
			error_key = NULL,
			attempts = 0,
			requested_at = EXCLUDED.requested_at,
			generation = ai_insights.generation + 1,
			recovery_count = 0,
			retry_at = NULL
		RETURNING generation
	`, number, kind, StatePending, now).Scan(&generacion).Error
	return generacion, err
}

// PrepararRecuperacion opens the single deferred cycle, only if the revision that failed is still
// current.
func (r *AIRepository) PrepararRecuperacion(number, kind string, generacion int64, noBefore time.Time) (int64, bool, error) {
	var nueva int64
	result := r.db.Raw(`
		UPDATE ai_insights SET
			state = ?, error_key = NULL, attempts = 0, requested_at = now(),
			generation = generation + 1, recovery_count = 1, retry_at = ?
		WHERE ticket_number = ? AND kind = ? AND generation = ? AND recovery_count = 0
		RETURNING generation
	`, StatePending, noBefore, number, kind, generacion).Scan(&nueva)
	return nueva, result.RowsAffected == 1, result.Error
}

// ErroresToRecuperar returns only errors from the previous contract that have not yet received the
// additional cycle. PrepararRecuperacion atomically decides which one is still current.
func (r *AIRepository) ErrorsToRecover(limit int) ([]AIInsight, error) {
	var filas []AIInsight
	err := r.db.Where("state IN ? AND recovery_count = 0", []string{StateError, StateWithoutEngine}).
		Order("requested_at ASC").Limit(limit).Find(&filas).Error
	return filas, err
}

// SaveResult stores the two texts and leaves the field in `ready`.
//
// Attempts **are not touched** here: `UploadIntentos` handles them, since it is what counts calls to
// the engine, and resetting them to zero on save would erase that count.
func (r *AIRepository) SaveResult(number, kind, is, in, modelo string, generadoIn time.Time) error {
	fila := AIInsight{
		TicketNumber:   number,
		Kind:           kind,
		State:          StateReady,
		TextIs:         &is,
		TextIn:         &in,
		Model:          &modelo,
		RequestedAt:    generadoIn,
		GeneratedAt:    &generadoIn,
		ContextVersion: contextVersion(kind),
	}

	return r.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "ticket_number"}, {Name: "kind"}},
		DoUpdates: clause.Assignments(map[string]any{
			"state":           StateReady,
			"text_es":         is,
			"text_en":         in,
			"error_key":       nil,
			"model":           modelo,
			"generated_at":    generadoIn,
			"context_version": contextVersion(kind),
		}),
	}).Create(&fila).Error
}

func (r *AIRepository) SaveResultIfCurrent(number, kind string, generacion int64, is, in, modelo string, generadoIn time.Time) (bool, error) {
	result := r.db.Model(&AIInsight{}).Where("ticket_number = ? AND kind = ? AND generation = ?", number, kind, generacion).
		Updates(map[string]any{"state": StateReady, "text_es": is, "text_en": in, "error_key": nil, "model": modelo, "generated_at": generadoIn, "context_version": contextVersion(kind), "retry_at": nil})
	return result.RowsAffected == 1, result.Error
}

func (r *AIRepository) SaveResultGlobalSiVigente(number, kind string, generacion int64, text, language, provider, model string, generatedAt time.Time) (bool, error) {
	result := r.db.Model(&AIInsight{}).Where("ticket_number = ? AND kind = ? AND generation = ?", number, kind, generacion).
		Updates(map[string]any{"state": StateReady, "text": text, "language": language, "provider": provider, "text_es": nil, "text_en": nil, "error_key": nil, "model": model, "generated_at": generatedAt, "context_version": contextVersion(kind), "retry_at": nil})
	return result.RowsAffected == 1, result.Error
}

// MarkError leaves the field in `error`: the engine answered, but what it answered is not valid.
func (r *AIRepository) MarkError(number, kind, key string) error {
	return r.markFailure(number, kind, StateError, key)
}

// MarkWithoutEngine leaves the field in `no_engine`: an engine is configured but does not answer.
// It is the state of an installation without an engine and of a downed container, which look the
// same to the reader.
func (r *AIRepository) MarkWithoutEngine(number, kind, key string) error {
	return r.markFailure(number, kind, StateWithoutEngine, key)
}

// UploadIntentos adds one to the field counter.
//
// It is what stops infinite retries: without this number, a downed container would be retried
// forever every time the backend starts (decision 8).
func (r *AIRepository) UploadIntentos(number, kind string) error {
	return r.db.Model(&AIInsight{}).
		Where("ticket_number = ? AND kind = ?", number, kind).
		UpdateColumn("attempts", gorm.Expr("attempts + 1")).Error
}

func (r *AIRepository) UploadAttemptsIfCurrent(number, kind string, generacion int64) (bool, error) {
	result := r.db.Model(&AIInsight{}).
		Where("ticket_number = ? AND kind = ? AND generation = ?", number, kind, generacion).
		UpdateColumn("attempts", gorm.Expr("attempts + 1"))
	return result.RowsAffected == 1, result.Error
}

func (r *AIRepository) MarkFailureIfCurrent(number, kind string, generacion int64, state, key string) (bool, error) {
	result := r.db.Model(&AIInsight{}).
		Where("ticket_number = ? AND kind = ? AND generation = ?", number, kind, generacion).
		Updates(map[string]any{"state": state, "error_key": key, "retry_at": nil})
	return result.RowsAffected == 1, result.Error
}

func (r *AIRepository) CurrentGeneration(number, kind string, generacion int64) (bool, error) {
	var total int64
	err := r.db.Model(&AIInsight{}).
		Where("ticket_number = ? AND kind = ? AND generation = ?", number, kind, generacion).
		Count(&total).Error
	return total == 1, err
}

// ByNumbers fetches the summaries of several tickets **at once**: that is what makes the list render
// with a single query instead of one per row (decision 9).
func (r *AIRepository) ByNumbers(numbers []string) ([]AIInsight, error) {
	if len(numbers) == 0 {
		return nil, nil
	}

	var filas []AIInsight
	if err := r.db.Where("ticket_number IN ?", numbers).Find(&filas).Error; err != nil {
		return nil, err
	}

	return filas, nil
}

// Pending returns the fields left unfinished that can be requested again: the `pending` ones from a
// queue lost when the backend restarted, and the `no_engine` ones that **have not exhausted their
// attempts** (decision 10).
//
// Errors do not come out of here: their single additional cycle is selected separately through
// `ErroresToRecuperar`, which persists `recovery_count` and prevents infinite retries.
//
// The order is by `requested_at`: what has been waiting longest is resumed first.
func (r *AIRepository) Pending(maxIntentos int) ([]AIInsight, error) {
	var filas []AIInsight

	err := r.db.
		Where(
			"state = ? OR (state = ? AND attempts < ?)",
			StatePending, StateWithoutEngine, maxIntentos,
		).
		Order("requested_at ASC").
		Find(&filas).Error
	if err != nil {
		return nil, err
	}

	return filas, nil
}

// LastsActionsDesactualizadas returns a persistent batch of results created with a previous context
// contract. The version changes only when the new result is saved, so a restart picks up again what
// did not finish.
func (r *AIRepository) LastsActionsDesactualizadas(version, limit int) ([]AIInsight, error) {
	var filas []AIInsight
	err := r.db.Where("kind = ? AND context_version < ?", KindLastAction, version).
		Order("requested_at ASC").Limit(limit).Find(&filas).Error
	return filas, err
}

func (r *AIRepository) NumbersWithCurrentInsight(kind string, version int) ([]string, error) {
	var numbers []string
	err := r.db.Model(&AIInsight{}).
		Where("kind = ? AND context_version >= ?", kind, version).
		Pluck("ticket_number", &numbers).Error
	return numbers, err
}

// markFailure records the state and its key while preserving the last valid text. The state makes
// clear that it is out of date and allows a retry without replacing useful information with an
// error.
func (r *AIRepository) markFailure(number, kind, state, key string) error {
	fila := AIInsight{
		TicketNumber: number,
		Kind:         kind,
		State:        state,
		ErrorKey:     &key,
		RequestedAt:  time.Now(),
	}

	return r.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "ticket_number"}, {Name: "kind"}},
		DoUpdates: clause.Assignments(map[string]any{
			"state":     state,
			"error_key": key,
		}),
	}).Create(&fila).Error
}
