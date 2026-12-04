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
	DevelopmentOnly bool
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

// TagWithAccount is a tag with **how many tickets carry it**, whether it is development-only
// and, when it belongs to a category, that category.
type TagWithAccount struct {
	ID              int64
	Tag             string
	Tickets         int64
	DevelopmentOnly bool
	CategoryID      *int64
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
		SELECT c.id, c.development_only, c.name, c.normalized, c.active, c.created_by_id, c.created_at, c.deactivated_at,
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
		SELECT c.id, c.development_only, c.name, c.normalized, c.active, c.created_by_id, c.created_at, c.deactivated_at,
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

// ListTags returns the global tags that can be used on a ticket, with how many tickets carry them.
//
// `allowDevelopment` is false on a main Incident ticket: development-only tags are left out.
func (r *CategoryRepository) ListTags(prefijo string, limit int, allowDevelopment bool) ([]TagWithAccount, error) {
	consulta := `
		SELECT n.id, n.tag AS tag, n.development_only, n.category_id,
		       COUNT(DISTINCT tt.ticket_id) AS tickets
		FROM ticket_tag_names n
		LEFT JOIN ticket_tags tt ON tt.tag_id = n.id
		WHERE n.category_id IS NULL`

	if !allowDevelopment {
		consulta += ` AND n.development_only = false`
	}

	argumentos := make([]any, 0, 2)
	if prefijo != "" {
		consulta += ` AND n.normalized LIKE ?`
		argumentos = append(argumentos, prefijo+"%")
	}

	consulta += ` GROUP BY n.id, n.tag, n.development_only, n.category_id
		ORDER BY tickets DESC, n.tag ASC LIMIT ?`
	argumentos = append(argumentos, limit)

	var filas []TagWithAccount
	if err := r.db.Raw(consulta, argumentos...).Scan(&filas).Error; err != nil {
		return nil, err
	}

	return filas, nil
}

// ListAllTags returns the whole global tag catalog, by name, with how many tickets carry each.
func (r *CategoryRepository) ListAllTags() ([]TagWithAccount, error) {
	var filas []TagWithAccount
	if err := r.db.Raw(`
		SELECT n.id, n.tag AS tag, n.development_only, n.category_id,
		       COUNT(DISTINCT tt.ticket_id) AS tickets
		FROM ticket_tag_names n
		LEFT JOIN ticket_tags tt ON tt.tag_id = n.id
		WHERE n.category_id IS NULL
		GROUP BY n.id, n.tag, n.development_only, n.category_id
		ORDER BY n.tag ASC`).Scan(&filas).Error; err != nil {
		return nil, err
	}

	return filas, nil
}

// ListCategoryTags returns the tags of one development category, by name.
func (r *CategoryRepository) ListCategoryTags(categoryID int64) ([]TagWithAccount, error) {
	var filas []TagWithAccount
	if err := r.db.Raw(`
		SELECT n.id, n.tag AS tag, n.development_only, n.category_id,
		       COUNT(DISTINCT tt.ticket_id) AS tickets
		FROM ticket_tag_names n
		LEFT JOIN ticket_tags tt ON tt.tag_id = n.id
		WHERE n.category_id = ?
		GROUP BY n.id, n.tag, n.development_only, n.category_id
		ORDER BY n.tag ASC`, categoryID).Scan(&filas).Error; err != nil {
		return nil, err
	}

	return filas, nil
}

// TagsByTicket returns a ticket's tags, ordered.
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

// TagsByTickets brings several tickets' tags at once.
func (r *CategoryRepository) TagsByTickets(ticketIDs []int64) (map[int64][]string, error) {
	byTicket := map[int64][]string{}
	if len(ticketIDs) == 0 {
		return byTicket, nil
	}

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

// ReplaceTags leaves exactly the requested tags on a ticket. Each name is looked up in the catalog
// first; a name that is not there is created as a global tag (or as a tag of the selected category).
func (r *CategoryRepository) ReplaceTags(tx *gorm.DB, ticketID int64, tags []string, categoryID *int64, requestType string, createdByID int64) error {
	if err := tx.Where("ticket_id = ?", ticketID).Delete(&TicketTag{}).Error; err != nil {
		return err
	}

	if len(tags) == 0 {
		return nil
	}

	// A category tag only exists for a development category. On a plain Incident category the
	// names are looked up (and created) as global tags.
	scope := categoryID
	if scope != nil {
		var development bool
		if err := tx.Table("ticket_categories").Select("development_only").Where("id = ?", *scope).Scan(&development).Error; err != nil {
			return err
		}
		if !development {
			scope = nil
		}
	}

	filas := make([]TicketTag, 0, len(tags))
	for _, tag := range tags {
		var name TicketTagName
		consulta := tx.Where("normalized = ?", tag)
		if scope != nil {
			consulta = consulta.Where("category_id = ?", *scope)
		} else {
			consulta = consulta.Where("category_id IS NULL")
		}

		result := consulta.Limit(1).Find(&name)
		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected == 0 {
			nueva := TicketTagName{
				Tag:             tag,
				Normalized:      tag,
				DevelopmentOnly: requestType == "development",
				CreatedByID:     &createdByID,
			}
			if scope != nil {
				nueva.CategoryID = scope
			}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&nueva).Error; err != nil {
				return err
			}
			segunda := tx.Where("normalized = ?", tag)
			if scope != nil {
				segunda = segunda.Where("category_id = ?", *scope)
			} else {
				segunda = segunda.Where("category_id IS NULL")
			}
			if err := segunda.Limit(1).Find(&name).Error; err != nil {
				return err
			}
		}

		filas = append(filas, TicketTag{TicketID: ticketID, TagID: name.ID, CreatedByID: createdByID})
	}

	return tx.Create(&filas).Error
}

// TagNameByNormalized looks for a catalog tag with the given scope.
func (r *CategoryRepository) TagNameByNormalized(normalized string, categoryID *int64) (TicketTagName, error) {
	var name TicketTagName
	consulta := r.db.Where("normalized = ?", normalized)
	if categoryID != nil {
		consulta = consulta.Where("category_id = ?", *categoryID)
	} else {
		consulta = consulta.Where("category_id IS NULL")
	}
	result := consulta.Limit(1).Find(&name)
	if result.Error != nil {
		return TicketTagName{}, result.Error
	}
	if result.RowsAffected == 0 {
		return TicketTagName{}, ErrTagNotFound
	}
	return name, nil
}

// TagNameByID returns a catalog tag by identifier.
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

// CreateTagName inserts a tag.
func (r *CategoryRepository) CreateTagName(tag TicketTagName) (TicketTagName, error) {
	if err := r.db.Create(&tag).Error; err != nil {
		return TicketTagName{}, err
	}
	return tag, nil
}

// UpdateTagName stores a tag's name, development mark or category.
func (r *CategoryRepository) UpdateTagName(tag TicketTagName) error {
	return r.db.Save(&tag).Error
}

// DeleteTagName removes a tag and its ticket rows.
func (r *CategoryRepository) DeleteTagName(id int64) error {
	if err := r.db.Where("tag_id = ?", id).Delete(&TicketTag{}).Error; err != nil {
		return err
	}
	return r.db.Where("id = ?", id).Delete(&TicketTagName{}).Error
}

// CountTicketsWithTag says how many tickets carry a tag.
func (r *CategoryRepository) CountTicketsWithTag(id int64) (int64, error) {
	var total int64
	if err := r.db.Model(&TicketTag{}).Where("tag_id = ?", id).Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

// CountCategoryTags counts the tags of one category.
func (r *CategoryRepository) CountCategoryTags(categoryID int64) (int64, error) {
	var total int64
	if err := r.db.Model(&TicketTagName{}).Where("category_id = ?", categoryID).Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}