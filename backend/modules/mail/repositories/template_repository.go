// Package repositories is the data access layer of the mail module.
package repositories

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

type LanguageTemplate struct{ Key, Subject, Body string }

// ApplyLanguage updates all destination templates and the global language in one transaction.
func (r *TemplateRepository) ApplyLanguage(language string, templates []LanguageTemplate, actorID *int64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		for _, template := range templates {
			result := tx.Model(&Template{}).Where("key = ? AND language = ?", template.Key, language).
				Updates(map[string]any{"subject": template.Subject, "body": template.Body, "updated_at": time.Now(), "updated_by_id": actorID})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrTemplateNotFound
			}
		}
		return tx.Table("installation_settings").Where("id = 1").Updates(map[string]any{
			"language": language, "settings_version": gorm.Expr("settings_version + 1"),
			"updated_at": time.Now(), "updated_by_id": actorID,
		}).Error
	})
}

// ErrTemplateNotFound is returned when the requested template does not exist.
var ErrTemplateNotFound = errors.New("mail.template.notFound")

// Template is one of the twenty templates: an email, in one language.
//
// Each row stores the text that is used and the factory one. Factory texts are never edited: they are what
// allows restoring a text without also having it in the code, which would be the other way
// to end up with two versions that say different things (docs/modules/mail.md, section 3).
type Template struct {
	ID             int64     `gorm:"primaryKey"`
	Key            string    `gorm:"column:key"`
	Language       string    `gorm:"column:language"`
	Subject        string    `gorm:"column:subject"`
	Body           string    `gorm:"column:body"`
	DefaultSubject string    `gorm:"column:default_subject"`
	DefaultBody    string    `gorm:"column:default_body"`
	UpdatedAt      time.Time `gorm:"column:updated_at"`
	UpdatedByID    *int64    `gorm:"column:updated_by_id"`
}

// TableName sets the table name, which is not inferred from the type.
func (Template) TableName() string { return "mail_templates" }

// Edited says whether today's text differs from the factory one, which is the difference between "restore"
// and "there is nothing to restore".
//
// The text is compared and `updated_by_id` is not checked, which would be the easy way: the factory account is not
// in the accounts table, so its edits are saved without an identifier and would appear as
// "not edited". The text does not lie (docs/modules/mail.md, section 3).
func (t Template) Edited() bool {
	return t.Subject != t.DefaultSubject || t.Body != t.DefaultBody
}

// TemplateRepository reads and writes the templates.
type TemplateRepository struct {
	db *gorm.DB
}

// NewTemplateRepository builds the repository.
func NewTemplateRepository(db *gorm.DB) *TemplateRepository {
	return &TemplateRepository{db: db}
}

// FindAll returns the twenty templates, ordered by key and language.
func (r *TemplateRepository) FindAll() ([]Template, error) {
	var templates []Template
	err := r.db.Order("key, language").Find(&templates).Error
	return templates, err
}

// FindAllByLanguage returns one template per key for the active installation language.
func (r *TemplateRepository) FindAllByLanguage(language string) ([]Template, error) {
	var templates []Template
	err := r.db.Where("language = ?", language).Order("key").Find(&templates).Error
	return templates, err
}

// DeleteOtherLanguages leaves only the active installation language.
func (r *TemplateRepository) DeleteOtherLanguages(language string) error {
	return r.db.Where("language <> ?", language).Delete(&Template{}).Error
}

// Find returns a specific template.
func (r *TemplateRepository) Find(key, language string) (Template, error) {
	var template Template

	result := r.db.Where("key = ? AND language = ?", key, language).Limit(1).Find(&template)
	if result.Error != nil {
		return Template{}, result.Error
	}
	if result.RowsAffected == 0 {
		return Template{}, ErrTemplateNotFound
	}

	return template, nil
}

// Update saves a template's text. It does not touch the factory columns: the factory text cannot
// be written from the API.
func (r *TemplateRepository) Update(key, language, subject, body string, updatedByID *int64) error {
	result := r.db.Model(&Template{}).
		Where("key = ? AND language = ?", key, language).
		Updates(map[string]any{
			"subject":       subject,
			"body":          body,
			"updated_at":    time.Now(),
			"updated_by_id": updatedByID,
		})

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrTemplateNotFound
	}

	return nil
}

// Reset returns a template to its factory text.
func (r *TemplateRepository) Reset(key, language string) error {
	result := r.db.Exec(`
		UPDATE mail_templates
		   SET subject = default_subject,
		       body = default_body,
		       updated_at = now(),
		       updated_by_id = NULL
		 WHERE key = ? AND language = ?`, key, language)

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrTemplateNotFound
	}

	return nil
}
