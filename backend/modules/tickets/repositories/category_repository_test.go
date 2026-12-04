package repositories

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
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

func TestTagsOfATicket(t *testing.T) {
	categories, _, tx := repositorioOfTest(t)

	user := primerUser(t, tx)
	ticket := primerTicket(t, tx)

	// A prefix of this run's own: the database is the development one and the tag catalog is
	// shared, so a fixed name would run into what other tests left behind.
	prefijo := "prueba-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "-"
	uno := prefijo + "uno"
	two := prefijo + "dos"

	if err := categories.ReplaceTags(tx, ticket, []string{uno, two}, nil, "incident", user); err != nil {
		t.Fatalf("ReplaceTags falló: %v", err)
	}

	tags, err := categories.TagsByTicket(ticket)
	if err != nil {
		t.Fatalf("TagsByTicket falló: %v", err)
	}
	if len(tags) != 2 || tags[0] != two || tags[1] != uno {
		t.Fatalf("las etiquetas salieron %v", tags)
	}

	// The list for suggestions: with a prefix, the ones that start with it; without a prefix, the most used.
	sugeridas, err := categories.ListTags(prefijo, 10, true)
	if err != nil {
		t.Fatalf("ListTags falló: %v", err)
	}
	if len(sugeridas) != 2 {
		t.Fatalf("se esperaban 2 sugerencias y salieron %v", sugeridas)
	}
	for _, sugerida := range sugeridas {
		if sugerida.Tickets != 1 {
			t.Fatalf("la etiqueta %s dice tener %d tickets", sugerida.Tag, sugerida.Tickets)
		}
	}

	// And in bulk, which is how a list is rendered.
	byTicket, err := categories.TagsByTickets([]int64{ticket})
	if err != nil {
		t.Fatalf("TagsByTickets falló: %v", err)
	}
	if len(byTicket[ticket]) != 2 {
		t.Fatalf("el mapa de etiquetas salió %v", byTicket)
	}

	// Replacing leaves **exactly** the requested ones: the one that is not there leaves the ticket —but its
	// tag remains in the catalog, to be used again—.
	if err := categories.ReplaceTags(tx, ticket, []string{uno}, nil, "incident", user); err != nil {
		t.Fatalf("ReplaceTags falló: %v", err)
	}

	tags, err = categories.TagsByTicket(ticket)
	if err != nil {
		t.Fatalf("TagsByTicket falló: %v", err)
	}
	if len(tags) != 1 || tags[0] != uno {
		t.Fatalf("después de reemplazar quedaron %v", tags)
	}

	// The one that was removed from the ticket remains in the catalog, with zero tickets.
	sugeridas, err = categories.ListTags(two, 10, true)
	if err != nil {
		t.Fatalf("ListTags falló: %v", err)
	}
	if len(sugeridas) != 1 || sugeridas[0].Tickets != 0 {
		t.Fatalf("la etiqueta quitada del ticket tenía que seguir en el catálogo con 0 tickets: %v", sugeridas)
	}

	// And emptying the list removes them all.
	if err := categories.ReplaceTags(tx, ticket, nil, nil, "incident", user); err != nil {
		t.Fatalf("ReplaceTags con la lista vacía falló: %v", err)
	}
	tags, err = categories.TagsByTicket(ticket)
	if err != nil {
		t.Fatalf("TagsByTicket falló: %v", err)
	}
	if len(tags) != 0 {
		t.Fatalf("quedaron etiquetas: %v", tags)
	}
}

// TestCatalogOfTags is the heart of decision 72: a tag can exist **without any
// ticket carrying it**, renaming it reaches **all** the tickets that carry it, and retiring it removes it from
// them. All of that comes from a single source of truth: the name lives in the catalog.
func TestCatalogOfTags(t *testing.T) {
	categories, _, tx := repositorioOfTest(t)

	user := primerUser(t, tx)
	ticket := primerTicket(t, tx)
	other := otherTicket(t, tx, ticket)

	// A name of this run's own, for the same reason as in the test above.
	name := "prueba-catalogo-" + strconv.FormatInt(time.Now().UnixNano(), 36)

	created, err := categories.CreateTagName(TicketTagName{
		Tag: name, Normalized: name, CreatedByID: &user,
	})
	if err != nil {
		t.Fatalf("CreateTagName falló: %v", err)
	}
	if created.ID == 0 {
		t.Fatal("la etiqueta creada no tiene identificador")
	}

	// The normalized name is unique: the same tag again does not enter.
	if _, err := categories.CreateTagName(TicketTagName{Tag: "OTRA", Normalized: name}); !errors.Is(err, ErrTagDuplicate) {
		t.Fatalf("repetir el nombre normalizado debería salir %v y salió %v", ErrTagDuplicate, err)
	}

	// And it appears in the catalog with **zero tickets**: that is what makes it possible to use it again.
	filas, err := categories.ListTags(name, 10, true)
	if err != nil {
		t.Fatalf("ListTags falló: %v", err)
	}
	if len(filas) != 1 || filas[0].Tickets != 0 || filas[0].Tag != name {
		t.Fatalf("una etiqueta recién creada tenía que salir sola y con 0 tickets: %v", filas)
	}

	// Putting it on two tickets counts it twice.
	for _, id := range []int64{ticket, other} {
		if err := categories.ReplaceTags(tx, id, []string{name}, nil, "incident", user); err != nil {
			t.Fatalf("ReplaceTags falló: %v", err)
		}
	}

	total, err := categories.CountTicketsWithTag(created.ID)
	if err != nil {
		t.Fatalf("CountTicketsWithTag falló: %v", err)
	}
	if total != 2 {
		t.Fatalf("la etiqueta dice tener %d tickets y son 2", total)
	}

	// **Renaming it reaches all the tickets that carry it**, because they only store its key.
	nuevo := name + "-nuevo"
	created.Tag = nuevo
	created.Normalized = nuevo
	if err := categories.UpdateTagName(created); err != nil {
		t.Fatalf("UpdateTagName falló: %v", err)
	}

	for _, id := range []int64{ticket, other} {
		tags, err := categories.TagsByTicket(id)
		if err != nil {
			t.Fatalf("TagsByTicket falló: %v", err)
		}
		if len(tags) != 1 || tags[0] != nuevo {
			t.Fatalf("el ticket %d tendría que llevar %q y lleva %v", id, nuevo, tags)
		}
	}

	// **Retiring it removes it from its tickets**, through the foreign key's cascade delete.
	if err := categories.DeleteTagName(created.ID); err != nil {
		t.Fatalf("DeleteTagName falló: %v", err)
	}

	for _, id := range []int64{ticket, other} {
		tags, err := categories.TagsByTicket(id)
		if err != nil {
			t.Fatalf("TagsByTicket falló: %v", err)
		}
		if len(tags) != 0 {
			t.Fatalf("el ticket %d tendría que quedarse sin la etiqueta y lleva %v", id, tags)
		}
	}

	// The save relies on the transaction: none of this remains at the end.
	if err := tx.Rollback().Error; err != nil {
		t.Fatalf("no se pudo deshacer la transacción: %v", err)
	}
}

// TestFiltersOfCategoryAndTag is the heart of decision 68: both chips filter and the search box
// finds by category and by tag.
func TestFiltersOfCategoryAndTag(t *testing.T) {
	categories, tickets, tx := repositorioOfTest(t)

	user := primerUser(t, tx)
	ticket := primerTicket(t, tx)

	created, err := categories.CreateCategory(TicketCategory{
		Name: "Prueba Filtro", Normalized: "prueba-filtro", Active: true,
	})
	if err != nil {
		t.Fatalf("CreateCategory falló: %v", err)
	}

	if err := tx.Model(&Ticket{}).Where("id = ?", ticket).Updates(map[string]any{"category_id": created.ID, "subcategory_id": nil}).Error; err != nil {
		t.Fatalf("no se pudo poner la categoría al ticket: %v", err)
	}
	if err := categories.ReplaceTags(tx, ticket, []string{"prueba-filtro"}, nil, "incident", user); err != nil {
		t.Fatalf("ReplaceTags falló: %v", err)
	}

	// By category, by its identifier.
	founds, _, err := tickets.List(Filters{CategoryID: &created.ID, Page: 1, PerPage: 100})
	if err != nil {
		t.Fatalf("List por categoría falló: %v", err)
	}
	if !containsTicket(founds, ticket) {
		t.Fatalf("el filtro por categoría no encontró el ticket: %v", idsOfTickets(founds))
	}

	// By tag.
	founds, _, err = tickets.List(Filters{Tag: "prueba-filtro", Page: 1, PerPage: 100})
	if err != nil {
		t.Fatalf("List por etiqueta falló: %v", err)
	}
	if !containsTicket(founds, ticket) {
		t.Fatalf("el filtro por etiqueta no encontró el ticket: %v", idsOfTickets(founds))
	}

	// And the search: “filtro” comes up through the category name “Prueba Filtro” and through the tag
	// `prueba-filtro`, without looking at the ticket's subject or description.
	founds, _, err = tickets.List(Filters{Query: "filtro", Page: 1, PerPage: 100})
	if err != nil {
		t.Fatalf("List por texto falló: %v", err)
	}
	if !containsTicket(founds, ticket) {
		t.Fatalf("la búsqueda no encontró el ticket por su categoría ni por su etiqueta: %v", idsOfTickets(founds))
	}
}

// TestFullListOfTags: the whole catalog, **without a limit and by name**, includes the tag
// that no ticket carries —precisely the one the ten suggestions leave out— (decision 72).
func TestFullListOfTags(t *testing.T) {
	categories, _, tx := repositorioOfTest(t)

	// A prefix of this run's own: the catalog is shared and a fixed name would run into
	// what other tests left behind.
	prefijo := "prueba-completo-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "-"

	// Twelve tags without tickets: with the suggestion limit, two are left out.
	for i := 0; i < 12; i++ {
		name := prefijo + fmt.Sprintf("%02d", i)
		if _, err := categories.CreateTagName(TicketTagName{Tag: name, Normalized: name}); err != nil {
			t.Fatalf("CreateTagName(%q) falló: %v", name, err)
		}
	}

	// The suggestions stay at ten: that is why a tag without tickets is not seen in that list.
	sugeridas, err := categories.ListTags(prefijo, 10, true)
	if err != nil {
		t.Fatalf("ListTags falló: %v", err)
	}
	if len(sugeridas) != 10 {
		t.Fatalf("las sugerencias tenían que ser diez y salieron %d", len(sugeridas))
	}

	// And the full list brings them all, by name.
	all, err := categories.ListAllTags()
	if err != nil {
		t.Fatalf("ListAllTags falló: %v", err)
	}

	nuestras := make([]string, 0, 12)
	for _, fila := range all {
		if !strings.HasPrefix(fila.Tag, prefijo) {
			continue
		}
		nuestras = append(nuestras, fila.Tag)
		if fila.Tickets != 0 {
			t.Fatalf("la etiqueta %s dice llevar %d tickets", fila.Tag, fila.Tickets)
		}
	}
	if len(nuestras) != 12 {
		t.Fatalf("el listado completo tenía que traer las 12 y trajo %v", nuestras)
	}
	for i := 1; i < len(nuestras); i++ {
		if nuestras[i-1] > nuestras[i] {
			t.Fatalf("el listado completo no viene por nombre: %v", nuestras)
		}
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
