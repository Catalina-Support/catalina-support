package repositories

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"catalina-support/backend/shared/config"
	"catalina-support/backend/shared/database"
)

type loggerOfErrores struct {
	errors []error
}

func (l *loggerOfErrores) LogMode(logger.LogLevel) logger.Interface { return l }
func (l *loggerOfErrores) Info(context.Context, string, ...any)     {}
func (l *loggerOfErrores) Warn(context.Context, string, ...any)     {}
func (l *loggerOfErrores) Error(_ context.Context, _ string, args ...any) {
	for _, arg := range args {
		if err, ok := arg.(error); ok {
			l.errors = append(l.errors, err)
		}
	}
}
func (l *loggerOfErrores) Trace(_ context.Context, _ time.Time, _ func() (string, int64), err error) {
	if err != nil {
		l.errors = append(l.errors, err)
	}
}

// The catalog repository tests run **against the real database**, because what
// must be checked here is the SQL: that the normalized name is unique, that a ticket's
// tags are fully replaced, and that filters by category, tag, and search find what
// they are supposed to find.
//
// Everything is done **inside a transaction that is undone at the end**, so nothing remains in the
// database, and without a database at hand the tests **are skipped**: `go test ./...` must keep
// serving what does not need containers.

func TestCatalogOfCategories(t *testing.T) {
	categories, _, tx := repositorioOfTest(t)

	before, err := categories.CountActiveCategories()
	if err != nil {
		t.Fatalf("CountActiveCategories falló: %v", err)
	}

	created, err := categories.CreateCategory(TicketCategory{
		Name: "Prueba Categoría", Normalized: "prueba-categoria", Active: true,
	})
	if err != nil {
		t.Fatalf("CreateCategory falló: %v", err)
	}
	if created.ID == 0 {
		t.Fatal("la categoría creada no tiene identificador")
	}

	// The normalized name is unique: the same category again does not enter.
	if _, err := categories.CreateCategory(TicketCategory{
		Name: "PRUEBA CATEGORIA", Normalized: "prueba-categoria", Active: true,
	}); !errors.Is(err, ErrCategoryDuplicate) {
		t.Fatalf("repetir el nombre normalizado debería salir %v y salió %v", ErrCategoryDuplicate, err)
	}

	// And it can be read by it.
	byName, err := categories.CategoryByNormalized("prueba-categoria")
	if err != nil {
		t.Fatalf("CategoryByNormalized falló: %v", err)
	}
	if byName.ID != created.ID {
		t.Fatalf("se leyó la categoría %d y se esperaba la %d", byName.ID, created.ID)
	}

	// The catalog shows it with its ticket count, which for now is zero.
	list, err := categories.ListCategories(false)
	if err != nil {
		t.Fatalf("ListCategories falló: %v", err)
	}
	encontrada := false
	for _, fila := range list {
		if fila.ID == created.ID {
			encontrada = true
			if fila.Tickets != 0 {
				t.Fatalf("una categoría recién creada tiene %d tickets", fila.Tickets)
			}
			if fila.Name != "Prueba Categoría" || !fila.Active {
				t.Fatalf("la categoría salió mal: %+v", fila)
			}
		}
	}
	if !encontrada {
		t.Fatal("la categoría creada no aparece en el catálogo")
	}

	// The “active only” filter does not leave it out while it is active.
	active, err := categories.ListCategories(true)
	if err != nil {
		t.Fatalf("ListCategories(soloActivas) falló: %v", err)
	}
	for _, fila := range active {
		if fila.ID == created.ID && !fila.Active {
			t.Fatal("el filtro de activas devolvió una retirada")
		}
	}

	// Retiring it means deactivating it, and it counts one fewer active category.
	created.Active = false
	if err := categories.UpdateCategory(created); err != nil {
		t.Fatalf("UpdateCategory falló: %v", err)
	}

	after, err := categories.CountActiveCategories()
	if err != nil {
		t.Fatalf("CountActiveCategories falló: %v", err)
	}
	if after != before {
		t.Fatalf("se esperaban %d activas después de retirar la creada y hay %d", before, after)
	}

	// And it still appears with its count: retiring does not delete it (decision 66).
	withAccount, err := categories.CategoryWithCount(created.ID)
	if err != nil {
		t.Fatalf("CategoryWithCount falló: %v", err)
	}
	if withAccount.Active {
		t.Fatal("la categoría tenía que quedar retirada")
	}

	// The save relies on the transaction: none of this remains at the end.
	if err := tx.Rollback().Error; err != nil {
		t.Fatalf("no se pudo deshacer la transacción: %v", err)
	}
}

func TestSubcategoriesOfCatalog(t *testing.T) {
	categories, tickets, tx := repositorioOfTest(t)
	user := primerUser(t, tx)

	sufijo := strconv.FormatInt(time.Now().UnixNano(), 36)
	a, err := categories.CreateCategory(TicketCategory{
		Name: "Subcategorías A " + sufijo, Normalized: "subcategorias-a-" + sufijo, Active: true,
	})
	if err != nil {
		t.Fatalf("CreateCategory A falló: %v", err)
	}
	other, err := categories.CreateCategory(TicketCategory{
		Name: "Subcategorías B " + sufijo, Normalized: "subcategorias-b-" + sufijo, Active: true,
	})
	if err != nil {
		t.Fatalf("CreateCategory B falló: %v", err)
	}

	web, err := categories.CreateSubcategory(TicketSubcategory{
		CategoryID: a.ID, Name: "Web", Normalized: "web", Active: true,
	})
	if err != nil {
		t.Fatalf("CreateSubcategory falló: %v", err)
	}

	// The name is unique within its category, not across the whole catalog.
	if _, err := categories.CreateSubcategory(TicketSubcategory{
		CategoryID: a.ID, Name: "WEB", Normalized: "web", Active: true,
	}); !errors.Is(err, ErrSubcategoryDuplicate) {
		t.Fatalf("repetir en la misma categoría debería salir %v y salió %v", ErrSubcategoryDuplicate, err)
	}
	if _, err := categories.CreateSubcategory(TicketSubcategory{
		CategoryID: other.ID, Name: "Web", Normalized: "web", Active: true,
	}); err != nil {
		t.Fatalf("el mismo nombre en otra categoría debería valer, y salió %v", err)
	}

	// The active count is what decides whether the ticket is required to choose one.
	if total, err := categories.CountActiveSubcategories(a.ID); err != nil || total != 1 {
		t.Fatalf("la categoría A debería tener 1 activa, y salió %d (%v)", total, err)
	}

	// The composite foreign key prevents saving a subcategory from another category.
	number := "SUB-" + sufijo
	if err := tx.SavePoint("antes_de_la_subcategoria").Error; err != nil {
		t.Fatalf("no se pudo crear el punto de guardado: %v", err)
	}
	if _, err := tickets.CreateTicket(tx, CreateTicketInput{
		Number: number, NumberYear: 2999, NumberSeq: 1, Subject: "Prueba de subcategoría",
		Description: "<p>Prueba</p>", State: StateNew, Priority: PriorityMedium,
		CategoryID: &other.ID, SubcategoryID: &web.ID, RequesterID: user, CreatedByID: user,
	}); err == nil {
		t.Fatal("la base tenía que rechazar una subcategoría de otra categoría")
	}
	// The foreign key aborts the transaction: it returns to the previous point to keep testing.
	if err := tx.RollbackTo("antes_de_la_subcategoria").Error; err != nil {
		t.Fatalf("no se pudo volver al punto de guardado: %v", err)
	}

	// The correct pair is saved and can be filtered and searched by it.
	if _, err := tickets.CreateTicket(tx, CreateTicketInput{
		Number: number + "-ok", NumberYear: 2999, NumberSeq: 2, Subject: "Prueba de subcategoría",
		Description: "<p>Prueba</p>", State: StateNew, Priority: PriorityMedium,
		CategoryID: &a.ID, SubcategoryID: &web.ID, RequesterID: user, CreatedByID: user,
	}); err != nil {
		t.Fatalf("la pareja correcta debería guardarse, y salió %v", err)
	}

	filtrados, _, err := tickets.List(Filters{SubcategoryID: &web.ID, Page: 1, PerPage: 100})
	if err != nil {
		t.Fatalf("el filtro por subcategoría falló: %v", err)
	}
	if len(filtrados) != 1 || filtrados[0].SubcategoryID == nil || *filtrados[0].SubcategoryID != web.ID {
		t.Fatalf("el filtro por subcategoría devolvió %v", idsOfTickets(filtrados))
	}

	founds, _, err := tickets.List(Filters{Query: "Web", Page: 1, PerPage: 100})
	if err != nil {
		t.Fatalf("la búsqueda por subcategoría falló: %v", err)
	}
	if !containsTicket(founds, filtrados[0].ID) {
		t.Fatalf("la búsqueda no encontró el ticket por el nombre de su subcategoría: %v", idsOfTickets(founds))
	}

	// Retiring it removes it from the active ones but not from the tickets that have it.
	web.Active = false
	if err := categories.UpdateSubcategory(web); err != nil {
		t.Fatalf("UpdateSubcategory falló: %v", err)
	}
	if total, err := categories.CountActiveSubcategories(a.ID); err != nil || total != 0 {
		t.Fatalf("tras retirarla debería quedar 0 activa, y salió %d (%v)", total, err)
	}
}

func TestExpectedAbsenceDoesNotLogAsError(t *testing.T) {
	_, _, tx := repositorioOfTest(t)
	registro := &loggerOfErrores{}
	db := tx.Session(&gorm.Session{Logger: registro})
	repositorio := NewCategoryRepository(db)

	name := "ausente-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	if _, err := repositorio.CategoryByNormalized(name); !errors.Is(err, ErrCategoryNotFound) {
		t.Fatalf("la categoría ausente debería devolver %v y devolvió %v", ErrCategoryNotFound, err)
	}
	if len(registro.errors) != 0 {
		t.Fatalf("la ausencia esperada se registró como error: %v", registro.errors)
	}

	if err := db.Table("tabla_que_no_existe_para_prueba").Find(&[]struct{}{}).Error; err == nil {
		t.Fatal("la consulta inválida tenía que fallar")
	}
	if len(registro.errors) == 0 {
		t.Fatal("un error SQL real no llegó al logger")
	}
}

func TestCategoryTags(t *testing.T) {
	categories, _, tx := repositorioOfTest(t)

	user := primerUser(t, tx)
	ticket := primerTicket(t, tx)

	var categoryID int64
	if err := tx.Raw(`SELECT id FROM ticket_categories WHERE development_only LIMIT 1`).Scan(&categoryID).Error; err != nil {
		t.Fatalf("no se pudo leer una categoría de sistema: %v", err)
	}
	if categoryID == 0 {
		t.Skip("no hay categorías de sistema en el catálogo")
	}
	if err := tx.Model(&Ticket{}).Where("id = ?", ticket).Updates(map[string]any{
		"category_id": categoryID, "subcategory_id": nil,
	}).Error; err != nil {
		t.Fatalf("no se pudo asignar la categoría de sistema: %v", err)
	}

	name := "prueba-categoria-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	created, err := categories.CreateTagName(TicketTagName{
		Tag: name, Normalized: name, CategoryID: &categoryID, CreatedByID: &user,
	})
	if err != nil {
		t.Fatalf("CreateTagName falló: %v", err)
	}

	// It belongs to that category and is listed there with zero tickets.
	filas, err := categories.ListCategoryTags(categoryID)
	if err != nil {
		t.Fatalf("ListCategoryTags falló: %v", err)
	}
	found := false
	for _, fila := range filas {
		if fila.ID == created.ID && fila.Tickets == 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf("la etiqueta recién creada no aparece en su categoría: %v", filas)
	}

	// Replacing with a name that does not exist in the category is rejected, never created on the fly.
	if err := categories.ReplaceTags(tx, ticket, []string{name + "-inexistente"}, &categoryID, "development", user); !errors.Is(err, ErrTagNotFound) {
		t.Fatalf("ReplaceTags debía rechazar una etiqueta fuera de la categoría y salió %v", err)
	}
	if err := categories.ReplaceTags(tx, ticket, []string{name}, &categoryID, "development", user); err != nil {
		t.Fatalf("ReplaceTags falló: %v", err)
	}
	tags, err := categories.TagsByTicket(ticket)
	if err != nil || len(tags) != 1 || tags[0] != name {
		t.Fatalf("las etiquetas del ticket salieron %v (%v)", tags, err)
	}

	if err := tx.Rollback().Error; err != nil {
		t.Fatalf("no se pudo deshacer la transacción: %v", err)
	}
}

// ============================================================================
// Utilities
// ============================================================================

// repositorioOfTest opens the project database and returns the repositories working inside a
// transaction that is undone when the test ends.
func repositorioOfTest(t *testing.T) (*CategoryRepository, *TicketRepository, *gorm.DB) {
	t.Helper()

	cfg, err := config.Load()
	if err != nil {
		t.Skip("sin configuración de base de datos: " + err.Error())
	}

	db, err := database.Connect(cfg)
	if err != nil {
		t.Skip("la base de datos no responde: " + err.Error())
	}

	tx := db.Begin()
	if tx.Error != nil {
		t.Skip("no se pudo abrir la transacción: " + tx.Error.Error())
	}

	if !tx.Migrator().HasTable(&TicketCategory{}) || !tx.Migrator().HasTable(&TicketSubcategory{}) ||
		!tx.Migrator().HasTable(&TicketTag{}) || !tx.Migrator().HasTable(&TicketTagName{}) {
		_ = tx.Rollback()
		t.Skip("faltan ticket_categories, ticket_subcategories, ticket_tags o ticket_tag_names: aplica las migraciones")
	}

	t.Cleanup(func() {
		_ = tx.Rollback()

		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	return NewCategoryRepository(tx), NewTicketRepository(tx), tx
}

// primerUser returns any account from the database: tags have an author and this test is not
// meant to create accounts. Without any account at hand —a freshly created database— the test is skipped.
func primerUser(t *testing.T, tx *gorm.DB) int64 {
	t.Helper()

	var id int64
	if err := tx.Raw(`SELECT id FROM users ORDER BY id LIMIT 1`).Scan(&id).Error; err != nil {
		t.Fatalf("no se pudo leer una cuenta: %v", err)
	}
	if id == 0 {
		t.Skip("no hay ninguna cuenta en la base: aplica backend/migrations/v1.0_seed_es.sql")
	}

	return id
}

// primerTicket returns any ticket: filters and tags are tested on one that already
// exists. Without tickets, the test is skipped.
func primerTicket(t *testing.T, tx *gorm.DB) int64 {
	t.Helper()

	var id int64
	if err := tx.Raw(`SELECT id FROM tickets ORDER BY id LIMIT 1`).Scan(&id).Error; err != nil {
		t.Fatalf("no se pudo leer un ticket: %v", err)
	}
	if id == 0 {
		t.Skip("no hay ningún ticket en la base: aplica backend/migrations/v1.0_seed_es.sql")
	}

	return id
}

// otherTicket returns any ticket other than the indicated one: it is what is needed to
// check that renaming a tag reaches **all** tickets, not just one. Without a second
// ticket, the test is skipped.
func otherTicket(t *testing.T, tx *gorm.DB, different int64) int64 {
	t.Helper()

	var id int64
	if err := tx.Raw(`SELECT id FROM tickets WHERE id <> ? ORDER BY id LIMIT 1`, different).Scan(&id).Error; err != nil {
		t.Fatalf("no se pudo leer otro ticket: %v", err)
	}
	if id == 0 {
		t.Skip("no hay un segundo ticket en la base: aplica backend/migrations/v1.0_seed_es.sql")
	}

	return id
}

func containsTicket(tickets []Ticket, id int64) bool {
	for _, ticket := range tickets {
		if ticket.ID == id {
			return true
		}
	}

	return false
}

func idsOfTickets(tickets []Ticket) []int64 {
	ids := make([]int64, 0, len(tickets))
	for _, ticket := range tickets {
		ids = append(ids, ticket.ID)
	}

	return ids
}
