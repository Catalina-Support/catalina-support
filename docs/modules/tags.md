# Tags: global, category, and development-only

## 1. What a tag is

A tag is an optional nuance added to a ticket. Tags live in a catalog of their own
(`ticket_tag_names`) and `ticket_tags` only says which ticket carries which tag.

A tag has two independent dimensions:

- **Scope**: global (`category_id IS NULL`) or belonging to a category.
- **Audience**: shared, or **development-only** (`development_only = true`).

## 2. Usage rules

A tag is offered on a ticket when all of these hold:

1. If the tag belongs to a category, that category is the ticket's category.
2. If the tag is development-only, the ticket is a **Development** ticket or internal work.
3. The ticket's category is valid for its type (Development requires a development category).

| Tag | Main Incident | Development | Internal |
| --- | --- | --- | --- |
| Global, shared | Yes | Yes | Yes |
| Global, development-only | No | Yes | Yes |
| Category, shared | Only if its category is the ticket's | Only if its category is the ticket's | Only if its category is the ticket's |
| Category, development-only | No | Only if its category is the ticket's | Only if its category is the ticket's |

Main Incident tickets ignore development-only tags: they are neither offered nor valid.

## 3. Catalog

- Unique global name by `normalized`.
- Unique per category by `(category_id, normalized)`.
- A category tag can only point at a category with `development_only = true` (database trigger).
- A tag may exist without any ticket carrying it.
- Retiring a tag removes it from the tickets that carry it, after asking how many are affected.

## 4. Permissions

- Support and the Administrator create and rename tags, global and per category.
- Only the Administrator retires a tag.

## 5. Screen

The tags are maintained inside the **Categories** screen (`/tickets/categories`), not in a module of
their own: the **global tags** at the top and, under each development category, the **tags of that
category**. Each row shows its ticket count and whether it is development-only. Creating a tag opens
a **dialog** with the name and the development mark (false by default), the same way categories and
subcategories are created; the dialog says which category it belongs to when it is not global.
Retiring a tag asks first and says how many tickets it affects. The old `/tags` address redirects to
`/tickets/categories`.

## 6. Migration

`ticket_tag_names.system_id` and `scope` are dropped; `category_id` and `development_only` are added.
Production has no tags to migrate; the development seeds are rewritten.

## 7. API

- `GET/POST /api/tickets/tags` (global)
- `PATCH/DELETE /api/tickets/tags/{id}`
- `GET /api/tickets/tags?all=1&categoryId={id}` (tags of one development category)

## Document control

> **State:** approved
> **Last updated:** 2026-12-04
