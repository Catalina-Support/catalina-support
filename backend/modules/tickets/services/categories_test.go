package services

import (
	"errors"
	"strings"
	"testing"
	"time"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// catalogStub is a fake `Catalog` for testing the service rules without a database.
//
// It implements what these tests ask; the rest is inherited from the embedded `Catalog`, which is
// nil: if a test calls something that is not here, it crashes and the gap becomes visible.
type catalogStub struct {
	Catalog
	byID     map[int64]repositories.TicketCategory
	active   int64
	createds []repositories.TicketCategory
	updated  *repositories.TicketCategory

	// Subcategories and how many active ones each category has, which is what decides whether the ticket
	// is required to choose one.
	subcategories         map[int64]repositories.TicketSubcategory
	activeByCategory      map[int64]int64
	subcategoriesCreateds []repositories.TicketSubcategory
	subcategoryEditada    *repositories.TicketSubcategory

	// The tag catalog, indexed by normalized name —which is how it is looked up—, the ticket
	// count each one carries, and what the tests want to check afterward.
	tags         map[string]repositories.TicketTagName
	accounts     map[int64]int64
	tagsCreateds []repositories.TicketTagName
	tagEditada   *repositories.TicketTagName
	tagBorrada   *int64

	// What the two lists return: the usual suggestions and the full catalog.
	sugeridas []repositories.TagWithAccount
	catalog   []repositories.TagWithAccount
}

func (c *catalogStub) ListTags(prefijo string, limit int) ([]repositories.TagWithAccount, error) {
	return c.sugeridas, nil
}

func (c *catalogStub) ListAllTags() ([]repositories.TagWithAccount, error) {
	return c.catalog, nil
}

func (c *catalogStub) ListSystemTags(systemID int64) ([]repositories.TagWithAccount, error) {
	return nil, nil
}

func (c *catalogStub) CountSystemTags(systemID int64) (int64, error) {
	return 0, nil
}

func (c *catalogStub) ListGlobalDevelopmentTags() ([]repositories.TagWithAccount, error) {
	return nil, nil
}

func (c *catalogStub) TagNameByGlobalDevelopmentNormalized(normalized string) (repositories.TicketTagName, error) {
	return repositories.TicketTagName{}, repositories.ErrTagNotFound
}

func (c *catalogStub) TagNameBySystemNormalized(systemID int64, normalized string) (repositories.TicketTagName, error) {
	return repositories.TicketTagName{}, repositories.ErrTagNotFound
}

func (c *catalogStub) TagNameByID(id int64) (repositories.TicketTagName, error) {
	if tag, there_is := c.tags[""]; there_is && tag.ID == id {
		return tag, nil
	}
	return repositories.TicketTagName{}, repositories.ErrTagNotFound
}

func (c *catalogStub) TagNameByNormalized(normalized string) (repositories.TicketTagName, error) {
	if tag, there_is := c.tags[normalized]; there_is {
		return tag, nil
	}

	return repositories.TicketTagName{}, repositories.ErrTagNotFound
}

func (c *catalogStub) CreateTagName(name repositories.TicketTagName) (repositories.TicketTagName, error) {
	if c.tags == nil {
		c.tags = map[string]repositories.TicketTagName{}
	}
	if _, there_is := c.tags[name.Normalized]; there_is {
		return repositories.TicketTagName{}, repositories.ErrTagDuplicate
	}

	name.ID = 77
	c.tags[name.Normalized] = name
	c.tagsCreateds = append(c.tagsCreateds, name)

	return name, nil
}

func (c *catalogStub) UpdateTagName(name repositories.TicketTagName) error {
	c.tagEditada = &name

	// The map is keyed by normalized name, so renaming changes its key.
	for key, tag := range c.tags {
		if tag.ID == name.ID {
			delete(c.tags, key)
		}
	}
	if c.tags == nil {
		c.tags = map[string]repositories.TicketTagName{}
	}
	c.tags[name.Normalized] = name

	return nil
}

func (c *catalogStub) DeleteTagName(id int64) error {
	c.tagBorrada = &id

	return nil
}

func (c *catalogStub) CountTicketsWithTag(id int64) (int64, error) { return c.accounts[id], nil }

func (c *catalogStub) CategoryByID(id int64) (repositories.TicketCategory, error) {
	if category, there_is := c.byID[id]; there_is {
		return category, nil
	}

	return repositories.TicketCategory{}, repositories.ErrCategoryNotFound
}

func (c *catalogStub) CategoryByNormalized(normalized string) (repositories.TicketCategory, error) {
	for _, category := range c.byID {
		if category.Normalized == normalized {
			return category, nil
		}
	}

	return repositories.TicketCategory{}, repositories.ErrCategoryNotFound
}

func (c *catalogStub) CountActiveCategories() (int64, error) { return c.active, nil }

func (c *catalogStub) SubcategoryByID(id int64) (repositories.TicketSubcategory, error) {
	if subcategory, there_is := c.subcategories[id]; there_is {
		return subcategory, nil
	}

	return repositories.TicketSubcategory{}, repositories.ErrSubcategoryNotFound
}

func (c *catalogStub) SubcategoryByNormalized(categoryID int64, normalized string) (repositories.TicketSubcategory, error) {
	for _, subcategory := range c.subcategories {
		if subcategory.CategoryID == categoryID && subcategory.Normalized == normalized {
			return subcategory, nil
		}
	}

	return repositories.TicketSubcategory{}, repositories.ErrSubcategoryNotFound
}

func (c *catalogStub) CountActiveSubcategories(categoryID int64) (int64, error) {
	return c.activeByCategory[categoryID], nil
}

func (c *catalogStub) CreateSubcategory(subcategory repositories.TicketSubcategory) (repositories.TicketSubcategory, error) {
	if c.subcategories == nil {
		c.subcategories = map[int64]repositories.TicketSubcategory{}
	}
	if _, there_is := c.subcategories[subcategory.ID]; there_is {
		return repositories.TicketSubcategory{}, repositories.ErrSubcategoryDuplicate
	}

	subcategory.ID = 88
	c.subcategories[subcategory.ID] = subcategory
	c.subcategoriesCreateds = append(c.subcategoriesCreateds, subcategory)

	return subcategory, nil
}

func (c *catalogStub) UpdateSubcategory(subcategory repositories.TicketSubcategory) error {
	c.subcategoryEditada = &subcategory
	if c.subcategories == nil {
		c.subcategories = map[int64]repositories.TicketSubcategory{}
	}
	c.subcategories[subcategory.ID] = subcategory

	return nil
}

func (c *catalogStub) SubcategoryWithCount(id int64) (repositories.SubcategoryWithAccount, error) {
	subcategory, err := c.SubcategoryByID(id)
	if err != nil {
		return repositories.SubcategoryWithAccount{}, err
	}

	return repositories.SubcategoryWithAccount{
		ID: subcategory.ID, CategoryID: subcategory.CategoryID, Name: subcategory.Name,
		Normalized: subcategory.Normalized, Active: subcategory.Active,
	}, nil
}

func (c *catalogStub) UpdateCategory(category repositories.TicketCategory) error {
	c.updated = &category
	if c.byID == nil {
		c.byID = map[int64]repositories.TicketCategory{}
	}
	c.byID[category.ID] = category

	return nil
}

func (c *catalogStub) CreateCategory(category repositories.TicketCategory) (repositories.TicketCategory, error) {
	category.ID = 99
	c.createds = append(c.createds, category)

	return category, nil
}

func (c *catalogStub) CategoryWithCount(id int64) (repositories.CategoryWithAccount, error) {
	category, err := c.CategoryByID(id)
	if err != nil {
		return repositories.CategoryWithAccount{}, err
	}

	return repositories.CategoryWithAccount{
		ID:         category.ID,
		Name:       category.Name,
		Normalized: category.Normalized,
		Active:     category.Active,
	}, nil
}

// TestNormalizeTag: lowercase, spaces to hyphens, no accents, and everything that is not a
// letter, number, or hyphen removed (docs/modules/tickets.md, decision 68).
func TestNormalizeTag(t *testing.T) {
	cases := []struct {
		bruta  string
		quiere string
	}{
		{"Red Wifi", "red-wifi"},
		{"  Licencia Office  ", "licencia-office"},
		{"CONTRASEÑA", "contrasena"},
		{"Aplicación", "aplicacion"},
		{"red--wifi", "red-wifi"},
		{"red_wifi", "redwifi"},
		{"¿qué?", "que"},
		{"2026", "2026"},
		// The inner hyphen stays, and the ones at the ends are dropped.
		{"-red-", "red"},
	}

	for _, caso := range cases {
		obtenida, err := NormalizeTag(caso.bruta)
		if err != nil {
			t.Fatalf("NormalizarEtiqueta(%q) falló: %v", caso.bruta, err)
		}
		if obtenida != caso.quiere {
			t.Fatalf("NormalizarEtiqueta(%q) = %q, se esperaba %q", caso.bruta, obtenida, caso.quiere)
		}
	}

	// **A tag that comes out empty is rejected**: only signs or spaces is not a tag.
	for _, bruta := range []string{"", "   ", "!!!", "¿?", "..."} {
		if _, err := NormalizeTag(bruta); !errors.Is(err, ErrTagRequired) {
			t.Fatalf("%q debería rechazarse con %v y salió %v", bruta, ErrTagRequired, err)
		}
	}

	// And one that exceeds the limit too, instead of storing something that breaks the chip:
	larga := make([]rune, MaxTagLength+1)
	for i := range larga {
		larga[i] = 'a'
	}
	if _, err := NormalizeTag(string(larga)); !errors.Is(err, ErrTagTooLong) {
		t.Fatalf("una etiqueta de más de %d caracteres debería rechazarse con %v", MaxTagLength, ErrTagTooLong)
	}
}

// TestNormalizeTags: the same tag twice is once, and the order in which they are
// written is preserved, which is the screen's order.
func TestNormalizeTags(t *testing.T) {
	obtenidas, err := NormalizeTags([]string{"Red Wifi", "red-wifi", "Licencias", "  licencias  ", "Impresoras"})
	if err != nil {
		t.Fatalf("NormalizarEtiquetas falló: %v", err)
	}

	quiere := []string{"red-wifi", "licencias", "impresoras"}
	if len(obtenidas) != len(quiere) {
		t.Fatalf("se esperaban %v y salieron %v", quiere, obtenidas)
	}
	for i := range quiere {
		if obtenidas[i] != quiere[i] {
			t.Fatalf("se esperaban %v y salieron %v", quiere, obtenidas)
		}
	}

	if _, err := NormalizeTags([]string{"red", "!!!"}); !errors.Is(err, ErrTagRequired) {
		t.Fatalf("una etiqueta vacía en la lista debería rechazar la lista entera, y salió %v", err)
	}
}

// TestNormalizeCategory: the normalized name is lowercase and accent-free, and it is what prevents
// “Red” and “red” in the same catalog (decision 65).
func TestNormalizeCategory(t *testing.T) {
	cases := map[string]string{
		"Red":              "red",
		"  Software  ":     "software",
		"LICENCIAS":        "licencias",
		"Aplicación":       "aplicacion",
		"Impresoras":       "impresoras",
		"Software interno": "software interno",
	}

	for name, quiere := range cases {
		if obtenido := NormalizeCategory(name); obtenido != quiere {
			t.Fatalf("NormalizarCategoria(%q) = %q, se esperaba %q", name, obtenido, quiere)
		}
	}
}

// TestCategoryOfTicket: the three keys for a ticket's category —you did not set it, it does not exist, or
// it is retired—, which are three different things (decisions 65 and 66).
func TestCategoryOfTicket(t *testing.T) {
	servicio := &Service{categories: &catalogStub{byID: map[int64]repositories.TicketCategory{
		1: {ID: 1, Name: "Red", Normalized: "red", Active: true},
		2: {ID: 2, Name: "Retirada", Normalized: "retirada", Active: false},
	}}}

	if _, err := servicio.categoryToTicket(0); !errors.Is(err, ErrCategoryRequired) {
		t.Fatalf("sin categoría debería salir %v y salió %v", ErrCategoryRequired, err)
	}
	if _, err := servicio.categoryToTicket(99); !errors.Is(err, ErrCategoryNotFound) {
		t.Fatalf("una categoría que no existe debería salir %v y salió %v", ErrCategoryNotFound, err)
	}
	if _, err := servicio.categoryToTicket(2); !errors.Is(err, ErrCategoryInactive) {
		t.Fatalf("una categoría retirada debería salir %v y salió %v", ErrCategoryInactive, err)
	}

	category, err := servicio.categoryToTicket(1)
	if err != nil || category.ID != 1 {
		t.Fatalf("una categoría activa debería valer, y salió %v (%v)", category, err)
	}
}

// TestSubcategoryOfTicket: optional when the category has no active subcategories,
// required when it has them, and always from the ticket's category.
func TestSubcategoryOfTicket(t *testing.T) {
	uno := int64(1)
	siete := int64(7)
	ocho := int64(8)
	servicio := &Service{categories: &catalogStub{
		byID: map[int64]repositories.TicketCategory{
			1: {ID: 1, Name: "Software", Normalized: "software", Active: true},
			2: {ID: 2, Name: "General", Normalized: "general", Active: true},
		},
		activeByCategory: map[int64]int64{1: 2, 2: 0},
		subcategories: map[int64]repositories.TicketSubcategory{
			7: {ID: 7, CategoryID: 1, Name: "Web", Normalized: "web", Active: true},
			8: {ID: 8, CategoryID: 2, Name: "Otra", Normalized: "otra", Active: true},
		},
	}}

	// Category 2 has no active subcategories: without a subcategory it is valid, and sending one is rejected.
	if subcategory, err := servicio.subcategoryToTicket(repositories.TicketCategory{ID: 2}, nil); err != nil || subcategory != nil {
		t.Fatalf("sin subcategorías debería valer y salió %v (%v)", subcategory, err)
	}
	if _, err := servicio.subcategoryToTicket(repositories.TicketCategory{ID: 2}, &uno); !errors.Is(err, ErrSubcategoryNotAvailable) {
		t.Fatalf("una subcategoría en una categoría sin subcategorías debería salir %v y salió %v", ErrSubcategoryNotAvailable, err)
	}

	// Category 1 has active subcategories: without choosing one, no.
	if _, err := servicio.subcategoryToTicket(repositories.TicketCategory{ID: 1}, nil); !errors.Is(err, ErrSubcategoryRequired) {
		t.Fatalf("sin subcategoría debería salir %v y salió %v", ErrSubcategoryRequired, err)
	}

	// One from another category is not valid, even if it exists.
	if _, err := servicio.subcategoryToTicket(repositories.TicketCategory{ID: 1}, &ocho); !errors.Is(err, ErrSubcategoryMismatch) {
		t.Fatalf("una subcategoría de otra categoría debería salir %v y salió %v", ErrSubcategoryMismatch, err)
	}

	// One that does not exist and a retired one have their own keys.
	if _, err := servicio.subcategoryToTicket(repositories.TicketCategory{ID: 1}, &uno); !errors.Is(err, ErrSubcategoryNotFound) {
		t.Fatalf("una subcategoría que no existe debería salir %v y salió %v", ErrSubcategoryNotFound, err)
	}
	stub := servicio.categories.(*catalogStub)
	stub.subcategories[9] = repositories.TicketSubcategory{ID: 9, CategoryID: 1, Name: "Retirada", Normalized: "retirada", Active: false}
	nueve := int64(9)
	if _, err := servicio.subcategoryToTicket(repositories.TicketCategory{ID: 1}, &nueve); !errors.Is(err, ErrSubcategoryInactive) {
		t.Fatalf("una subcategoría retirada debería salir %v y salió %v", ErrSubcategoryInactive, err)
	}

	// The valid one is returned whole.
	subcategory, err := servicio.subcategoryToTicket(repositories.TicketCategory{ID: 1}, &siete)
	if err != nil || subcategory == nil || subcategory.ID != 7 {
		t.Fatalf("la subcategoría válida debería volver, y salió %v (%v)", subcategory, err)
	}
}

// TestCreateSubcategory: the name is normalized, the collision is within the category, and only the
// Administrator creates it.
func TestCreateSubcategory(t *testing.T) {
	stub := &catalogStub{
		byID: map[int64]repositories.TicketCategory{
			1: {ID: 1, Name: "Software", Normalized: "software", Active: true},
		},
		subcategories: map[int64]repositories.TicketSubcategory{
			7: {ID: 7, CategoryID: 1, Name: "Web", Normalized: "web", Active: true},
		},
	}
	servicio := &Service{categories: stub}

	created, err := servicio.CreateSubcategory(1, "  Escritorio  ", administrator)
	if err != nil {
		t.Fatalf("crear una subcategoría válida falló: %v", err)
	}
	if created.Name != "Escritorio" || created.CategoryID != 1 || created.ID != 88 {
		t.Fatalf("la subcategoría creada salió %+v", created)
	}
	if len(stub.subcategoriesCreateds) != 1 || stub.subcategoriesCreateds[0].Normalized != "escritorio" {
		t.Fatalf("la subcategoría no se guardó normalizada: %+v", stub.subcategoriesCreateds)
	}

	// The collision is compared within the category: “web” is already in 1.
	if _, err := servicio.CreateSubcategory(1, "WEB", administrator); !errors.Is(err, ErrSubcategoryDuplicate) {
		t.Fatalf("repetir el nombre debería salir %v y salió %v", ErrSubcategoryDuplicate, err)
	}

	if _, err := servicio.CreateSubcategory(1, "   ", administrator); !errors.Is(err, ErrSubcategoryNameRequired) {
		t.Fatalf("un nombre vacío debería salir %v y salió %v", ErrSubcategoryNameRequired, err)
	}

	for _, who := range []auth.Identity{support, development, user} {
		if _, err := servicio.CreateSubcategory(1, "Otra", who); !errors.Is(err, ErrSubcategoryForbidden) {
			t.Fatalf("el papel %s no puede crear subcategorías, y salió %v", who.Role, err)
		}
	}
}

// TestRetireSubcategory: retiring and reactivating is the Administrator's job, and retiring the last active one is
// allowed: the category ends up without subcategories again.
func TestRetireSubcategory(t *testing.T) {
	stub := &catalogStub{
		byID: map[int64]repositories.TicketCategory{
			1: {ID: 1, Name: "Software", Normalized: "software", Active: true},
		},
		subcategories: map[int64]repositories.TicketSubcategory{
			7: {ID: 7, CategoryID: 1, Name: "Web", Normalized: "web", Active: true},
		},
	}
	servicio := &Service{categories: stub, now: time.Now}

	retirada, err := servicio.SubcategoryState(7, false, administrator)
	if err != nil {
		t.Fatalf("retirar una subcategoría falló: %v", err)
	}
	if retirada.Active {
		t.Fatal("la subcategoría tenía que quedar retirada")
	}

	for _, who := range []auth.Identity{support, development, user} {
		if _, err := servicio.SubcategoryState(7, true, who); !errors.Is(err, ErrSubcategoryForbidden) {
			t.Fatalf("el papel %s no puede reactivarla, y salió %v", who.Role, err)
		}
	}
}

// TestRetireTheLastActive: the catalog cannot be left without any active category, because the
// creation form would have nothing to offer (decision 65). And retiring is **Administrator-only** (decision 64).
func TestRetireTheLastActive(t *testing.T) {
	nueva := func(active int64) *catalogStub {
		return &catalogStub{
			byID: map[int64]repositories.TicketCategory{
				1: {ID: 1, Name: "General", Normalized: "general", Active: true},
				2: {ID: 2, Name: "Red", Normalized: "red", Active: true},
			},
			active: active,
		}
	}

	// With two active ones, retiring one is allowed.
	servicio := &Service{categories: nueva(2), now: time.Now}
	category, err := servicio.CategoryState(2, false, administrator)
	if err != nil {
		t.Fatalf("con dos activas debería poder retirarse una, y salió %v", err)
	}
	if category.Active {
		t.Fatal("la categoría tenía que quedar retirada")
	}

	// With only one, no: it is the last one left for the creation form.
	servicio = &Service{categories: nueva(1), now: time.Now}
	if _, err := servicio.CategoryState(1, false, administrator); !errors.Is(err, ErrCategoryLastActive) {
		t.Fatalf("retirar la última activa debería salir %v y salió %v", ErrCategoryLastActive, err)
	}

	// Reactivating does not look at the number of active ones.
	if _, err := servicio.CategoryState(2, true, administrator); err != nil {
		t.Fatalf("reactivar no debería fallar, y salió %v", err)
	}

	// And whoever is not an Administrator neither retires nor reactivates.
	for _, who := range []auth.Identity{support, development, user} {
		if _, err := servicio.CategoryState(1, false, who); !errors.Is(err, ErrCategoryForbidden) {
			t.Fatalf("el papel %s no puede retirar, y salió %v", who.Role, err)
		}
	}
}

// TestPermissionsOfCatalog: **the catalog is maintained only by the Administrator** (decision 83, which corrects
// 73): the user, Support, and Development do not touch it, and the Administrator does.
func TestPermissionsOfCatalog(t *testing.T) {
	servicio := &Service{categories: &catalogStub{byID: map[int64]repositories.TicketCategory{
		1: {ID: 1, Name: "Red", Normalized: "red", Active: true},
	}}}

	for _, who := range []auth.Identity{user, support, development} {
		if _, err := servicio.CreateCategory("Nueva", who); !errors.Is(err, ErrCategoryForbidden) {
			t.Fatalf("el papel %s no puede crear categorías, y salió %v", who.Role, err)
		}
		if _, err := servicio.RenameCategory(1, "Otra", who); !errors.Is(err, ErrCategoryForbidden) {
			t.Fatalf("el papel %s no puede renombrar, y salió %v", who.Role, err)
		}
	}

	// The Administrator does. **Support does not**: they use it, they do not change it.
	for _, who := range []auth.Identity{administrator} {
		if _, err := servicio.CreateCategory("Nueva", who); err != nil {
			t.Fatalf("el papel %s debería poder crear, y salió %v", who.Role, err)
		}
	}

	// The empty name is rejected before writing anything.
	if _, err := servicio.CreateCategory("   ", administrator); !errors.Is(err, ErrCategoryNameRequired) {
		t.Fatalf("un nombre vacío debería salir %v y salió %v", ErrCategoryNameRequired, err)
	}
}

// TestRenameDuplicateCategory: renaming to a name that already exists is rejected by comparing the
// **normalized** form, so “RED” collides with “red”; renaming itself to itself, no.
func TestRenameDuplicateCategory(t *testing.T) {
	servicio := &Service{categories: &catalogStub{byID: map[int64]repositories.TicketCategory{
		1: {ID: 1, Name: "Red", Normalized: "red", Active: true},
		2: {ID: 2, Name: "Software", Normalized: "software", Active: true},
	}}}

	if _, err := servicio.RenameCategory(1, "SOFTWARE", administrator); !errors.Is(err, ErrCategoryDuplicate) {
		t.Fatalf("renombrar a un nombre ya existente debería salir %v y salió %v", ErrCategoryDuplicate, err)
	}

	category, err := servicio.RenameCategory(1, "Red Wifi", administrator)
	if err != nil {
		t.Fatalf("renombrar a un nombre libre debería valer, y salió %v", err)
	}
	if category.Name != "Red Wifi" {
		t.Fatalf("el nombre quedó en %q", category.Name)
	}

	// To itself, changing only the case: it is not a collision.
	if _, err := servicio.RenameCategory(1, "RED WIFI", administrator); err != nil {
		t.Fatalf("renombrarse a sí misma no debería chocar, y salió %v", err)
	}
}

// TestInternalInheritsCategoryAndTags: the category and tags are **the case's**, and the internal ticket
// inherits them from its main ticket when read (docs/modules/tickets.md, decision 67).
func TestInternalInheritsCategoryAndTags(t *testing.T) {
	subcategoryID := int64(7)
	categoryID := int64(5)
	main := repositories.Ticket{ID: 10, Number: "CS-2026-0001", Subject: "Asunto", CategoryID: &categoryID, SubcategoryID: &subcategoryID}
	internal := repositories.InternalTicket{ID: 20, TicketID: 10, Number: "INT-CS-2026-0001", State: "new"}

	category := &Category{ID: 5, Name: "Red", Active: true}
	subcategory := &Subcategory{ID: 7, CategoryID: 5, Name: "Wi-Fi", Active: true}
	tags := []string{"red-wifi", "manana"}

	servicio := &Service{}
	convertido := servicio.toTicketInternal(internal, main, map[int64]auth.Account{}, category, subcategory, tags)

	if convertido.Number != "INT-CS-2026-0001" || !convertido.Internal {
		t.Fatalf("el interno se convirtió mal: %+v", convertido)
	}
	if convertido.Subject != "Asunto" {
		t.Fatal("el interno tiene que heredar el asunto de su principal")
	}
	if convertido.Category == nil || convertido.Category.ID != 5 || convertido.Category.Name != "Red" {
		t.Fatalf("el interno tiene que heredar la categoría de su principal, y salió %+v", convertido.Category)
	}
	if convertido.Subcategory == nil || convertido.Subcategory.ID != 7 || convertido.Subcategory.Name != "Wi-Fi" {
		t.Fatalf("el interno tiene que heredar la subcategoría de su principal, y salió %+v", convertido.Subcategory)
	}
	if len(convertido.Tags) != 2 || convertido.Tags[0] != "red-wifi" || convertido.Tags[1] != "manana" {
		t.Fatalf("el interno tiene que heredar las etiquetas de su principal, y salieron %v", convertido.Tags)
	}
}

// TestCreateTag: the name is normalized when stored, a duplicate collides by normalized
// name, and one that is not valid is rejected with the usual keys (decision 72).
func TestCreateTag(t *testing.T) {
	stub := &catalogStub{}
	servicio := &Service{categories: stub}

	// It is normalized: what is stored in the catalog is the hyphenated, lowercase form.
	created, err := servicio.CreateTag("  Red Wifi  ", administrator)
	if err != nil {
		t.Fatalf("crear una etiqueta debería valer, y salió %v", err)
	}
	if created.Tag != "red-wifi" || created.Tickets != 0 {
		t.Fatalf("la etiqueta salió %+v: se esperaba red-wifi con 0 tickets", created)
	}
	if len(stub.tagsCreateds) != 1 || stub.tagsCreateds[0].Normalized != "red-wifi" {
		t.Fatalf("el catálogo no recibió la etiqueta normalizada: %+v", stub.tagsCreateds)
	}

	// Duplicate, even if case and spaces change: it is a duplicate, compared by the normalized form.
	if _, err := servicio.CreateTag("RED-WIFI", administrator); !errors.Is(err, ErrTagDuplicate) {
		t.Fatalf("una etiqueta repetida debería salir %v y salió %v", ErrTagDuplicate, err)
	}

	// One that becomes empty after normalization: `tickets.tag.required`.
	if _, err := servicio.CreateTag("!!!", administrator); !errors.Is(err, ErrTagRequired) {
		t.Fatalf("una etiqueta sin nada debería salir %v y salió %v", ErrTagRequired, err)
	}

	// And one that exceeds the limit: `tickets.tag.tooLong`.
	if _, err := servicio.CreateTag(strings.Repeat("a", MaxTagLength+1), administrator); !errors.Is(err, ErrTagTooLong) {
		t.Fatalf("una etiqueta demasiado larga debería salir %v y salió %v", ErrTagTooLong, err)
	}
}

// TestRenameTag: the catalog row is changed —and the change applies to all tickets that
// carry it—, the path is normalized before looking it up, and renaming itself is not a duplicate.
func TestRenameTag(t *testing.T) {
	// A new catalog per scenario: renaming moves the map's keys and chaining scenarios on
	// the same one would stop testing what each name says.
	base := func() *catalogStub {
		return &catalogStub{
			tags: map[string]repositories.TicketTagName{
				"red-wifi": {ID: 1, Tag: "red-wifi", Normalized: "red-wifi"},
				"software": {ID: 2, Tag: "software", Normalized: "software"},
			},
			accounts: map[int64]int64{1: 3, 2: 0},
		}
	}

	// The catalog row is changed, which is what reaches all tickets that carry it.
	stub := base()
	servicio := &Service{categories: stub}
	renombrada, err := servicio.RenameTag("red-wifi", "wifi-casa", administrator)
	if err != nil {
		t.Fatalf("renombrar debería valer, y salió %v", err)
	}
	if renombrada.Tag != "wifi-casa" || renombrada.Tickets != 3 {
		t.Fatalf("la etiqueta renombrada salió %+v", renombrada)
	}
	if stub.tagEditada == nil || stub.tagEditada.Normalized != "wifi-casa" {
		t.Fatalf("el catálogo no guardó el nombre nuevo: %+v", stub.tagEditada)
	}

	// The path is normalized before looking it up: `Red Wifi` finds `red-wifi`.
	if _, err := (&Service{categories: base()}).RenameTag("Red Wifi", "wifi-casa", administrator); err != nil {
		t.Fatalf("la etiqueta de la ruta tendría que normalizarse, y salió %v", err)
	}

	// To a name that already exists: collision, compared by the normalized form.
	if _, err := (&Service{categories: base()}).RenameTag("software", "RED-WIFI", administrator); !errors.Is(err, ErrTagDuplicate) {
		t.Fatalf("renombrar a una etiqueta que ya existe debería salir %v y salió %v", ErrTagDuplicate, err)
	}

	// Renaming itself by changing only the case: valid and not a duplicate.
	if _, err := (&Service{categories: base()}).RenameTag("software", "SOFTWARE", administrator); err != nil {
		t.Fatalf("renombrarse a sí misma no debería chocar, y salió %v", err)
	}

	// One that does not exist: `tickets.tag.notFound`.
	if _, err := (&Service{categories: base()}).RenameTag("no-existe", "otra", administrator); !errors.Is(err, ErrTagNotFound) {
		t.Fatalf("una etiqueta que no existe debería salir %v y salió %v", ErrTagNotFound, err)
	}
}

// TestRetireTag: retiring it removes it from the catalog —and from its tickets, through the foreign key—, it is
// **Administrator-only**, and one that does not exist is a “not found” (decisions 72 and 73).
func TestRetireTag(t *testing.T) {
	stub := &catalogStub{
		tags: map[string]repositories.TicketTagName{
			"red-wifi": {ID: 1, Tag: "red-wifi", Normalized: "red-wifi"},
		},
	}
	servicio := &Service{categories: stub}

	for _, who := range []auth.Identity{support, development, user} {
		if err := servicio.DeleteTag("red-wifi", who); !errors.Is(err, ErrTagForbidden) {
			t.Fatalf("el papel %s no puede retirar etiquetas, y salió %v", who.Role, err)
		}
	}
	if stub.tagBorrada != nil {
		t.Fatal("un papel que no puede retirar no debería haber borrado nada")
	}

	if err := servicio.DeleteTag("no-existe", administrator); !errors.Is(err, ErrTagNotFound) {
		t.Fatalf("retirar una etiqueta que no existe debería salir %v y salió %v", ErrTagNotFound, err)
	}

	if err := servicio.DeleteTag("Red Wifi", administrator); err != nil {
		t.Fatalf("el Administrador debería poder retirarla, y salió %v", err)
	}
	if stub.tagBorrada == nil || *stub.tagBorrada != 1 {
		t.Fatalf("no se borró la etiqueta del catálogo: %+v", stub.tagBorrada)
	}
}

// TestFactoryAuthorInTheCatalog: the factory account is not in `users`, so the author that is
// stored is **nil** and not the zero of its identifier, which does not exist and would break the foreign key. And
// creating **does not fail** (docs/modules/tickets.md, decisions 64, 72, and 73).
func TestFactoryAuthorInTheCatalog(t *testing.T) {
	fabrica := auth.Identity{ID: 0, Factory: true, Role: auth.RoleAdministrator}

	stub := &catalogStub{}
	servicio := &Service{categories: stub}

	if _, err := servicio.CreateTag("sin-tickets", fabrica); err != nil {
		t.Fatalf("la cuenta de fábrica debería poder crear una etiqueta, y salió %v", err)
	}
	if len(stub.tagsCreateds) != 1 || stub.tagsCreateds[0].CreatedByID != nil {
		t.Fatalf("la etiqueta de la cuenta de fábrica tenía que quedar sin autor: %+v", stub.tagsCreateds)
	}

	if _, err := servicio.CreateCategory("Sin autor", fabrica); err != nil {
		t.Fatalf("la cuenta de fábrica debería poder crear una categoría, y salió %v", err)
	}
	if len(stub.createds) != 1 || stub.createds[0].CreatedByID != nil {
		t.Fatalf("la categoría de la cuenta de fábrica tenía que quedar sin autor: %+v", stub.createds)
	}

	// And an account that is in `users` still leaves its identifier: the fix does not take the
	// author away from anyone.
	withAutor := &catalogStub{}
	if _, err := (&Service{categories: withAutor}).CreateTag("con-autor", administrator); err != nil {
		t.Fatalf("el Administrador debería poder crear una etiqueta, y salió %v", err)
	}
	if len(withAutor.tagsCreateds) != 1 || withAutor.tagsCreateds[0].CreatedByID == nil ||
		*withAutor.tagsCreateds[0].CreatedByID != administrator.ID {
		t.Fatalf("la etiqueta del Administrador tenía que guardar su autor: %+v", withAutor.tagsCreateds)
	}
}

// TestFullListOfTags: with the full catalog **all** of them come out —including the tag that
// no ticket carries, which the ten suggestions would leave out— and without it, it behaves as usual
// (docs/modules/tickets.md, decision 72).
func TestFullListOfTags(t *testing.T) {
	servicio := &Service{categories: &catalogStub{
		sugeridas: []repositories.TagWithAccount{{Tag: "usada", Tickets: 3}},
		catalog: []repositories.TagWithAccount{
			{Tag: "sin-tickets", Tickets: 0},
			{Tag: "usada", Tickets: 3},
		},
	}}

	// Without the full catalog: the usual ten suggestions, which is the dropdown.
	sugeridas, err := servicio.Tags("", false)
	if err != nil {
		t.Fatalf("Tags sin catálogo completo falló: %v", err)
	}
	if len(sugeridas) != 1 || sugeridas[0].Tag != "usada" {
		t.Fatalf("sin catálogo completo tenían que salir sólo las sugeridas: %+v", sugeridas)
	}

	// With the full catalog: everything, and the one that no ticket carries is included.
	completo, err := servicio.Tags("", true)
	if err != nil {
		t.Fatalf("Tags con catálogo completo falló: %v", err)
	}
	if len(completo) != 2 {
		t.Fatalf("el catálogo completo tenía que traer las dos etiquetas y trajo %+v", completo)
	}

	encontrada := false
	for _, tag := range completo {
		if tag.Tag == "sin-tickets" {
			encontrada = true
			if tag.Tickets != 0 {
				t.Fatalf("la etiqueta sin tickets dice llevar %d", tag.Tickets)
			}
		}
	}
	if !encontrada {
		t.Fatalf("el listado completo no incluye la etiqueta que no lleva ningún ticket: %+v", completo)
	}
}

// TestPermissionsOfTheTags: **the catalog is maintained only by the Administrator** (decision 83, which
// corrects 73): neither Development, nor Support, nor the user touch it.
func TestPermissionsOfTheTags(t *testing.T) {
	nuevo := func() *catalogStub {
		return &catalogStub{
			tags: map[string]repositories.TicketTagName{
				"red-wifi": {ID: 1, Tag: "red-wifi", Normalized: "red-wifi"},
			},
		}
	}

	for _, who := range []auth.Identity{support, development, user} {
		servicio := &Service{categories: nuevo()}
		if _, err := servicio.CreateTag("nueva", who); !errors.Is(err, ErrTagForbidden) {
			t.Fatalf("el papel %s no puede crear etiquetas, y salió %v", who.Role, err)
		}
		if _, err := servicio.RenameTag("red-wifi", "otra", who); !errors.Is(err, ErrTagForbidden) {
			t.Fatalf("el papel %s no puede renombrar etiquetas, y salió %v", who.Role, err)
		}
	}

	for _, who := range []auth.Identity{administrator} {
		servicio := &Service{categories: nuevo()}
		if _, err := servicio.CreateTag("nueva", who); err != nil {
			t.Fatalf("el papel %s debería poder crear, y salió %v", who.Role, err)
		}
		if _, err := servicio.RenameTag("red-wifi", "otra", who); err != nil {
			t.Fatalf("el papel %s debería poder renombrar, y salió %v", who.Role, err)
		}
	}
}
