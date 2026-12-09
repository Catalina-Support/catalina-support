package services

import (
	"errors"
	"testing"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// catalogRulesStub answers only what the classification rules need.
type catalogRulesStub struct {
	Catalog
	category    repositories.TicketCategory
	tickets     int64
	categoryTag int64
	tag         repositories.TicketTagName
	created     []repositories.TicketTagName
	tagTickets  int64
	deleted     []int64
}

func (c *catalogRulesStub) CategoryByID(id int64) (repositories.TicketCategory, error) {
	if c.category.ID == 0 {
		return repositories.TicketCategory{}, repositories.ErrCategoryNotFound
	}
	return c.category, nil
}

func (c *catalogRulesStub) CategoryWithCount(id int64) (repositories.CategoryWithAccount, error) {
	return repositories.CategoryWithAccount{
		ID:              c.category.ID,
		DevelopmentOnly: c.category.DevelopmentOnly,
		Name:            c.category.Name,
		Active:          c.category.Active,
		Tickets:         c.tickets,
	}, nil
}

func (c *catalogRulesStub) UpdateCategory(category repositories.TicketCategory) error {
	c.category = category
	return nil
}

func (c *catalogRulesStub) CountCategoryTags(categoryID int64) (int64, error) {
	return c.categoryTag, nil
}

func (c *catalogRulesStub) TagNameByNormalized(normalized string, categoryID *int64) (repositories.TicketTagName, error) {
	if c.tag.Normalized == normalized {
		return c.tag, nil
	}
	return repositories.TicketTagName{}, repositories.ErrTagNotFound
}

func (c *catalogRulesStub) TagNameByID(id int64) (repositories.TicketTagName, error) {
	if c.tag.ID == id {
		return c.tag, nil
	}
	return repositories.TicketTagName{}, repositories.ErrTagNotFound
}

func (c *catalogRulesStub) CreateTagName(tag repositories.TicketTagName) (repositories.TicketTagName, error) {
	tag.ID = 10
	c.created = append(c.created, tag)
	return tag, nil
}

func (c *catalogRulesStub) UpdateTagName(tag repositories.TicketTagName) error {
	c.tag = tag
	return nil
}

func (c *catalogRulesStub) CountTicketsWithTag(id int64) (int64, error) {
	return c.tagTickets, nil
}

func (c *catalogRulesStub) DeleteTagName(id int64) error {
	c.deleted = append(c.deleted, id)
	return nil
}

func TestDevelopmentRequiresADevelopmentCategory(t *testing.T) {
	plain := &catalogRulesStub{category: repositories.TicketCategory{ID: 1, Name: "Red", Active: true}}
	service := &Service{categories: plain}
	if _, err := service.categoryForRequest("development", pointer(1)); !errors.Is(err, ErrCategoryDevelopment) {
		t.Fatalf("development accepted a plain category: %v", err)
	}
	if _, err := service.categoryForRequest("incident", pointer(1)); err != nil {
		t.Fatalf("incident rejected a plain category: %v", err)
	}

	development := &catalogRulesStub{category: repositories.TicketCategory{ID: 2, Name: "Portal", DevelopmentOnly: true, Active: true}}
	service = &Service{categories: development}
	if _, err := service.categoryForRequest("development", pointer(2)); err != nil {
		t.Fatalf("development rejected a development category: %v", err)
	}
	if _, err := service.categoryForRequest("incident", pointer(2)); err != nil {
		t.Fatalf("incident rejected a development category: %v", err)
	}

}

func TestCategoryCannotLoseTheDevelopmentMarkInUse(t *testing.T) {
	administrator := auth.Identity{Role: auth.RoleAdministrator}
	stub := &catalogRulesStub{
		category: repositories.TicketCategory{ID: 3, Name: "Portal", DevelopmentOnly: true, Active: true},
		tickets:  2,
	}
	service := &Service{categories: stub}

	if _, err := service.CategoryDevelopment(3, false, administrator); !errors.Is(err, ErrCategoryInUse) {
		t.Fatalf("expected in-use error, got %v", err)
	}

	stub.tickets = 0
	stub.categoryTag = 1
	if _, err := service.CategoryDevelopment(3, false, administrator); !errors.Is(err, ErrCategoryHasTags) {
		t.Fatalf("expected has-tags error, got %v", err)
	}

	stub.categoryTag = 0
	if _, err := service.CategoryDevelopment(3, false, administrator); err != nil {
		t.Fatalf("clean category could not lose the mark: %v", err)
	}
	if stub.category.DevelopmentOnly {
		t.Fatal("the mark was not cleared")
	}
}

func TestCategoryTagRequiresADevelopmentCategory(t *testing.T) {
	administrator := auth.Identity{Role: auth.RoleAdministrator}
	stub := &catalogRulesStub{category: repositories.TicketCategory{ID: 4, Name: "Red", Active: true}}
	service := &Service{categories: stub}

	if _, err := service.CreateCategoryTag(4, "red-wifi", administrator); !errors.Is(err, ErrTagCategory) {
		t.Fatalf("expected category-tag error, got %v", err)
	}

	stub.category.DevelopmentOnly = true
	created, err := service.CreateCategoryTag(4, "checkout", administrator)
	if err != nil {
		t.Fatalf("development category rejected its tag: %v", err)
	}
	if created.CategoryID == nil || *created.CategoryID != 4 {
		t.Fatalf("unexpected created tag: %#v", created)
	}
}

func pointer(value int64) *int64 { return &value }

func TestDevelopmentManagesTagsWithoutBeingAdministrator(t *testing.T) {
	stub := &catalogRulesStub{
		category: repositories.TicketCategory{ID: 4, Name: "Portal", DevelopmentOnly: true, Active: true},
	}
	service := &Service{categories: stub}
	development := auth.Identity{Role: auth.RoleDevelopment}
	support := auth.Identity{Role: auth.RoleSupport}

	created, err := service.CreateCategoryTag(4, "checkout", development)
	if err != nil {
		t.Fatalf("Development could not create a tag: %v", err)
	}
	if created.CategoryID == nil || *created.CategoryID != 4 {
		t.Fatalf("unexpected created tag: %#v", created)
	}

	if _, err := service.CreateCategoryTag(4, "support", support); !errors.Is(err, ErrTagForbidden) {
		t.Fatalf("Support must not manage tags, got %v", err)
	}

	stub.tag = repositories.TicketTagName{ID: 7, Tag: "old", Normalized: "old", CategoryID: pointer(4)}
	renamed, err := service.UpdateTag(7, "new", development)
	if err != nil || renamed.ID != 7 {
		t.Fatalf("Development could not rename a tag: %#v %v", renamed, err)
	}
}

func TestOnlyAdministratorRetiresATagWithTickets(t *testing.T) {
	stub := &catalogRulesStub{
		tag:        repositories.TicketTagName{ID: 9, Tag: "in-use", Normalized: "in-use"},
		tagTickets: 3,
	}
	service := &Service{categories: stub}
	development := auth.Identity{Role: auth.RoleDevelopment}
	administrator := auth.Identity{Role: auth.RoleAdministrator}

	if err := service.DeleteTag(9, development); !errors.Is(err, ErrTagInUse) {
		t.Fatalf("Development should not retire a tag with tickets, got %v", err)
	}
	if len(stub.deleted) != 0 {
		t.Fatal("the tag was deleted despite being in use")
	}
	if err := service.DeleteTag(9, administrator); err != nil {
		t.Fatalf("Administrator could not retire an in-use tag: %v", err)
	}
	if len(stub.deleted) != 1 || stub.deleted[0] != 9 {
		t.Fatalf("unexpected deletions: %v", stub.deleted)
	}

	stub.tagTickets = 0
	if err := service.DeleteTag(9, development); err != nil {
		t.Fatalf("Development could not retire an empty tag: %v", err)
	}
}
