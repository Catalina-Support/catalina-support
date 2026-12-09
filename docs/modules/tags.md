# Tags: category tags for system categories

## 1. What a tag is

A tag is an optional nuance added to a ticket. Tags live in a catalog of their own
(`ticket_tag_names`) and `ticket_tags` says which ticket carries which tag.

Every tag belongs to **one category**. There are no global tags. Only categories marked as
**system** (`development_only = true`) can own tags.

## 2. Usage rules

A tag is offered on a ticket when the ticket's category is the category that owns the tag.
Incident and Development tickets follow the same rule: if the ticket uses a system category, its
category tags are available.

- A normal category has no tags.
- A Development ticket still requires a system category.
- A tag may exist without any ticket carrying it.
- A tag name is unique inside its category; the same name may exist in another category.

## 3. Catalog

- `ticket_tag_names.category_id` is required.
- The category must have `development_only = true`; the database trigger enforces both rules.
- A category with tickets or tags cannot lose the system mark.
- Renaming a tag changes every ticket that carries it.
- Retiring a tag removes it from the tickets that carry it.
- The Administrator and Development maintain tags. Development may retire only a tag with no tickets;
  retiring a tag that is used is Administrator-only.

## 4. Screen

Tags are maintained inside the **Categories** screen (`/tickets/categories`), under each system
category. There is no global-tags section and no dialog for creating a global tag. Creating,
renaming and retiring a tag happens in the category that owns it.

The ticket's tag modal asks only for the tags of the ticket's category. A ticket in a normal
category shows an empty tag catalog.

When a ticket changes category, tags that do not exist in the new category are removed. Tags whose
name exists in the new category remain.

## 5. API

- `GET /api/tickets/tags?categoryId={id}`.
- `POST /api/tickets/tags` with `tag` and `categoryId`; the category must be a system category.
- `PATCH /api/tickets/tags/{id}`.
- `DELETE /api/tickets/tags/{id}`; a tag with tickets only accepts an Administrator and otherwise answers
  `409 tickets.tag.inUse`.

There is no global creation or global listing. The tag request has no `developmentOnly`.

## Document control

> **State:** as-built
> **Last updated:** 2026-12-07
