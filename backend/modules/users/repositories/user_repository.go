// Package repositories is the data access for the users module: the accounts table.
package repositories

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"catalina-support/backend/shared/auth"
)

// ErrUserNotFound is returned when the requested account does not exist.
var ErrUserNotFound = errors.New("users.notFound")

// User is an account from the `users` table.
//
// Null values from the database are read as empty strings or nil pointers, and the model keeps them
// as they are: whoever decides what each one means is the service, not the data access
// (docs/modules/users.md, section 2).
type User struct {
	ID           int64      `gorm:"primaryKey"`
	Name         string     `gorm:"column:name"`
	LastName     string     `gorm:"column:last_name"`
	Email        string     `gorm:"column:email"`
	PasswordHash *string    `gorm:"column:password_hash"`
	Role         string     `gorm:"column:role"`
	IsAdmin      bool       `gorm:"column:is_admin"`
	Origin       string     `gorm:"column:origin"`
	ExternalID   *string    `gorm:"column:external_id"`
	IsActive     bool       `gorm:"column:is_active"`
	LastLoginAt  *time.Time `gorm:"column:last_login_at"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at"`
}

type AdminEvent struct {
	ID             int64      `gorm:"primaryKey"`
	UserID         int64      `gorm:"column:user_id"`
	ActorUserID    *int64     `gorm:"column:actor_user_id"`
	ActorLabel     string     `gorm:"column:actor_label"`
	Action         string     `gorm:"column:action"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
	AcknowledgedAt *time.Time `gorm:"column:acknowledged_at"`
}

func (AdminEvent) TableName() string { return "user_admin_events" }

type DirectoryEvent struct {
	ID          int64     `gorm:"primaryKey"`
	UserID      int64     `gorm:"column:user_id"`
	ActorUserID *int64    `gorm:"column:actor_user_id"`
	ActorLabel  string    `gorm:"column:actor_label"`
	Action      string    `gorm:"column:action"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

func (DirectoryEvent) TableName() string { return "user_directory_events" }

// TableName fixes the table name, which is not inferred from the type.
func (User) TableName() string { return "users" }

// Account translates the row into what the rest of the system understands as an account.
//
// It is the module boundary: outside, neither `*string` nor a column name is visible
// (docs/arquitectura.md, section 4).
func (u User) Account() auth.Account {
	account := auth.Account{
		ID:          u.ID,
		Name:        u.Name,
		LastName:    u.LastName,
		Email:       u.Email,
		Role:        u.Role,
		IsAdmin:     u.IsAdmin,
		Origin:      u.Origin,
		IsActive:    u.IsActive,
		LastLoginAt: u.LastLoginAt,
	}

	if u.PasswordHash != nil {
		account.PasswordHash = *u.PasswordHash
	}
	if u.ExternalID != nil {
		account.ExternalID = *u.ExternalID
	}

	return account
}

// textOrNil turns an empty string into a null, which is how the database stores "there is none".
func textOrNil(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return &value
}

// UserRepository reads and writes the accounts.
type UserRepository struct {
	db *gorm.DB
}

// NewUserRepository builds the repository.
func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{db: db}
}

// FindByID returns an account by its identifier.
func (r *UserRepository) FindByID(id int64) (User, error) {
	var user User

	result := r.db.Where("id = ?", id).Limit(1).Find(&user)
	if result.Error != nil {
		return User{}, result.Error
	}
	if result.RowsAffected == 0 {
		return User{}, ErrUserNotFound
	}

	return user, nil
}

// FindByEmail looks up by email **without distinguishing case**: `Ana@…` and `ana@…` are the same
// person.
//
// It is compared with `lower()` and not with `ILIKE` because the unique index is on `lower(email)` and
// that way the search uses it.
func (r *UserRepository) FindByEmail(email string) (User, error) {
	var user User

	result := r.db.Where("lower(email) = lower(?)", strings.TrimSpace(email)).Limit(1).Find(&user)
	if result.Error != nil {
		return User{}, result.Error
	}
	if result.RowsAffected == 0 {
		return User{}, ErrUserNotFound
	}

	return user, nil
}

// FindByExternalID looks up a directory account by its identifier there.
func (r *UserRepository) FindByExternalID(origin, externalID string) (User, error) {
	var user User

	result := r.db.Where("origin = ? AND external_id = ?", origin, externalID).Limit(1).Find(&user)
	if result.Error != nil {
		return User{}, result.Error
	}
	if result.RowsAffected == 0 {
		return User{}, ErrUserNotFound
	}

	return user, nil
}

// RecordDirectoryEvent keeps who prepared an AD account or confirmed the link of a pre-existing local
// account. The administrative-capability notices are not reused because this record is audit and not
// a pending notification for the affected person.
func (r *UserRepository) RecordDirectoryEvent(userID int64, actorUserID *int64, actorLabel, action string) error {
	return r.db.Create(&DirectoryEvent{
		UserID: userID, ActorUserID: actorUserID, ActorLabel: actorLabel, Action: action,
	}).Error
}

// EmailExists says whether that email is already used by **another** account.
//
// `exceptID` is the account being edited, which does not count as a duplicate of itself.
func (r *UserRepository) EmailExists(email string, exceptID int64) (bool, error) {
	var total int64

	consulta := r.db.Model(&User{}).Where("lower(email) = lower(?)", strings.TrimSpace(email))
	if exceptID > 0 {
		consulta = consulta.Where("id <> ?", exceptID)
	}

	if err := consulta.Count(&total).Error; err != nil {
		return false, err
	}

	return total > 0, nil
}

// Filters of the account list (docs/modules/users.md, section 4).
type Filters struct {
	// Role, Origin and IsActive empty or nil mean "do not filter by that".
	Role     string
	Origin   string
	IsActive *bool
	// Query searches the name, the last names and the email, without distinguishing case.
	Query string
}

// FindByIDs returns the accounts for those identifiers, regardless of order.
//
// It is what avoids asking one by one when a screen shows twenty-five tickets with their requester and
// their assignee.
func (r *UserRepository) FindByIDs(ids []int64) ([]User, error) {
	if len(ids) == 0 {
		return []User{}, nil
	}

	var users []User
	if err := r.db.Where("id IN ?", ids).Find(&users).Error; err != nil {
		return nil, err
	}

	return users, nil
}

// FindActiveByRole returns the active accounts with that role, by last names and name.
//
// Two things that are not from this module use it: the `tickets` shift assignment, which needs to know
// who is on duty, and its list of possible assignees.
func (r *UserRepository) FindActiveByRole(role string) ([]User, error) {
	var users []User

	err := r.db.
		Where("role = ? AND is_active = true", role).
		Order("last_name, name").
		Find(&users).Error
	if err != nil {
		return nil, err
	}

	return users, nil
}

// List returns a page of accounts, ordered by last names and name.
//
// The order is that of a list of people, not insertion order: looking someone up in a list that
// changes order every time another person is created is what makes nobody use it.
func (r *UserRepository) List(filters Filters, page, byPage int) ([]User, error) {
	var users []User

	consulta := r.withFilters(r.db.Model(&User{}), filters).
		Order("last_name, name").
		Limit(byPage).
		Offset((page - 1) * byPage)

	err := consulta.Find(&users).Error
	return users, err
}

// Count says how many accounts there are with those filters, which is what pagination needs.
func (r *UserRepository) Count(filters Filters) (int64, error) {
	var total int64

	err := r.withFilters(r.db.Model(&User{}), filters).Count(&total).Error
	return total, err
}

func (r *UserRepository) CountActiveAdmins() (int64, error) {
	var total int64
	err := r.db.Model(&User{}).Where("is_admin = true AND is_active = true").Count(&total).Error
	return total, err
}

// It applies the filters that have been requested.
func (r *UserRepository) withFilters(consulta *gorm.DB, filters Filters) *gorm.DB {
	if filters.Role != "" {
		consulta = consulta.Where("role = ?", filters.Role)
	}
	if filters.Origin != "" {
		consulta = consulta.Where("origin = ?", filters.Origin)
	}
	if filters.IsActive != nil {
		consulta = consulta.Where("is_active = ?", *filters.IsActive)
	}
	if text := strings.TrimSpace(filters.Query); text != "" {
		// All three places are searched at once: whoever searches "ana" expects to find her whether
		// they type the name or the email.
		patron := "%" + strings.ToLower(text) + "%"
		consulta = consulta.Where(
			"lower(name) LIKE ? OR lower(last_name) LIKE ? OR lower(email) LIKE ?",
			patron, patron, patron,
		)
	}

	return consulta
}

// Create stores a new account and returns its identifier.
func (r *UserRepository) Create(user *User) error {
	return r.db.Create(user).Error
}

// UpdatePasswordHash leaves the account with that password, or with none if it arrives empty.
func (r *UserRepository) UpdatePasswordHash(id int64, hash string) error {
	result := r.db.Model(&User{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"password_hash": textOrNil(hash),
			"updated_at":    time.Now(),
		})

	return r.afterWrite(result)
}

// TouchLastLogin records when they last signed in.
//
// It is done on sign-in and not on every request: it is information for the account profile, not for
// watching anyone (docs/modules/users.md, section 2).
func (r *UserRepository) TouchLastLogin(id int64, when time.Time) error {
	return r.afterWrite(r.db.Model(&User{}).Where("id = ?", id).Update("last_login_at", when))
}

// UpdateFields changes the indicated columns of an account. The map is built by the service, which is
// the one that decides what can be changed (docs/modules/users.md, section 6).
func (r *UserRepository) UpdateFields(id int64, cambios map[string]any) error {
	cambios["updated_at"] = time.Now()
	return r.afterWrite(r.db.Model(&User{}).Where("id = ?", id).Updates(cambios))
}

func (r *UserRepository) UpdateFieldsWithAdminEvent(id int64, cambios map[string]any, actorID *int64, actorLabel, action string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		cambios["updated_at"] = time.Now()
		result := tx.Model(&User{}).Where("id = ?", id).Updates(cambios)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrUserNotFound
		}
		return tx.Create(&AdminEvent{UserID: id, ActorUserID: actorID, ActorLabel: actorLabel, Action: action}).Error
	})
}

func (r *UserRepository) AdminEvents(userID int64, pendingOnly bool) ([]AdminEvent, error) {
	var events []AdminEvent
	query := r.db.Where("user_id = ?", userID)
	if pendingOnly {
		query = query.Where("acknowledged_at IS NULL")
	}
	err := query.Order("created_at DESC").Find(&events).Error
	return events, err
}

func (r *UserRepository) AcknowledgeAdminEvent(userID, eventID int64) error {
	result := r.db.Model(&AdminEvent{}).
		Where("id = ? AND user_id = ? AND acknowledged_at IS NULL", eventID, userID).
		Update("acknowledged_at", time.Now())
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrUserNotFound
	}
	return nil
}

// afterWrite turns "no row has been touched" into "the account does not exist", which is what whoever
// asks wants to know: a write on something that is not there has to fail, not pass silently.
func (r *UserRepository) afterWrite(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrUserNotFound
	}
	return nil
}
