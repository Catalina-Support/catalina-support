// Package repositories is the data access for the auth module: the password link tokens.
package repositories

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// The two purposes of a link, which is a closed value in the database.
const (
	PurposeInvitation = "invitation"
	PurposeRecovery   = "recovery"
)

// ErrTokenNotFound is returned when the token is missing: either it never existed, or a newer one
// deleted it.
var ErrTokenNotFound = errors.New("auth.token.used")

// PasswordToken is a password link.
type PasswordToken struct {
	ID        int64      `gorm:"primaryKey"`
	UserID    int64      `gorm:"column:user_id"`
	Purpose   string     `gorm:"column:purpose"`
	TokenHash string     `gorm:"column:token_hash"`
	ExpiresAt time.Time  `gorm:"column:expires_at"`
	UsedAt    *time.Time `gorm:"column:used_at"`
	CreatedBy *int64     `gorm:"column:created_by_id"`
	CreatedAt time.Time  `gorm:"column:created_at"`
}

// TableName fixes the table name, which is not inferred from the type.
func (PasswordToken) TableName() string { return "password_tokens" }

// Expired says whether the link is already past its time.
func (t PasswordToken) Expired(now time.Time) bool { return now.After(t.ExpiresAt) }

// Used says whether the link was already used, which is the same as not being valid.
func (t PasswordToken) Used() bool { return t.UsedAt != nil }

// PasswordTokenRepository reads and writes the links.
type PasswordTokenRepository struct {
	db *gorm.DB
}

// NewPasswordTokenRepository builds the repository.
func NewPasswordTokenRepository(db *gorm.DB) *PasswordTokenRepository {
	return &PasswordTokenRepository{db: db}
}

// Create deletes the previous links for that account and purpose, and stores the new one.
//
// Both things run in a transaction: asking for a new link and ending up with none because the old one
// was deleted and the insert failed would be the worst way to fail. The previous ones are deleted on
// purpose: if someone asks for three emails in a row, only the last one is valid
// (docs/modules/auth.md, section 2).
func (r *PasswordTokenRepository) Create(token *PasswordToken) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ? AND purpose = ?", token.UserID, token.Purpose).
			Delete(&PasswordToken{}).Error; err != nil {
			return err
		}

		return tx.Create(token).Error
	})
}

// FindByHash looks up the link by the hash of the token that arrived.
//
// It is looked up by hash and not by token because the token is not stored anywhere: that is what
// makes reading the database useless for entering any account.
func (r *PasswordTokenRepository) FindByHash(hash string) (PasswordToken, error) {
	var token PasswordToken

	result := r.db.Where("token_hash = ?", hash).Limit(1).Find(&token)
	if result.Error != nil {
		return PasswordToken{}, result.Error
	}
	if result.RowsAffected == 0 {
		return PasswordToken{}, ErrTokenNotFound
	}

	return token, nil
}

// MarkUsed marks the link as used: one link, one use.
//
// It only marks it if it was still unused, so two requests with the same token at the same time
// cannot both use it: the second one touches no row and finds out.
func (r *PasswordTokenRepository) MarkUsed(id int64, now time.Time) (bool, error) {
	result := r.db.Model(&PasswordToken{}).
		Where("id = ? AND used_at IS NULL", id).
		Update("used_at", now)

	if result.Error != nil {
		return false, result.Error
	}

	return result.RowsAffected == 1, nil
}

// DeleteFor deletes the links for an account and a purpose. It is used once the password has been
// set: any links left open no longer make sense.
func (r *PasswordTokenRepository) DeleteFor(userID int64, purpose string) error {
	return r.db.Where("user_id = ? AND purpose = ?", userID, purpose).
		Delete(&PasswordToken{}).Error
}
