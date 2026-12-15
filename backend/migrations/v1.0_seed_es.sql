-- Catalina-Support — DEVELOPMENT sample data IN SPANISH
--
-- **This file is NOT applied in production.** The schema and what the application needs to
-- work are in `v1.0.sql`; this is data to look at the application with content: accounts,
-- 29 tickets with their history, escalations, attachments and notifications.
--
-- It is applied **with its script**, which also copies the attachment files:
--
--   ./scripts/dev-seed-es.sh
--
-- It is idempotent: it starts by deleting the previous sample data and recreates it. **It deletes
-- every ticket**, including ones you created by hand while testing, so it leaves the environment in a
-- known state: it is a development seeder, not a migration.
--
-- **All eleven accounts sign in with the same development password: `123123123`** (decision by the
-- person in charge, 2026-09-25): in development people sign in and out many times a day, and a
-- password typed with one hand is what keeps testing from feeling like a chore.
--
-- **It complies with the product policy**, which requires at least eight characters, so this seeder does not
-- skip any rule: it stores the password already hashed because a SQL file cannot call the
-- application, and the result is the same as if it had been set from the screen.

BEGIN;

-- ============================================================================
-- 1. Cleaning up the previous run
-- ============================================================================

-- Deleting the tickets also removes their comments, attachments, history and internal tickets (ON DELETE
-- CASCADE). And they go **before** the accounts: a ticket points to the person who requested it, and the database does not
-- allow deleting an account that has tickets behind it.
-- **AI engine summaries go with the tickets and must be deleted here** (docs/modules/ai.md):
-- the summaries table is keyed by **ticket number**, and this file **re-emits the
-- same numbers** (CS-2026-0001 and following), so an old row would stick to the new ticket and
-- show another ticket's reason. There is no foreign key to prevent it —tickets live in their module and
-- summaries in theirs—, so it is cleaned by hand, here and in the same place where the
-- tickets are deleted. **At the end of this file they are recreated, already written, for the sample data.**
DELETE FROM ai_insights;
-- Signed story evidence uses RESTRICT on purpose. The development seeder wipes the sample data,
-- so it removes the evidence rows first, in dependency order, before deleting the tickets.
DELETE FROM ticket_story_signatures;
DELETE FROM ticket_story_documents;
DELETE FROM ticket_stories;
-- Tags hang from the ticket and go with it (ON DELETE CASCADE), but they are deleted first to
-- make it clear that this file recreates them. **The tag catalog is deleted too**:
-- this file leaves the environment in a known state and registers them again with the tickets.
-- Categories come **after** the tickets: a ticket points to its own, and the database does not
-- allow deleting one that is in use.
DELETE FROM ticket_tags;
DELETE FROM tickets;
DELETE FROM ticket_tag_names;
DELETE FROM ticket_subcategories;
DELETE FROM ticket_categories;
DELETE FROM ticket_number_counters;

-- The sample accounts, with their password links. **All are deleted**: the seeder leaves the
-- environment with the usual eleven accounts and no account from previous runs —`e2e-…`
-- and similar test accounts— that used to clutter the Users list.
DELETE FROM password_tokens;
-- Administration and directory traces hang from the account and are not deleted in cascade.
DELETE FROM user_directory_events;
DELETE FROM user_admin_events;
-- This file is only the data set and must not leave accounts
-- outside it.
DELETE FROM users;

-- ============================================================================
-- 2. The accounts: five requesters, three Support and three Development
-- ============================================================================

INSERT INTO users (name, last_name, email, password_hash, role, origin, is_active, created_at, updated_at) VALUES
    ('Usuario', 'Uno', 'user1@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'user', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Usuario', 'Dos', 'user2@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'user', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Usuario', 'Tres', 'user3@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'user', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Usuario', 'Cuatro', 'user4@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'user', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Usuario', 'Cinco', 'user5@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'user', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Soporte', 'Uno', 'support1@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'support', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Soporte', 'Dos', 'support2@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'support', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Soporte', 'Tres', 'support3@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'support', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Desarrollador', 'Uno', 'dev1@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'development', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Desarrollador', 'Dos', 'dev2@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'development', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Desarrollador', 'Tres', 'dev3@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'development', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'));

-- ============================================================================
-- 3. The category catalog
-- ============================================================================

-- The five sample categories. **«General» is the factory one**: the migration creates it so no ticket
-- can be left without a category, and here it is added again because this file deletes the catalog to
-- leave it in a known state. The other four show the feature: grouping tickets by «what
-- they are about».
--
-- `created_by_id` points to Support One except for «General», which nobody creates. `ON CONFLICT` keeps
-- the file applicable twice in case someone runs it without the cleanup above.
INSERT INTO ticket_categories (name, normalized, active, created_by_id) VALUES
    ('General',    'general',    true, NULL),
    ('Red',        'red',        true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ('Software',   'software',   true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ('Licencias',  'licencias',  true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ('Impresoras', 'impresoras', true, (SELECT id FROM users WHERE email = 'support1@demo.com'))
ON CONFLICT DO NOTHING;

-- ============================================================================
-- 3 bis. The subcategories
-- ============================================================================
--
-- Red, Software and Licencias have two each; General and Impresoras have none, and
-- that is also a valid state: their tickets are created without a subcategory. Names are
-- normalized like the category names (lowercase and without accents).
INSERT INTO ticket_subcategories (category_id, name, normalized, active, created_by_id) VALUES
    ((SELECT id FROM ticket_categories WHERE normalized = 'red'), 'Wi-Fi', 'wifi', true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ((SELECT id FROM ticket_categories WHERE normalized = 'red'), 'VPN', 'vpn', true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ((SELECT id FROM ticket_categories WHERE normalized = 'software'), 'Aplicación web', 'web', true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ((SELECT id FROM ticket_categories WHERE normalized = 'software'), 'Cliente de escritorio', 'desktop', true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ((SELECT id FROM ticket_categories WHERE normalized = 'licencias'), 'Altas y bajas', 'accounts', true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ((SELECT id FROM ticket_categories WHERE normalized = 'licencias'), 'Renovaciones', 'renewals', true, (SELECT id FROM users WHERE email = 'support1@demo.com'))
ON CONFLICT (category_id, normalized) DO NOTHING;

-- ============================================================================
INSERT INTO ticket_categories (name, normalized, active, created_by_id, development_only) VALUES
    ('Portal de clientes', 'portal-de-clientes', true, (SELECT id FROM users WHERE email = 'dev1@demo.com'), true),
    ('Aplicación móvil', 'aplicacion-movil', true, (SELECT id FROM users WHERE email = 'dev1@demo.com'), true),
    ('Facturación', 'facturacion', true, (SELECT id FROM users WHERE email = 'dev2@demo.com'), true)
ON CONFLICT DO NOTHING;

INSERT INTO ticket_tag_names (tag, normalized, category_id, created_by_id)
SELECT v.tag, v.tag, c.id, u.id
FROM (VALUES
    ('accesibilidad', 'portal-de-clientes'),
    ('checkout', 'portal-de-clientes'),
    ('notificaciones-push', 'aplicacion-movil'),
    ('rendimiento', 'aplicacion-movil'),
    ('facturas', 'facturacion'),
    ('reportes', 'facturacion'),
    ('mejora', 'portal-de-clientes'),
    ('nueva-funcionalidad', 'facturacion'),
    ('prioridad-alta', 'aplicacion-movil')
) AS v(tag, categoria)
JOIN ticket_categories c ON c.normalized = v.categoria
JOIN users u ON u.email = 'dev1@demo.com'
ON CONFLICT DO NOTHING;


-- 4. The 29 tickets, with their assignment, comments and history
-- ============================================================================

-- **Descriptions and comments are HTML**, because that is what they have been since 2026-09-26
-- (docs/modules/tickets.md, section 2.3): each sample text goes inside its `<p>`, with no more formatting
-- than needed. **None carries attachments inside the text**: the sample attachments still
-- hang from the ticket and the comment, and are listed at the end, which is the path that must
-- be testable.

-- CS-2026-0001 · I cannot sign in to the application
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0001', 2026, 1, 'No puedo entrar en la aplicación', '<p>Desde ayer me dice que la contraseña no es correcta y no he cambiado nada.</p>', 'new',
        (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'user1@demo.com'), NULL,
        NULL, NULL,
        (date_trunc('day', now()) - interval '1 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '1 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0001'), (SELECT id FROM users WHERE email = 'user1@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '1 days' + interval '9 hours 0 minutes'));

-- CS-2026-0002 · The monthly report shows the dates incorrectly
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0002', 2026, 2, 'El informe mensual sale con las fechas cambiadas', '<p>Descargo el informe de agosto y las columnas de fecha salen en otro formato. Adjunto una captura.</p>', 'new',
        (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'user2@demo.com'), NULL,
        NULL, NULL,
        (date_trunc('day', now()) - interval '2 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '1 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0002'), (SELECT id FROM users WHERE email = 'user2@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '2 days' + interval '9 hours 0 minutes'));

-- This attachment's file is copied by `scripts/dev-seed-es.sh` from `config/seed/es/captura.png`.
INSERT INTO ticket_attachments (ticket_id, uploaded_by_id, filename, stored_name, content_type, size_bytes, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0002'), (SELECT id FROM users WHERE email = 'user2@demo.com'), 'captura.png', '2026/CS-2026-0002/eee4d316b5ebefd9b17df4eed40097a7.png', 'image/png', 1024, (date_trunc('day', now()) - interval '2 days' + interval '9 hours 30 minutes'));

-- CS-2026-0003 · Create a user for the new team member
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0003', 2026, 3, 'Pido un usuario para la persona nueva', '<p>Ha entrado una compañera al equipo y necesita acceso a la aplicación.</p>', 'new',
        (SELECT id FROM users WHERE email = 'user3@demo.com'), (SELECT id FROM users WHERE email = 'user3@demo.com'), NULL,
        NULL, NULL,
        (date_trunc('day', now()) - interval '3 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '2 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'licencias'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'licencias')
           AND normalized = 'accounts'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0003'), (SELECT id FROM users WHERE email = 'user3@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '3 days' + interval '9 hours 0 minutes'));

-- CS-2026-0004 · The second-floor printer does not print
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0004', 2026, 4, 'La impresora de la segunda planta no imprime', '<p>Manda el trabajo pero no sale nada. Ya la hemos apagado y encendido.</p>', 'escalated',
        (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'support1@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '6 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '5 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'impresoras'), NULL);

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0004'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'escalated', 'in_progress', 'escalated', 'La impresora necesita que alguien mire el servidor de colas, no es cosa del equipo.', (date_trunc('day', now()) - interval '4 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0004'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '5 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0004'), (SELECT id FROM users WHERE email = 'user4@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '6 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0004'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Soporte Uno', (date_trunc('day', now()) - interval '6 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0004'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>¿Le pasa a todo el mundo o sólo a tu equipo?</p>', (date_trunc('day', now()) - interval '5 days' + interval '11 hours 15 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0004'), (SELECT id FROM users WHERE email = 'user4@demo.com'), '<p>A todos: lo hemos probado entre tres.</p>', (date_trunc('day', now()) - interval '4 days' + interval '12 hours 15 minutes'));

-- INT-CS-2026-0004: the internal ticket that hangs from CS-2026-0004
INSERT INTO internal_tickets (ticket_id, number, state, escalation_reason, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0004'), 'INT-CS-2026-0004', 'new', 'La impresora necesita que alguien mire el servidor de colas, no es cosa del equipo.', (SELECT id FROM users WHERE email = 'support1@demo.com'), NULL,
        NULL, NULL,
        (date_trunc('day', now()) - interval '4 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '3 days' + interval '16 hours 0 minutes'));

INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0004'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'created', NULL, 'new', 'La impresora necesita que alguien mire el servidor de colas, no es cosa del equipo.', (date_trunc('day', now()) - interval '4 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0004'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>Te lo paso con todo lo que he probado hasta ahora.</p>', (date_trunc('day', now()) - interval '4 days' + interval '12 hours 20 minutes'));

-- CS-2026-0005 · Attachments larger than 10 MB do not upload
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0005', 2026, 5, 'Los adjuntos de más de 10 MB no se suben', '<p>Intento adjuntar un PDF de 12 MB y se queda pensando y no termina.</p>', 'in_progress',
        (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'support2@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '9 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '8 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0005'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '8 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0005'), (SELECT id FROM users WHERE email = 'user5@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '9 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0005'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'assigned', NULL, NULL, 'Soporte Dos', (date_trunc('day', now()) - interval '9 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0005'), (SELECT id FROM users WHERE email = 'support2@demo.com'), '<p>Estamos mirándolo. Mientras tanto, ¿puedes dejarlo en la carpeta compartida?</p>', (date_trunc('day', now()) - interval '8 days' + interval '11 hours 15 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0005'), (SELECT id FROM users WHERE email = 'user5@demo.com'), '<p>Hecho, ahí está.</p>', (date_trunc('day', now()) - interval '7 days' + interval '12 hours 15 minutes'));

-- CS-2026-0006 · Change the email on my account
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0006', 2026, 6, 'Cambio de correo en mi cuenta', '<p>Me han cambiado el correo de la empresa y quiero seguir entrando con él.</p>', 'in_progress',
        (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'support3@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '12 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '11 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'licencias'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'licencias')
           AND normalized = 'accounts'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0006'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0006'), (SELECT id FROM users WHERE email = 'user1@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '12 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0006'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'assigned', NULL, NULL, 'Soporte Tres', (date_trunc('day', now()) - interval '12 days' + interval '10 hours 0 minutes'));

-- CS-2026-0007 · The application is slow in the morning
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0007', 2026, 7, 'La aplicación va lenta por la mañana', '<p>Entre las nueve y las diez tarda mucho en abrir la bandeja.</p>', 'escalated',
        (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'support1@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '14 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '13 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'red'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'red')
           AND normalized = 'wifi'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'escalated', 'in_progress', 'escalated', 'La lentitud es de la base de datos: hace falta Desarrollo.', (date_trunc('day', now()) - interval '12 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '13 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), (SELECT id FROM users WHERE email = 'user2@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '14 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Soporte Uno', (date_trunc('day', now()) - interval '14 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>¿Pasa siempre en el mismo equipo?</p>', (date_trunc('day', now()) - interval '13 days' + interval '11 hours 15 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), (SELECT id FROM users WHERE email = 'support2@demo.com'), '<p>Sí, en el mío, y en el de al lado no.</p>', (date_trunc('day', now()) - interval '12 days' + interval '12 hours 15 minutes'));

-- This attachment's file is copied by `scripts/dev-seed-es.sh` from `config/seed/es/captura.png`.
INSERT INTO ticket_attachments (ticket_id, uploaded_by_id, filename, stored_name, content_type, size_bytes, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), (SELECT id FROM users WHERE email = 'user2@demo.com'), 'captura.png', '2026/CS-2026-0007/c9385c11ec0efd571d5faa7118635a20.png', 'image/png', 1024, (date_trunc('day', now()) - interval '14 days' + interval '9 hours 30 minutes'));

-- INT-CS-2026-0007: the internal ticket that hangs from CS-2026-0007
INSERT INTO internal_tickets (ticket_id, number, state, escalation_reason, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), 'INT-CS-2026-0007', 'in_progress', 'La lentitud es de la base de datos: hace falta Desarrollo.', (SELECT id FROM users WHERE email = 'support1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '12 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '11 days' + interval '16 hours 0 minutes'));

INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0007'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'created', NULL, 'new', 'La lentitud es de la base de datos: hace falta Desarrollo.', (date_trunc('day', now()) - interval '12 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0007'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), 'assigned', NULL, NULL, 'Desarrollo Uno', (date_trunc('day', now()) - interval '12 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0007'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>Te lo paso con todo lo que he probado hasta ahora.</p>', (date_trunc('day', now()) - interval '12 days' + interval '12 hours 20 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0007'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), '<p>Lo miro hoy y te digo algo.</p>', (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes'));

-- CS-2026-0008 · I do not receive new ticket notifications
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0008', 2026, 8, 'No me llegan los avisos de ticket nuevo', '<p>Me asignan tickets y no recibo el correo de aviso.</p>', 'in_progress',
        (SELECT id FROM users WHERE email = 'user3@demo.com'), (SELECT id FROM users WHERE email = 'user3@demo.com'), (SELECT id FROM users WHERE email = 'support2@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '17 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '16 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0008'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '16 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0008'), (SELECT id FROM users WHERE email = 'user3@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '17 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0008'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'assigned', NULL, NULL, 'Soporte Dos', (date_trunc('day', now()) - interval '17 days' + interval '10 hours 0 minutes'));

-- CS-2026-0009 · The contact phone number is missing from the profile
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0009', 2026, 9, 'Falta el teléfono de contacto en la ficha', '<p>Necesitamos el teléfono en la ficha del cliente para llamarle.</p>', 'escalated',
        (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'support1@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '20 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '19 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0009'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'escalated', 'in_progress', 'escalated', 'Desarrollo tiene que decir si el campo se puede añadir sin tocar la importación.', (date_trunc('day', now()) - interval '18 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0009'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '19 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0009'), (SELECT id FROM users WHERE email = 'user4@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '20 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0009'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Soporte Uno', (date_trunc('day', now()) - interval '20 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0009'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>Se lo he pasado a Desarrollo. Te digo algo en cuanto sepa.</p>', (date_trunc('day', now()) - interval '19 days' + interval '11 hours 15 minutes'));

-- INT-CS-2026-0009: the internal ticket that hangs from CS-2026-0009
INSERT INTO internal_tickets (ticket_id, number, state, escalation_reason, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0009'), 'INT-CS-2026-0009', 'waiting', 'Desarrollo tiene que decir si el campo se puede añadir sin tocar la importación.', (SELECT id FROM users WHERE email = 'support1@demo.com'), (SELECT id FROM users WHERE email = 'dev2@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '18 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '17 days' + interval '16 hours 0 minutes'));

INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0009'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'created', NULL, 'new', 'Desarrollo tiene que decir si el campo se puede añadir sin tocar la importación.', (date_trunc('day', now()) - interval '18 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0009'), (SELECT id FROM users WHERE email = 'dev2@demo.com'), 'assigned', NULL, NULL, 'Desarrollo Dos', (date_trunc('day', now()) - interval '18 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0009'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>Te lo paso con todo lo que he probado hasta ahora.</p>', (date_trunc('day', now()) - interval '18 days' + interval '12 hours 20 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0009'), (SELECT id FROM users WHERE email = 'dev2@demo.com'), '<p>Lo miro hoy y te digo algo.</p>', (date_trunc('day', now()) - interval '17 days' + interval '10 hours 0 minutes'));

-- CS-2026-0010 · A comment was deleted
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0010', 2026, 10, 'Se ha borrado un comentario', '<p>Ayer escribí un comentario en un ticket y hoy ya no está.</p>', 'waiting',
        (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'support3@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '22 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '21 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'general'), NULL);

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0010'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'state', 'in_progress', 'waiting', NULL, (date_trunc('day', now()) - interval '20 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0010'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '21 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0010'), (SELECT id FROM users WHERE email = 'user5@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '22 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0010'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'assigned', NULL, NULL, 'Soporte Tres', (date_trunc('day', now()) - interval '22 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0010'), (SELECT id FROM users WHERE email = 'support3@demo.com'), '<p>¿Recuerdas en qué ticket era? Vamos a mirarlo.</p>', (date_trunc('day', now()) - interval '21 days' + interval '11 hours 15 minutes'));

-- CS-2026-0011 · I want to change the installation name
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0011', 2026, 11, 'Quiero cambiar el nombre de la instalación', '<p>En la cabecera pone el nombre de la aplicación y debería poner el nuestro.</p>', 'waiting',
        (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'support2@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '25 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '24 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0011'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'state', 'in_progress', 'waiting', NULL, (date_trunc('day', now()) - interval '23 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0011'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '24 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0011'), (SELECT id FROM users WHERE email = 'user1@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '25 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0011'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'assigned', NULL, NULL, 'Soporte Dos', (date_trunc('day', now()) - interval '25 days' + interval '10 hours 0 minutes'));

-- CS-2026-0012 · Search does not find tickets by number
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0012', 2026, 12, 'El buscador no encuentra por número', '<p>Si pego el número del ticket no sale nada; buscando por texto sí aparece.</p>', 'in_progress',
        (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'support1@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '28 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '27 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0012'), NULL, 'state', 'escalated', 'in_progress', 'Desarrollo ha resuelto el interno: el ticket vuelve a Soporte.', (date_trunc('day', now()) - interval '24 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0012'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'escalated', 'in_progress', 'escalated', 'La búsqueda por número necesita un cambio en la consulta.', (date_trunc('day', now()) - interval '26 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0012'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '27 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0012'), (SELECT id FROM users WHERE email = 'user2@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '28 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0012'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Soporte Uno', (date_trunc('day', now()) - interval '28 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0012'), (SELECT id FROM users WHERE email = 'support2@demo.com'), '<p>Lo he probado con el 4 y tampoco sale.</p>', (date_trunc('day', now()) - interval '27 days' + interval '11 hours 15 minutes'));

-- INT-CS-2026-0012: the internal ticket that hangs from CS-2026-0012
INSERT INTO internal_tickets (ticket_id, number, state, escalation_reason, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0012'), 'INT-CS-2026-0012', 'resolved', 'La búsqueda por número necesita un cambio en la consulta.', (SELECT id FROM users WHERE email = 'support1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
        (date_trunc('day', now()) - interval '24 days' + interval '12 hours 0 minutes'), NULL,
        (date_trunc('day', now()) - interval '26 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '25 days' + interval '16 hours 0 minutes'));

INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0012'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'created', NULL, 'new', 'La búsqueda por número necesita un cambio en la consulta.', (date_trunc('day', now()) - interval '26 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0012'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), 'assigned', NULL, NULL, 'Desarrollo Uno', (date_trunc('day', now()) - interval '26 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0012'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '24 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0012'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>Te lo paso con todo lo que he probado hasta ahora.</p>', (date_trunc('day', now()) - interval '26 days' + interval '12 hours 20 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0012'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), '<p>Lo miro hoy y te digo algo.</p>', (date_trunc('day', now()) - interval '25 days' + interval '10 hours 0 minutes'));

-- CS-2026-0013 · Request access to the shared folder
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0013', 2026, 13, 'Pedir acceso a la carpeta compartida', '<p>Necesito permiso de escritura en la carpeta de trabajo del equipo.</p>', 'resolved',
        (SELECT id FROM users WHERE email = 'user3@demo.com'), (SELECT id FROM users WHERE email = 'user3@demo.com'), (SELECT id FROM users WHERE email = 'support1@demo.com'),
        (date_trunc('day', now()) - interval '29 days' + interval '13 hours 0 minutes'), NULL,
        (date_trunc('day', now()) - interval '32 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '31 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'red'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'red')
           AND normalized = 'vpn'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0013'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '29 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0013'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '31 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0013'), (SELECT id FROM users WHERE email = 'user3@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '32 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0013'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Soporte Uno', (date_trunc('day', now()) - interval '32 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0013'), (SELECT id FROM users WHERE email = 'support3@demo.com'), '<p>Ya puedo escribir, muchas gracias.</p>', (date_trunc('day', now()) - interval '31 days' + interval '11 hours 15 minutes'));

-- CS-2026-0014 · The account email went to spam
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0014', 2026, 14, 'El correo de alta llegó a spam', '<p>Aviso por si le pasa a más gente: el correo de alta me llegó a spam.</p>', 'resolved',
        (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'support2@demo.com'),
        (date_trunc('day', now()) - interval '32 days' + interval '13 hours 0 minutes'), NULL,
        (date_trunc('day', now()) - interval '35 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '34 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'general'), NULL);

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0014'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '32 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0014'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '34 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0014'), (SELECT id FROM users WHERE email = 'user4@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '35 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0014'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'assigned', NULL, NULL, 'Soporte Dos', (date_trunc('day', now()) - interval '35 days' + interval '10 hours 0 minutes'));

-- CS-2026-0015 · Duplicate: the second-floor printer
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0015', 2026, 15, 'Duplicado: la impresora de la segunda planta', '<p>Abro esto por error, ya había un ticket de la impresora.</p>', 'resolved',
        (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'support3@demo.com'),
        (date_trunc('day', now()) - interval '35 days' + interval '13 hours 0 minutes'), NULL,
        (date_trunc('day', now()) - interval '38 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '37 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'impresoras'), NULL);

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0015'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '35 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0015'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '37 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0015'), (SELECT id FROM users WHERE email = 'user5@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '38 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0015'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'assigned', NULL, NULL, 'Soporte Tres', (date_trunc('day', now()) - interval '38 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0015'), (SELECT id FROM users WHERE email = 'support3@demo.com'), '<p>Es el mismo, sí: seguimos en el otro.</p>', (date_trunc('day', now()) - interval '37 days' + interval '11 hours 15 minutes'));

-- CS-2026-0016 · My password was expiring and I did not know
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0016', 2026, 16, 'La contraseña caducaba y no lo sabía', '<p>Debería avisar antes de que caduque, no al intentar entrar.</p>', 'resolved',
        (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'support1@demo.com'),
        (date_trunc('day', now()) - interval '38 days' + interval '13 hours 0 minutes'), NULL,
        (date_trunc('day', now()) - interval '41 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '40 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), NULL, 'state', 'escalated', 'in_progress', 'Desarrollo ha devuelto el ticket a Soporte.', (date_trunc('day', now()) - interval '37 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '38 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'escalated', 'in_progress', 'escalated', 'El aviso de caducidad no existe: hay que añadirlo al módulo de acceso.', (date_trunc('day', now()) - interval '39 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '40 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), (SELECT id FROM users WHERE email = 'user1@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '41 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Soporte Uno', (date_trunc('day', now()) - interval '41 days' + interval '10 hours 0 minutes'));

-- This attachment's file is copied by `scripts/dev-seed-es.sh` from `config/seed/es/informe.pdf`.
INSERT INTO ticket_attachments (ticket_id, uploaded_by_id, filename, stored_name, content_type, size_bytes, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), (SELECT id FROM users WHERE email = 'user1@demo.com'), 'informe.pdf', '2026/CS-2026-0016/748c64619c90ab6963f56c425ef9150b.pdf', 'application/pdf', 1024, (date_trunc('day', now()) - interval '41 days' + interval '9 hours 30 minutes'));

-- INT-CS-2026-0016: the internal ticket that hangs from CS-2026-0016
INSERT INTO internal_tickets (ticket_id, number, state, escalation_reason, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), 'INT-CS-2026-0016', 'resolved', 'El aviso de caducidad no existe: hay que añadirlo al módulo de acceso.', (SELECT id FROM users WHERE email = 'support1@demo.com'), (SELECT id FROM users WHERE email = 'dev3@demo.com'),
        (date_trunc('day', now()) - interval '37 days' + interval '12 hours 0 minutes'), (date_trunc('day', now()) - interval '36 days' + interval '15 hours 0 minutes'),
        (date_trunc('day', now()) - interval '39 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '38 days' + interval '16 hours 0 minutes'));

INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0016'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'created', NULL, 'new', 'El aviso de caducidad no existe: hay que añadirlo al módulo de acceso.', (date_trunc('day', now()) - interval '39 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0016'), (SELECT id FROM users WHERE email = 'dev3@demo.com'), 'assigned', NULL, NULL, 'Desarrollo Tres', (date_trunc('day', now()) - interval '39 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0016'), (SELECT id FROM users WHERE email = 'dev3@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '37 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0016'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'closed', 'resolved', 'closed', NULL, (date_trunc('day', now()) - interval '36 days' + interval '15 hours 0 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0016'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>Te lo paso con todo lo que he probado hasta ahora.</p>', (date_trunc('day', now()) - interval '39 days' + interval '12 hours 20 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0016'), (SELECT id FROM users WHERE email = 'dev3@demo.com'), '<p>Lo miro hoy y te digo algo.</p>', (date_trunc('day', now()) - interval '38 days' + interval '10 hours 0 minutes'));

-- CS-2026-0017 · I want to sort the inbox by date
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0017', 2026, 17, 'Quiero ordenar la bandeja por fecha', '<p>Por defecto sale por lo más antiguo y prefiero lo más nuevo.</p>', 'resolved',
        (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'support3@demo.com'),
        (date_trunc('day', now()) - interval '42 days' + interval '13 hours 0 minutes'), NULL,
        (date_trunc('day', now()) - interval '45 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '44 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0017'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '42 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0017'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '44 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0017'), (SELECT id FROM users WHERE email = 'user2@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '45 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0017'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'assigned', NULL, NULL, 'Soporte Tres', (date_trunc('day', now()) - interval '45 days' + interval '10 hours 0 minutes'));

-- CS-2026-0018 · The ticket was closed by mistake
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0018', 2026, 18, 'El ticket se cerró sin querer', '<p>Se cerró solo al quedarse sin actividad y el problema sigue.</p>', 'closed',
        (SELECT id FROM users WHERE email = 'user3@demo.com'), (SELECT id FROM users WHERE email = 'user3@demo.com'), (SELECT id FROM users WHERE email = 'support1@demo.com'),
        (date_trunc('day', now()) - interval '47 days' + interval '13 hours 0 minutes'), (date_trunc('day', now()) - interval '45 days' + interval '16 hours 0 minutes'),
        (date_trunc('day', now()) - interval '50 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '49 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'general'), NULL);

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0018'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'closed', 'resolved', 'closed', NULL, (date_trunc('day', now()) - interval '45 days' + interval '16 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0018'), (SELECT id FROM users WHERE email = 'user3@demo.com'), 'reopened', 'closed', 'in_progress', NULL, (date_trunc('day', now()) - interval '46 days' + interval '15 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0018'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '47 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0018'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '48 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0018'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '49 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0018'), (SELECT id FROM users WHERE email = 'user3@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '50 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0018'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Soporte Uno', (date_trunc('day', now()) - interval '50 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0018'), (SELECT id FROM users WHERE email = 'support3@demo.com'), '<p>¿Lo podéis reabrir? Sigue pasando.</p>', (date_trunc('day', now()) - interval '49 days' + interval '11 hours 15 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0018'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>Reabierto, perdona.</p>', (date_trunc('day', now()) - interval '48 days' + interval '12 hours 15 minutes'));

-- CS-2026-0019 · I cannot upload a ZIP attachment
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0019', 2026, 19, 'No puedo subir un adjunto en ZIP', '<p>Adjunto un zip con los registros y me lo rechaza.</p>', 'closed',
        (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'support2@demo.com'),
        (date_trunc('day', now()) - interval '51 days' + interval '13 hours 0 minutes'), (date_trunc('day', now()) - interval '49 days' + interval '16 hours 0 minutes'),
        (date_trunc('day', now()) - interval '54 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '53 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0019'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'closed', 'resolved', 'closed', NULL, (date_trunc('day', now()) - interval '49 days' + interval '16 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0019'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '51 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0019'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '53 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0019'), (SELECT id FROM users WHERE email = 'user4@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '54 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0019'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'assigned', NULL, NULL, 'Soporte Dos', (date_trunc('day', now()) - interval '54 days' + interval '10 hours 0 minutes'));

-- This attachment's file is copied by `scripts/dev-seed-es.sh` from `config/seed/es/notas.txt`.
INSERT INTO ticket_attachments (ticket_id, uploaded_by_id, filename, stored_name, content_type, size_bytes, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0019'), (SELECT id FROM users WHERE email = 'user4@demo.com'), 'notas.txt', '2026/CS-2026-0019/fb3af71bf3908eb8dbc6105c1edff4e2.txt', 'text/plain', 1024, (date_trunc('day', now()) - interval '54 days' + interval '9 hours 30 minutes'));

-- CS-2026-0020 · Change the language of email notifications
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0020', 2026, 20, 'Cambiar el idioma de los correos', '<p>Los avisos me llegan en español y los quiero en inglés.</p>', 'closed',
        (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'support3@demo.com'),
        (date_trunc('day', now()) - interval '55 days' + interval '13 hours 0 minutes'), (date_trunc('day', now()) - interval '53 days' + interval '16 hours 0 minutes'),
        (date_trunc('day', now()) - interval '58 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '57 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0020'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'closed', 'resolved', 'closed', NULL, (date_trunc('day', now()) - interval '53 days' + interval '16 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0020'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '55 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0020'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '57 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0020'), (SELECT id FROM users WHERE email = 'user5@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '58 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0020'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'assigned', NULL, NULL, 'Soporte Tres', (date_trunc('day', now()) - interval '58 days' + interval '10 hours 0 minutes'));

-- CS-2026-0021 · August ticket report
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0021', 2026, 21, 'Informe de tickets de agosto', '<p>Necesito el listado de agosto para la reunión de equipo.</p>', 'closed',
        (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'support1@demo.com'),
        (date_trunc('day', now()) - interval '59 days' + interval '13 hours 0 minutes'), (date_trunc('day', now()) - interval '57 days' + interval '16 hours 0 minutes'),
        (date_trunc('day', now()) - interval '62 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '61 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0021'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'closed', 'resolved', 'closed', NULL, (date_trunc('day', now()) - interval '57 days' + interval '16 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0021'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '59 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0021'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '61 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0021'), (SELECT id FROM users WHERE email = 'user1@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '62 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0021'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Soporte Uno', (date_trunc('day', now()) - interval '62 days' + interval '10 hours 0 minutes'));

-- CS-2026-0022 · The logo looks small on mobile
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0022', 2026, 22, 'El logo se ve pequeño en móvil', '<p>En la pantalla de entrada el logo se ve muy pequeño en el móvil.</p>', 'closed',
        (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'support2@demo.com'),
        (date_trunc('day', now()) - interval '63 days' + interval '13 hours 0 minutes'), (date_trunc('day', now()) - interval '61 days' + interval '16 hours 0 minutes'),
        (date_trunc('day', now()) - interval '66 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '65 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0022'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'closed', 'resolved', 'closed', NULL, (date_trunc('day', now()) - interval '61 days' + interval '16 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0022'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '63 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0022'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '65 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0022'), (SELECT id FROM users WHERE email = 'user2@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '66 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0022'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'assigned', NULL, NULL, 'Soporte Dos', (date_trunc('day', now()) - interval '66 days' + interval '10 hours 0 minutes'));

-- CS-2026-0023 · The escalation notification is missing
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0023', 2026, 23, 'Falta el aviso cuando alguien escala', '<p>Desarrollo no se entera de que le toca un ticket.</p>', 'closed',
        (SELECT id FROM users WHERE email = 'user3@demo.com'), (SELECT id FROM users WHERE email = 'user3@demo.com'), (SELECT id FROM users WHERE email = 'support3@demo.com'),
        (date_trunc('day', now()) - interval '67 days' + interval '13 hours 0 minutes'), (date_trunc('day', now()) - interval '65 days' + interval '16 hours 0 minutes'),
        (date_trunc('day', now()) - interval '70 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '69 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'closed', 'resolved', 'closed', NULL, (date_trunc('day', now()) - interval '65 days' + interval '16 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), NULL, 'state', 'escalated', 'in_progress', 'Desarrollo ha devuelto el ticket a Soporte.', (date_trunc('day', now()) - interval '66 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '67 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'escalated', 'in_progress', 'escalated', 'El aviso de escalado no salía por un error de configuración del reparto.', (date_trunc('day', now()) - interval '68 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '69 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), (SELECT id FROM users WHERE email = 'user3@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '70 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'assigned', NULL, NULL, 'Soporte Tres', (date_trunc('day', now()) - interval '70 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), (SELECT id FROM users WHERE email = 'support3@demo.com'), '<p>Al final era cosa de la configuración del aviso.</p>', (date_trunc('day', now()) - interval '69 days' + interval '11 hours 15 minutes'));

-- INT-CS-2026-0023: the internal ticket that hangs from CS-2026-0023
INSERT INTO internal_tickets (ticket_id, number, state, escalation_reason, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), 'INT-CS-2026-0023', 'resolved', 'El aviso de escalado no salía por un error de configuración del reparto.', (SELECT id FROM users WHERE email = 'support1@demo.com'), (SELECT id FROM users WHERE email = 'dev2@demo.com'),
        (date_trunc('day', now()) - interval '66 days' + interval '12 hours 0 minutes'), (date_trunc('day', now()) - interval '65 days' + interval '15 hours 0 minutes'),
        (date_trunc('day', now()) - interval '68 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '67 days' + interval '16 hours 0 minutes'));

INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0023'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'created', NULL, 'new', 'El aviso de escalado no salía por un error de configuración del reparto.', (date_trunc('day', now()) - interval '68 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0023'), (SELECT id FROM users WHERE email = 'dev2@demo.com'), 'assigned', NULL, NULL, 'Desarrollo Dos', (date_trunc('day', now()) - interval '68 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0023'), (SELECT id FROM users WHERE email = 'dev2@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '66 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0023'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'closed', 'resolved', 'closed', NULL, (date_trunc('day', now()) - interval '65 days' + interval '15 hours 0 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0023'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>Te lo paso con todo lo que he probado hasta ahora.</p>', (date_trunc('day', now()) - interval '68 days' + interval '12 hours 20 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0023'), (SELECT id FROM users WHERE email = 'dev2@demo.com'), '<p>Lo miro hoy y te digo algo.</p>', (date_trunc('day', now()) - interval '67 days' + interval '10 hours 0 minutes'));

-- CS-2026-0024 · Two tickets have the same number
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0024', 2026, 24, 'Dos tickets con el mismo número', '<p>He visto dos tickets seguidos con el mismo número.</p>', 'closed',
        (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'support1@demo.com'),
        (date_trunc('day', now()) - interval '71 days' + interval '13 hours 0 minutes'), (date_trunc('day', now()) - interval '69 days' + interval '16 hours 0 minutes'),
        (date_trunc('day', now()) - interval '74 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '73 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0024'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'closed', 'resolved', 'closed', NULL, (date_trunc('day', now()) - interval '69 days' + interval '16 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0024'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '71 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0024'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '73 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0024'), (SELECT id FROM users WHERE email = 'user4@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '74 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0024'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Soporte Uno', (date_trunc('day', now()) - interval '74 days' + interval '10 hours 0 minutes'));

-- This attachment's file is copied by `scripts/dev-seed-es.sh` from `config/seed/es/captura.png`.
INSERT INTO ticket_attachments (ticket_id, uploaded_by_id, filename, stored_name, content_type, size_bytes, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0024'), (SELECT id FROM users WHERE email = 'user4@demo.com'), 'captura.png', '2026/CS-2026-0024/04cd1e6b4d81a038f95ec51a6438abba.png', 'image/png', 1024, (date_trunc('day', now()) - interval '74 days' + interval '9 hours 30 minutes'));

-- CS-2026-0025 · Request deactivation of an old account
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0025', 2026, 25, 'Pedir la baja de una cuenta antigua', '<p>Se ha ido una persona y su cuenta sigue activa.</p>', 'escalated',
        (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'support2@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '80 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '79 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'licencias'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'licencias')
           AND normalized = 'accounts'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0025'), NULL, 'state', 'escalated', 'in_progress', 'Desarrollo ha devuelto el ticket a Soporte.', (date_trunc('day', now()) - interval '76 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0025'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'escalated', 'in_progress', 'escalated', 'La baja de cuentas no está prevista: hay que desactivarla a mano.', (date_trunc('day', now()) - interval '78 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0025'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '79 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0025'), (SELECT id FROM users WHERE email = 'user5@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '80 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0025'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'assigned', NULL, NULL, 'Soporte Dos', (date_trunc('day', now()) - interval '80 days' + interval '10 hours 0 minutes'));

-- INT-CS-2026-0025: the internal ticket that hangs from CS-2026-0025
INSERT INTO internal_tickets (ticket_id, number, state, escalation_reason, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0025'), 'INT-CS-2026-0025', 'resolved', 'La baja de cuentas no está prevista: hay que desactivarla a mano.', (SELECT id FROM users WHERE email = 'support1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
        (date_trunc('day', now()) - interval '76 days' + interval '12 hours 0 minutes'), (date_trunc('day', now()) - interval '75 days' + interval '15 hours 0 minutes'),
        (date_trunc('day', now()) - interval '78 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '77 days' + interval '16 hours 0 minutes'));

INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0025'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'created', NULL, 'new', 'La baja de cuentas no está prevista: hay que desactivarla a mano.', (date_trunc('day', now()) - interval '78 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0025'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), 'assigned', NULL, NULL, 'Desarrollo Uno', (date_trunc('day', now()) - interval '78 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0025'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '76 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0025'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'closed', 'resolved', 'closed', NULL, (date_trunc('day', now()) - interval '75 days' + interval '15 hours 0 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0025'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>Te lo paso con todo lo que he probado hasta ahora.</p>', (date_trunc('day', now()) - interval '78 days' + interval '12 hours 20 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0025'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), '<p>Lo miro hoy y te digo algo.</p>', (date_trunc('day', now()) - interval '77 days' + interval '10 hours 0 minutes'));

-- ============================================================================
-- 4 bis. Development tickets, without an internal ticket
-- ============================================================================
-- These tickets are main tickets in the Development flow: they have no category or subcategory, but
-- a system and its tags. They do not create `internal_tickets`.

INSERT INTO tickets (number, request_type, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('DEV-2026-0001', 'development', 2026, 1, 'Mejorar la accesibilidad del checkout', '<p>Quien navega con teclado no puede terminar la compra: el botón de pago pierde el foco y no se puede confirmar el pedido.</p>', 'assigned',
        (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '2 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '2 days' + interval '9 hours 0 minutes'),
        (SELECT id FROM ticket_categories WHERE normalized = 'portal-de-clientes'), NULL);

INSERT INTO tickets (number, request_type, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('DEV-2026-0002', 'development', 2026, 2, 'Notificaciones push al cambiar el estado', '<p>Nos gustaría recibir una notificación push cuando un envío cambie de estado, sin abrir la aplicación.</p>', 'in_progress',
        (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'dev2@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '6 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '1 days' + interval '16 hours 0 minutes'),
        (SELECT id FROM ticket_categories WHERE normalized = 'aplicacion-movil'), NULL);

INSERT INTO tickets (number, request_type, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('DEV-2026-0003', 'development', 2026, 3, 'Nueva exportación de facturas', '<p>Contabilidad necesita una exportación mensual de facturas en CSV con el desglose de impuestos.</p>', 'resolved',
        (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'dev3@demo.com'),
        (date_trunc('day', now()) - interval '4 days' + interval '15 hours 0 minutes'), NULL,
        (date_trunc('day', now()) - interval '12 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '4 days' + interval '15 hours 0 minutes'),
        (SELECT id FROM ticket_categories WHERE normalized = 'facturacion'), NULL);

INSERT INTO tickets (number, request_type, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('DEV-2026-0004', 'development', 2026, 4, 'Recuperar contraseña desde el portal', '<p>Los usuarios no pueden recuperar su contraseña desde el portal de clientes; tienen que llamar a Soporte.</p>', 'closed',
        (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
        (date_trunc('day', now()) - interval '18 days' + interval '15 hours 0 minutes'), (date_trunc('day', now()) - interval '17 days' + interval '11 hours 0 minutes'),
        (date_trunc('day', now()) - interval '20 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '17 days' + interval '11 hours 0 minutes'),
        (SELECT id FROM ticket_categories WHERE normalized = 'portal-de-clientes'), NULL);

-- Minimal history for each Development ticket.
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0001'), (SELECT id FROM users WHERE email = 'user5@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '2 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0001'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), 'assigned', 'new', 'assigned', 'Developer One', (date_trunc('day', now()) - interval '2 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0002'), (SELECT id FROM users WHERE email = 'user2@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '6 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0002'), (SELECT id FROM users WHERE email = 'dev2@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '5 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'), (SELECT id FROM users WHERE email = 'user4@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '12 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'), (SELECT id FROM users WHERE email = 'dev3@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '4 days' + interval '15 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0004'), (SELECT id FROM users WHERE email = 'user1@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '20 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0004'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), 'closed', 'resolved', 'closed', NULL, (date_trunc('day', now()) - interval '17 days' + interval '11 hours 0 minutes'));

-- Sample public conversation.
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0001'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), '<p>Lo reproduje con el teclado. Estoy revisando el orden de foco del checkout.</p>', (date_trunc('day', now()) - interval '1 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0002'), (SELECT id FROM users WHERE email = 'user2@demo.com'), '<p>Nos ayudaría mucho para los envíos urgentes.</p>', (date_trunc('day', now()) - interval '4 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0002'), (SELECT id FROM users WHERE email = 'dev2@demo.com'), '<p>Hemos preparado el payload de la notificación y lo estamos probando en Android.</p>', (date_trunc('day', now()) - interval '2 days' + interval '15 hours 0 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'), (SELECT id FROM users WHERE email = 'user4@demo.com'), '<p>¿La exportación podría incluir también el estado de la factura?</p>', (date_trunc('day', now()) - interval '6 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'), (SELECT id FROM users WHERE email = 'dev3@demo.com'), '<p>Sí, la exportación ya incluye estado e impuestos. Está lista para revisar.</p>', (date_trunc('day', now()) - interval '4 days' + interval '14 hours 0 minutes'));

-- ============================================================================
-- 4 ter. User stories for the Development tickets
-- ============================================================================
-- Every Development sample ticket carries between two and five stories. They are plain
-- text, have no signatures and therefore stay editable; the done flags show progress on
-- the board. Development tickets have no SLA, so there is no SLA row for these tickets.

INSERT INTO ticket_stories (ticket_id, sequence, title, role, want, reason, acceptance_criteria, done, created_by_id, updated_by_id, created_at, updated_at)
VALUES
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0001'),
     1,
     'Recorrer el checkout con el teclado', 'Persona que compra con teclado', 'Recorrer todo el checkout con Tab sin perder el foco.', 'Necesito completar la compra sin usar el ratón.', 'El foco sigue el orden visible, nunca desaparece y el botón de pago se alcanza con Tab.', false,
     (SELECT id FROM users WHERE email = 'dev1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
     (date_trunc('day', now()) - interval '2 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '2 days' + interval '11 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0001'),
     2,
     'Anunciar el control enfocado', 'Persona que usa lector de pantalla', 'Escuchar qué control tiene el foco después de cada Tab.', 'Necesito saber dónde estoy antes de escribir o confirmar.', 'La etiqueta accesible del control enfocado se anuncia una sola vez.', false,
     (SELECT id FROM users WHERE email = 'dev1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
     (date_trunc('day', now()) - interval '2 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '2 days' + interval '11 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0001'),
     3,
     'Confirmar el pedido sin ratón', 'Persona que compra con teclado', 'Activar el botón de pago con Enter y con Space.', 'Necesito terminar la compra igual que quien usa el ratón.', 'El botón responde a Enter y Space y muestra el estado de procesamiento.', true,
     (SELECT id FROM users WHERE email = 'dev1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
     (date_trunc('day', now()) - interval '2 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '2 days' + interval '11 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0002'),
     1,
     'Recibir un aviso cuando cambie el envío', 'Cliente que sigue un envío', 'Recibir una notificación push cuando el estado del envío cambie.', 'Necesito enterarme sin abrir la aplicación.', 'Cada cambio de estado genera una notificación con el número de envío y el estado nuevo.', true,
     (SELECT id FROM users WHERE email = 'dev2@demo.com'), (SELECT id FROM users WHERE email = 'dev2@demo.com'),
     (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0002'),
     2,
     'Abrir el envío desde la notificación', 'Cliente que sigue un envío', 'Tocar la notificación y abrir el detalle del envío.', 'Quiero ver el estado completo sin buscar el pedido.', 'La notificación abre el envío correcto.', false,
     (SELECT id FROM users WHERE email = 'dev2@demo.com'), (SELECT id FROM users WHERE email = 'dev2@demo.com'),
     (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0002'),
     3,
     'Silenciar los avisos que no quiero', 'Cliente que sigue varios envíos', 'Silenciar las notificaciones por tipo de envío.', 'No quiero recibir avisos que no me interesan.', 'Si el tipo de envío está silenciado, no se envía la notificación push.', false,
     (SELECT id FROM users WHERE email = 'dev2@demo.com'), (SELECT id FROM users WHERE email = 'dev2@demo.com'),
     (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0002'),
     4,
     'Registrar este teléfono para los avisos', 'Cliente que inicia sesión en la aplicación', 'Guardar este dispositivo para recibir notificaciones push.', 'Necesito que los avisos lleguen a este teléfono.', 'El token del dispositivo se registra una vez y se actualiza si cambia.', true,
     (SELECT id FROM users WHERE email = 'dev2@demo.com'), (SELECT id FROM users WHERE email = 'dev2@demo.com'),
     (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'),
     1,
     'Exportar las facturas del mes', 'Contador', 'Descargar un CSV con las facturas del mes elegido.', 'Necesito conciliar las facturas sin revisarlas una por una.', 'El CSV contiene las facturas del rango y su total.', true,
     (SELECT id FROM users WHERE email = 'dev3@demo.com'), (SELECT id FROM users WHERE email = 'dev3@demo.com'),
     (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes'), (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'),
     2,
     'Ver el desglose de impuestos', 'Contador', 'Ver la base, el IVA y el total de cada factura.', 'Necesito revisar los impuestos antes de cerrar el mes.', 'Cada fila incluye la base, el impuesto y el total.', true,
     (SELECT id FROM users WHERE email = 'dev3@demo.com'), (SELECT id FROM users WHERE email = 'dev3@demo.com'),
     (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes'), (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'),
     3,
     'Ver el estado de cada factura', 'Contador', 'Ver si cada factura está pagada, pendiente o anulada.', 'Necesito saber qué importes todavía se pueden cobrar.', 'La columna de estado coincide con el estado de la factura.', true,
     (SELECT id FROM users WHERE email = 'dev3@demo.com'), (SELECT id FROM users WHERE email = 'dev3@demo.com'),
     (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes'), (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'),
     4,
     'Abrir el archivo con acentos', 'Analista de datos', 'Abrir el CSV en UTF-8 sin perder acentos ni la letra ñ.', 'Necesito que los nombres y conceptos se lean bien.', 'El archivo declara UTF-8 y conserva acentos y ñ.', true,
     (SELECT id FROM users WHERE email = 'dev3@demo.com'), (SELECT id FROM users WHERE email = 'dev3@demo.com'),
     (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes'), (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'),
     5,
     'Elegir el mes de la exportación', 'Contador', 'Elegir un mes y descargar solo ese rango de facturas.', 'No quiero procesar facturas de otros meses.', 'El archivo incluye solo las facturas del mes elegido y muestra su total.', true,
     (SELECT id FROM users WHERE email = 'dev3@demo.com'), (SELECT id FROM users WHERE email = 'dev3@demo.com'),
     (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes'), (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0004'),
     1,
     'Pedir el enlace de recuperación', 'Cliente del portal', 'Pedir un enlace de recuperación con mi correo electrónico.', 'Necesito volver a entrar sin llamar a Soporte.', 'El portal confirma el envío sin revelar si el correo existe.', true,
     (SELECT id FROM users WHERE email = 'dev1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
     (date_trunc('day', now()) - interval '19 days' + interval '10 hours 0 minutes'), (date_trunc('day', now()) - interval '19 days' + interval '10 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0004'),
     2,
     'Definir una contraseña nueva', 'Cliente del portal', 'Abrir el enlace y definir una contraseña nueva.', 'Necesito recuperar el acceso a mi cuenta.', 'El enlace caduca en una hora y la contraseña nueva permite entrar.', true,
     (SELECT id FROM users WHERE email = 'dev1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
     (date_trunc('day', now()) - interval '19 days' + interval '10 hours 0 minutes'), (date_trunc('day', now()) - interval '19 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_story_counters (ticket_id, last_sequence)
SELECT ticket_id, MAX(sequence) FROM ticket_stories GROUP BY ticket_id
ON CONFLICT (ticket_id) DO UPDATE SET
    last_sequence = GREATEST(ticket_story_counters.last_sequence, EXCLUDED.last_sequence);

-- ============================================================================
-- 5. The numbering counter
-- ============================================================================

-- The numbers used so far: the next sample ticket anyone creates will be 26.
INSERT INTO ticket_number_counters (ticket_type, year, last_number) VALUES ('incident', 2026, 25), ('development', 2026, 4);

-- Development ticket tags: each one belongs to the ticket's system.
INSERT INTO ticket_tags (ticket_id, tag_id, created_by_id)
SELECT t.id, n.id, u.id
FROM (VALUES
    ('DEV-2026-0001', 'accesibilidad'),
    ('DEV-2026-0001', 'checkout'),
    ('DEV-2026-0002', 'notificaciones-push'),
    ('DEV-2026-0002', 'rendimiento'),
    ('DEV-2026-0003', 'facturas'),
    ('DEV-2026-0003', 'reportes'),
    ('DEV-2026-0004', 'accesibilidad'),
    ('DEV-2026-0001', 'mejora'),
    ('DEV-2026-0002', 'prioridad-alta'),
    ('DEV-2026-0003', 'nueva-funcionalidad'),
    ('DEV-2026-0004', 'mejora')
) AS v(numero, tag)
JOIN tickets t ON t.number = v.numero
JOIN ticket_tag_names n ON n.normalized = v.tag AND n.category_id = t.category_id
JOIN users u ON u.email = 'dev1@demo.com'
ON CONFLICT DO NOTHING;

-- ============================================================================
-- 6. The two directory paths, configured but disabled
-- ============================================================================

-- Both configurations remain in place and **the method stays `local`**: the environment starts
-- by signing in with the eleven sample accounts, and changing the method is done from Settings, which is
-- exactly what must be testable by hand (docs/environments.md, section 3.3).
--
-- Both services live **each in their own file** (`active-directory.yml` and `keycloak.yml`) and are
-- started with their own command. With them running, «Test the connection» answers yes and the
-- method can be changed; without them, it answers no, which is the truth.
--
-- The service account password is the one in the test LDIF (`config/ldap/`): it is a fake
-- directory in a development container, not a secret.

-- The settings of a sealed installation belong to the user: they are not rewritten.
DO $$
BEGIN
IF EXISTS (SELECT 1 FROM installation_settings WHERE id = 1 AND installed_at IS NULL) THEN
UPDATE directory_settings SET
    host = 'ldap',
    port = '389',
    use_tls = false,
    bind_dn = 'cn=admin,dc=ejemplo,dc=com',
    bind_password = 'admin-directorio',
    search_base = 'ou=personas,dc=ejemplo,dc=com',
    user_filter = '(objectClass=inetOrgPerson)',
    attr_username = 'uid',
    attr_email = 'mail',
    attr_name = 'givenName',
    attr_last_name = 'sn',
    attr_id = 'uid',
    updated_at = now()
WHERE id = 1;

UPDATE keycloak_settings SET
    issuer = 'http://127.0.0.1:11006/sso/realms/catalina-support',
    internal_issuer = 'http://keycloak:8080/sso/realms/catalina-support',
    client_id = 'catalina-support',
    client_secret = 'el-secreto-de-desarrollo',
    redirect_uri = 'http://127.0.0.1:11001/api/auth/keycloak/callback',
    updated_at = now()
WHERE id = 1;

UPDATE installation_settings
   SET installation_name = 'Catalina Support',
       language = 'es',
       entry_method = 'local',
       -- **The development outgoing mail lives here**, not in the environment (decision by the person in charge,
       -- 2026-09-30): it is the test mailbox, and without it no mail would go out in the environment.
       ai_url          = 'http://ai:8080',
       ai_model        = 'qwen2.5-1.5b-instruct',
       smtp_host       = 'mail',
       smtp_port       = '1025',
       smtp_security_mode = 'plain',
       smtp_insecure_ack  = true,
       smtp_user       = '',
       smtp_password   = '',
       smtp_from_name  = 'Catalina Support',
       smtp_from_email = 'no-responder@catalina-support.local',
       time_zone      = 'America/Guayaquil',
       public_app_url = 'http://127.0.0.1:11001',
       -- The incomplete demo is left installed; the tests walk their own empty installation.
       installed_at   = COALESCE(installed_at, now()),
       updated_at     = now()
 WHERE id = 1;

-- **The sample local AI is configured too**, not just the inherited URL: without this the installation
-- is born sealed with `aiRequired` and users cannot get past the no-permission screen until
-- an administrator configures AI. The engine may not be running; then summaries
-- will say «No engine», but tickets and the rest of the application remain usable.
-- The URL uses the `ai` service name from `ai.yml`, which is what the Compose network resolves.
UPDATE ai_settings SET
    mode = 'local',
    provider = '',
    base_url = 'http://ai:8080',
    model = 'qwen2.5-1.5b-instruct',
    auth_type = 'none',
    auth_header = '',
    credential_version = NULL,
    credential_nonce = NULL,
    credential_ciphertext = NULL,
    tested_at = now(),
    updated_at = now()
WHERE id = 1;

END IF;
END $$;

-- All four priorities appear in the demo. The marker prevents reseeding from simulating a notice:
-- seeders load data; emails are tested through the application.
UPDATE tickets
SET priority = CASE
    WHEN number_seq IN (4, 17) THEN 'critical'
    WHEN number_seq IN (2, 7, 11, 16, 21, 24) THEN 'high'
    WHEN number_seq IN (3, 8, 13, 18, 22, 25) THEN 'low'
    ELSE 'medium'
END,
critical_notified_at = CASE WHEN number_seq IN (4, 17) THEN created_at ELSE NULL END;

-- ============================================================================
-- 7. The demonstration summaries
-- ============================================================================

-- **The sample tickets come with both fields already written**, in the seeder's language. The
-- AI engine remains the one that writes new tickets; this only keeps a freshly
-- seeded installation from depending on downloading a model and hours of CPU to show the inbox with content
-- (decision by the person in charge, 2026-11-22).
--
-- They are marked `demo` so they can be distinguished from a real generation. The context version is the
-- current one in `ai_insights`: if the summary contract changes, it must be updated here.
INSERT INTO ai_insights
    (ticket_number, kind, state, text, language, provider, model,
     requested_at, generated_at, context_version, generation, attempts, recovery_count)
SELECT numero, tipo, 'ready', texto, 'es', 'demo', 'demo-seed',
       now(), now(), 2, 1, 0, 0
FROM (VALUES
    ('CS-2026-0001', 'summary', 'El usuario no puede entrar desde ayer: la aplicación rechaza su contraseña sin que la haya cambiado.'),
    ('CS-2026-0001', 'last_action', 'El ticket acaba de crearse y sigue sin asignar; Soporte aún no lo ha revisado.'),
    ('CS-2026-0002', 'summary', 'El informe mensual de agosto muestra las fechas en un formato distinto al esperado; el usuario adjuntó una captura.'),
    ('CS-2026-0002', 'last_action', 'El ticket acaba de crearse y espera la revisión de Soporte.'),
    ('CS-2026-0003', 'summary', 'Una nueva compañera necesita acceso a la aplicación.'),
    ('CS-2026-0003', 'last_action', 'Pendiente de que Soporte tramite el alta de la cuenta.'),
    ('CS-2026-0004', 'summary', 'La impresora de la segunda planta recibe el trabajo pero no imprime, incluso después de reiniciarla.'),
    ('CS-2026-0004', 'last_action', 'Soporte escaló el ticket a Desarrollo para revisar el servidor de colas.'),
    ('CS-2026-0005', 'summary', 'No se pueden subir adjuntos de más de 10 MB; un PDF de 12 MB se queda cargando.'),
    ('CS-2026-0005', 'last_action', 'El usuario confirmó que el archivo ya está adjunto y el ticket sigue en progreso.'),
    ('CS-2026-0006', 'summary', 'El usuario cambió de correo corporativo y necesita seguir entrando con la nueva dirección.'),
    ('CS-2026-0006', 'last_action', 'Soporte está revisando el cambio de correo y el ticket sigue en progreso.'),
    ('CS-2026-0007', 'summary', 'La aplicación tarda mucho en abrir la bandeja entre las 9 y las 10 de la mañana.'),
    ('CS-2026-0007', 'last_action', 'Escalado a Desarrollo porque la lentitud apunta a la base de datos.'),
    ('CS-2026-0008', 'summary', 'El usuario no recibe los avisos por correo cuando le asignan un ticket.'),
    ('CS-2026-0008', 'last_action', 'Soporte está comprobando la configuración de las notificaciones.'),
    ('CS-2026-0009', 'summary', 'Falta el teléfono de contacto en la ficha del cliente para poder llamar al solicitante.'),
    ('CS-2026-0009', 'last_action', 'Escalado a Desarrollo para confirmar que el campo no rompe la importación.'),
    ('CS-2026-0010', 'summary', 'Un comentario escrito ayer en un ticket ha desaparecido.'),
    ('CS-2026-0010', 'last_action', 'Soporte pidió al usuario el número del ticket para localizarlo.'),
    ('CS-2026-0011', 'summary', 'El usuario quiere cambiar el nombre de la instalación que aparece en la cabecera.'),
    ('CS-2026-0011', 'last_action', 'En espera de que se confirme el nuevo nombre y se aplique el cambio.'),
    ('CS-2026-0012', 'summary', 'El buscador no encuentra tickets al pegar su número, aunque la búsqueda por texto sí funciona.'),
    ('CS-2026-0012', 'last_action', 'Desarrollo resolvió el ticket interno y lo devolvió a Soporte.'),
    ('CS-2026-0013', 'summary', 'El usuario pide permiso de escritura en la carpeta compartida del equipo.'),
    ('CS-2026-0013', 'last_action', 'Soporte resolvió la solicitud y concedió el acceso.'),
    ('CS-2026-0014', 'summary', 'El correo de alta llegó a la carpeta de spam; el usuario avisa por si afecta a más personas.'),
    ('CS-2026-0014', 'last_action', 'Soporte revisó el aviso y resolvió el ticket.'),
    ('CS-2026-0015', 'summary', 'Ticket duplicado: ya existía otro sobre la impresora de la segunda planta.'),
    ('CS-2026-0015', 'last_action', 'Se cerró como duplicado y se continuó en el ticket original.'),
    ('CS-2026-0016', 'summary', 'La contraseña caducó sin aviso previo; el usuario solo lo descubrió al intentar entrar.'),
    ('CS-2026-0016', 'last_action', 'Desarrollo devolvió el ticket a Soporte tras revisar el aviso de caducidad.'),
    ('CS-2026-0017', 'summary', 'El usuario prefiere que la bandeja se ordene por la fecha más reciente en lugar de la más antigua.'),
    ('CS-2026-0017', 'last_action', 'Soporte resolvió el cambio de orden de la bandeja.'),
    ('CS-2026-0018', 'summary', 'El ticket se cerró automáticamente por inactividad mientras el problema seguía sin resolverse.'),
    ('CS-2026-0018', 'last_action', 'El usuario confirmó la reapertura y Soporte continuó la revisión.'),
    ('CS-2026-0019', 'summary', 'El usuario no puede subir un archivo ZIP con los registros porque el sistema lo rechaza.'),
    ('CS-2026-0019', 'last_action', 'Soporte revisó la extensión y cerró el ticket después de permitir la subida.'),
    ('CS-2026-0020', 'summary', 'El usuario quiere recibir los correos de aviso en inglés en lugar de español.'),
    ('CS-2026-0020', 'last_action', 'Soporte aplicó el cambio de idioma y cerró el ticket.'),
    ('CS-2026-0021', 'summary', 'El usuario necesita el listado de tickets de agosto para una reunión de equipo.'),
    ('CS-2026-0021', 'last_action', 'Soporte generó el informe y cerró la solicitud.'),
    ('CS-2026-0022', 'summary', 'El logo de la pantalla de entrada se ve demasiado pequeño en el móvil.'),
    ('CS-2026-0022', 'last_action', 'Soporte ajustó el tamaño y cerró el ticket.'),
    ('CS-2026-0023', 'summary', 'Desarrollo no recibe ningún aviso cuando Soporte le escala un ticket.'),
    ('CS-2026-0023', 'last_action', 'Se corrigió la configuración del aviso de escalado y se cerró el ticket.'),
    ('CS-2026-0024', 'summary', 'El usuario vio dos tickets consecutivos con el mismo número.'),
    ('CS-2026-0024', 'last_action', 'Soporte revisó la numeración, confirmó que era un duplicado y cerró el ticket.'),
    ('CS-2026-0025', 'summary', 'El usuario pide dar de baja la cuenta de una persona que ya no trabaja en la empresa.'),
    ('CS-2026-0025', 'last_action', 'Desarrollo devolvió el ticket a Soporte; la baja debe hacerse manualmente.'),
    ('INT-CS-2026-0004', 'summary', 'Desarrollo debe revisar el servidor de colas de la impresora de la segunda planta.'),
    ('INT-CS-2026-0004', 'last_action', 'Soporte escaló el ticket y espera la revisión de Desarrollo.'),
    ('INT-CS-2026-0007', 'summary', 'La lentitud de la mañana apunta a la base de datos y necesita revisión de Desarrollo.'),
    ('INT-CS-2026-0007', 'last_action', 'Desarrollo está investigando el rendimiento de la base de datos.'),
    ('INT-CS-2026-0009', 'summary', 'Hay que confirmar si el teléfono se puede añadir a la ficha sin afectar a la importación.'),
    ('INT-CS-2026-0009', 'last_action', 'Desarrollo está evaluando el cambio; Soporte espera respuesta.'),
    ('INT-CS-2026-0012', 'summary', 'La búsqueda por número necesita un cambio en la consulta.'),
    ('INT-CS-2026-0012', 'last_action', 'Desarrollo resolvió el cambio y devolvió el ticket a Soporte.'),
    ('INT-CS-2026-0016', 'summary', 'El aviso de caducidad de contraseña no existe y hay que añadirlo al módulo de acceso.'),
    ('INT-CS-2026-0016', 'last_action', 'Desarrollo cerró el ticket tras implementar el aviso; Soporte lo devolvió al usuario.'),
    ('INT-CS-2026-0023', 'summary', 'El aviso de escalado no salía por un error de configuración del reparto.'),
    ('INT-CS-2026-0023', 'last_action', 'Se corrigió la configuración y se cerró el ticket interno.'),
    ('INT-CS-2026-0025', 'summary', 'La baja de cuentas no está prevista en la aplicación y debe hacerse manualmente.'),
    ('INT-CS-2026-0025', 'last_action', 'Desarrollo cerró el ticket interno; Soporte gestionó la baja a mano.'),
    ('DEV-2026-0001', 'summary', 'Quien navega con teclado no puede completar el checkout porque el botón de pago pierde el foco.'),
    ('DEV-2026-0001', 'last_action', 'Desarrollo reprodujo el fallo y está revisando el orden de foco.'),
    ('DEV-2026-0002', 'summary', 'El solicitante quiere recibir una notificación push cuando un envío cambie de estado.'),
    ('DEV-2026-0002', 'last_action', 'Desarrollo está probando el payload de la notificación en Android.'),
    ('DEV-2026-0003', 'summary', 'Contabilidad necesita una exportación mensual de facturas en CSV con el desglose de impuestos.'),
    ('DEV-2026-0003', 'last_action', 'Desarrollo terminó la exportación con estado e impuestos; está lista para revisar.'),
    ('DEV-2026-0004', 'summary', 'Los usuarios no pueden recuperar su contraseña desde el portal de clientes.'),
    ('DEV-2026-0004', 'last_action', 'Desarrollo implementó el flujo de recuperación y cerró el ticket.')
) AS demo(numero, tipo, texto)
ON CONFLICT (ticket_number, kind) DO UPDATE SET
    state = EXCLUDED.state,
    text = EXCLUDED.text,
    language = EXCLUDED.language,
    provider = EXCLUDED.provider,
    model = EXCLUDED.model,
    error_key = NULL,
    generated_at = EXCLUDED.generated_at,
    context_version = EXCLUDED.context_version,
    retry_at = NULL;

-- The internal view of a main ticket («CS-…::internal») uses the same demonstration wording: there
-- are no private notes in the sample data that would justify two different texts.
INSERT INTO ai_insights
    (ticket_number, kind, state, text, language, provider, model,
     requested_at, generated_at, context_version, generation, attempts, recovery_count)
SELECT ticket_number || '::internal', kind, state, text, language, provider, model,
       requested_at, generated_at, context_version, generation, attempts, recovery_count
FROM ai_insights
WHERE ticket_number LIKE 'CS-%'
  AND ticket_number NOT LIKE '%::internal'
ON CONFLICT (ticket_number, kind) DO UPDATE SET
    state = EXCLUDED.state,
    text = EXCLUDED.text,
    language = EXCLUDED.language,
    provider = EXCLUDED.provider,
    model = EXCLUDED.model,
    error_key = NULL,
    generated_at = EXCLUDED.generated_at,
    context_version = EXCLUDED.context_version,
    retry_at = NULL;

COMMIT;
