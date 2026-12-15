-- Catalina-Support — development sample data IN ENGLISH
--
-- **This file is NOT applied in production.** The schema and what the application needs to
-- work are in `v1.0.sql`; this is data to look at the application with content: accounts,
-- 29 tickets with their history, escalations, attachments and notifications.
--
-- It is applied **with its script**, which also copies the attachment files:
--
--   ./scripts/dev-seed-en.sh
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
    ('User', 'One', 'user1@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'user', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('User', 'Two', 'user2@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'user', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('User', 'Three', 'user3@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'user', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('User', 'Four', 'user4@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'user', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('User', 'Five', 'user5@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'user', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Support', 'One', 'support1@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'support', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Support', 'Two', 'support2@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'support', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Support', 'Three', 'support3@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'support', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Developer', 'One', 'dev1@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'development', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Developer', 'Two', 'dev2@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'development', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes')),
    ('Developer', 'Three', 'dev3@demo.com', '$2a$12$VD3neJ0zGzwWD2PmyPe55O6GRHbLfCd4fspMzk9U7WRRilLiZvFe.', 'development', 'local', true, (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'), (date_trunc('day', now()) - interval '90 days' + interval '8 hours 0 minutes'));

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
    ('Network',        'network',        true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ('Software',   'software',   true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ('Licenses',  'licenses',  true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ('Printers', 'printers', true, (SELECT id FROM users WHERE email = 'support1@demo.com'))
ON CONFLICT DO NOTHING;

-- ============================================================================
-- 3 bis. The subcategories
-- ============================================================================
--
-- Network, Software and Licenses have two each; General and Printers have none, and
-- that is also a valid state: their tickets are created without a subcategory. Names are
-- normalized like the category names (lowercase and without accents).
INSERT INTO ticket_subcategories (category_id, name, normalized, active, created_by_id) VALUES
    ((SELECT id FROM ticket_categories WHERE normalized = 'network'), 'Wi-Fi', 'wifi', true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ((SELECT id FROM ticket_categories WHERE normalized = 'network'), 'VPN', 'vpn', true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ((SELECT id FROM ticket_categories WHERE normalized = 'software'), 'Web application', 'web', true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ((SELECT id FROM ticket_categories WHERE normalized = 'software'), 'Desktop client', 'desktop', true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ((SELECT id FROM ticket_categories WHERE normalized = 'licenses'), 'Accounts', 'accounts', true, (SELECT id FROM users WHERE email = 'support1@demo.com')),
    ((SELECT id FROM ticket_categories WHERE normalized = 'licenses'), 'Renewals', 'renewals', true, (SELECT id FROM users WHERE email = 'support1@demo.com'))
ON CONFLICT (category_id, normalized) DO NOTHING;

-- ============================================================================
INSERT INTO ticket_categories (name, normalized, active, created_by_id, development_only) VALUES
    ('Customer portal', 'customer-portal', true, (SELECT id FROM users WHERE email = 'dev1@demo.com'), true),
    ('Mobile app', 'mobile-app', true, (SELECT id FROM users WHERE email = 'dev1@demo.com'), true),
    ('Billing', 'billing', true, (SELECT id FROM users WHERE email = 'dev2@demo.com'), true)
ON CONFLICT DO NOTHING;

INSERT INTO ticket_tag_names (tag, normalized, category_id, created_by_id)
SELECT v.tag, v.tag, c.id, u.id
FROM (VALUES
    ('accessibility', 'customer-portal'),
    ('checkout', 'customer-portal'),
    ('push-notifications', 'mobile-app'),
    ('performance', 'mobile-app'),
    ('invoices', 'billing'),
    ('reports', 'billing'),
    ('improvement', 'customer-portal'),
    ('new-feature', 'billing'),
    ('high-priority', 'mobile-app')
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
VALUES ('CS-2026-0001', 2026, 1, 'I cannot sign in to the application', '<p>Since yesterday it says my password is incorrect, but I have not changed anything.</p>', 'new',
        (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'user1@demo.com'), NULL,
        NULL, NULL,
        (date_trunc('day', now()) - interval '1 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '1 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0001'), (SELECT id FROM users WHERE email = 'user1@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '1 days' + interval '9 hours 0 minutes'));

-- CS-2026-0002 · The monthly report shows the dates incorrectly
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0002', 2026, 2, 'The monthly report shows the dates incorrectly', '<p>I download the August report and the date columns use a different format. I am attaching a screenshot.</p>', 'new',
        (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'user2@demo.com'), NULL,
        NULL, NULL,
        (date_trunc('day', now()) - interval '2 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '1 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0002'), (SELECT id FROM users WHERE email = 'user2@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '2 days' + interval '9 hours 0 minutes'));

-- This attachment's file is copied by `scripts/dev-seed-en.sh` from `config/seed/en/screenshot.png`.
INSERT INTO ticket_attachments (ticket_id, uploaded_by_id, filename, stored_name, content_type, size_bytes, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0002'), (SELECT id FROM users WHERE email = 'user2@demo.com'), 'screenshot.png', '2026/CS-2026-0002/eee4d316b5ebefd9b17df4eed40097a7.png', 'image/png', 1024, (date_trunc('day', now()) - interval '2 days' + interval '9 hours 30 minutes'));

-- CS-2026-0003 · Create a user for the new team member
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0003', 2026, 3, 'Create a user for the new team member', '<p>A new colleague joined the team and needs access to the application.</p>', 'new',
        (SELECT id FROM users WHERE email = 'user3@demo.com'), (SELECT id FROM users WHERE email = 'user3@demo.com'), NULL,
        NULL, NULL,
        (date_trunc('day', now()) - interval '3 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '2 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'licenses'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'licenses')
           AND normalized = 'accounts'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0003'), (SELECT id FROM users WHERE email = 'user3@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '3 days' + interval '9 hours 0 minutes'));

-- CS-2026-0004 · The second-floor printer does not print
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0004', 2026, 4, 'The second-floor printer does not print', '<p>It sends the job, but nothing comes out. We have already turned it off and on.</p>', 'escalated',
        (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'support1@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '6 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '5 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'printers'), NULL);

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0004'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'escalated', 'in_progress', 'escalated', 'Someone needs to check the print queue server; the workstation is not the cause.', (date_trunc('day', now()) - interval '4 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0004'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '5 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0004'), (SELECT id FROM users WHERE email = 'user4@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '6 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0004'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Support One', (date_trunc('day', now()) - interval '6 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0004'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>Does it happen to everyone or only on your workstation?</p>', (date_trunc('day', now()) - interval '5 days' + interval '11 hours 15 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0004'), (SELECT id FROM users WHERE email = 'user4@demo.com'), '<p>Everyone: three of us tested it.</p>', (date_trunc('day', now()) - interval '4 days' + interval '12 hours 15 minutes'));

-- INT-CS-2026-0004: the internal ticket that hangs from CS-2026-0004
INSERT INTO internal_tickets (ticket_id, number, state, escalation_reason, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0004'), 'INT-CS-2026-0004', 'new', 'Someone needs to check the print queue server; the workstation is not the cause.', (SELECT id FROM users WHERE email = 'support1@demo.com'), NULL,
        NULL, NULL,
        (date_trunc('day', now()) - interval '4 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '3 days' + interval '16 hours 0 minutes'));

INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0004'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'created', NULL, 'new', 'Someone needs to check the print queue server; the workstation is not the cause.', (date_trunc('day', now()) - interval '4 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0004'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>I am sending it over with everything I have tried so far.</p>', (date_trunc('day', now()) - interval '4 days' + interval '12 hours 20 minutes'));

-- CS-2026-0005 · Attachments larger than 10 MB do not upload
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0005', 2026, 5, 'Attachments larger than 10 MB do not upload', '<p>I try to attach a 12 MB PDF, but it keeps loading and never finishes.</p>', 'in_progress',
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
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0005'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'assigned', NULL, NULL, 'Support Two', (date_trunc('day', now()) - interval '9 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0005'), (SELECT id FROM users WHERE email = 'support2@demo.com'), '<p>We are looking into it. In the meantime, can you leave it in the shared folder?</p>', (date_trunc('day', now()) - interval '8 days' + interval '11 hours 15 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0005'), (SELECT id FROM users WHERE email = 'user5@demo.com'), '<p>Done, it is there.</p>', (date_trunc('day', now()) - interval '7 days' + interval '12 hours 15 minutes'));

-- CS-2026-0006 · Change the email on my account
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0006', 2026, 6, 'Change the email on my account', '<p>My company email changed and I want to keep signing in with it.</p>', 'in_progress',
        (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'support3@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '12 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '11 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'licenses'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'licenses')
           AND normalized = 'accounts'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0006'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0006'), (SELECT id FROM users WHERE email = 'user1@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '12 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0006'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'assigned', NULL, NULL, 'Support Three', (date_trunc('day', now()) - interval '12 days' + interval '10 hours 0 minutes'));

-- CS-2026-0007 · The application is slow in the morning
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0007', 2026, 7, 'The application is slow in the morning', '<p>Between nine and ten, opening the inbox takes a long time.</p>', 'escalated',
        (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'support1@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '14 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '13 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'network'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'network')
           AND normalized = 'wifi'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'escalated', 'in_progress', 'escalated', 'The database is causing the slowdown, so Development needs to investigate.', (date_trunc('day', now()) - interval '12 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '13 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), (SELECT id FROM users WHERE email = 'user2@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '14 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Support One', (date_trunc('day', now()) - interval '14 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>Does it always happen on the same workstation?</p>', (date_trunc('day', now()) - interval '13 days' + interval '11 hours 15 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), (SELECT id FROM users WHERE email = 'support2@demo.com'), '<p>Yes, on mine; the workstation next to it is fine.</p>', (date_trunc('day', now()) - interval '12 days' + interval '12 hours 15 minutes'));

-- This attachment's file is copied by `scripts/dev-seed-en.sh` from `config/seed/en/screenshot.png`.
INSERT INTO ticket_attachments (ticket_id, uploaded_by_id, filename, stored_name, content_type, size_bytes, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), (SELECT id FROM users WHERE email = 'user2@demo.com'), 'screenshot.png', '2026/CS-2026-0007/c9385c11ec0efd571d5faa7118635a20.png', 'image/png', 1024, (date_trunc('day', now()) - interval '14 days' + interval '9 hours 30 minutes'));

-- INT-CS-2026-0007: the internal ticket that hangs from CS-2026-0007
INSERT INTO internal_tickets (ticket_id, number, state, escalation_reason, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0007'), 'INT-CS-2026-0007', 'in_progress', 'The database is causing the slowdown, so Development needs to investigate.', (SELECT id FROM users WHERE email = 'support1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '12 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '11 days' + interval '16 hours 0 minutes'));

INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0007'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'created', NULL, 'new', 'The database is causing the slowdown, so Development needs to investigate.', (date_trunc('day', now()) - interval '12 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0007'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), 'assigned', NULL, NULL, 'Developer One', (date_trunc('day', now()) - interval '12 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0007'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>I am sending it over with everything I have tried so far.</p>', (date_trunc('day', now()) - interval '12 days' + interval '12 hours 20 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0007'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), '<p>I will look at it today and let you know.</p>', (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes'));

-- CS-2026-0008 · I do not receive new ticket notifications
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0008', 2026, 8, 'I do not receive new ticket notifications', '<p>Tickets are assigned to me, but I do not receive the notification email.</p>', 'in_progress',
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
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0008'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'assigned', NULL, NULL, 'Support Two', (date_trunc('day', now()) - interval '17 days' + interval '10 hours 0 minutes'));

-- CS-2026-0009 · The contact phone number is missing from the profile
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0009', 2026, 9, 'The contact phone number is missing from the profile', '<p>We need the phone number in the customer profile so we can call them.</p>', 'escalated',
        (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'support1@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '20 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '19 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0009'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'escalated', 'in_progress', 'escalated', 'Development needs to confirm whether the field can be added without changing the import.', (date_trunc('day', now()) - interval '18 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0009'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '19 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0009'), (SELECT id FROM users WHERE email = 'user4@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '20 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0009'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Support One', (date_trunc('day', now()) - interval '20 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0009'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>I sent it to Development. I will let you know as soon as I hear back.</p>', (date_trunc('day', now()) - interval '19 days' + interval '11 hours 15 minutes'));

-- INT-CS-2026-0009: the internal ticket that hangs from CS-2026-0009
INSERT INTO internal_tickets (ticket_id, number, state, escalation_reason, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0009'), 'INT-CS-2026-0009', 'waiting', 'Development needs to confirm whether the field can be added without changing the import.', (SELECT id FROM users WHERE email = 'support1@demo.com'), (SELECT id FROM users WHERE email = 'dev2@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '18 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '17 days' + interval '16 hours 0 minutes'));

INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0009'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'created', NULL, 'new', 'Development needs to confirm whether the field can be added without changing the import.', (date_trunc('day', now()) - interval '18 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0009'), (SELECT id FROM users WHERE email = 'dev2@demo.com'), 'assigned', NULL, NULL, 'Developer Two', (date_trunc('day', now()) - interval '18 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0009'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>I am sending it over with everything I have tried so far.</p>', (date_trunc('day', now()) - interval '18 days' + interval '12 hours 20 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0009'), (SELECT id FROM users WHERE email = 'dev2@demo.com'), '<p>I will look at it today and let you know.</p>', (date_trunc('day', now()) - interval '17 days' + interval '10 hours 0 minutes'));

-- CS-2026-0010 · A comment was deleted
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0010', 2026, 10, 'A comment was deleted', '<p>Yesterday I wrote a comment on a ticket and today it is gone.</p>', 'waiting',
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
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0010'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'assigned', NULL, NULL, 'Support Three', (date_trunc('day', now()) - interval '22 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0010'), (SELECT id FROM users WHERE email = 'support3@demo.com'), '<p>Do you remember which ticket it was? We will look into it.</p>', (date_trunc('day', now()) - interval '21 days' + interval '11 hours 15 minutes'));

-- CS-2026-0011 · I want to change the installation name
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0011', 2026, 11, 'I want to change the installation name', '<p>The header shows the application name, but it should show ours.</p>', 'waiting',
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
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0011'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'assigned', NULL, NULL, 'Support Two', (date_trunc('day', now()) - interval '25 days' + interval '10 hours 0 minutes'));

-- CS-2026-0012 · Search does not find tickets by number
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0012', 2026, 12, 'Search does not find tickets by number', '<p>If I paste the ticket number, nothing appears; searching by text works.</p>', 'in_progress',
        (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'support1@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '28 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '27 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0012'), NULL, 'state', 'escalated', 'in_progress', 'Development resolved the internal ticket, so the ticket returns to Support.', (date_trunc('day', now()) - interval '24 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0012'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'escalated', 'in_progress', 'escalated', 'Searching by number requires a query change.', (date_trunc('day', now()) - interval '26 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0012'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '27 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0012'), (SELECT id FROM users WHERE email = 'user2@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '28 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0012'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Support One', (date_trunc('day', now()) - interval '28 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0012'), (SELECT id FROM users WHERE email = 'support2@demo.com'), '<p>I tried it with number 4 and it does not appear either.</p>', (date_trunc('day', now()) - interval '27 days' + interval '11 hours 15 minutes'));

-- INT-CS-2026-0012: the internal ticket that hangs from CS-2026-0012
INSERT INTO internal_tickets (ticket_id, number, state, escalation_reason, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0012'), 'INT-CS-2026-0012', 'resolved', 'Searching by number requires a query change.', (SELECT id FROM users WHERE email = 'support1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
        (date_trunc('day', now()) - interval '24 days' + interval '12 hours 0 minutes'), NULL,
        (date_trunc('day', now()) - interval '26 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '25 days' + interval '16 hours 0 minutes'));

INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0012'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'created', NULL, 'new', 'Searching by number requires a query change.', (date_trunc('day', now()) - interval '26 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0012'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), 'assigned', NULL, NULL, 'Developer One', (date_trunc('day', now()) - interval '26 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0012'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '24 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0012'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>I am sending it over with everything I have tried so far.</p>', (date_trunc('day', now()) - interval '26 days' + interval '12 hours 20 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0012'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), '<p>I will look at it today and let you know.</p>', (date_trunc('day', now()) - interval '25 days' + interval '10 hours 0 minutes'));

-- CS-2026-0013 · Request access to the shared folder
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0013', 2026, 13, 'Request access to the shared folder', '<p>I need write access to the team shared folder.</p>', 'resolved',
        (SELECT id FROM users WHERE email = 'user3@demo.com'), (SELECT id FROM users WHERE email = 'user3@demo.com'), (SELECT id FROM users WHERE email = 'support1@demo.com'),
        (date_trunc('day', now()) - interval '29 days' + interval '13 hours 0 minutes'), NULL,
        (date_trunc('day', now()) - interval '32 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '31 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'network'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'network')
           AND normalized = 'vpn'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0013'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '29 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0013'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '31 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0013'), (SELECT id FROM users WHERE email = 'user3@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '32 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0013'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Support One', (date_trunc('day', now()) - interval '32 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0013'), (SELECT id FROM users WHERE email = 'support3@demo.com'), '<p>I can write to it now, thank you very much.</p>', (date_trunc('day', now()) - interval '31 days' + interval '11 hours 15 minutes'));

-- CS-2026-0014 · The account email went to spam
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0014', 2026, 14, 'The account email went to spam', '<p>Just reporting this in case it affects others: the account email went to spam.</p>', 'resolved',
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
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0014'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'assigned', NULL, NULL, 'Support Two', (date_trunc('day', now()) - interval '35 days' + interval '10 hours 0 minutes'));

-- CS-2026-0015 · Duplicate: the second-floor printer
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0015', 2026, 15, 'Duplicate: the second-floor printer', '<p>I opened this by mistake; there was already a printer ticket.</p>', 'resolved',
        (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'support3@demo.com'),
        (date_trunc('day', now()) - interval '35 days' + interval '13 hours 0 minutes'), NULL,
        (date_trunc('day', now()) - interval '38 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '37 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'printers'), NULL);

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0015'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '35 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0015'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '37 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0015'), (SELECT id FROM users WHERE email = 'user5@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '38 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0015'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'assigned', NULL, NULL, 'Support Three', (date_trunc('day', now()) - interval '38 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0015'), (SELECT id FROM users WHERE email = 'support3@demo.com'), '<p>Yes, it is the same issue. We will continue in the other ticket.</p>', (date_trunc('day', now()) - interval '37 days' + interval '11 hours 15 minutes'));

-- CS-2026-0016 · My password was expiring and I did not know
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0016', 2026, 16, 'My password was expiring and I did not know', '<p>It should warn me before it expires, not when I try to sign in.</p>', 'resolved',
        (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'support1@demo.com'),
        (date_trunc('day', now()) - interval '38 days' + interval '13 hours 0 minutes'), NULL,
        (date_trunc('day', now()) - interval '41 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '40 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), NULL, 'state', 'escalated', 'in_progress', 'Development returned the ticket to Support.', (date_trunc('day', now()) - interval '37 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '38 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'escalated', 'in_progress', 'escalated', 'There is no expiration warning; it needs to be added to the authentication module.', (date_trunc('day', now()) - interval '39 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '40 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), (SELECT id FROM users WHERE email = 'user1@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '41 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Support One', (date_trunc('day', now()) - interval '41 days' + interval '10 hours 0 minutes'));

-- This attachment's file is copied by `scripts/dev-seed-en.sh` from `config/seed/en/report.pdf`.
INSERT INTO ticket_attachments (ticket_id, uploaded_by_id, filename, stored_name, content_type, size_bytes, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), (SELECT id FROM users WHERE email = 'user1@demo.com'), 'report.pdf', '2026/CS-2026-0016/748c64619c90ab6963f56c425ef9150b.pdf', 'application/pdf', 1024, (date_trunc('day', now()) - interval '41 days' + interval '9 hours 30 minutes'));

-- INT-CS-2026-0016: the internal ticket that hangs from CS-2026-0016
INSERT INTO internal_tickets (ticket_id, number, state, escalation_reason, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0016'), 'INT-CS-2026-0016', 'resolved', 'There is no expiration warning; it needs to be added to the authentication module.', (SELECT id FROM users WHERE email = 'support1@demo.com'), (SELECT id FROM users WHERE email = 'dev3@demo.com'),
        (date_trunc('day', now()) - interval '37 days' + interval '12 hours 0 minutes'), (date_trunc('day', now()) - interval '36 days' + interval '15 hours 0 minutes'),
        (date_trunc('day', now()) - interval '39 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '38 days' + interval '16 hours 0 minutes'));

INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0016'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'created', NULL, 'new', 'There is no expiration warning; it needs to be added to the authentication module.', (date_trunc('day', now()) - interval '39 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0016'), (SELECT id FROM users WHERE email = 'dev3@demo.com'), 'assigned', NULL, NULL, 'Developer Three', (date_trunc('day', now()) - interval '39 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0016'), (SELECT id FROM users WHERE email = 'dev3@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '37 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0016'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'closed', 'resolved', 'closed', NULL, (date_trunc('day', now()) - interval '36 days' + interval '15 hours 0 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0016'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>I am sending it over with everything I have tried so far.</p>', (date_trunc('day', now()) - interval '39 days' + interval '12 hours 20 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0016'), (SELECT id FROM users WHERE email = 'dev3@demo.com'), '<p>I will look at it today and let you know.</p>', (date_trunc('day', now()) - interval '38 days' + interval '10 hours 0 minutes'));

-- CS-2026-0017 · I want to sort the inbox by date
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0017', 2026, 17, 'I want to sort the inbox by date', '<p>It shows the oldest items first by default, but I prefer the newest ones.</p>', 'resolved',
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
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0017'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'assigned', NULL, NULL, 'Support Three', (date_trunc('day', now()) - interval '45 days' + interval '10 hours 0 minutes'));

-- CS-2026-0018 · The ticket was closed by mistake
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0018', 2026, 18, 'The ticket was closed by mistake', '<p>It closed automatically after becoming inactive, but the problem continues.</p>', 'closed',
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
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0018'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Support One', (date_trunc('day', now()) - interval '50 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0018'), (SELECT id FROM users WHERE email = 'support3@demo.com'), '<p>Can you reopen it? It is still happening.</p>', (date_trunc('day', now()) - interval '49 days' + interval '11 hours 15 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0018'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>Reopened, sorry about that.</p>', (date_trunc('day', now()) - interval '48 days' + interval '12 hours 15 minutes'));

-- CS-2026-0019 · I cannot upload a ZIP attachment
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0019', 2026, 19, 'I cannot upload a ZIP attachment', '<p>I attach a ZIP file with the logs, but it is rejected.</p>', 'closed',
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
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0019'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'assigned', NULL, NULL, 'Support Two', (date_trunc('day', now()) - interval '54 days' + interval '10 hours 0 minutes'));

-- This attachment's file is copied by `scripts/dev-seed-en.sh` from `config/seed/en/notes.txt`.
INSERT INTO ticket_attachments (ticket_id, uploaded_by_id, filename, stored_name, content_type, size_bytes, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0019'), (SELECT id FROM users WHERE email = 'user4@demo.com'), 'notes.txt', '2026/CS-2026-0019/fb3af71bf3908eb8dbc6105c1edff4e2.txt', 'text/plain', 1024, (date_trunc('day', now()) - interval '54 days' + interval '9 hours 30 minutes'));

-- CS-2026-0020 · Change the language of email notifications
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0020', 2026, 20, 'Change the language of email notifications', '<p>The notifications arrive in Spanish and I want them in English.</p>', 'closed',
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
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0020'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'assigned', NULL, NULL, 'Support Three', (date_trunc('day', now()) - interval '58 days' + interval '10 hours 0 minutes'));

-- CS-2026-0021 · August ticket report
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0021', 2026, 21, 'August ticket report', '<p>I need the August list for the team meeting.</p>', 'closed',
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
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0021'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Support One', (date_trunc('day', now()) - interval '62 days' + interval '10 hours 0 minutes'));

-- CS-2026-0022 · The logo looks small on mobile
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0022', 2026, 22, 'The logo looks small on mobile', '<p>The logo looks very small on the mobile sign-in screen.</p>', 'closed',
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
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0022'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'assigned', NULL, NULL, 'Support Two', (date_trunc('day', now()) - interval '66 days' + interval '10 hours 0 minutes'));

-- CS-2026-0023 · The escalation notification is missing
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0023', 2026, 23, 'The escalation notification is missing', '<p>Development does not know when a ticket needs their attention.</p>', 'closed',
        (SELECT id FROM users WHERE email = 'user3@demo.com'), (SELECT id FROM users WHERE email = 'user3@demo.com'), (SELECT id FROM users WHERE email = 'support3@demo.com'),
        (date_trunc('day', now()) - interval '67 days' + interval '13 hours 0 minutes'), (date_trunc('day', now()) - interval '65 days' + interval '16 hours 0 minutes'),
        (date_trunc('day', now()) - interval '70 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '69 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'software'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'software')
           AND normalized = 'web'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'closed', 'resolved', 'closed', NULL, (date_trunc('day', now()) - interval '65 days' + interval '16 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), NULL, 'state', 'escalated', 'in_progress', 'Development returned the ticket to Support.', (date_trunc('day', now()) - interval '66 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '67 days' + interval '13 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'escalated', 'in_progress', 'escalated', 'The escalation notification was missing because of an assignment configuration error.', (date_trunc('day', now()) - interval '68 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '69 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), (SELECT id FROM users WHERE email = 'user3@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '70 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), (SELECT id FROM users WHERE email = 'support3@demo.com'), 'assigned', NULL, NULL, 'Support Three', (date_trunc('day', now()) - interval '70 days' + interval '10 hours 0 minutes'));

INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), (SELECT id FROM users WHERE email = 'support3@demo.com'), '<p>It turned out to be the notification configuration.</p>', (date_trunc('day', now()) - interval '69 days' + interval '11 hours 15 minutes'));

-- INT-CS-2026-0023: the internal ticket that hangs from CS-2026-0023
INSERT INTO internal_tickets (ticket_id, number, state, escalation_reason, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0023'), 'INT-CS-2026-0023', 'resolved', 'The escalation notification was missing because of an assignment configuration error.', (SELECT id FROM users WHERE email = 'support1@demo.com'), (SELECT id FROM users WHERE email = 'dev2@demo.com'),
        (date_trunc('day', now()) - interval '66 days' + interval '12 hours 0 minutes'), (date_trunc('day', now()) - interval '65 days' + interval '15 hours 0 minutes'),
        (date_trunc('day', now()) - interval '68 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '67 days' + interval '16 hours 0 minutes'));

INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0023'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'created', NULL, 'new', 'The escalation notification was missing because of an assignment configuration error.', (date_trunc('day', now()) - interval '68 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0023'), (SELECT id FROM users WHERE email = 'dev2@demo.com'), 'assigned', NULL, NULL, 'Developer Two', (date_trunc('day', now()) - interval '68 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0023'), (SELECT id FROM users WHERE email = 'dev2@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '66 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0023'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'closed', 'resolved', 'closed', NULL, (date_trunc('day', now()) - interval '65 days' + interval '15 hours 0 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0023'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>I am sending it over with everything I have tried so far.</p>', (date_trunc('day', now()) - interval '68 days' + interval '12 hours 20 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0023'), (SELECT id FROM users WHERE email = 'dev2@demo.com'), '<p>I will look at it today and let you know.</p>', (date_trunc('day', now()) - interval '67 days' + interval '10 hours 0 minutes'));

-- CS-2026-0024 · Two tickets have the same number
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0024', 2026, 24, 'Two tickets have the same number', '<p>I saw two consecutive tickets with the same number.</p>', 'closed',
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
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0024'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'assigned', NULL, NULL, 'Support One', (date_trunc('day', now()) - interval '74 days' + interval '10 hours 0 minutes'));

-- This attachment's file is copied by `scripts/dev-seed-en.sh` from `config/seed/en/screenshot.png`.
INSERT INTO ticket_attachments (ticket_id, uploaded_by_id, filename, stored_name, content_type, size_bytes, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0024'), (SELECT id FROM users WHERE email = 'user4@demo.com'), 'screenshot.png', '2026/CS-2026-0024/04cd1e6b4d81a038f95ec51a6438abba.png', 'image/png', 1024, (date_trunc('day', now()) - interval '74 days' + interval '9 hours 30 minutes'));

-- CS-2026-0025 · Request deactivation of an old account
INSERT INTO tickets (number, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('CS-2026-0025', 2026, 25, 'Request deactivation of an old account', '<p>A person left the organization and their account is still active.</p>', 'escalated',
        (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'support2@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '80 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '79 days' + interval '17 hours 0 minutes'), (SELECT id FROM ticket_categories WHERE normalized = 'licenses'), (SELECT id FROM ticket_subcategories
         WHERE category_id = (SELECT id FROM ticket_categories WHERE normalized = 'licenses')
           AND normalized = 'accounts'));

INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0025'), NULL, 'state', 'escalated', 'in_progress', 'Development returned the ticket to Support.', (date_trunc('day', now()) - interval '76 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0025'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'escalated', 'in_progress', 'escalated', 'Account removal is not implemented; the account must be deactivated manually.', (date_trunc('day', now()) - interval '78 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0025'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'state', 'new', 'in_progress', NULL, (date_trunc('day', now()) - interval '79 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0025'), (SELECT id FROM users WHERE email = 'user5@demo.com'), 'created', NULL, 'new', NULL, (date_trunc('day', now()) - interval '80 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_history (ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0025'), (SELECT id FROM users WHERE email = 'support2@demo.com'), 'assigned', NULL, NULL, 'Support Two', (date_trunc('day', now()) - interval '80 days' + interval '10 hours 0 minutes'));

-- INT-CS-2026-0025: the internal ticket that hangs from CS-2026-0025
INSERT INTO internal_tickets (ticket_id, number, state, escalation_reason, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at)
VALUES ((SELECT id FROM tickets WHERE number = 'CS-2026-0025'), 'INT-CS-2026-0025', 'resolved', 'Account removal is not implemented; the account must be deactivated manually.', (SELECT id FROM users WHERE email = 'support1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
        (date_trunc('day', now()) - interval '76 days' + interval '12 hours 0 minutes'), (date_trunc('day', now()) - interval '75 days' + interval '15 hours 0 minutes'),
        (date_trunc('day', now()) - interval '78 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '77 days' + interval '16 hours 0 minutes'));

INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0025'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'created', NULL, 'new', 'Account removal is not implemented; the account must be deactivated manually.', (date_trunc('day', now()) - interval '78 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0025'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), 'assigned', NULL, NULL, 'Developer One', (date_trunc('day', now()) - interval '78 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0025'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), 'resolved', 'in_progress', 'resolved', NULL, (date_trunc('day', now()) - interval '76 days' + interval '12 hours 0 minutes'));
INSERT INTO ticket_history (internal_ticket_id, actor_id, event, from_state, to_state, detail, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0025'), (SELECT id FROM users WHERE email = 'support1@demo.com'), 'closed', 'resolved', 'closed', NULL, (date_trunc('day', now()) - interval '75 days' + interval '15 hours 0 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0025'), (SELECT id FROM users WHERE email = 'support1@demo.com'), '<p>I am sending it over with everything I have tried so far.</p>', (date_trunc('day', now()) - interval '78 days' + interval '12 hours 20 minutes'));
INSERT INTO ticket_comments (internal_ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM internal_tickets WHERE number = 'INT-CS-2026-0025'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), '<p>I will look at it today and let you know.</p>', (date_trunc('day', now()) - interval '77 days' + interval '10 hours 0 minutes'));

-- ============================================================================
-- 4 bis. Development tickets, without an internal ticket
-- ============================================================================
-- These tickets are main tickets in the Development flow: they have no category or subcategory, but
-- a system and its tags. They do not create `internal_tickets`.

INSERT INTO tickets (number, request_type, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('DEV-2026-0001', 'development', 2026, 1, 'Improve checkout accessibility', '<p>Keyboard users cannot finish the checkout: the payment button loses focus and the order cannot be confirmed.</p>', 'assigned',
        (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'user5@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '2 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '2 days' + interval '9 hours 0 minutes'),
        (SELECT id FROM ticket_categories WHERE normalized = 'customer-portal'), NULL);

INSERT INTO tickets (number, request_type, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('DEV-2026-0002', 'development', 2026, 2, 'Push notifications for status changes', '<p>We would like to receive a push notification when a delivery changes status, without opening the app.</p>', 'in_progress',
        (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'user2@demo.com'), (SELECT id FROM users WHERE email = 'dev2@demo.com'),
        NULL, NULL,
        (date_trunc('day', now()) - interval '6 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '1 days' + interval '16 hours 0 minutes'),
        (SELECT id FROM ticket_categories WHERE normalized = 'mobile-app'), NULL);

INSERT INTO tickets (number, request_type, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('DEV-2026-0003', 'development', 2026, 3, 'New invoice export', '<p>The accounting team needs a monthly invoice export in CSV with the tax breakdown.</p>', 'resolved',
        (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'user4@demo.com'), (SELECT id FROM users WHERE email = 'dev3@demo.com'),
        (date_trunc('day', now()) - interval '4 days' + interval '15 hours 0 minutes'), NULL,
        (date_trunc('day', now()) - interval '12 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '4 days' + interval '15 hours 0 minutes'),
        (SELECT id FROM ticket_categories WHERE normalized = 'billing'), NULL);

INSERT INTO tickets (number, request_type, number_year, number_seq, subject, description, state, requester_id, created_by_id, assignee_id, resolved_at, closed_at, created_at, updated_at, category_id, subcategory_id)
VALUES ('DEV-2026-0004', 'development', 2026, 4, 'Password reset from the portal', '<p>Users cannot reset their password from the customer portal; they have to call Support.</p>', 'closed',
        (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'user1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
        (date_trunc('day', now()) - interval '18 days' + interval '15 hours 0 minutes'), (date_trunc('day', now()) - interval '17 days' + interval '11 hours 0 minutes'),
        (date_trunc('day', now()) - interval '20 days' + interval '9 hours 0 minutes'), (date_trunc('day', now()) - interval '17 days' + interval '11 hours 0 minutes'),
        (SELECT id FROM ticket_categories WHERE normalized = 'customer-portal'), NULL);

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
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0001'), (SELECT id FROM users WHERE email = 'dev1@demo.com'), '<p>I reproduced it with the keyboard. I am reviewing the focus order in checkout.</p>', (date_trunc('day', now()) - interval '1 days' + interval '11 hours 0 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0002'), (SELECT id FROM users WHERE email = 'user2@demo.com'), '<p>It would help us a lot for urgent deliveries.</p>', (date_trunc('day', now()) - interval '4 days' + interval '9 hours 0 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0002'), (SELECT id FROM users WHERE email = 'dev2@demo.com'), '<p>We have prepared the notification payload and are testing it on Android.</p>', (date_trunc('day', now()) - interval '2 days' + interval '15 hours 0 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'), (SELECT id FROM users WHERE email = 'user4@demo.com'), '<p>Could the export include the invoice status as well?</p>', (date_trunc('day', now()) - interval '6 days' + interval '10 hours 0 minutes'));
INSERT INTO ticket_comments (ticket_id, author_id, body, created_at)
VALUES ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'), (SELECT id FROM users WHERE email = 'dev3@demo.com'), '<p>Yes, the export now includes status and taxes. It is ready for review.</p>', (date_trunc('day', now()) - interval '4 days' + interval '14 hours 0 minutes'));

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
     'Go through checkout with the keyboard', 'Customer using the keyboard', 'Move through checkout with Tab without losing focus.', 'I need to complete the purchase without a mouse.', 'Focus follows the visible order, never disappears and reaches the payment button with Tab.', false,
     (SELECT id FROM users WHERE email = 'dev1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
     (date_trunc('day', now()) - interval '2 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '2 days' + interval '11 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0001'),
     2,
     'Announce the focused control', 'Customer using a screen reader', 'Hear which control has focus after each Tab.', 'I need to know where I am before typing or confirming.', 'The accessible label of the focused control is announced once.', false,
     (SELECT id FROM users WHERE email = 'dev1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
     (date_trunc('day', now()) - interval '2 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '2 days' + interval '11 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0001'),
     3,
     'Confirm the order without a mouse', 'Customer using the keyboard', 'Activate the payment button with Enter and Space.', 'I need to finish the purchase like a mouse user.', 'The button responds to Enter and Space and shows the processing state.', true,
     (SELECT id FROM users WHERE email = 'dev1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
     (date_trunc('day', now()) - interval '2 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '2 days' + interval '11 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0002'),
     1,
     'Get a notice when the delivery changes', 'Customer following a delivery', 'Receive a push notification when the delivery status changes.', 'I need to know without opening the app.', 'Each status change sends a notification with the delivery number and the new status.', true,
     (SELECT id FROM users WHERE email = 'dev2@demo.com'), (SELECT id FROM users WHERE email = 'dev2@demo.com'),
     (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0002'),
     2,
     'Open the delivery from the notification', 'Customer following a delivery', 'Tap the notification and open the delivery detail.', 'I want to see the full status without searching for the order.', 'The notification opens the correct delivery.', false,
     (SELECT id FROM users WHERE email = 'dev2@demo.com'), (SELECT id FROM users WHERE email = 'dev2@demo.com'),
     (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0002'),
     3,
     'Mute notices I do not want', 'Customer following several deliveries', 'Mute notifications for a delivery type.', 'I do not want notices that are not relevant to me.', 'If the delivery type is muted, no push notification is sent.', false,
     (SELECT id FROM users WHERE email = 'dev2@demo.com'), (SELECT id FROM users WHERE email = 'dev2@demo.com'),
     (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0002'),
     4,
     'Register this phone for notices', 'Customer signing in to the app', 'Save this device to receive push notifications.', 'I need the notices to reach this phone.', 'The device token is registered once and updated if it changes.', true,
     (SELECT id FROM users WHERE email = 'dev2@demo.com'), (SELECT id FROM users WHERE email = 'dev2@demo.com'),
     (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes'), (date_trunc('day', now()) - interval '5 days' + interval '11 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'),
     1,
     'Export the invoices of the month', 'Accountant', 'Download a CSV with the invoices of the chosen month.', 'I need to reconcile the invoices without checking them one by one.', 'The CSV contains the invoices in the range and their total.', true,
     (SELECT id FROM users WHERE email = 'dev3@demo.com'), (SELECT id FROM users WHERE email = 'dev3@demo.com'),
     (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes'), (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'),
     2,
     'See the tax breakdown', 'Accountant', 'See the base, VAT and total of each invoice.', 'I need to review the taxes before closing the month.', 'Each row includes the base, the tax and the total.', true,
     (SELECT id FROM users WHERE email = 'dev3@demo.com'), (SELECT id FROM users WHERE email = 'dev3@demo.com'),
     (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes'), (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'),
     3,
     'See the status of each invoice', 'Accountant', 'See whether each invoice is paid, pending or cancelled.', 'I need to know which amounts can still be collected.', 'The status column matches the invoice status.', true,
     (SELECT id FROM users WHERE email = 'dev3@demo.com'), (SELECT id FROM users WHERE email = 'dev3@demo.com'),
     (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes'), (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'),
     4,
     'Open the file with accents', 'Data analyst', 'Open the CSV in UTF-8 without losing accents or the letter ñ.', 'I need names and descriptions to be readable.', 'The file declares UTF-8 and keeps accents and ñ.', true,
     (SELECT id FROM users WHERE email = 'dev3@demo.com'), (SELECT id FROM users WHERE email = 'dev3@demo.com'),
     (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes'), (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0003'),
     5,
     'Choose the month for the export', 'Accountant', 'Choose a month and download only that range of invoices.', 'I do not want to process invoices from other months.', 'The file includes only the invoices of the chosen month and shows their total.', true,
     (SELECT id FROM users WHERE email = 'dev3@demo.com'), (SELECT id FROM users WHERE email = 'dev3@demo.com'),
     (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes'), (date_trunc('day', now()) - interval '11 days' + interval '10 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0004'),
     1,
     'Request the recovery link', 'Customer on the portal', 'Request a recovery link with my email address.', 'I need to sign in again without calling Support.', 'The portal confirms the send without revealing whether the email exists.', true,
     (SELECT id FROM users WHERE email = 'dev1@demo.com'), (SELECT id FROM users WHERE email = 'dev1@demo.com'),
     (date_trunc('day', now()) - interval '19 days' + interval '10 hours 0 minutes'), (date_trunc('day', now()) - interval '19 days' + interval '10 hours 0 minutes')),
    ((SELECT id FROM tickets WHERE number = 'DEV-2026-0004'),
     2,
     'Set a new password', 'Customer on the portal', 'Open the link and set a new password.', 'I need to regain access to my account.', 'The link expires in one hour and the new password allows signing in.', true,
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
    ('DEV-2026-0001', 'accessibility'),
    ('DEV-2026-0001', 'checkout'),
    ('DEV-2026-0002', 'push-notifications'),
    ('DEV-2026-0002', 'performance'),
    ('DEV-2026-0003', 'invoices'),
    ('DEV-2026-0003', 'reports'),
    ('DEV-2026-0004', 'accessibility'),
    ('DEV-2026-0001', 'improvement'),
    ('DEV-2026-0002', 'high-priority'),
    ('DEV-2026-0003', 'new-feature'),
    ('DEV-2026-0004', 'improvement')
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
       language = 'en',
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
SELECT numero, tipo, 'ready', texto, 'en', 'demo', 'demo-seed',
       now(), now(), 2, 1, 0, 0
FROM (VALUES
    ('CS-2026-0001', 'summary', 'The user has been unable to sign in since yesterday because the application rejects the password, although it has not changed.'),
    ('CS-2026-0001', 'last_action', 'The ticket has just been created and is waiting for Support to review it.'),
    ('CS-2026-0002', 'summary', 'The August monthly report shows dates in a different format than expected; the user attached a screenshot.'),
    ('CS-2026-0002', 'last_action', 'The ticket has just been created and is waiting for Support to review it.'),
    ('CS-2026-0003', 'summary', 'A new colleague needs access to the application.'),
    ('CS-2026-0003', 'last_action', 'Waiting for Support to process the account creation.'),
    ('CS-2026-0004', 'summary', 'The printer on the second floor receives the job but does not print, even after a restart.'),
    ('CS-2026-0004', 'last_action', 'Support escalated the ticket to Development to check the print queue server.'),
    ('CS-2026-0005', 'summary', 'Attachments larger than 10 MB cannot be uploaded; a 12 MB PDF keeps loading.'),
    ('CS-2026-0005', 'last_action', 'The user confirmed the file is now attached and the ticket remains in progress.'),
    ('CS-2026-0006', 'summary', 'The user changed corporate email and needs to keep signing in with the new address.'),
    ('CS-2026-0006', 'last_action', 'Support is reviewing the email change and the ticket remains in progress.'),
    ('CS-2026-0007', 'summary', 'The application is very slow to open the inbox between 9 and 10 in the morning.'),
    ('CS-2026-0007', 'last_action', 'Escalated to Development because the slowness points to the database.'),
    ('CS-2026-0008', 'summary', 'The user does not receive email notifications when a ticket is assigned.'),
    ('CS-2026-0008', 'last_action', 'Support is checking the notification configuration.'),
    ('CS-2026-0009', 'summary', 'The client card is missing the contact phone number needed to call the requester.'),
    ('CS-2026-0009', 'last_action', 'Escalated to Development to confirm the field will not break the import.'),
    ('CS-2026-0010', 'summary', 'A comment written yesterday on a ticket has disappeared.'),
    ('CS-2026-0010', 'last_action', 'Support asked the user for the ticket number so it can be located.'),
    ('CS-2026-0011', 'summary', 'The user wants to change the installation name shown in the header.'),
    ('CS-2026-0011', 'last_action', 'Waiting for the new name to be confirmed and applied.'),
    ('CS-2026-0012', 'summary', 'The search box does not find tickets when the number is pasted, although text search works.'),
    ('CS-2026-0012', 'last_action', 'Development resolved the internal ticket and returned it to Support.'),
    ('CS-2026-0013', 'summary', 'The user requests write access to the team shared folder.'),
    ('CS-2026-0013', 'last_action', 'Support resolved the request and granted access.'),
    ('CS-2026-0014', 'summary', 'The account creation email arrived in the spam folder; the user reports it in case it affects others.'),
    ('CS-2026-0014', 'last_action', 'Support reviewed the report and resolved the ticket.'),
    ('CS-2026-0015', 'summary', 'Duplicate ticket: another one about the second-floor printer already existed.'),
    ('CS-2026-0015', 'last_action', 'Closed as a duplicate and work continued on the original ticket.'),
    ('CS-2026-0016', 'summary', 'The password expired without prior notice; the user only found out when trying to sign in.'),
    ('CS-2026-0016', 'last_action', 'Development returned the ticket to Support after reviewing the expiry notice.'),
    ('CS-2026-0017', 'summary', 'The user prefers the inbox sorted by newest date instead of oldest.'),
    ('CS-2026-0017', 'last_action', 'Support resolved the sort order change.'),
    ('CS-2026-0018', 'summary', 'The ticket closed automatically due to inactivity while the problem was still unresolved.'),
    ('CS-2026-0018', 'last_action', 'The user confirmed the reopening and Support continued the review.'),
    ('CS-2026-0019', 'summary', 'The user cannot upload a ZIP file with the logs because the system rejects it.'),
    ('CS-2026-0019', 'last_action', 'Support reviewed the file extension and closed the ticket after allowing the upload.'),
    ('CS-2026-0020', 'summary', 'The user wants to receive notification emails in English instead of Spanish.'),
    ('CS-2026-0020', 'last_action', 'Support applied the language change and closed the ticket.'),
    ('CS-2026-0021', 'summary', 'The user needs the August ticket list for a team meeting.'),
    ('CS-2026-0021', 'last_action', 'Support generated the report and closed the request.'),
    ('CS-2026-0022', 'summary', 'The logo on the sign-in screen looks too small on mobile.'),
    ('CS-2026-0022', 'last_action', 'Support adjusted the size and closed the ticket.'),
    ('CS-2026-0023', 'summary', 'Development does not receive any notice when Support escalates a ticket.'),
    ('CS-2026-0023', 'last_action', 'The escalation notice configuration was fixed and the ticket was closed.'),
    ('CS-2026-0024', 'summary', 'The user saw two consecutive tickets with the same number.'),
    ('CS-2026-0024', 'last_action', 'Support reviewed the numbering, confirmed it was a duplicate and closed the ticket.'),
    ('CS-2026-0025', 'summary', 'The user asks to deactivate the account of a person who no longer works at the company.'),
    ('CS-2026-0025', 'last_action', 'Development returned the ticket to Support; the account must be deactivated manually.'),
    ('INT-CS-2026-0004', 'summary', 'Development must check the print queue server for the second-floor printer.'),
    ('INT-CS-2026-0004', 'last_action', 'Support escalated the ticket and is waiting for Development to review it.'),
    ('INT-CS-2026-0007', 'summary', 'The morning slowness points to the database and needs Development review.'),
    ('INT-CS-2026-0007', 'last_action', 'Development is investigating the database performance.'),
    ('INT-CS-2026-0009', 'summary', 'Development must confirm whether the phone field can be added without affecting the import.'),
    ('INT-CS-2026-0009', 'last_action', 'Development is assessing the change; Support is waiting for an answer.'),
    ('INT-CS-2026-0012', 'summary', 'Number search needs a change in the query.'),
    ('INT-CS-2026-0012', 'last_action', 'Development resolved the change and returned the ticket to Support.'),
    ('INT-CS-2026-0016', 'summary', 'The password expiry notice does not exist and must be added to the sign-in module.'),
    ('INT-CS-2026-0016', 'last_action', 'Development closed the ticket after implementing the notice; Support returned it to the user.'),
    ('INT-CS-2026-0023', 'summary', 'The escalation notice was not sent because of a routing configuration error.'),
    ('INT-CS-2026-0023', 'last_action', 'The configuration was fixed and the internal ticket was closed.'),
    ('INT-CS-2026-0025', 'summary', 'Account deactivation is not supported by the application and must be done manually.'),
    ('INT-CS-2026-0025', 'last_action', 'Development closed the internal ticket; Support handled the deactivation manually.'),
    ('DEV-2026-0001', 'summary', 'Keyboard users cannot complete checkout because the payment button loses focus.'),
    ('DEV-2026-0001', 'last_action', 'Development reproduced the issue and is reviewing the focus order.'),
    ('DEV-2026-0002', 'summary', 'The requester wants a push notification when a delivery changes status.'),
    ('DEV-2026-0002', 'last_action', 'Development is testing the notification payload on Android.'),
    ('DEV-2026-0003', 'summary', 'Accounting needs a monthly CSV invoice export with the tax breakdown.'),
    ('DEV-2026-0003', 'last_action', 'Development finished the export with status and taxes; it is ready for review.'),
    ('DEV-2026-0004', 'summary', 'Users cannot reset their password from the customer portal.'),
    ('DEV-2026-0004', 'last_action', 'Development implemented the reset flow and closed the ticket.')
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
