package services

import (
	"errors"
	"strings"
	"unicode"

	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// MaxTagLength is the limit of an already normalized tag.
//
// **32 characters**, and chosen, not inherited: a tag is a nuance read in a chip next to
// the category, and `licencia-office-2026` fits easily. A short limit keeps the chips readable and the
// index small; without a limit, a thousand-character tag is stored anyway and breaks the list. The
// column is `text`, so the limit is enforced by the service: it is a product rule, not a schema one.
const MaxTagLength = 32

// MaxTagsSugeridas is how many are offered while typing. It is a dropdown, not a list:
// with ten, one chooses without searching.
const MaxTagsSugeridas = 10

// Catalog is what this module needs from the category catalog and tags.
//
// It is declared here, where it is used, like `Accounts` and `Mailer`: so the service tests can
// fake it without a database and the repository does not know this interface exists.
type Catalog interface {
	ListCategories(onlyActive bool) ([]repositories.CategoryWithAccount, error)
	CategoryWithCount(id int64) (repositories.CategoryWithAccount, error)
	CategoryByID(id int64) (repositories.TicketCategory, error)
	CategoryByNormalized(normalized string) (repositories.TicketCategory, error)
	CategoriesByIDs(ids []int64) (map[int64]repositories.TicketCategory, error)
	CreateCategory(category repositories.TicketCategory) (repositories.TicketCategory, error)
	UpdateCategory(category repositories.TicketCategory) error
	CountActiveCategories() (int64, error)
	// Subcategories: the catalog's second level, optional on the category and required on the
	// ticket when the category has any active one.
	ListSubcategories(onlyActive bool) ([]repositories.SubcategoryWithAccount, error)
	SubcategoryWithCount(id int64) (repositories.SubcategoryWithAccount, error)
	SubcategoryByID(id int64) (repositories.TicketSubcategory, error)
	SubcategoryByNormalized(categoryID int64, normalized string) (repositories.TicketSubcategory, error)
	SubcategoriesByIDs(ids []int64) (map[int64]repositories.TicketSubcategory, error)
	CreateSubcategory(subcategory repositories.TicketSubcategory) (repositories.TicketSubcategory, error)
	UpdateSubcategory(subcategory repositories.TicketSubcategory) error
	CountActiveSubcategories(categoryID int64) (int64, error)
	ListTags(prefijo string, limit int, allowDevelopment bool) ([]repositories.TagWithAccount, error)
	// ListAllTags is the entire catalog, without a limit and by name: it is the maintenance listing, not the
	// suggestions one (docs/modules/tickets.md, decision 72).
	ListAllTags() ([]repositories.TagWithAccount, error)
	ListCategoryTags(categoryID int64) ([]repositories.TagWithAccount, error)
	CountCategoryTags(categoryID int64) (int64, error)
	TagsByTicket(ticketID int64) ([]string, error)
	TagsByTickets(ticketIDs []int64) (map[int64][]string, error)
	ReplaceTags(tx *gorm.DB, ticketID int64, tags []string, categoryID *int64, requestType string, createdByID int64) error
	// The tag catalog: it is maintained like the category one, but a tag can exist without
	// any ticket carrying it (docs/modules/tickets.md, decision 72).
	TagNameByNormalized(normalized string, categoryID *int64) (repositories.TicketTagName, error)
	TagNameByID(id int64) (repositories.TicketTagName, error)
	CreateTagName(name repositories.TicketTagName) (repositories.TicketTagName, error)
	UpdateTagName(name repositories.TicketTagName) error
	DeleteTagName(id int64) error
	CountTicketsWithTag(id int64) (int64, error)
}

// Category is the category as it travels inside a ticket.
type Category struct {
	ID              int64
	DevelopmentOnly bool
	Name            string
	Active          bool
}

// CategoryWithCount is a catalog category with how many tickets use it.
type CategoryWithCount struct {
	Category
	Tickets int64
	// Subcategories are the subcategories that hang from it. An empty array means the
	// category has no subcategories, which is a valid state.
	Subcategories []SubcategoryWithCount
}

// Subcategory is the subcategory as it travels inside a ticket.
type Subcategory struct {
	ID         int64
	CategoryID int64
	Name       string
	Active     bool
}

// SubcategoryWithCount is a catalog subcategory with how many tickets use it.
type SubcategoryWithCount struct {
	Subcategory
	Tickets int64
}

// TagCount is a tag with how many tickets carry it.
type TagCount struct {
	ID              int64
	Tag             string
	Tickets         int64
	DevelopmentOnly bool
	CategoryID      *int64
}

// acentos removes accents and the ñ. It is done with a table and not with Unicode normalization —which
// would require one more dependency for this— because the accents that arrive here are the Spanish ones, which
// are the ones written by whoever fills in a ticket.
var acentos = strings.NewReplacer(
	"á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n",
)

// NormalizeCategory leaves a category name as what is compared: lowercase, without accents, and without
// extra spaces. **It is what prevents “Red” and “red” in the same catalog** (decision 65).
//
// Inner spaces are deliberately not touched: the name is read as it was written, and “Software
// interno” and “Software  interno” are not the same thing written two ways, they are two names.
func NormalizeCategory(name string) string {
	return acentos.Replace(strings.ToLower(strings.TrimSpace(name)))
}

// NormalizeTag leaves a tag as it is stored (decision 68): lowercase, without accents, spaces
// turned into hyphens, and everything that is not a letter, number, or hyphen removed.
//
// **A tag that comes out empty is rejected** with `tickets.tag.required`: only signs, or spaces,
// is not a tag, and storing the empty string would be storing a hole nobody can read. Repeated
// hyphens are merged into one and those at the ends are dropped, so that `Red  wifi` and `red-wifi`
// are the same tag.
func NormalizeTag(bruta string) (string, error) {
	text := acentos.Replace(strings.ToLower(strings.TrimSpace(bruta)))

	var (
		constructor  strings.Builder
		guionPending bool
	)

	for _, letra := range text {
		switch {
		case letra >= 'a' && letra <= 'z', letra >= '0' && letra <= '9':
			if guionPending && constructor.Len() > 0 {
				constructor.WriteByte('-')
			}
			guionPending = false
			constructor.WriteRune(letra)

		case letra == '-' || unicode.IsSpace(letra):
			guionPending = true

		default:
			// Everything else is dropped: no periods, no commas, no slashes, no question marks.
		}
	}

	normalizada := constructor.String()
	if normalizada == "" {
		return "", ErrTagRequired
	}
	if len([]rune(normalizada)) > MaxTagLength {
		return "", ErrTagTooLong
	}

	return normalizada, nil
}

// NormalizeTags normalizes a whole list, **without duplicates** and in the order in which they are written:
// the order is the screen's, and the same tag twice is once.
func NormalizeTags(brutas []string) ([]string, error) {
	normalizadas := make([]string, 0, len(brutas))
	views := map[string]bool{}

	for _, bruta := range brutas {
		normalizada, err := NormalizeTag(bruta)
		if err != nil {
			return nil, err
		}
		if views[normalizada] {
			continue
		}

		views[normalizada] = true
		normalizadas = append(normalizadas, normalizada)
	}

	return normalizadas, nil
}

// creadorOfCatalog is the author stored when creating a category or a tag, or **nothing** if
// whoever creates it is the factory account.
//
// **The factory account is not in `users`: what is stored is that nobody created it, and not a zero
// that does not exist.** The catalog's two columns (`ticket_categories.created_by_id` and
// `ticket_tag_names.created_by_id`) are nullable precisely for this; storing the zero of the factory
// account breaks the foreign key against `users` and leaves the Administrator unable to create anything
// (docs/modules/tickets.md, decisions 64, 72, and 73).
func creadorOfCatalog(actor auth.Identity) *int64 {
	if actor.Factory || actor.ID == 0 {
		return nil
	}

	return &actor.ID
}

// canMantenerTheCatalog: **the catalog is maintained only by the Administrator** —create, rename, and
// retire, categories and tags— (docs/modules/tickets.md, decision 83, which corrects 73). **Support
// and Development use it** —they classify tickets and filter with it— but **do not change it**, and Development
// does not maintain it either.
//
// This also determines **what is shown in the catalog**: whoever does not maintain it **only sees active
// categories and tags** (`onlyActive`), which is consistent with not being able to change them.
func canMantenerTheCatalog(actor auth.Identity) bool {
	return actor.IsAdministrator()
}

// Categories returns the catalog with its ticket count.
//
// **Anyone who has logged in sees it** —creating a ticket needs the categories—, but retired ones
// are only seen by those who maintain it: Support and the Administrator. Thus the creation screen does not
// offer a category that can no longer be chosen.
func (s *Service) Categories(actor auth.Identity) ([]CategoryWithCount, error) {
	onlyActive := !canMantenerTheCatalog(actor)

	filas, err := s.categories.ListCategories(onlyActive)
	if err != nil {
		return nil, err
	}

	subfilas, err := s.categories.ListSubcategories(onlyActive)
	if err != nil {
		return nil, err
	}

	// Subcategories are grouped by category in memory: there are few and thus the entire catalog is
	// read with two queries instead of one per category.
	byCategory := make(map[int64][]SubcategoryWithCount, len(filas))
	for _, fila := range subfilas {
		byCategory[fila.CategoryID] = append(byCategory[fila.CategoryID], toSubcategoryWithCount(fila))
	}

	categories := make([]CategoryWithCount, 0, len(filas))
	for _, fila := range filas {
		category := toCategoryWithCount(fila)
		category.Subcategories = byCategory[fila.ID]
		if category.Subcategories == nil {
			category.Subcategories = []SubcategoryWithCount{}
		}
		categories = append(categories, category)
	}

	return categories, nil
}

// CreateCategory creates a new category: Support and the Administrator.
func (s *Service) CreateCategory(name string, developmentOnly bool, actor auth.Identity) (CategoryWithCount, error) {
	if !canMantenerTheCatalog(actor) {
		return CategoryWithCount{}, ErrCategoryForbidden
	}

	limpio := strings.TrimSpace(name)
	if limpio == "" {
		return CategoryWithCount{}, ErrCategoryNameRequired
	}

	normalizado := NormalizeCategory(limpio)

	// It is checked before writing so as to be able to say **“already exists”** and not the database error; the
	// unique constraint stays behind, because two requests at once can also collide.
	_, err := s.categories.CategoryByNormalized(normalizado)
	if err == nil {
		return CategoryWithCount{}, ErrCategoryDuplicate
	}
	if !errors.Is(err, repositories.ErrCategoryNotFound) {
		return CategoryWithCount{}, err
	}

	created, err := s.categories.CreateCategory(repositories.TicketCategory{
		Name:            limpio,
		Normalized:      normalizado,
		Active:          true,
		DevelopmentOnly: developmentOnly,
		CreatedByID:     creadorOfCatalog(actor),
	})
	if errors.Is(err, repositories.ErrCategoryDuplicate) {
		return CategoryWithCount{}, ErrCategoryDuplicate
	}
	if err != nil {
		return CategoryWithCount{}, err
	}

	return CategoryWithCount{Category: Category{
		ID:              created.ID,
		Name:            created.Name,
		Active:          created.Active,
		DevelopmentOnly: created.DevelopmentOnly,
	}}, nil
}

// RenameCategory changes a category's name. The comparison for a collision is **by normalized
// name**: renaming “red” to “Red” is renaming itself, and to “RED” too.
func (s *Service) RenameCategory(id int64, name string, actor auth.Identity) (CategoryWithCount, error) {
	if !canMantenerTheCatalog(actor) {
		return CategoryWithCount{}, ErrCategoryForbidden
	}

	limpio := strings.TrimSpace(name)
	if limpio == "" {
		return CategoryWithCount{}, ErrCategoryNameRequired
	}

	normalizado := NormalizeCategory(limpio)

	existing, err := s.categories.CategoryByNormalized(normalizado)
	if err == nil && existing.ID != id {
		return CategoryWithCount{}, ErrCategoryDuplicate
	}
	if err != nil && !errors.Is(err, repositories.ErrCategoryNotFound) {
		return CategoryWithCount{}, err
	}

	category, err := s.categories.CategoryByID(id)
	if err != nil {
		return CategoryWithCount{}, translateCategory(err)
	}

	category.Name = limpio
	category.Normalized = normalizado
	if err := s.categories.UpdateCategory(category); err != nil {
		return CategoryWithCount{}, err
	}

	return s.categoryWithAccount(id)
}

// CategoryState retires or restores a category. **Retiring means deactivating it**: it stops being offered
// when creating a ticket and the tickets that have it keep it (decision 66).
//
// It is **Administrator-only**, and **the last active one cannot be retired**: a catalog without any
// active category would leave ticket creation with nothing to offer, and the category is mandatory.
func (s *Service) CategoryState(id int64, active bool, actor auth.Identity) (CategoryWithCount, error) {
	if !actor.IsAdministrator() {
		return CategoryWithCount{}, ErrCategoryForbidden
	}

	category, err := s.categories.CategoryByID(id)
	if err != nil {
		return CategoryWithCount{}, translateCategory(err)
	}

	if category.Active != active {
		if active {
			category.DeactivatedAt = nil
		} else {
			total, err := s.categories.CountActiveCategories()
			if err != nil {
				return CategoryWithCount{}, err
			}
			if total <= 1 {
				return CategoryWithCount{}, ErrCategoryLastActive
			}

			now := s.now()
			category.DeactivatedAt = &now
		}

		category.Active = active
		if err := s.categories.UpdateCategory(category); err != nil {
			return CategoryWithCount{}, err
		}
	}

	return s.categoryWithAccount(id)
}

// CategoryDevelopment changes the development mark. It is only allowed while no ticket uses
// the category and it has no tags of its own, because both would be left pointing at a mark
// that no longer applies.
func (s *Service) CategoryDevelopment(id int64, developmentOnly bool, actor auth.Identity) (CategoryWithCount, error) {
	if !canMantenerTheCatalog(actor) {
		return CategoryWithCount{}, ErrCategoryForbidden
	}

	category, err := s.categories.CategoryByID(id)
	if err != nil {
		return CategoryWithCount{}, translateCategory(err)
	}

	if category.DevelopmentOnly == developmentOnly {
		return s.categoryWithAccount(id)
	}

	if !developmentOnly {
		withCount, err := s.categories.CategoryWithCount(id)
		if err != nil {
			return CategoryWithCount{}, translateCategory(err)
		}
		if withCount.Tickets > 0 {
			return CategoryWithCount{}, ErrCategoryInUse
		}
		tags, err := s.categories.CountCategoryTags(id)
		if err != nil {
			return CategoryWithCount{}, err
		}
		if tags > 0 {
			return CategoryWithCount{}, ErrCategoryHasTags
		}
	}

	category.DevelopmentOnly = developmentOnly
	if err := s.categories.UpdateCategory(category); err != nil {
		return CategoryWithCount{}, err
	}

	return s.categoryWithAccount(id)
}

// CreateSubcategory creates a subcategory within a category. It is **Administrator-only**,
// like the rest of the catalog (decision 83).
func (s *Service) CreateSubcategory(categoryID int64, name string, actor auth.Identity) (SubcategoryWithCount, error) {
	if !canMantenerTheCatalog(actor) {
		return SubcategoryWithCount{}, ErrSubcategoryForbidden
	}

	category, err := s.categories.CategoryByID(categoryID)
	if err != nil {
		return SubcategoryWithCount{}, translateCategory(err)
	}

	limpio := strings.TrimSpace(name)
	if limpio == "" {
		return SubcategoryWithCount{}, ErrSubcategoryNameRequired
	}
	normalizado := NormalizeCategory(limpio)

	// The name is unique **within its category**: two categories can each have their own “Web”.
	_, err = s.categories.SubcategoryByNormalized(category.ID, normalizado)
	if err == nil {
		return SubcategoryWithCount{}, ErrSubcategoryDuplicate
	}
	if !errors.Is(err, repositories.ErrSubcategoryNotFound) {
		return SubcategoryWithCount{}, err
	}

	created, err := s.categories.CreateSubcategory(repositories.TicketSubcategory{
		CategoryID:  category.ID,
		Name:        limpio,
		Normalized:  normalizado,
		Active:      true,
		CreatedByID: creadorOfCatalog(actor),
	})
	if errors.Is(err, repositories.ErrSubcategoryDuplicate) {
		return SubcategoryWithCount{}, ErrSubcategoryDuplicate
	}
	if err != nil {
		return SubcategoryWithCount{}, err
	}

	return SubcategoryWithCount{Subcategory: Subcategory{
		ID: created.ID, CategoryID: created.CategoryID, Name: created.Name, Active: created.Active,
	}}, nil
}

// RenameSubcategory changes a subcategory's name. The comparison for a collision is by
// normalized name and within its category.
func (s *Service) RenameSubcategory(id int64, name string, actor auth.Identity) (SubcategoryWithCount, error) {
	if !canMantenerTheCatalog(actor) {
		return SubcategoryWithCount{}, ErrSubcategoryForbidden
	}

	limpio := strings.TrimSpace(name)
	if limpio == "" {
		return SubcategoryWithCount{}, ErrSubcategoryNameRequired
	}
	normalizado := NormalizeCategory(limpio)

	current, err := s.categories.SubcategoryByID(id)
	if err != nil {
		return SubcategoryWithCount{}, translateSubcategory(err)
	}

	existing, err := s.categories.SubcategoryByNormalized(current.CategoryID, normalizado)
	if err == nil && existing.ID != id {
		return SubcategoryWithCount{}, ErrSubcategoryDuplicate
	}
	if err != nil && !errors.Is(err, repositories.ErrSubcategoryNotFound) {
		return SubcategoryWithCount{}, err
	}

	current.Name = limpio
	current.Normalized = normalizado
	if err := s.categories.UpdateSubcategory(current); err != nil {
		return SubcategoryWithCount{}, err
	}

	return s.subcategoryWithAccount(id)
}

// SubcategoryState retires or restores a subcategory. **Retiring means deactivating it**: it stops
// being offered when creating a ticket and the tickets that have it keep it.
//
// Retiring the last active one is not prevented: a category can end up without subcategories again, and
// then creation stops requiring one. It is different from the category, which cannot be left without any
// because the ticket cannot exist without it.
func (s *Service) SubcategoryState(id int64, active bool, actor auth.Identity) (SubcategoryWithCount, error) {
	if !canMantenerTheCatalog(actor) {
		return SubcategoryWithCount{}, ErrSubcategoryForbidden
	}

	subcategory, err := s.categories.SubcategoryByID(id)
	if err != nil {
		return SubcategoryWithCount{}, translateSubcategory(err)
	}

	if subcategory.Active != active {
		if active {
			subcategory.DeactivatedAt = nil
		} else {
			now := s.now()
			subcategory.DeactivatedAt = &now
		}

		subcategory.Active = active
		if err := s.categories.UpdateSubcategory(subcategory); err != nil {
			return SubcategoryWithCount{}, err
		}
	}

	return s.subcategoryWithAccount(id)
}

// Subcategory required when the category has any active one. It is checked **when creating and when
// changing the classification**, not on every edit: tickets that already existed are not filled
// retroactively and must remain editable.
func (s *Service) subcategoryToTicket(category repositories.TicketCategory, id *int64) (*repositories.TicketSubcategory, error) {
	total, err := s.categories.CountActiveSubcategories(category.ID)
	if err != nil {
		return nil, err
	}

	if total == 0 {
		if id != nil {
			return nil, ErrSubcategoryNotAvailable
		}
		return nil, nil
	}

	if id == nil {
		return nil, ErrSubcategoryRequired
	}

	subcategory, err := s.categories.SubcategoryByID(*id)
	if err != nil {
		return nil, translateSubcategory(err)
	}
	if subcategory.CategoryID != category.ID {
		return nil, ErrSubcategoryMismatch
	}
	if !subcategory.Active {
		return nil, ErrSubcategoryInactive
	}

	return &subcategory, nil
}

// Tags returns the global tag catalog. Without `catalogCompleto` they are the suggestions: at most
// ten, by usage, to offer while typing. With it, the whole catalog by name, including the tags no
// ticket carries, because they have to be viewable to be maintained.
func (s *Service) Tags(q string, catalogCompleto bool) ([]TagCount, error) {
	filas, err := s.filasOfTags(q, catalogCompleto)
	if err != nil {
		return nil, err
	}
	return toTagCounts(filas), nil
}

// CategoryTags returns the tags that belong to one development category.
func (s *Service) CategoryTags(categoryID int64) ([]TagCount, error) {
	filas, err := s.categories.ListCategoryTags(categoryID)
	if err != nil {
		return nil, err
	}
	return toTagCounts(filas), nil
}

func toTagCounts(filas []repositories.TagWithAccount) []TagCount {
	tags := make([]TagCount, 0, len(filas))
	for _, fila := range filas {
		tags = append(tags, TagCount{
			ID:              fila.ID,
			Tag:             fila.Tag,
			Tickets:         fila.Tickets,
			DevelopmentOnly: fila.DevelopmentOnly,
			CategoryID:      fila.CategoryID,
		})
	}
	return tags
}

func (s *Service) filasOfTags(q string, catalogCompleto bool) ([]repositories.TagWithAccount, error) {
	if catalogCompleto {
		return s.categories.ListAllTags()
	}

	var prefijo string
	if strings.TrimSpace(q) != "" {
		normalizada, err := NormalizeTag(q)
		if err != nil {
			return []repositories.TagWithAccount{}, nil
		}
		prefijo = normalizada
	}

	return s.categories.ListTags(prefijo, MaxTagsSugeridas, true)
}

// CreateTag creates a global tag in the catalog, even if no ticket carries it.
func (s *Service) CreateTag(name string, developmentOnly bool, actor auth.Identity) (TagCount, error) {
	if !canMantenerTheCatalog(actor) {
		return TagCount{}, ErrTagForbidden
	}

	normalizada, err := NormalizeTag(name)
	if err != nil {
		return TagCount{}, err
	}

	if _, err := s.categories.TagNameByNormalized(normalizada, nil); err == nil {
		return TagCount{}, ErrTagDuplicate
	} else if !errors.Is(err, repositories.ErrTagNotFound) {
		return TagCount{}, err
	}

	created, err := s.categories.CreateTagName(repositories.TicketTagName{
		Tag:             normalizada,
		Normalized:      normalizada,
		DevelopmentOnly: developmentOnly,
		CreatedByID:     creadorOfCatalog(actor),
	})
	if err != nil {
		return TagCount{}, err
	}

	return TagCount{ID: created.ID, Tag: created.Tag, DevelopmentOnly: created.DevelopmentOnly}, nil
}

// CreateCategoryTag creates a tag that belongs to one development category.
func (s *Service) CreateCategoryTag(categoryID int64, name string, developmentOnly bool, actor auth.Identity) (TagCount, error) {
	if !canMantenerTheCatalog(actor) {
		return TagCount{}, ErrTagForbidden
	}

	category, err := s.categories.CategoryByID(categoryID)
	if err != nil {
		return TagCount{}, translateCategory(err)
	}
	if !category.DevelopmentOnly {
		return TagCount{}, ErrTagCategory
	}

	normalizada, err := NormalizeTag(name)
	if err != nil {
		return TagCount{}, err
	}

	if _, err := s.categories.TagNameByNormalized(normalizada, &categoryID); err == nil {
		return TagCount{}, ErrTagDuplicate
	} else if !errors.Is(err, repositories.ErrTagNotFound) {
		return TagCount{}, err
	}

	created, err := s.categories.CreateTagName(repositories.TicketTagName{
		Tag:             normalizada,
		Normalized:      normalizada,
		CategoryID:      &categoryID,
		DevelopmentOnly: developmentOnly,
		CreatedByID:     creadorOfCatalog(actor),
	})
	if err != nil {
		return TagCount{}, err
	}

	return TagCount{ID: created.ID, Tag: created.Tag, DevelopmentOnly: created.DevelopmentOnly, CategoryID: created.CategoryID}, nil
}

// UpdateTag renames a tag and sets its development mark. The name applies to every ticket that
// carries it, because the ticket only stores the foreign key.
func (s *Service) UpdateTag(id int64, name string, developmentOnly bool, actor auth.Identity) (TagCount, error) {
	if !canMantenerTheCatalog(actor) {
		return TagCount{}, ErrTagForbidden
	}

	current, err := s.categories.TagNameByID(id)
	if err != nil {
		return TagCount{}, ErrTagNotFound
	}

	normalizada, err := NormalizeTag(name)
	if err != nil {
		return TagCount{}, err
	}

	if normalizada != current.Normalized {
		existing, err := s.categories.TagNameByNormalized(normalizada, current.CategoryID)
		if err == nil && existing.ID != current.ID {
			return TagCount{}, ErrTagDuplicate
		}
		if err != nil && !errors.Is(err, repositories.ErrTagNotFound) {
			return TagCount{}, err
		}
	}

	current.Tag = normalizada
	current.Normalized = normalizada
	current.DevelopmentOnly = developmentOnly
	if err := s.categories.UpdateTagName(current); err != nil {
		return TagCount{}, err
	}

	total, err := s.categories.CountTicketsWithTag(current.ID)
	if err != nil {
		return TagCount{}, err
	}

	return TagCount{ID: current.ID, Tag: current.Tag, Tickets: total, DevelopmentOnly: current.DevelopmentOnly, CategoryID: current.CategoryID}, nil
}

// DeleteTag retires a tag from the catalog and removes it from all its tickets.
func (s *Service) DeleteTag(id int64, actor auth.Identity) error {
	if !actor.IsAdministrator() {
		return ErrTagForbidden
	}

	tag, err := s.categories.TagNameByID(id)
	if err != nil {
		return ErrTagNotFound
	}

	return s.categories.DeleteTagName(tag.ID)
}
// categoryToTicket validates the category that arrives when creating or editing a ticket: **mandatory**, from the
// catalog, and active. The three keys are different on purpose, because they are three different things: you did not
// set it, it does not exist, or it is retired (decisions 65 and 66).
func (s *Service) categoryToTicket(id int64) (repositories.TicketCategory, error) {
	if id <= 0 {
		return repositories.TicketCategory{}, ErrCategoryRequired
	}

	category, err := s.categories.CategoryByID(id)
	if err != nil {
		return repositories.TicketCategory{}, translateCategory(err)
	}
	if !category.Active {
		return repositories.TicketCategory{}, ErrCategoryInactive
	}

	return category, nil
}

// categoryWithAccount reads a category with its ticket count after changing it.
func (s *Service) categoryWithAccount(id int64) (CategoryWithCount, error) {
	fila, err := s.categories.CategoryWithCount(id)
	if err != nil {
		return CategoryWithCount{}, translateCategory(err)
	}

	return toCategoryWithCount(fila), nil
}

// toCategoryWithCount translates the repository row into what travels through the API.
func toCategoryWithCount(fila repositories.CategoryWithAccount) CategoryWithCount {
	return CategoryWithCount{
		Category: Category{ID: fila.ID, DevelopmentOnly: fila.DevelopmentOnly, Name: fila.Name, Active: fila.Active},
		Tickets:  fila.Tickets,
	}
}

// toSubcategoryWithCount translates the repository row into what travels through the API.
func toSubcategoryWithCount(fila repositories.SubcategoryWithAccount) SubcategoryWithCount {
	return SubcategoryWithCount{
		Subcategory: Subcategory{
			ID: fila.ID, CategoryID: fila.CategoryID, Name: fila.Name, Active: fila.Active,
		},
		Tickets: fila.Tickets,
	}
}

// subcategoryWithAccount reads a subcategory with its ticket count after changing it.
func (s *Service) subcategoryWithAccount(id int64) (SubcategoryWithCount, error) {
	fila, err := s.categories.SubcategoryWithCount(id)
	if err != nil {
		return SubcategoryWithCount{}, translateSubcategory(err)
	}

	return toSubcategoryWithCount(fila), nil
}

// toSubcategory translates a repository subcategory into the one that travels inside a ticket.
func toSubcategory(subcategory repositories.TicketSubcategory) *Subcategory {
	return &Subcategory{
		ID: subcategory.ID, CategoryID: subcategory.CategoryID, Name: subcategory.Name,
		Active: subcategory.Active,
	}
}

// toSubcategoryOf does the same with one that may not exist: without a subcategory nothing is invented.
func toSubcategoryOf(subcategory *repositories.TicketSubcategory) *Subcategory {
	if subcategory == nil {
		return nil
	}

	return toSubcategory(*subcategory)
}

// idOfSubcategory returns the ticket's foreign key, or nil when there is no subcategory.
func idOfSubcategory(subcategory *repositories.TicketSubcategory) *int64 {
	if subcategory == nil {
		return nil
	}

	return &subcategory.ID
}

// subcategoriesOf reads several subcategories at once and leaves them ready to attach to a list of
// tickets. It is what avoids asking one by one when rendering a page.
func (s *Service) subcategoriesOf(ids []int64) (map[int64]*Subcategory, error) {
	filas, err := s.categories.SubcategoriesByIDs(ids)
	if err != nil {
		return nil, err
	}

	byID := make(map[int64]*Subcategory, len(filas))
	for id, fila := range filas {
		byID[id] = toSubcategory(fila)
	}

	return byID, nil
}

// toCategory translates a repository category into the one that travels inside a ticket.
func toCategory(category repositories.TicketCategory) *Category {
	if category.ID == 0 {
		return nil
	}
	return &Category{ID: category.ID, Name: category.Name, Active: category.Active, DevelopmentOnly: category.DevelopmentOnly}
}

// categoriesOf reads several categories at once and leaves them ready to attach to a ticket list.
// It is what avoids asking one by one when rendering a page.
func (s *Service) categoriesOf(ids []int64) (map[int64]*Category, error) {
	filas, err := s.categories.CategoriesByIDs(ids)
	if err != nil {
		return nil, err
	}

	byID := make(map[int64]*Category, len(filas))
	for id, fila := range filas {
		byID[id] = toCategory(fila)
	}

	return byID, nil
}

// translateCategory turns the repository error into the service error, which is the one that travels to the API.
func translateCategory(err error) error {
	if errors.Is(err, repositories.ErrCategoryNotFound) {
		return ErrCategoryNotFound
	}

	return err
}

// translateSubcategory does the same with subcategories.
func translateSubcategory(err error) error {
	if errors.Is(err, repositories.ErrSubcategoryNotFound) {
		return ErrSubcategoryNotFound
	}

	return err
}

// sameID compares two optional foreign keys: nil is only equal to nil.
func sameID(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}

	return *a == *b
}