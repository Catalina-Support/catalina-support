# Categories: the classification catalog

## 1. What a category is

A category is **the “what it is” of a ticket**. It is mandatory on every ticket and comes from a
single catalog. There is no separate `systems` table.

A category may be marked as **system** (`development_only`). The mark is what decides where it is
offered: Development tickets require it. Incident tickets accept any active category, whether or
not it is marked.

## 2. Model

- `ticket_categories.development_only` (`boolean`, false by default).
- `ticket_categories.normalized` is unique: `Red` and `red` cannot coexist.
- `ticket_subcategories` hang from a category; the mark lives on the category, not on each
  subcategory.
- A ticket stores `category_id` and, when the category has active subcategories, `subcategory_id`.
- The composite foreign key guarantees that the subcategory belongs to the chosen category.
- There is no factory category: a new installation starts with an empty catalog.

## 3. Visibility

| Ticket | Categories offered |
| --- | --- |
| Main Incident | All active categories, whether or not they have the development mark |
| Development | Only categories with the development mark |
| Internal | Inherits the main ticket's category; Development may correct it |

The main and the internal ticket share **one** category and **one** subcategory: there is no second
classification. Development can set or update the shared classification when it is not inherited.

## 4. Subcategories

Any category may have subcategories. They are optional in the catalog and required on the ticket when
the category has at least one active one. Retiring a subcategory deactivates it; tickets that already
have it keep it.

## 5. Changing the mark

The mark can be changed after creation **only when the category has no tickets and no category
tags**. The API answers with a translated key when the rule is not met, and the database trigger
enforces the same rule.

## 6. Permissions

- Support and the Administrator create, rename and maintain subcategories.
- Only the Administrator retires or reactivates a category or a subcategory.

The screen is `/tickets/categories`. It shows the category list with its subcategories and the
**tags of each system category**, so the classification catalog lives in one place. There are no
global tags. Development reaches this screen in **tags-only mode** for system categories; the Administrator keeps the full catalogue. Inside a system category, **subcategories are on the left and its tags on the right**;
a normal category shows only the subcategory column. Retiring a category, a subcategory or a tag asks
for confirmation first.

## 7. Migration

`systems` disappears. `ticket_categories.system_id` and `tickets.system_id` are dropped, and
`ticket_categories.development_only` is added. Production has no classification data to migrate; the
development seeds are rewritten.

## 8. API

- `GET /api/tickets/categories`
- `POST /api/tickets/categories` (`name`, `developmentOnly`)
- `PATCH /api/tickets/categories/{id}` (`name`, `active`, `developmentOnly`)
- `GET/POST /api/tickets/subcategories`
- `PATCH /api/tickets/subcategories/{id}`

## Document control

> **State:** approved
> **Last updated:** 2026-12-04
