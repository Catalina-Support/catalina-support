package repositories

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CategoryWithAccount is a category with **how many tickets use it**: it is what the catalog screen
// shows next to the name, and what makes it visible that retiring a category does not empty it
// (docs/modules/tickets.md, decision 66).
type CategoryWithAccount struct {
	ID            int64
	SystemID      *int64
	Name          string
	Normalized    string
	Active        bool
	CreatedByID   *int64
	CreatedAt     time.Time
	DeactivatedAt *time.Time
	// Tickets is how many use it. It counts both ticket types: a main ticket's tag or category
	// is seen on its internal ticket.
	Tickets int64
}

// TagWithAccount is a tag with **how many tickets carry it**. It is what is suggested while
// typing, so that they do not end up being five ways of saying the same thing (decision 68).
const (
	TagScopeSupport     = "support"
	TagScopeDevelopment = "development"
)

type TagWithAccount struct {
	ID      int64
	Tag     string
	Tickets int64
}

// SubcategoryWithAccount is a subcategory with **how many tickets use it**. It counts main tickets,
// like a category's count: the internal ticket inherits its main ticket's classification.
type SubcategoryWithAccount struct {
	ID            int64
	CategoryID    int64
	Name          string
	Normalized    string
	Active        bool
	CreatedByID   *int64
	CreatedAt     time.Time
	DeactivatedAt *time.Time
	Tickets       int64
}

// CategoryRepository reads and writes the category catalog and the ticket tags.
//
// Both things live in this repository because they are a single function —classifying—: the catalog is
// closed and maintained by Support and the Administrator, and tags are free text that is born the
// first time someone writes them.
type CategoryRepository struct {
	db *gorm.DB
}

// NewCategoryRepository builds the repository.
func NewCategoryRepository(db *gorm.DB) *CategoryRepository {
	return &CategoryRepository{db: db}
}

// DB leaves the connection to whoever needs a transaction spanning more than one table.
func (r *CategoryRepository) DB() *gorm.DB { return r.db }

// ListCategories returns the catalog with how many tickets each category has.
//
// `onlyActive` is the role filter: **creating a ticket needs the active ones**, and retired ones
// are only seen by those who maintain the catalog, which are Support and the Administrator
// (docs/modules/tickets.md, section 5).
func (r *CategoryRepository) ListCategories(onlyActive bool) ([]CategoryWithAccount, error) {
	consulta := `
		SELECT c.id, c.system_id, c.name, c.normalized, c.active, c.created_by_id, c.created_at, c.deactivated_at,
		       COUNT(t.id) AS tickets
		FROM ticket_categories c
		LEFT JOIN tickets t ON t.category_id = c.id`

	if onlyActive {
		consulta += ` WHERE c.active = true`
	}

	// **Active ones first and by name**: what is offered when creating a ticket comes first, and what is
	// retired stays below and in sight, which is how it is put back.
	consulta += ` GROUP BY c.id ORDER BY c.active DESC, c.name ASC`

	var filas []CategoryWithAccount
	if err := r.db.Raw(consulta).Scan(&filas).Error; err != nil {
		return nil, err
	}

	return filas, nil
}

// CategoryWithCount returns a category with its ticket count.
func (r *CategoryRepository) CategoryWithCount(id int64) (CategoryWithAccount, error) {
	var fila CategoryWithAccount

	err := r.db.Raw(`
		SELECT c.id, c.system_id, c.name, c.normalized, c.active, c.created_by_id, c.created_at, c.deactivated_at,
		       COUNT(t.id) AS tickets
		FROM ticket_categories c
		LEFT JOIN tickets t ON t.category_id = c.id
		WHERE c.id = ?
		GROUP BY c.id`, id).Scan(&fila).Error
	if err != nil {
		return CategoryWithAccount{}, err
	}
	if fila.ID == 0 {
		return CategoryWithAccount{}, ErrCategoryNotFound
	}

	return fila, nil
}

// CategoryByID looks for a category by its identifier.
func (r *CategoryRepository) CategoryByID(id int64) (TicketCategory, error) {
	var category TicketCategory

	result := r.db.Where("id = ?", id).Limit(1).Find(&category)
	if result.Error != nil {
		return TicketCategory{}, result.Error
	}
	if result.RowsAffected == 0 {
		return TicketCategory{}, ErrCategoryNotFound
	}

	return category, nil
}

// CategoryBySystemID returns the category linked to a system, if any.
func (r *CategoryRepository) CategoryBySystemID(systemID int64) (TicketCategory, error) {
	var category TicketCategory
	result := r.db.Where("system_id = ?", systemID).Limit(1).Find(&category)
	if result.Error != nil {
		return TicketCategory{}, result.Error
	}
	if result.RowsAffected == 0 {
		return TicketCategory{}, ErrCategoryNotFound
	}
	return category, nil
}

// CategoryByNormalized looks for a category by its normalized name: it is how it is checked that
// “Red” and “red” do not coexist in the same catalog.
func (r *CategoryRepository) CategoryByNormalized(normalized string) (TicketCategory, error) {
	var category TicketCategory

	result := r.db.Where("normalized = ?", normalized).Limit(1).Find(&category)
	if result.Error != nil {
		return TicketCategory{}, result.Error
	}
	if result.RowsAffected == 0 {
		return TicketCategory{}, ErrCategoryNotFound
	}

	return category, nil
}

// CategoriesByIDs brings several categories at once: it is what avoids asking one by one when rendering
// a paginated list.
func (r *CategoryRepository) CategoriesByIDs(ids []int64) (map[int64]TicketCategory, error) {
	byID := map[int64]TicketCategory{}
	if len(ids) == 0 {
		return byID, nil
	}

	var categories []TicketCategory
	if err := r.db.Where("id IN ?", ids).Find(&categories).Error; err != nil {
		return nil, err
	}

	for _, category := range categories {
		byID[category.ID] = category
	}

	return byID, nil
}

// CreateCategory inserts a category.
//
// It uses `ON CONFLICT DO NOTHING` and checks the affected rows: if the normalized name was already there,
// nothing is written and it is reported as duplicated, instead of letting the database answer with its error
// —which the service would have to guess—. It is the net below the service check,
// because two requests at once can also collide.
func (r *CategoryRepository) CreateCategory(category TicketCategory) (TicketCategory, error) {
	result := r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&category)
	if result.Error != nil {
		return TicketCategory{}, result.Error
	}
	if result.RowsAffected == 0 {
		return TicketCategory{}, ErrCategoryDuplicate
	}

	return category, nil
}

// UpdateCategory stores a category's name, state, or retirement mark.
func (r *CategoryRepository) UpdateCategory(category TicketCategory) error {
	return r.db.Save(&category).Error
}

// CountActiveCategories counts how many are still active: it is what prevents retiring the last one, because a
// catalog without any active category would leave ticket creation with nothing to offer.
func (r *CategoryRepository) CountActiveCategories() (int64, error) {
	var total int64
	if err := r.db.Model(&TicketCategory{}).Where("active = true").Count(&total).Error; err != nil {
		return 0, err
	}

	return total, nil
}

// ListSubcategories returns the subcategory catalog with how many tickets each uses.
//
// `onlyActive` is the role filter: creation needs the active ones, and retired ones are only seen
// by those who maintain the catalog. They are ordered by category and then like categories: active
// first and by name.
func (r *CategoryRepository) ListSubcategories(onlyActive bool) ([]SubcategoryWithAccount, error) {
	consulta := `
		SELECT s.id, s.category_id, s.name, s.normalized, s.active, s.created_by_id, s.created_at,
		       s.deactivated_at, COUNT(t.id) AS tickets
		FROM ticket_subcategories s
		LEFT JOIN tickets t ON t.subcategory_id = s.id`

	if onlyActive {
		consulta += ` WHERE s.active = true`
	}

	consulta += ` GROUP BY s.id ORDER BY s.category_id ASC, s.active DESC, s.name ASC`

	var filas []SubcategoryWithAccount
	if err := r.db.Raw(consulta).Scan(&filas).Error; err != nil {
		return nil, err
	}

	return filas, nil
}

// SubcategoryWithCount returns a subcategory with its ticket count.
func (r *CategoryRepository) SubcategoryWithCount(id int64) (SubcategoryWithAccount, error) {
	var fila SubcategoryWithAccount

	err := r.db.Raw(`
		SELECT s.id, s.category_id, s.name, s.normalized, s.active, s.created_by_id, s.created_at,
		       s.deactivated_at, COUNT(t.id) AS tickets
		FROM ticket_subcategories s
		LEFT JOIN tickets t ON t.subcategory_id = s.id
		WHERE s.id = ?
		GROUP BY s.id`, id).Scan(&fila).Error
	if err != nil {
		return SubcategoryWithAccount{}, err
	}
	if fila.ID == 0 {
		return SubcategoryWithAccount{}, ErrSubcategoryNotFound
	}

	return fila, nil
}

// SubcategoryByID looks for a subcategory by its identifier.
func (r *CategoryRepository) SubcategoryByID(id int64) (TicketSubcategory, error) {
	var subcategory TicketSubcategory

	result := r.db.Where("id = ?", id).Limit(1).Find(&subcategory)
	if result.Error != nil {
		return TicketSubcategory{}, result.Error
	}
	if result.RowsAffected == 0 {
		return TicketSubcategory{}, ErrSubcategoryNotFound
	}

	return subcategory, nil
}

// SubcategoryByNormalized looks for a subcategory by its normalized name **within its category**:
// it is how it is checked that two different categories can each have their own “Web”.
func (r *CategoryRepository) SubcategoryByNormalized(categoryID int64, normalized string) (TicketSubcategory, error) {
	var subcategory TicketSubcategory

	result := r.db.Where("category_id = ? AND normalized = ?", categoryID, normalized).Limit(1).Find(&subcategory)
	if result.Error != nil {
		return TicketSubcategory{}, result.Error
	}
	if result.RowsAffected == 0 {
		return TicketSubcategory{}, ErrSubcategoryNotFound
	}

	return subcategory, nil
}

// SubcategoriesByIDs brings several subcategories at once to render a paginated list.
func (r *CategoryRepository) SubcategoriesByIDs(ids []int64) (map[int64]TicketSubcategory, error) {
	byID := map[int64]TicketSubcategory{}
	if len(ids) == 0 {
		return byID, nil
	}

	var subcategories []TicketSubcategory
	if err := r.db.Where("id IN ?", ids).Find(&subcategories).Error; err != nil {
		return nil, err
	}

	for _, subcategory := range subcategories {
		byID[subcategory.ID] = subcategory
	}

	return byID, nil
}

// CreateSubcategory inserts a subcategory. Like categories, it uses `ON CONFLICT DO NOTHING` and
// checks the affected rows: the normalized name is unique within its category.
func (r *CategoryRepository) CreateSubcategory(subcategory TicketSubcategory) (TicketSubcategory, error) {
	result := r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&subcategory)
	if result.Error != nil {
		return TicketSubcategory{}, result.Error
	}
	if result.RowsAffected == 0 {
		return TicketSubcategory{}, ErrSubcategoryDuplicate
	}

	return subcategory, nil
}

// UpdateSubcategory stores a subcategory's name, state, or retirement mark.
func (r *CategoryRepository) UpdateSubcategory(subcategory TicketSubcategory) error {
	return r.db.Save(&subcategory).Error
}

// CountActiveSubcategories counts how many active subcategories a category has: it is what decides
// whether the ticket is required to choose one. Zero means the category has no subcategories.
func (r *CategoryRepository) CountActiveSubcategories(categoryID int64) (int64, error) {
	var total int64
	if err := r.db.Model(&TicketSubcategory{}).
		Where("category_id = ? AND active = true", categoryID).
		Count(&total).Error; err != nil {
		return 0, err
	}

	return total, nil
}

// ListTags returns **the tag catalog with how many tickets each carries**.
//
// An empty `prefijo` means **the most used**, which is what is shown when nobody has typed anything;
// with a prefix it means **those that start with what is typed**, to suggest them while typing. The
// order is by usage and, on ties, by name, so that the list does not jump around.
//
// **Those that nobody carries also appear, with `tickets: 0`** (docs/modules/tickets.md, decision 72):
// a tag created by hand must be viewable so it can be used again, and it is the `LEFT JOIN` that
// brings them. The prefix is compared against the normalized name, which is how it arrives: already lowercase.
func (r *CategoryRepository) ListTags(prefijo string, limit int) ([]TagWithAccount, error) {
	consulta := `
		SELECT n.tag AS tag, COUNT(DISTINCT tt.ticket_id) AS tickets
		FROM ticket_tag_names n
		LEFT JOIN ticket_tags tt ON tt.tag_id = n.id
		WHERE n.system_id IS NULL AND n.scope = 'support'`

	argumentos := make([]any, 0, 2)
	if prefijo != "" {
		consulta += ` AND n.normalized LIKE ?`
		argumentos = append(argumentos, prefijo+"%")
	}

	consulta += ` GROUP BY n.id, n.tag ORDER BY tickets DESC, n.tag ASC LIMIT ?`
	argumentos = append(argumentos, limit)

	var filas []TagWithAccount
	if err := r.db.Raw(consulta, argumentos...).Scan(&filas).Error; err != nil {
		return nil, err
	}

	return filas, nil
}

// ListAllTags returns **the entire tag catalog, without a limit and by name**, with how many tickets
// each carries.
//
// It is the maintenance listing of the “Categories and tags” screen, and that is why **it is not the same
// as `ListTags`**: suggestions are a dropdown of ten by usage, and by usage a newly
// created tag that carries no ticket is left out and cannot be maintained (docs/modules/tickets.md,
// decision 72). The order is by name so that the listing does not jump between requests.
func (r *CategoryRepository) ListAllTags() ([]TagWithAccount, error) {
	var filas []TagWithAccount
	if err := r.db.Raw(`
		SELECT n.tag AS tag, COUNT(DISTINCT tt.ticket_id) AS tickets
		FROM ticket_tag_names n
		LEFT JOIN ticket_tags tt ON tt.tag_id = n.id
		WHERE n.system_id IS NULL AND n.scope = 'support'
		GROUP BY n.id, n.tag
		ORDER BY n.tag ASC`).Scan(&filas).Error; err != nil {
		return nil, err
	}

	return filas, nil
}

// TagsByTicket returns a ticket's tags, ordered. The name is read from the catalog, which is
// where it lives (docs/modules/tickets.md, decision 72).
func (r *CategoryRepository) TagsByTicket(ticketID int64) ([]string, error) {
	var tags []string
	if err := r.db.Raw(`
		SELECT n.tag
		FROM ticket_tags tt
		JOIN ticket_tag_names n ON n.id = tt.tag_id
		WHERE tt.ticket_id = ?
		ORDER BY n.tag ASC`, ticketID).Scan(&tags).Error; err != nil {
		return nil, err
	}

	return tags, nil
}

// TagsByTickets brings several tickets' tags at once: it is what avoids asking one by one
// when rendering a paginated list.
func (r *CategoryRepository) TagsByTickets(ticketIDs []int64) (map[int64][]string, error) {
	byTicket := map[int64][]string{}
	if len(ticketIDs) == 0 {
		return byTicket, nil
	}

	// The pair is read with its own shape because here there is no table that represents it: it is the
	// union of the two.
	var filas []struct {
		TicketID int64
		Tag      string
	}
	if err := r.db.Raw(`
		SELECT tt.ticket_id, n.tag
		FROM ticket_tags tt
		JOIN ticket_tag_names n ON n.id = tt.tag_id
		WHERE tt.ticket_id IN ?
		ORDER BY n.tag ASC`, ticketIDs).Scan(&filas).Error; err != nil {
		return nil, err
	}

	for _, fila := range filas {
		byTicket[fila.TicketID] = append(byTicket[fila.TicketID], fila.Tag)
	}

	return byTicket, nil
}

// ReplaceTags leaves **exactly** the requested tags on a ticket: it deletes whatever there was and
// writes the new ones, all inside the transaction that stores the ticket.
//
// It replaces in bulk and does not add one to another on purpose: removing a tag from a ticket is
// done by removing it from the list, as is done with the text. **Removing a tag from a ticket
// deletes its row, not the catalog's**: the tag still exists to be used again, which is
// what makes it maintainable (docs/modules/tickets.md, decision 72).
//
// **Each name is ensured in the catalog first**: writing a new tag in a ticket creates it,
// which is what made it lightweight. `ON CONFLICT DO NOTHING` does not overwrite the name or the author of the one that
// was already there.
func (r *CategoryRepository) ReplaceTags(tx *gorm.DB, ticketID int64, tags []string, createdByID int64) error {
	var ticket struct {
		SystemID    *int64
		RequestType string
	}
	if err := tx.Table("tickets").Select("system_id, request_type").Where("id = ?", ticketID).Scan(&ticket).Error; err != nil {
		return err
	}
	systemID := ticket.SystemID
	if err := tx.Where("ticket_id = ?", ticketID).Delete(&TicketTag{}).Error; err != nil {
		return err
	}

	if len(tags) == 0 {
		return nil
	}

	for _, tag := range tags {
		scope := TagScopeSupport
		if systemID != nil || ticket.RequestType == "development" {
			scope = TagScopeDevelopment
		}
		nueva := TicketTagName{Tag: tag, Normalized: tag, SystemID: systemID, Scope: scope, CreatedByID: &createdByID}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&nueva).Error; err != nil {
			return err
		}
	}

	// And its keys are read at once, which is how the ticket's rows are hooked up.
	var names []TicketTagName
	consulta := tx.Where("normalized IN ?", tags)
	if ticket.RequestType == "development" {
		if systemID == nil {
			consulta = consulta.Where("system_id IS NULL AND scope = ?", TagScopeDevelopment)
		} else {
			consulta = consulta.Where("scope = ? AND (system_id = ? OR system_id IS NULL)", TagScopeDevelopment, *systemID)
		}
	} else {
		consulta = consulta.Where("system_id IS NULL AND scope = ?", TagScopeSupport)
	}
	if err := consulta.Find(&names).Error; err != nil {
		return err
	}

	byNormalizado := make(map[string]int64, len(names))
	for _, name := range names {
		byNormalizado[name.Normalized] = name.ID
	}

	filas := make([]TicketTag, 0, len(tags))
	for _, tag := range tags {
		id, there_is := byNormalizado[tag]
		if !there_is {
			continue
		}

		filas = append(filas, TicketTag{TicketID: ticketID, TagID: id, CreatedByID: createdByID})
	}

	if len(filas) == 0 {
		return nil
	}

	return tx.Create(&filas).Error
}

// TagNameByNormalized looks for a catalog tag by its normalized name: it is how it is checked
// that `red-wifi` and `Red-Wifi` do not coexist in the same catalog.
func (r *CategoryRepository) TagNameByNormalized(normalized string) (TicketTagName, error) {
	var name TicketTagName

	result := r.db.Where("normalized = ? AND system_id IS NULL AND scope = ?", normalized, TagScopeSupport).Limit(1).Find(&name)
	if result.Error != nil {
		return TicketTagName{}, result.Error
	}
	if result.RowsAffected == 0 {
		return TicketTagName{}, ErrTagNotFound
	}

	return name, nil
}

// CreateTagName creates a tag in the catalog, **even if no ticket carries it**.
//
// It uses `ON CONFLICT DO NOTHING` and checks the affected rows, like categories: if the normalized
// name was already there, nothing is written and it is reported as duplicated, instead of letting the database
// answer with its error. It is the net below the service check.
func (r *CategoryRepository) CreateTagName(name TicketTagName) (TicketTagName, error) {
	if name.Scope == "" {
		name.Scope = TagScopeSupport
	}
	result := r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&name)
	if result.Error != nil {
		return TicketTagName{}, result.Error
	}
	if result.RowsAffected == 0 {
		return TicketTagName{}, ErrTagDuplicate
	}

	return name, nil
}

// UpdateTagName stores a catalog tag's name. **The change applies to all
// tickets that carry it**, because they only store its foreign key (docs/modules/tickets.md,
// decision 72): renaming is changing this row and nothing else.
func (r *CategoryRepository) UpdateTagName(name TicketTagName) error {
	return r.db.Save(&name).Error
}

// DeleteTagName retires a tag from the catalog. The `ticket_tags` rows that used it go with
// it through the foreign key's `ON DELETE CASCADE`: **removing it from all its tickets is the same
// movement**, and that is why decision 72 makes it the Administrator's.
func (r *CategoryRepository) DeleteTagName(id int64) error {
	return r.db.Delete(&TicketTagName{}, id).Error
}

// CountTicketsWithTag counts how many tickets carry a tag: it is the number shown next to
// the name and what says how many are affected by retiring it (docs/modules/tickets.md, decision 72).
func (r *CategoryRepository) CountTicketsWithTag(id int64) (int64, error) {
	var total int64
	if err := r.db.Model(&TicketTag{}).Where("tag_id = ?", id).Count(&total).Error; err != nil {
		return 0, err
	}

	return total, nil
}

func (r *CategoryRepository) ListSystemTags(systemID int64) ([]TagWithAccount, error) {
	var filas []TagWithAccount
	err := r.db.Raw(`
		SELECT n.id, n.tag AS tag, COUNT(DISTINCT tt.ticket_id) AS tickets
		FROM ticket_tag_names n
		LEFT JOIN ticket_tags tt ON tt.tag_id = n.id
		WHERE n.system_id = ? AND n.scope = 'development'
		GROUP BY n.id, n.tag
		ORDER BY n.tag ASC`, systemID).Scan(&filas).Error
	return filas, err
}

func (r *CategoryRepository) TagNameBySystemNormalized(systemID int64, normalized string) (TicketTagName, error) {
	var name TicketTagName
	result := r.db.Where("normalized = ? AND system_id = ? AND scope = ?", normalized, systemID, TagScopeDevelopment).Limit(1).Find(&name)
	if result.Error != nil {
		return TicketTagName{}, result.Error
	}
	if result.RowsAffected == 0 {
		return TicketTagName{}, ErrTagNotFound
	}
	return name, nil
}

func (r *CategoryRepository) CountSystemTags(systemID int64) (int64, error) {
	var total int64
	err := r.db.Model(&TicketTagName{}).Where("system_id = ?", systemID).Count(&total).Error
	return total, err
}

func (r *CategoryRepository) TagNameByID(id int64) (TicketTagName, error) {
	var name TicketTagName
	result := r.db.Where("id = ?", id).Limit(1).Find(&name)
	if result.Error != nil {
		return TicketTagName{}, result.Error
	}
	if result.RowsAffected == 0 {
		return TicketTagName{}, ErrTagNotFound
	}
	return name, nil
}

func (r *CategoryRepository) ListGlobalDevelopmentTags() ([]TagWithAccount, error) {
	var filas []TagWithAccount
	err := r.db.Raw(`
		SELECT n.id, n.tag AS tag, COUNT(DISTINCT tt.ticket_id) AS tickets
		FROM ticket_tag_names n
		LEFT JOIN ticket_tags tt ON tt.tag_id = n.id
		WHERE n.system_id IS NULL AND n.scope = ?
		GROUP BY n.id, n.tag
		ORDER BY n.tag ASC`, TagScopeDevelopment).Scan(&filas).Error
	return filas, err
}

func (r *CategoryRepository) TagNameByGlobalDevelopmentNormalized(normalized string) (TicketTagName, error) {
	var name TicketTagName
	result := r.db.Where("normalized = ? AND system_id IS NULL AND scope = ?", normalized, TagScopeDevelopment).Limit(1).Find(&name)
	if result.Error != nil {
		return TicketTagName{}, result.Error
	}
	if result.RowsAffected == 0 {
		return TicketTagName{}, ErrTagNotFound
	}
	return name, nil
}
