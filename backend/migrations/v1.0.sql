-- Catalina-Support — base schema for version 1.0
--
-- This is the ONLY schema migration. It includes the consolidated state of all previous
-- versions and the factory data the application needs to start. It contains no sample
-- data: that lives in the seeders `v1.0_dev_en.sql` and `v1.0_dev_es.sql`.
--
-- The migration runner owns the transaction that includes this content and its record
-- in `schema_migrations`.


-- ============================================================================
-- Consolidated section
-- ============================================================================

-- Catalina-Support — version 1.0 schema
--
-- This file is the ONLY way to create the schema, **in development and in production**
-- (docs/environments.md, section 27). It is idempotent and the migration runner owns the
-- transaction that includes both this content and its record in `schema_migrations`.
-- It is not applied directly: `cmd/migrate` discovers it, backs up the database and runs it
-- atomically.
--
-- **It also carries the data without which the application does not work** —the two
-- settings rows and the thirty-four mail template rows—, because that is not sample data: in a
-- freshly deployed installation, without the settings row neither the language nor the
-- name can be read, and without a template no mail goes out (docs/modules/settings.md, decision 10).
--
-- **Development sample data does NOT go here**: it goes in `v1.0_dev_en.sql` or
-- `v1.0_dev_es.sql`, which are applied only in development and never in production.
--
-- It is organized in sections, one per module, in the order they are implemented.

-- ============================================================================
-- mail — the mail templates (docs/modules/mail.md)
-- ============================================================================

CREATE TABLE IF NOT EXISTS mail_templates (
    id              bigserial PRIMARY KEY,
    key             text        NOT NULL,
    language        text        NOT NULL,
    subject         text        NOT NULL,
    body            text        NOT NULL,
    -- The factory text, which is never edited: it is what makes «restore» possible.
    default_subject text        NOT NULL,
    default_body    text        NOT NULL,
    updated_at      timestamptz NOT NULL DEFAULT now(),
    -- Null while the text remains the factory text. The reference to `users` will be added when
    -- that table exists (users module); today there cannot be a foreign key to something that does not exist.
    updated_by_id   bigint,
    CONSTRAINT mail_templates_key_language_key UNIQUE (key, language),
    CONSTRAINT mail_templates_language_check CHECK (language IN ('es', 'en'))
);

COMMENT ON TABLE mail_templates IS
    'Los trece correos del sistema, en dos idiomas: veintiséis filas. Los escribe un administrador; el texto de fábrica se conserva para poder restaurarlo.';

-- The thirty-four factory template rows (docs/modules/mail.md, section 5).
-- ON CONFLICT DO NOTHING: applying the migration again does NOT overwrite what an administrator has edited.
INSERT INTO mail_templates (key, language, subject, body, default_subject, default_body) VALUES
-- ---------------------------------------------------------------- ticket notices
('ticket.created', 'es',
 'Ticket nuevo: {{number}}',
 '<p>Se ha creado el ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p>Lo ha pedido {{requester}}.</p><p><a href="{{link}}">Abrir el ticket</a></p>',
 'Ticket nuevo: {{number}}',
 '<p>Se ha creado el ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p>Lo ha pedido {{requester}}.</p><p><a href="{{link}}">Abrir el ticket</a></p>'),

('ticket.created', 'en',
 'New ticket: {{number}}',
 '<p>Ticket <strong>{{number}}</strong> has been created.</p><p>{{subject}}</p><p>Requested by {{requester}}.</p><p><a href="{{link}}">Open the ticket</a></p>',
 'New ticket: {{number}}',
 '<p>Ticket <strong>{{number}}</strong> has been created.</p><p>{{subject}}</p><p>Requested by {{requester}}.</p><p><a href="{{link}}">Open the ticket</a></p>'),

('ticket.escalated', 'es',
 'Escalado: {{number}}',
 '<p>El ticket <strong>{{number}}</strong> se ha escalado a Desarrollo.</p><p>{{subject}}</p><p><strong>Motivo:</strong> {{reason}}</p><p><a href="{{link}}">Abrir el ticket interno</a></p>',
 'Escalado: {{number}}',
 '<p>El ticket <strong>{{number}}</strong> se ha escalado a Desarrollo.</p><p>{{subject}}</p><p><strong>Motivo:</strong> {{reason}}</p><p><a href="{{link}}">Abrir el ticket interno</a></p>'),

('ticket.escalated', 'en',
 'Escalated: {{number}}',
 '<p>Ticket <strong>{{number}}</strong> has been escalated to Development.</p><p>{{subject}}</p><p><strong>Reason:</strong> {{reason}}</p><p><a href="{{link}}">Open the internal ticket</a></p>',
 'Escalated: {{number}}',
 '<p>Ticket <strong>{{number}}</strong> has been escalated to Development.</p><p>{{subject}}</p><p><strong>Reason:</strong> {{reason}}</p><p><a href="{{link}}">Open the internal ticket</a></p>'),

('ticket.waitingUser', 'es',
 'Necesitamos algo de ti: {{number}}',
 '<p>Hola {{name}}:</p><p>Para seguir con tu ticket <strong>{{number}}</strong> ({{subject}}) necesitamos que nos contestes.</p><p><a href="{{link}}">Responder en el ticket</a></p>',
 'Necesitamos algo de ti: {{number}}',
 '<p>Hola {{name}}:</p><p>Para seguir con tu ticket <strong>{{number}}</strong> ({{subject}}) necesitamos que nos contestes.</p><p><a href="{{link}}">Responder en el ticket</a></p>'),

('ticket.waitingUser', 'en',
 'We need something from you: {{number}}',
 '<p>Hi {{name}},</p><p>To continue with ticket <strong>{{number}}</strong> ({{subject}}) we need you to get back to us.</p><p><a href="{{link}}">Reply in the ticket</a></p>',
 'We need something from you: {{number}}',
 '<p>Hi {{name}},</p><p>To continue with ticket <strong>{{number}}</strong> ({{subject}}) we need you to get back to us.</p><p><a href="{{link}}">Reply in the ticket</a></p>'),

('ticket.waitingSupport', 'es',
 'Desarrollo necesita algo: {{number}}',
 '<p>Desarrollo necesita algo de Soporte para seguir con el ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p><a href="{{link}}">Abrir el ticket interno</a></p>',
 'Desarrollo necesita algo: {{number}}',
 '<p>Desarrollo necesita algo de Soporte para seguir con el ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p><a href="{{link}}">Abrir el ticket interno</a></p>'),

('ticket.waitingSupport', 'en',
 'Development needs something: {{number}}',
 '<p>Development needs something from Support to continue with ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p><a href="{{link}}">Open the internal ticket</a></p>',
 'Development needs something: {{number}}',
 '<p>Development needs something from Support to continue with ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p><a href="{{link}}">Open the internal ticket</a></p>'),

('ticket.resolved', 'es',
 'Tu ticket {{number}} está resuelto',
 '<p>Hola {{name}}:</p><p>El ticket <strong>{{number}}</strong> ({{subject}}) está resuelto.</p><p>Si no es así, respóndenos en el ticket o ábrelo de nuevo.</p><p><a href="{{link}}">Ver el ticket</a></p>',
 'Tu ticket {{number}} está resuelto',
 '<p>Hola {{name}}:</p><p>El ticket <strong>{{number}}</strong> ({{subject}}) está resuelto.</p><p>Si no es así, respóndenos en el ticket o ábrelo de nuevo.</p><p><a href="{{link}}">Ver el ticket</a></p>'),

('ticket.resolved', 'en',
 'Your ticket {{number}} is resolved',
 '<p>Hi {{name}},</p><p>Ticket <strong>{{number}}</strong> ({{subject}}) is resolved.</p><p>If that is not the case, reply in the ticket or reopen it.</p><p><a href="{{link}}">View the ticket</a></p>',
 'Your ticket {{number}} is resolved',
 '<p>Hi {{name}},</p><p>Ticket <strong>{{number}}</strong> ({{subject}}) is resolved.</p><p>If that is not the case, reply in the ticket or reopen it.</p><p><a href="{{link}}">View the ticket</a></p>'),

('ticket.closed', 'es',
 'Tu ticket {{number}} se ha cerrado',
 '<p>Hola {{name}}:</p><p>El ticket <strong>{{number}}</strong> está cerrado.</p><p>Si vuelve a pasar, puedes reabrirlo.</p><p><a href="{{link}}">Ver el ticket</a></p>',
 'Tu ticket {{number}} se ha cerrado',
 '<p>Hola {{name}}:</p><p>El ticket <strong>{{number}}</strong> está cerrado.</p><p>Si vuelve a pasar, puedes reabrirlo.</p><p><a href="{{link}}">Ver el ticket</a></p>'),

('ticket.closed', 'en',
 'Your ticket {{number}} has been closed',
 '<p>Hi {{name}},</p><p>Ticket <strong>{{number}}</strong> is closed.</p><p>If it happens again, you can reopen it.</p><p><a href="{{link}}">View the ticket</a></p>',
 'Your ticket {{number}} has been closed',
 '<p>Hi {{name}},</p><p>Ticket <strong>{{number}}</strong> is closed.</p><p>If it happens again, you can reopen it.</p><p><a href="{{link}}">View the ticket</a></p>'),

('ticket.backToSupport', 'es',
 '{{number}} ha vuelto a tu bandeja',
 '<p>El ticket <strong>{{number}}</strong> ha vuelto a Soporte.</p><p>{{subject}}</p><p><a href="{{link}}">Abrir el ticket</a></p>',
 '{{number}} ha vuelto a tu bandeja',
 '<p>El ticket <strong>{{number}}</strong> ha vuelto a Soporte.</p><p>{{subject}}</p><p><a href="{{link}}">Abrir el ticket</a></p>'),

('ticket.backToSupport', 'en',
 '{{number}} is back in your queue',
 '<p>Ticket <strong>{{number}}</strong> is back with Support.</p><p>{{subject}}</p><p><a href="{{link}}">Open the ticket</a></p>',
 '{{number}} is back in your queue',
 '<p>Ticket <strong>{{number}}</strong> is back with Support.</p><p>{{subject}}</p><p><a href="{{link}}">Open the ticket</a></p>'),

-- The eleventh template: **the person who has just been mentioned** in a ticket body
-- (docs/modules/tickets.md, decision 58). It carries the number, the subject and the link, never the text.
('ticket.mentioned', 'es',
 'Te han etiquetado en {{number}}: {{subject}}',
 '<p>Te han etiquetado en el ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p>Lo sigues desde tu bandeja, en «Observo».</p><p><a href="{{link}}">Abrir el ticket</a></p>',
 'Te han etiquetado en {{number}}: {{subject}}',
 '<p>Te han etiquetado en el ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p>Lo sigues desde tu bandeja, en «Observo».</p><p><a href="{{link}}">Abrir el ticket</a></p>'),

('ticket.mentioned', 'en',
 'You were mentioned in {{number}}: {{subject}}',
 '<p>You were mentioned in ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p>You are following it from your inbox, under “Watching”.</p><p><a href="{{link}}">Open the ticket</a></p>',
 'You were mentioned in {{number}}: {{subject}}',
 '<p>You were mentioned in ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p>You are following it from your inbox, under “Watching”.</p><p><a href="{{link}}">Open the ticket</a></p>'),

('ticket.priorityCritical', 'es',
 'Prioridad crítica: {{number}}',
 '<p>El ticket <strong>{{number}}</strong> se ha marcado como crítico.</p><p>{{subject}}</p><p>Lo ha solicitado {{requester}}.</p><p><strong>Prioridad:</strong> {{priority}}</p><p><a href="{{link}}">Abrir el ticket</a></p>',
 'Prioridad crítica: {{number}}',
 '<p>El ticket <strong>{{number}}</strong> se ha marcado como crítico.</p><p>{{subject}}</p><p>Lo ha solicitado {{requester}}.</p><p><strong>Prioridad:</strong> {{priority}}</p><p><a href="{{link}}">Abrir el ticket</a></p>'),

('ticket.priorityCritical', 'en',
 'Critical priority: {{number}}',
 '<p>Ticket <strong>{{number}}</strong> has been marked critical.</p><p>{{subject}}</p><p>Requested by {{requester}}.</p><p><strong>Priority:</strong> {{priority}}</p><p><a href="{{link}}">Open the ticket</a></p>',
 'Critical priority: {{number}}',
 '<p>Ticket <strong>{{number}}</strong> has been marked critical.</p><p>{{subject}}</p><p>Requested by {{requester}}.</p><p><strong>Priority:</strong> {{priority}}</p><p><a href="{{link}}">Open the ticket</a></p>'),

-- ---------------------------------------------------------------- account emails
('auth.invitation', 'es',
 'Establece tu contraseña de Catalina Support',
 '<p>Hola {{name}}:</p><p>Ya tienes cuenta. Establece tu contraseña desde este enlace, que caduca en {{expiry}}.</p><p><a href="{{link}}">Establecer mi contraseña</a></p>',
 'Establece tu contraseña de Catalina Support',
 '<p>Hola {{name}}:</p><p>Ya tienes cuenta. Establece tu contraseña desde este enlace, que caduca en {{expiry}}.</p><p><a href="{{link}}">Establecer mi contraseña</a></p>'),

('auth.invitation', 'en',
 'Set your Catalina Support password',
 '<p>Hi {{name}},</p><p>Your account is ready. Set your password from this link; it expires in {{expiry}}.</p><p><a href="{{link}}">Set my password</a></p>',
 'Set your Catalina Support password',
 '<p>Hi {{name}},</p><p>Your account is ready. Set your password from this link; it expires in {{expiry}}.</p><p><a href="{{link}}">Set my password</a></p>'),

('auth.recovery', 'es',
 'Restablecer tu contraseña',
 '<p>Hola {{name}}:</p><p>Alguien ha pedido restablecer tu contraseña. Si has sido tú, hazlo desde este enlace; caduca en {{expiry}}.</p><p>Si no has sido tú, no hagas nada: sin abrir el enlace, tu contraseña no cambia.</p><p><a href="{{link}}">Restablecer mi contraseña</a></p>',
 'Restablecer tu contraseña',
 '<p>Hola {{name}}:</p><p>Alguien ha pedido restablecer tu contraseña. Si has sido tú, hazlo desde este enlace; caduca en {{expiry}}.</p><p>Si no has sido tú, no hagas nada: sin abrir el enlace, tu contraseña no cambia.</p><p><a href="{{link}}">Restablecer mi contraseña</a></p>'),

('auth.recovery', 'en',
 'Reset your password',
 '<p>Hi {{name}},</p><p>Someone asked to reset your password. If it was you, use this link; it expires in {{expiry}}.</p><p>If it was not you, do nothing: your password does not change unless the link is opened.</p><p><a href="{{link}}">Reset my password</a></p>',
 'Reset your password',
 '<p>Hi {{name}},</p><p>Someone asked to reset your password. If it was you, use this link; it expires in {{expiry}}.</p><p>If it was not you, do nothing: your password does not change unless the link is opened.</p><p><a href="{{link}}">Reset my password</a></p>'),

('auth.passwordChanged', 'es',
 'Tu contraseña ha cambiado',
 '<p>Hola {{name}}:</p><p>Tu contraseña ha cambiado el {{when}}, desde la dirección {{ip}}.</p><p>Si no has sido tú, avisa a Soporte cuanto antes.</p>',
 'Tu contraseña ha cambiado',
 '<p>Hola {{name}}:</p><p>Tu contraseña ha cambiado el {{when}}, desde la dirección {{ip}}.</p><p>Si no has sido tú, avisa a Soporte cuanto antes.</p>'),

('auth.passwordChanged', 'en',
 'Your password has changed',
 '<p>Hi {{name}},</p><p>Your password changed on {{when}}, from the address {{ip}}.</p><p>If it was not you, tell Support as soon as you can.</p>',
 'Your password has changed',
 '<p>Hi {{name}},</p><p>Your password changed on {{when}}, from the address {{ip}}.</p><p>If it was not you, tell Support as soon as you can.</p>')

ON CONFLICT (key, language) DO NOTHING;

-- Internal notice for a private note. It deliberately includes neither body nor attachments.
INSERT INTO mail_templates (key, language, subject, body, default_subject, default_body) VALUES
('ticket.privateComment', 'es',
 'Nuevo comentario privado en {{number}}',
 '<p>{{author}} añadió un comentario privado en el ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p><a href="{{link}}">Abrir el ticket</a></p>',
 'Nuevo comentario privado en {{number}}',
 '<p>{{author}} añadió un comentario privado en el ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p><a href="{{link}}">Abrir el ticket</a></p>'),
('ticket.privateComment', 'en',
 'New private comment on {{number}}',
 '<p>{{author}} added a private comment to ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p><a href="{{link}}">Open the ticket</a></p>',
 'New private comment on {{number}}',
 '<p>{{author}} added a private comment to ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p><a href="{{link}}">Open the ticket</a></p>')
ON CONFLICT (key, language) DO NOTHING;

-- The **eleventh template** (`ticket.mentioned`), separately in addition to the block above:
-- the large block already includes it, so on a new database this is a no-op; on one that already had the earlier
-- rows, the large block also inserts it, and this statement records, in its place and without depending
-- on reading a two-hundred-line `INSERT`, that this email is an addition from 1.0 and cannot be
-- overwritten (docs/modules/tickets.md, section 5, and docs/modules/mail.md, section 5.1).
INSERT INTO mail_templates (key, language, subject, body, default_subject, default_body) VALUES
('ticket.mentioned', 'es',
 'Te han etiquetado en {{number}}: {{subject}}',
 '<p>Te han etiquetado en el ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p>Lo sigues desde tu bandeja, en «Observo».</p><p><a href="{{link}}">Abrir el ticket</a></p>',
 'Te han etiquetado en {{number}}: {{subject}}',
 '<p>Te han etiquetado en el ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p>Lo sigues desde tu bandeja, en «Observo».</p><p><a href="{{link}}">Abrir el ticket</a></p>'),

('ticket.mentioned', 'en',
 'You were mentioned in {{number}}: {{subject}}',
 '<p>You were mentioned in ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p>You are following it from your inbox, under “Watching”.</p><p><a href="{{link}}">Open the ticket</a></p>',
 'You were mentioned in {{number}}: {{subject}}',
 '<p>You were mentioned in ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p>You are following it from your inbox, under “Watching”.</p><p><a href="{{link}}">Open the ticket</a></p>')
ON CONFLICT (key, language) DO NOTHING;

-- ============================================================================
-- users — accounts (docs/modules/users.md)
-- ============================================================================

CREATE TABLE IF NOT EXISTS users (
    id            bigserial PRIMARY KEY,
    name          text        NOT NULL,
    last_name     text        NOT NULL,
    email         text        NOT NULL,
    -- Null while the account has no password: directory accounts have none, and local
    -- accounts stay this way until the person sets one from the link in the welcome email.
    password_hash text,
    role          text        NOT NULL,
    is_admin      boolean     NOT NULL DEFAULT false,
    origin        text        NOT NULL,
    -- The directory identifier (Keycloak's `sub` or the AD GUID). Null for local accounts.
    external_id   text,
    is_active     boolean     NOT NULL DEFAULT true,
    last_login_at timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_role_check CHECK (role IN ('user', 'support', 'development')),
    CONSTRAINT users_admin_operational_role_check CHECK (NOT is_admin OR role IN ('support', 'development')),
    CONSTRAINT users_origin_check CHECK (origin IN ('local', 'ad', 'keycloak')),
    -- If the origin is a directory, there is no local password: the rule lives in the database, not just in
    -- the code (docs/users-and-permissions.md, section 5).
    CONSTRAINT users_directory_has_no_password CHECK (origin = 'local' OR password_hash IS NULL)
);

COMMENT ON TABLE users IS
    'Las cuentas reales. La de fábrica (`admin`) NO está aquí: vive en la configuración.';

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_language_check;
ALTER TABLE users DROP COLUMN IF EXISTS language;

ALTER TABLE users ADD COLUMN IF NOT EXISTS is_admin boolean NOT NULL DEFAULT false;
UPDATE users SET role = 'support', is_admin = true WHERE role = 'administrator';
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('user', 'support', 'development'));
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_admin_operational_role_check;
ALTER TABLE users ADD CONSTRAINT users_admin_operational_role_check
    CHECK (NOT is_admin OR role IN ('support', 'development'));

-- One email, one account, case-insensitive: Ana@… and ana@… are the same person.
CREATE UNIQUE INDEX IF NOT EXISTS users_email_unique ON users (lower(email));

-- Two accounts cannot point to the same directory user.
CREATE UNIQUE INDEX IF NOT EXISTS users_origin_external_id_unique
    ON users (origin, external_id) WHERE external_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS user_admin_events (
    id              bigserial PRIMARY KEY,
    user_id         bigint      NOT NULL REFERENCES users(id),
    actor_user_id   bigint      REFERENCES users(id),
    actor_label     text        NOT NULL,
    action          text        NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    acknowledged_at timestamptz,
    CONSTRAINT user_admin_events_action_check CHECK (action IN ('granted', 'revoked'))
);
CREATE INDEX IF NOT EXISTS user_admin_events_user_created_idx
    ON user_admin_events (user_id, created_at DESC);

-- Records the sign-ups prepared from /users and, above all, the explicit decision to
-- link an existing local account to the identity returned by Active Directory.
CREATE TABLE IF NOT EXISTS user_directory_events (
    id            bigserial PRIMARY KEY,
    user_id       bigint      NOT NULL REFERENCES users(id),
    actor_user_id bigint      REFERENCES users(id),
    actor_label   text        NOT NULL,
    action        text        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT user_directory_events_action_check CHECK (action IN ('created', 'linked'))
);
CREATE INDEX IF NOT EXISTS user_directory_events_user_created_idx
    ON user_directory_events (user_id, created_at DESC);

-- The foreign key that was missing in mail_templates, now that the accounts table exists.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'mail_templates_updated_by_id_fkey') THEN
        ALTER TABLE mail_templates
            ADD CONSTRAINT mail_templates_updated_by_id_fkey
            FOREIGN KEY (updated_by_id) REFERENCES users (id) ON DELETE SET NULL;
    END IF;
END $$;

-- ============================================================================
-- auth — password link tokens (docs/modules/auth.md, section 2)
-- ============================================================================

CREATE TABLE IF NOT EXISTS password_tokens (
    id            bigserial PRIMARY KEY,
    user_id       bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose       text        NOT NULL,
    -- The token fingerprint, never the token: anyone reading the database cannot reconstruct any link.
    token_hash    text        NOT NULL,
    expires_at    timestamptz NOT NULL,
    used_at       timestamptz,
    -- Null if the person requested it from «forgot my password»; non-null if Support or
    -- an administrator triggered it.
    created_by_id bigint      REFERENCES users (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT password_tokens_purpose_check CHECK (purpose IN ('invitation', 'recovery'))
);

COMMENT ON TABLE password_tokens IS
    'Los enlaces de alta y de recuperación: un uso cada uno, y pedir uno nuevo borra los anteriores.';

CREATE UNIQUE INDEX IF NOT EXISTS password_tokens_hash_unique ON password_tokens (token_hash);
CREATE INDEX IF NOT EXISTS password_tokens_user_idx ON password_tokens (user_id);

-- ============================================================================
-- settings — installation settings (docs/modules/settings.md)
--
-- Two single-row tables, not one «settings» table with key and value: this way it is obvious at a glance what
-- is configurable, and adding a setting forces a schema change, which is the conversation worth
-- having (docs/modules/tickets.md, section 2.2).
-- ============================================================================

CREATE TABLE IF NOT EXISTS installation_settings (
    -- A single row: the constraint enforces it, not anyone's good will.
    id            integer     PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    -- The name of the institution, company or team: **what replaces «Catalina Support»**
    -- on the sign-in screen, in the side menu and in the browser tab
    -- (docs/modules/settings.md, section 5.7).
    installation_name text    NOT NULL DEFAULT 'Catalina Support',
    -- **The installation's sign-in method: one at a time.** `local` is the factory method, and with it
    -- the accounts that live here sign in; `ad` and `keycloak` delegate to the company directory.
    -- It can be changed at any time, and the factory account always remains as a door
    -- (docs/modules/settings.md, section 5.8).
    entry_method  text        NOT NULL DEFAULT 'local',
    -- **The installation time zone** (IANA name, `America/Guayaquil`): it decides how
    -- dates are read, in the interface and in emails. Stored dates remain in UTC, so changing it does not
    -- move any ticket (docs/modules/settings.md, decision 15).
    time_zone     text        NOT NULL DEFAULT 'UTC',
    -- **The public address**: scheme, host and port. It is the basis for the links that go out in
    -- emails and for the Keycloak callback. Empty means «not configured», and then the environment variable is used
    -- (docs/modules/settings.md, decision 14).
    public_app_url text       NOT NULL DEFAULT '',
    -- **The AI engine** (docs/modules/ai.md): its address and its model. They lived in the environment and move
    -- here, like the directory, Keycloak and mail, so it can later be integrated from Settings.
    ai_url        text        NOT NULL DEFAULT '',
    ai_model      text        NOT NULL DEFAULT '',
    -- **The installation seal**: null until someone has completed the first-run wizard.
    -- It is what makes the setup view appear **only** on an unconfigured installation and
    -- makes its API refuse to configure it twice (docs/first-start.md, section 2).
    installed_at  timestamptz,
    -- **Outgoing mail** (docs/first-start.md, section 5): it lives here, like the directory and
    -- Keycloak. The wizard's suggestions do not configure sending. The password **never leaves
    -- through the API**.
    smtp_host      text NOT NULL DEFAULT '',
    smtp_port      text NOT NULL DEFAULT '',
    smtp_security_mode text NOT NULL DEFAULT 'starttls',
    smtp_insecure_ack boolean NOT NULL DEFAULT false,
    smtp_user      text NOT NULL DEFAULT '',
    smtp_password  text NOT NULL DEFAULT '',
    smtp_from_name  text NOT NULL DEFAULT '',
    smtp_from_email text NOT NULL DEFAULT '',
    language      text        NOT NULL DEFAULT 'en',
    -- Grows when a global change is applied so that open sessions adopt the language on their
    -- next authenticated response.
    settings_version bigint   NOT NULL DEFAULT 1,
    -- The NAME of the logo file, not the file: it lives on disk, in _files/brand.
    -- Null means «no custom logo» and the factory logo shipped with the application is used.
    logo_light    text,
    logo_dark     text,
    -- Custom tab icon. Null falls back to the effective light logo.
    site_icon     text,
    updated_at    timestamptz NOT NULL DEFAULT now(),
    updated_by_id bigint      REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT installation_settings_language_check CHECK (language IN ('es', 'en')),
    -- The name cannot be left blank —an installation without a name cannot even be named— and
    -- it has a cap, because it is shown in a narrow menu and on the sign-in card.
    CONSTRAINT installation_settings_name_check CHECK (
        btrim(installation_name) <> '' AND char_length(installation_name) <= 60
    ),
    CONSTRAINT installation_settings_method_check CHECK (entry_method IN ('local', 'ad', 'keycloak')),
    -- The address, if written, must be http or https with its host: anything else would be a broken
    -- link inside an email.
    CONSTRAINT installation_public_url_is_http CHECK (public_app_url = '' OR public_app_url ~ '^https?://[^[:space:]]+$')
);

COMMENT ON TABLE installation_settings IS
    'La configuración de la instalación: el nombre, el idioma y la marca (los dos huecos del logo).';

-- A new installation starts in English. Changing the default does not touch the row of an
-- existing installation, so its language is preserved when the migration is applied again.
ALTER TABLE installation_settings ALTER COLUMN language SET DEFAULT 'en';
ALTER TABLE installation_settings ADD COLUMN IF NOT EXISTS settings_version bigint NOT NULL DEFAULT 1;
ALTER TABLE installation_settings ADD COLUMN IF NOT EXISTS site_icon text;

-- The AI integration has its own shape: mode, provider, authentication and encrypted
-- credential. credential_ciphertext is never returned by the API.
CREATE TABLE IF NOT EXISTS ai_settings (
    id                    integer PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    mode                  text NOT NULL DEFAULT '',
    provider              text NOT NULL DEFAULT '',
    base_url              text NOT NULL DEFAULT '',
    model                 text NOT NULL DEFAULT '',
    auth_type             text NOT NULL DEFAULT 'none',
    auth_header           text NOT NULL DEFAULT '',
    credential_version    smallint,
    credential_nonce      bytea,
    credential_ciphertext bytea,
    privacy_confirmed_at  timestamptz,
    privacy_confirmed_by_id bigint REFERENCES users (id) ON DELETE SET NULL,
    privacy_confirmed_in_setup boolean NOT NULL DEFAULT false,
    tested_at             timestamptz,
    updated_at            timestamptz NOT NULL DEFAULT now(),
    updated_by_id         bigint REFERENCES users (id) ON DELETE SET NULL,
    acceleration_mode      text NOT NULL DEFAULT 'auto',
    CONSTRAINT ai_settings_mode_check CHECK (mode IN ('', 'local', 'remote', 'provider')),
    CONSTRAINT ai_settings_auth_check CHECK (auth_type IN ('none', 'bearer', 'header', 'basic'))
);
ALTER TABLE ai_settings ADD COLUMN IF NOT EXISTS acceleration_mode text NOT NULL DEFAULT 'auto';
ALTER TABLE ai_settings DROP CONSTRAINT IF EXISTS ai_settings_acceleration_mode_check;
ALTER TABLE ai_settings ADD CONSTRAINT ai_settings_acceleration_mode_check CHECK (acceleration_mode IN ('auto', 'cpu', 'nvidia'));
INSERT INTO ai_settings (id) VALUES (1) ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS ai_model_acceptances (
    id             bigserial PRIMARY KEY,
    model_id       text NOT NULL,
    model_version  text NOT NULL,
    checksum       text NOT NULL,
    accepted_at    timestamptz NOT NULL DEFAULT now(),
    accepted_by_id bigint REFERENCES users (id) ON DELETE SET NULL,
    accepted_in_setup boolean NOT NULL DEFAULT false,
    CONSTRAINT ai_model_acceptances_unique UNIQUE (model_id, model_version, checksum)
);

CREATE TABLE IF NOT EXISTS ai_recovery_batches (
    id                  bigserial PRIMARY KEY,
    reason              text NOT NULL,
    state               text NOT NULL DEFAULT 'waiting_confirmation',
    pending_items       integer NOT NULL DEFAULT 0,
    estimated_requests  integer NOT NULL DEFAULT 0,
    estimated_tokens    bigint NOT NULL DEFAULT 0,
    confirmed_at        timestamptz,
    confirmed_by_id     bigint REFERENCES users (id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ai_recovery_batches_state_check CHECK (
        state IN ('waiting_confirmation', 'running', 'paused', 'completed', 'cancelled')
    )
);

-- The organization directory (AD over LDAP). **An Administrator configures it from the
-- screen**, not from the environment (decision by the person in charge, 2026-09-25): with an empty server, that path
-- does not exist. The service account password is stored here and **is never returned** through the
-- API.
CREATE TABLE IF NOT EXISTS directory_settings (
    id             integer     PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    -- Empty means «this installation has no directory».
    host           text        NOT NULL DEFAULT '',
    port           text        NOT NULL DEFAULT '389',
    -- Credentials travel through it: in production, yes.
    use_tls        boolean     NOT NULL DEFAULT false,
    bind_dn        text        NOT NULL DEFAULT '',
    bind_password  text        NOT NULL DEFAULT '',
    search_base    text        NOT NULL DEFAULT '',
    -- Base security condition; the application adds username/email with LDAP escaping.
    user_filter    text        NOT NULL DEFAULT '(objectClass=person)',
    attr_username  text        NOT NULL DEFAULT 'sAMAccountName',
    attr_email     text        NOT NULL DEFAULT 'mail',
    attr_name      text        NOT NULL DEFAULT 'givenName',
    attr_last_name text        NOT NULL DEFAULT 'sn',
    attr_id        text        NOT NULL DEFAULT 'objectGUID',
    updated_at     timestamptz NOT NULL DEFAULT now(),
    updated_by_id  bigint      REFERENCES users (id) ON DELETE SET NULL
);

COMMENT ON TABLE directory_settings IS
    'La configuración del directorio de la organización (AD por LDAP): una sola fila, editable desde la pantalla.';

ALTER TABLE directory_settings ADD COLUMN IF NOT EXISTS attr_username text NOT NULL DEFAULT 'sAMAccountName';

-- Transition from the old templates to the base filter. The two known values are converted without
-- losing the condition that excludes disabled accounts; a custom template remains
-- visible so that Settings rejects it and the administrator corrects it explicitly.
UPDATE directory_settings
SET user_filter = CASE
    WHEN user_filter = '(mail=%s)' THEN '(objectClass=person)'
    WHEN user_filter LIKE '%(sAMAccountName=%s)%' THEN replace(user_filter, '(sAMAccountName=%s)', '')
    ELSE user_filter
END,
attr_username = CASE WHEN attr_username = '' THEN 'sAMAccountName' ELSE attr_username END
WHERE user_filter IN ('(mail=%s)') OR user_filter LIKE '%(sAMAccountName=%s)%' OR attr_username = '';

-- Keycloak (OIDC). Same: an empty issuer means «this path does not exist», and the client secret never leaves
-- through the API.
CREATE TABLE IF NOT EXISTS keycloak_settings (
    id            integer     PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    issuer        text        NOT NULL DEFAULT '',
    internal_issuer text NOT NULL DEFAULT '',
    client_id     text        NOT NULL DEFAULT '',
    client_secret text        NOT NULL DEFAULT '',
    redirect_uri  text        NOT NULL DEFAULT '',
    updated_at    timestamptz NOT NULL DEFAULT now(),
    updated_by_id bigint      REFERENCES users (id) ON DELETE SET NULL
);

COMMENT ON TABLE keycloak_settings IS
    'La configuración del camino de Keycloak: una sola fila, editable desde la pantalla.';

CREATE TABLE IF NOT EXISTS ticket_settings (
    id                    integer     PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    number_prefix         text        NOT NULL DEFAULT 'CS',
    main_assignment       text        NOT NULL DEFAULT 'round_robin',
    main_notification     text        NOT NULL DEFAULT 'assignee',
    internal_assignment   text        NOT NULL DEFAULT 'none',
    internal_notification text        NOT NULL DEFAULT 'nobody',
    report_overdue_critical_hours integer NOT NULL DEFAULT 4 CHECK (report_overdue_critical_hours > 0),
    report_overdue_high_hours     integer NOT NULL DEFAULT 24 CHECK (report_overdue_high_hours > 0),
    report_overdue_medium_hours   integer NOT NULL DEFAULT 72 CHECK (report_overdue_medium_hours > 0),
    report_overdue_low_hours      integer NOT NULL DEFAULT 120 CHECK (report_overdue_low_hours > 0),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    updated_by_id         bigint      REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT ticket_settings_prefix_check CHECK (number_prefix ~ '^[A-Z0-9]{2,8}$'),
    CONSTRAINT ticket_settings_assignment_check CHECK (
        main_assignment IN ('none', 'round_robin') AND internal_assignment IN ('none', 'round_robin')
    ),
    CONSTRAINT ticket_settings_notification_check CHECK (
        main_notification IN ('nobody', 'whole_team', 'assignee')
        AND internal_notification IN ('nobody', 'whole_team', 'assignee')
    ),
    -- Notifying «the assignee» without assigning makes no sense: there is no one to notify. The screen does not
    -- offer that combination and the database does not accept it either.
    CONSTRAINT ticket_settings_notification_needs_assignment CHECK (
        (main_assignment = 'round_robin' OR main_notification <> 'assignee')
        AND (internal_assignment = 'round_robin' OR internal_notification <> 'assignee')
    )
);

COMMENT ON TABLE ticket_settings IS
    'El prefijo de la numeración y el reparto y el aviso de cada tipo de ticket.';

-- ============================================================================
-- settings — catching up a database that already existed
-- ============================================================================
--
-- **An idempotent file must serve both purposes**: creating the database from scratch and bringing
-- an existing one up to date. `CREATE TABLE IF NOT EXISTS` does not touch a table that exists, so the
-- columns and constraints added **after** the table was created must be declared
-- separately, with `IF NOT EXISTS`. On a new database they are a no-op; on one that already existed, they are the change.

ALTER TABLE keycloak_settings ADD COLUMN IF NOT EXISTS internal_issuer text NOT NULL DEFAULT '';

ALTER TABLE ticket_settings ADD COLUMN IF NOT EXISTS report_overdue_critical_hours integer NOT NULL DEFAULT 4;
ALTER TABLE ticket_settings ADD COLUMN IF NOT EXISTS report_overdue_high_hours integer NOT NULL DEFAULT 24;
ALTER TABLE ticket_settings ADD COLUMN IF NOT EXISTS report_overdue_medium_hours integer NOT NULL DEFAULT 72;
ALTER TABLE ticket_settings ADD COLUMN IF NOT EXISTS report_overdue_low_hours integer NOT NULL DEFAULT 120;

ALTER TABLE installation_settings
    ADD COLUMN IF NOT EXISTS installation_name text NOT NULL DEFAULT 'Catalina Support';

ALTER TABLE installation_settings
    ADD COLUMN IF NOT EXISTS entry_method text NOT NULL DEFAULT 'local';

-- **The time zone and the public address** (docs/modules/settings.md, decisions 14 and 15). They appear here
-- in addition to the table definition for the same reason as the ones above: a database that already existed
-- is not touched by `CREATE TABLE IF NOT EXISTS`, and this is what brings it up to date.
ALTER TABLE installation_settings
    ADD COLUMN IF NOT EXISTS time_zone text NOT NULL DEFAULT 'UTC';

ALTER TABLE installation_settings
    ADD COLUMN IF NOT EXISTS public_app_url text NOT NULL DEFAULT '';

-- **The installation seal, with its backfill, in a single block**: we must know whether the column
-- **has just been created**, because only then were the rows that already existed configured and get sealed.
-- This works in all three cases (docs/first-start.md, section 2):
--   · **newly created** database: the column is created and **the row does not exist yet** —it is inserted at the end of the
--     file—, so nothing is sealed and the installation remains **uninstalled**;
--   · **already existing** database (production): the column is created and **its row is sealed**, so the wizard
--     does not appear after upgrading;
--   · file applied **again**: the column already exists and **no seal is touched**.
DO $$
DECLARE
    columna_nueva boolean := NOT EXISTS (
        SELECT 1 FROM information_schema.columns
         WHERE table_name = 'installation_settings' AND column_name = 'installed_at');
BEGIN
    IF columna_nueva THEN
        ALTER TABLE installation_settings ADD COLUMN installed_at timestamptz;
        UPDATE installation_settings SET installed_at = COALESCE(updated_at, now()) WHERE id = 1;
    END IF;
END
$$;

ALTER TABLE installation_settings
    ADD COLUMN IF NOT EXISTS ai_url text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS ai_model text NOT NULL DEFAULT '';

ALTER TABLE installation_settings
    ADD COLUMN IF NOT EXISTS smtp_host text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS smtp_port text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS smtp_security_mode text NOT NULL DEFAULT 'starttls',
    ADD COLUMN IF NOT EXISTS smtp_insecure_ack boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS smtp_user text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS smtp_password text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS smtp_from_name text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS smtp_from_email text NOT NULL DEFAULT '';

-- The migration does not downgrade existing connections: the previous boolean can only become
-- STARTTLS or direct TLS. Unencrypted mode is chosen later explicitly.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
         WHERE table_schema = current_schema()
           AND table_name = 'installation_settings'
           AND column_name = 'smtp_secure'
    ) THEN
        UPDATE installation_settings
           SET smtp_security_mode = CASE WHEN smtp_secure THEN 'tls_direct' ELSE 'starttls' END,
               smtp_insecure_ack = false;
        ALTER TABLE installation_settings DROP COLUMN smtp_secure;
    END IF;
END
$$;
ALTER TABLE installation_settings DROP CONSTRAINT IF EXISTS installation_settings_smtp_security_mode_check;
ALTER TABLE installation_settings
    ADD CONSTRAINT installation_settings_smtp_security_mode_check
    CHECK (smtp_security_mode IN ('starttls', 'tls_direct', 'plain'));

-- Constraints are dropped and recreated: there is no `ADD CONSTRAINT IF NOT EXISTS`, and dropping it
-- first is what makes the file safe to apply twice.
ALTER TABLE installation_settings DROP CONSTRAINT IF EXISTS installation_settings_name_check;
ALTER TABLE installation_settings
    ADD CONSTRAINT installation_settings_name_check CHECK (
        btrim(installation_name) <> '' AND char_length(installation_name) <= 60
    );

ALTER TABLE installation_settings DROP CONSTRAINT IF EXISTS installation_public_url_is_http;
ALTER TABLE installation_settings
    ADD CONSTRAINT installation_public_url_is_http
    CHECK (public_app_url = '' OR public_app_url ~ '^https?://[^[:space:]]+$');

ALTER TABLE installation_settings DROP CONSTRAINT IF EXISTS installation_settings_method_check;
ALTER TABLE installation_settings
    ADD CONSTRAINT installation_settings_method_check CHECK (entry_method IN ('local', 'ad', 'keycloak'));

COMMENT ON COLUMN installation_settings.installation_name IS
    'El nombre de la institución, la empresa o el equipo. Es lo que se enseña donde antes decía «Catalina Support».';

COMMENT ON COLUMN installation_settings.entry_method IS
    'El método de entrada de la instalación: local, ad o keycloak. Uno a la vez, y se puede cambiar.';

COMMENT ON COLUMN installation_settings.time_zone IS
    'La zona horaria de la instalación (nombre IANA). Decide cómo se leen las fechas; las guardadas siguen en UTC.';

COMMENT ON COLUMN installation_settings.ai_url IS
    'La dirección del motor de IA (http://ai:8080). Vacío es «no integrado»: la mesa de ayuda funciona sin él.';

COMMENT ON COLUMN installation_settings.ai_model IS
    'El modelo que sirve el motor, para poder decirlo en la pantalla.';

COMMENT ON COLUMN installation_settings.installed_at IS
    'Cuándo se terminó el asistente de primer arranque. Nulo es «sin instalar»: sólo entonces se enseña la vista de instalación.';

COMMENT ON COLUMN installation_settings.smtp_host IS
    'El servidor de correo saliente. Vacío usa SMTP_HOST del entorno.';

COMMENT ON COLUMN installation_settings.public_app_url IS
    'La dirección pública: base de los enlaces de los correos y de la vuelta de Keycloak. Vacío usa PUBLIC_APP_URL.';

-- The row for each table, with factory values: the application must be able to start and create
-- the first ticket without going through the settings screen. The two directory path rows
-- are born **empty**, which means «this installation does not have them».
INSERT INTO installation_settings (id) VALUES (1) ON CONFLICT (id) DO NOTHING;
INSERT INTO ticket_settings (id) VALUES (1) ON CONFLICT (id) DO NOTHING;
INSERT INTO directory_settings (id) VALUES (1) ON CONFLICT (id) DO NOTHING;
INSERT INTO keycloak_settings (id) VALUES (1) ON CONFLICT (id) DO NOTHING;

-- ============================================================================
-- tickets — main tickets, internal tickets and what hangs from them
-- (docs/modules/tickets.md, sections 2 and 6)
--
-- Two ticket tables instead of one, and in exchange the three dependent tables carry TWO destination
-- columns —one per type— with the constraint that exactly one is filled. The price is paid
-- here and only here; in exchange, each table has only its own columns.
-- ============================================================================

CREATE TABLE IF NOT EXISTS tickets (
    id                    bigserial   PRIMARY KEY,
    -- The number is stored whole and is NOT recomposed from the current prefix: if the prefix changes tomorrow,
    -- old tickets keep theirs.
    number                text        NOT NULL UNIQUE,
    number_year           integer     NOT NULL,
    number_seq            integer     NOT NULL,
    subject               text        NOT NULL,
    description           text        NOT NULL,
    state                 text        NOT NULL DEFAULT 'new',
    priority              text        NOT NULL DEFAULT 'medium',
    critical_notified_at  timestamptz,
    requester_id          bigint      NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_by_id         bigint      NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    -- Null only if there was no active technician at assignment time.
    assignee_id           bigint      REFERENCES users (id) ON DELETE SET NULL,
    -- Null until someone edits that field: one marker per field, to know what changed.
    subject_edited_at     timestamptz,
    description_edited_at timestamptz,
    resolved_at           timestamptz,
    closed_at             timestamptz,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT tickets_state_check CHECK (
        state IN ('new', 'in_progress', 'waiting', 'escalated', 'resolved', 'closed')
    ),
    CONSTRAINT tickets_priority_check CHECK (priority IN ('low', 'medium', 'high', 'critical')),
    CONSTRAINT tickets_subject_check CHECK (btrim(subject) <> ''),
    CONSTRAINT tickets_description_check CHECK (btrim(description) <> ''),
    CONSTRAINT tickets_number_seq_check CHECK (number_seq > 0),
    UNIQUE (number_year, number_seq)
);

COMMENT ON TABLE tickets IS
    'Los tickets principales. La API se dirige por `number`, nunca por `id`.';

ALTER TABLE tickets ADD COLUMN IF NOT EXISTS priority text NOT NULL DEFAULT 'medium';
ALTER TABLE tickets ADD COLUMN IF NOT EXISTS critical_notified_at timestamptz;
UPDATE tickets SET priority = 'medium' WHERE priority IS NULL;
ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_priority_check;
ALTER TABLE tickets ADD CONSTRAINT tickets_priority_check
    CHECK (priority IN ('low', 'medium', 'high', 'critical'));

CREATE TABLE IF NOT EXISTS internal_tickets (
    id                bigserial   PRIMARY KEY,
    -- Unique: it is what guarantees a single internal ticket per main ticket, and the database guarantees it.
    ticket_id         bigint      NOT NULL UNIQUE REFERENCES tickets (id) ON DELETE CASCADE,
    number            text        NOT NULL UNIQUE,
    state             text        NOT NULL DEFAULT 'new',
    -- The reason is required and is not edited: rewriting it is rewriting history.
    escalation_reason text        NOT NULL,
    created_by_id     bigint      NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    assignee_id       bigint      REFERENCES users (id) ON DELETE SET NULL,
    resolved_at       timestamptz,
    closed_at         timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    -- The internal ticket cannot be `escalated`: the internal ticket IS the escalation.
    CONSTRAINT internal_tickets_state_check CHECK (
        state IN ('new', 'in_progress', 'waiting', 'resolved', 'closed')
    ),
    CONSTRAINT internal_tickets_reason_check CHECK (btrim(escalation_reason) <> '')
);

COMMENT ON TABLE internal_tickets IS
    'Los tickets internos, uno por principal. Su contenido es el motivo del escalado: lo demás se lee del principal.';

-- The sequence for each year, incremented in the same transaction that creates the ticket: with
-- `MAX(number) + 1`, two tickets at once would get the same number (docs/modules/tickets.md, 2.2).
CREATE TABLE IF NOT EXISTS ticket_number_counters (
    year        integer PRIMARY KEY,
    last_number integer NOT NULL DEFAULT 0,
    CONSTRAINT ticket_number_counters_last_check CHECK (last_number >= 0)
);

COMMENT ON TABLE ticket_number_counters IS
    'El último número emitido en cada año. Sólo los tickets principales consumen secuencial.';

CREATE TABLE IF NOT EXISTS ticket_comments (
    id                bigserial   PRIMARY KEY,
    -- Exactly one of the two: a comment belongs to a main ticket or an internal ticket, never both.
    ticket_id         bigint      REFERENCES tickets (id) ON DELETE CASCADE,
    internal_ticket_id bigint     REFERENCES internal_tickets (id) ON DELETE CASCADE,
    author_id         bigint      NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    body              text        NOT NULL,
    visibility        text        NOT NULL DEFAULT 'public',
    edited_at         timestamptz,
    -- SOFT delete: the row keeps its marker and the text is actually emptied.
    deleted_at        timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ticket_comments_one_target CHECK (
        (ticket_id IS NOT NULL AND internal_ticket_id IS NULL)
        OR (ticket_id IS NULL AND internal_ticket_id IS NOT NULL)
    ),
    CONSTRAINT ticket_comments_visibility_check CHECK (visibility IN ('public', 'private'))
);

COMMENT ON TABLE ticket_comments IS
    'La conversación de los dos tipos de ticket. Editables por su autor; borrar vacía el texto y deja la marca.';

CREATE TABLE IF NOT EXISTS ticket_attachments (
    id                 bigserial   PRIMARY KEY,
    ticket_id          bigint      REFERENCES tickets (id) ON DELETE CASCADE,
    internal_ticket_id bigint      REFERENCES internal_tickets (id) ON DELETE CASCADE,
    -- Null when the attachment is on the initial description, not on a comment.
    comment_id         bigint      REFERENCES ticket_comments (id) ON DELETE SET NULL,
    uploaded_by_id     bigint      NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    filename           text        NOT NULL,
    -- The name on disk, generated and unique: the original can repeat and can contain anything.
    stored_name        text        NOT NULL UNIQUE,
    content_type       text        NOT NULL,
    size_bytes         bigint      NOT NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ticket_attachments_one_target CHECK (
        (ticket_id IS NOT NULL AND internal_ticket_id IS NULL)
        OR (ticket_id IS NULL AND internal_ticket_id IS NOT NULL)
    ),
    CONSTRAINT ticket_attachments_size_check CHECK (size_bytes > 0)
);

COMMENT ON TABLE ticket_attachments IS
    'Los adjuntos de los dos tipos. El archivo vive en disco (FILES_PATH), no en la base.';

CREATE TABLE IF NOT EXISTS ticket_history (
    id                 bigserial   PRIMARY KEY,
    ticket_id          bigint      REFERENCES tickets (id) ON DELETE CASCADE,
    internal_ticket_id bigint      REFERENCES internal_tickets (id) ON DELETE CASCADE,
    -- Null when the system did it: moving the main ticket to `in_progress` because the internal ticket was resolved.
    actor_id           bigint      REFERENCES users (id) ON DELETE SET NULL,
    event              text        NOT NULL,
    from_state         text,
    to_state           text,
    detail             text,
    -- When the movement carries a comment, this relation says which one explains it. It is not inferred from
    -- date proximity: both are created in the same transaction.
    comment_id         bigint REFERENCES ticket_comments (id) ON DELETE SET NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ticket_history_one_target CHECK (
        (ticket_id IS NOT NULL AND internal_ticket_id IS NULL)
        OR (ticket_id IS NULL AND internal_ticket_id IS NOT NULL)
    ),
    CONSTRAINT ticket_history_event_check CHECK (
        event IN ('created', 'edited', 'assigned', 'state', 'escalated', 'resolved', 'closed', 'reopened', 'observer', 'observer_added', 'priority')
    )
);

COMMENT ON TABLE ticket_history IS
    'Lo que hizo el sistema en los dos tipos de ticket. No lo escribe nadie a mano: lo genera cada transición.';

-- The catch-up of the event constraint: `CREATE TABLE IF NOT EXISTS` does not touch it on a database
-- that already existed. `observer` was added on 2026-09-27 with observers, and `observer_added` on
-- 2026-09-28 when they could be **added by hand** from the ticket page (docs/modules/tickets.md, section 2.3.1 and
-- decision 74): the same list is filled in two ways, and the history says which one. It is dropped and
-- recreated, which is what makes the file safe to apply twice.
ALTER TABLE ticket_history DROP CONSTRAINT IF EXISTS ticket_history_event_check;
ALTER TABLE ticket_history
    ADD CONSTRAINT ticket_history_event_check CHECK (
        event IN ('created', 'edited', 'assigned', 'state', 'escalated', 'resolved', 'closed', 'reopened', 'observer', 'observer_added', 'priority')
    );

-- A ticket's observers: **who follows the ticket without handling it**, and they are not the same as the
-- assignee —at most one, and still optional— (docs/modules/tickets.md, section 2.3.1,
-- decision 60). They live in their own table because there are many per ticket and because the list must be able to
-- change without touching anyone's text: **removing by hand overrides what was already written** (decision 63).
CREATE TABLE IF NOT EXISTS ticket_observers (
    id                 bigserial   PRIMARY KEY,
    -- One of the two, and only one: each thread has its observers, like its comments.
    ticket_id          bigint      REFERENCES tickets (id) ON DELETE CASCADE,
    internal_ticket_id bigint      REFERENCES internal_tickets (id) ON DELETE CASCADE,
    -- Who observes. Foreign key to `users`: it is a real account, and deactivating it does not remove it from here.
    account_id         bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Who added it: today, the author of the mention.
    added_by_id        bigint      NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at         timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ticket_observers_one_target CHECK (
        (ticket_id IS NOT NULL AND internal_ticket_id IS NULL)
        OR (ticket_id IS NULL AND internal_ticket_id IS NOT NULL)
    )
);

COMMENT ON TABLE ticket_observers IS
    'Quien sigue el ticket sin atenderlo. Se añade al etiquetar y se quita a mano —lo puede hacer cualquier técnico o desarrollador—, y quitar manda sobre lo ya escrito.';

-- Mentioning the same person twice does not add them twice. With `NULL` involved —a null column
-- is always different from another— **two partial unique indexes** are needed, one for each side,
-- as in comments (docs/modules/tickets.md, section 2.3.1).
CREATE UNIQUE INDEX IF NOT EXISTS ticket_observers_ticket_unique
    ON ticket_observers (ticket_id, account_id) WHERE ticket_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ticket_observers_internal_unique
    ON ticket_observers (internal_ticket_id, account_id) WHERE internal_ticket_id IS NOT NULL;

-- And one index per person, which is how «the tickets I watch» is queried in the inbox.
CREATE INDEX IF NOT EXISTS ticket_observers_account_idx ON ticket_observers (account_id);

-- The indexes from section 2.5, for what is actually queried: inboxes, «my tickets»,
-- a person's tickets and the conversation in order.
CREATE INDEX IF NOT EXISTS tickets_state_idx ON tickets (state);
CREATE INDEX IF NOT EXISTS tickets_requester_idx ON tickets (requester_id);
CREATE INDEX IF NOT EXISTS tickets_assignee_idx ON tickets (assignee_id);
CREATE INDEX IF NOT EXISTS internal_tickets_state_idx ON internal_tickets (state);
CREATE INDEX IF NOT EXISTS internal_tickets_assignee_idx ON internal_tickets (assignee_id);
CREATE INDEX IF NOT EXISTS ticket_comments_ticket_idx ON ticket_comments (ticket_id, created_at);
CREATE INDEX IF NOT EXISTS ticket_comments_internal_idx ON ticket_comments (internal_ticket_id, created_at);
CREATE INDEX IF NOT EXISTS ticket_history_ticket_idx ON ticket_history (ticket_id, created_at);
CREATE INDEX IF NOT EXISTS ticket_history_internal_idx ON ticket_history (internal_ticket_id, created_at);
CREATE INDEX IF NOT EXISTS ticket_attachments_ticket_idx ON ticket_attachments (ticket_id);
CREATE INDEX IF NOT EXISTS ticket_attachments_internal_idx ON ticket_attachments (internal_ticket_id);

-- ============================================================================
-- tickets — text catch-up: from plain text to HTML
-- ============================================================================
--
-- On 2026-09-26 the text of a ticket and of a comment **stopped being plain text and became formatted HTML**
-- (docs/modules/tickets.md, section 2.3), so a database that already had tickets has its
-- descriptions and comments as plain text. This section brings them up to date: it wraps each
-- text in its paragraph, escapes what HTML would swallow and replaces line breaks with `<br>`, which is what
-- makes an old ticket read **the same as before** —now with formatting— and not as a single line.
--
-- **The `&` goes first**: if it were escaped later, the `&` in the newly written `&lt;` and `&gt;` would
-- be escaped again and a `<` would end up reading `&amp;lt;`. And line breaks go **after escaping**,
-- because the `<br>` that is written carries a `<` that must not be escaped.
--
-- The three line breaks are covered separately, and the Windows one (`\r\n`) before the bare one: the other way around,
-- `\r\n` would become `<br>` and leave a dangling `\r`.
--
-- **The condition is «it has neither `<` nor `&`», not «it does not start with `<`»** (fixed on 2026-09-26, in
-- the same work that put attachments inside the text). With the old condition, a body written
-- by the editor **started with its text and carried tags inside** —«Look what I get.
-- <img …>»—, so it came back in, was escaped entirely and the references to
-- attachments became literal text: applying the file twice **broke what the editor
-- writes**. Now **only what can be old plain text** is converted:
--
--   - text written by the editor **always carries `&` or `<`**: it escapes `&` and `<` when saving
--     (`&amp;`, `&lt;`) and inserts tags as soon as there is formatting or an attachment;
--   - text converted by this same section starts with `<p>`, so it does not qualify either.
--
-- What the condition leaves out, and it is stated: an old text that **carried a `<` or an `&` by hand** is not
-- touched, and reads as what it is, without formatting. That is the price of making the conversion safe to apply
-- as many times as needed, which is what `docs/environments.md`, section 5 requires.
--
-- **The `<p>` stays**, even though it is no longer what sustains idempotency: it is how a text
-- reads as a paragraph.
--
-- **In production it touches no rows**, because there are no tickets there yet
-- (docs/environments.md, section 5). What must be known is that **backups from before that day
-- contain plain text**: an old restore looks the same, without formatting, and this file must be applied again
-- to bring it up to date.

UPDATE tickets
SET description = '<p>' || replace(
        replace(
            replace(
                replace(
                    replace(replace(description, '&', '&amp;'), '<', '&lt;'), '>', '&gt;'
                ),
                E'\r\n', '<br>'
            ),
            E'\n', '<br>'
        ),
        E'\r', '<br>'
    ) || '</p>'
WHERE btrim(description) <> '' AND description !~ '[<&]';

UPDATE ticket_comments
SET body = '<p>' || replace(
        replace(
            replace(
                replace(
                    replace(replace(body, '&', '&amp;'), '<', '&lt;'), '>', '&gt;'
                ),
                E'\r\n', '<br>'
            ),
            E'\n', '<br>'
        ),
        E'\r', '<br>'
    ) || '</p>'
-- A deleted comment intentionally has empty text and stays empty: there is nothing to convert.
WHERE btrim(body) <> '' AND body !~ '[<&]';

-- Comments that already existed were published before privacy existed and therefore
-- remain public. The migration stays repeatable while version 1.0 is open.
ALTER TABLE ticket_comments ADD COLUMN IF NOT EXISTS visibility text NOT NULL DEFAULT 'public';
ALTER TABLE ticket_comments DROP CONSTRAINT IF EXISTS ticket_comments_visibility_check;
ALTER TABLE ticket_comments ADD CONSTRAINT ticket_comments_visibility_check
    CHECK (visibility IN ('public', 'private'));

-- ============================================================================
-- ai — catch-up: the table for the AI engine's two summaries
-- (docs/modules/ai.md, sections 3 and 4)
-- ============================================================================
--
-- The table is born **here, in the 1.0 catch-up**, and not in a new version file: 1.0
-- is not closed, so opening a version for one table would be inventing a migration for
-- something that has not shipped yet (docs/modules/ai.md, section 4). `CREATE TABLE IF NOT EXISTS` creates it
-- on a new database and **touches nothing** on one that already has it, which is what makes this file
-- still serve both purposes (docs/environments.md, section 5).
--
-- One row per ticket and per field, and **the row is rewritten**: what matters is the latest, and
-- storing every version would fill the database with texts nobody reads.

CREATE TABLE IF NOT EXISTS ai_insights (
    id            bigserial   PRIMARY KEY,
    -- The ticket number, `ACME-2026-0042` or `INT-ACME-2026-0042`, **exactly as it reads in
    -- emails**. It deliberately has no foreign key: the same slot stores the number of a main ticket and
    -- that of an internal ticket, and those two numbers live in two different tables.
    ticket_number text        NOT NULL,
    -- The two tasks given to the engine: what the ticket is about and what happened last.
    -- They are two different requests with the same shape (docs/modules/ai.md, decision 7).
    kind          text        NOT NULL,
    -- `pending` while the engine has not answered, `ready` when there is text, `error` when the
    -- response was invalid and `no_engine` when an engine is configured but does not answer. The two failures
    -- are stored separately because **they do not mean the same thing**: one is the model's fault and the other is
    -- the container being down (docs/modules/ai.md, decision 8).
    state         text        NOT NULL DEFAULT 'pending',
    -- Both write-ups in the same row: the engine returns them together (decision 3) and the screen
    -- shows the one in the reader's language, so translating on the fly would mean requesting the same thing twice.
    -- Null while there is no text: the row of a `pending` field has nothing to show.
    text_es       text,
    text_en       text,
    -- New shape: a single text, with the global language and the source that produced it. The
    -- previous columns are kept during the catch-up and will be removed when migration 1.0 closes.
    text          text,
    language      text,
    provider      text,
    -- The error key (`ai.unavailable` or `ai.invalid`) when the state is not `ready`. The key is stored,
    -- not the failure text, as in the rest of the API.
    error_key     text,
    -- The model that wrote it, to know what generated it: an old text may come from another
    -- model, and summary quality depends on it (docs/modules/ai.md, section 7).
    model         text,
    -- How many attempts it has made. This is what stops infinite retries: a retry loop against a
    -- down container is noise, and without this number there would be no way to stop it (decision 8).
    attempts      integer     NOT NULL DEFAULT 0,
    -- When it was requested and when it was written. `requested_at` is what orders the startup
    -- catch-up; `generated_at` stays null until there is text.
    requested_at  timestamptz NOT NULL DEFAULT now(),
    generated_at  timestamptz,
    CONSTRAINT ai_insights_kind_check CHECK (kind IN ('summary', 'last_action')),
    CONSTRAINT ai_insights_state_check CHECK (state IN ('pending', 'ready', 'error', 'no_engine')),
    CONSTRAINT ai_insights_attempts_check CHECK (attempts >= 0),
    -- **One row per ticket and per field**, and the database guarantees it: the field is rewritten on every
    -- ticket movement and no history is accumulated (docs/modules/ai.md, section 4).
    CONSTRAINT ai_insights_ticket_kind_key UNIQUE (ticket_number, kind)
);

COMMENT ON TABLE ai_insights IS
    'Los dos resúmenes que redacta el motor de IA: motivo y última acción, en español y en inglés. No sustituyen a nada.';

COMMENT ON COLUMN ai_insights.state IS
    'pendiente, listo, error o sin_motor. `error` es una respuesta que no valía y `sin_motor` un motor que no contesta.';

-- It is indexed by ticket number because that is how it is queried: the ticket list requests its own **in
-- bulk**, not one by one (docs/modules/ai.md, decision 9).
CREATE INDEX IF NOT EXISTS ai_insights_ticket_number_idx ON ai_insights (ticket_number);
ALTER TABLE ai_insights ADD COLUMN IF NOT EXISTS text text;
ALTER TABLE ai_insights ADD COLUMN IF NOT EXISTS language text;
ALTER TABLE ai_insights ADD COLUMN IF NOT EXISTS provider text;
ALTER TABLE ai_insights ADD COLUMN IF NOT EXISTS context_version integer NOT NULL DEFAULT 1;
-- `generation` prevents an old response from overwriting a newer request. The
-- automatic recovery has a single additional cycle and is persisted to survive the
-- restart without becoming infinite polling (docs/modules/ai.md, section 22).
ALTER TABLE ai_insights ADD COLUMN IF NOT EXISTS generation bigint NOT NULL DEFAULT 0;
ALTER TABLE ai_insights ADD COLUMN IF NOT EXISTS recovery_count integer NOT NULL DEFAULT 0;
ALTER TABLE ai_insights ADD COLUMN IF NOT EXISTS retry_at timestamptz;
UPDATE ai_insights SET generation = 1 WHERE generation = 0;
ALTER TABLE ai_insights DROP CONSTRAINT IF EXISTS ai_insights_recovery_count_check;
ALTER TABLE ai_insights ADD CONSTRAINT ai_insights_recovery_count_check CHECK (recovery_count BETWEEN 0 AND 1);
ALTER TABLE ticket_history ADD COLUMN IF NOT EXISTS comment_id bigint REFERENCES ticket_comments (id) ON DELETE SET NULL;
ALTER TABLE ai_insights DROP CONSTRAINT IF EXISTS ai_insights_kind_check;
UPDATE ai_insights SET kind = 'summary', context_version = 1 WHERE kind = 'motivo';
ALTER TABLE ai_insights ADD CONSTRAINT ai_insights_kind_check CHECK (kind IN ('summary', 'last_action'));

-- ============================================================================
-- tickets — catch-up: categories and tags
-- (docs/modules/tickets.md, section 2.3.2, decisions 64 to 68)
-- ============================================================================
--
-- **The category is required and the database guarantees it, not the screen** (decision 65): the column
-- `tickets.category_id` is `NOT NULL` with a foreign key to the catalog. For that to hold from the first
-- day, the migration **creates «General»** and assigns it to everything that already exists —in production there are no
-- tickets and no row is touched; in development there are—.
--
-- **Retiring a category means deactivating it** (decision 66), as an account is deactivated: it stops
-- being offered when creating a ticket and **tickets that have it keep it**. No row is deleted,
-- and that is what makes «there is no ticket without a category» always hold.

CREATE TABLE IF NOT EXISTS ticket_categories (
    id             bigserial   PRIMARY KEY,
    -- The name exactly as it reads on screen.
    name           text        NOT NULL,
    -- The name in lowercase and without accents: it is what prevents «Red» and «red» in the same catalog.
    normalized     text        NOT NULL UNIQUE,
    -- Retired means no longer offered; tickets that have it still display it.
    active         boolean     NOT NULL DEFAULT true,
    -- Null on the factory category («General»), which nobody creates.
    created_by_id  bigint      REFERENCES users (id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    -- When it was retired. Reactivating it clears this.
    deactivated_at timestamptz
);

COMMENT ON TABLE ticket_categories IS
    'El catálogo de categorías: una por ticket y obligatoria. Retirar es desactivar, y no se borra ninguna fila.';

COMMENT ON COLUMN ticket_categories.normalized IS
    'El nombre en minúsculas y sin acentos. Único: es lo que impide «Red» y «red» en el mismo catálogo.';

-- The factory category, so that no ticket can be left without one. `ON CONFLICT` is what
-- makes reapplying the file not fail.
INSERT INTO ticket_categories (name, normalized, active) VALUES ('General', 'general', true)
ON CONFLICT (normalized) DO NOTHING;

-- The category was originally created as required. With the Development flow it is nullable:
-- a Development ticket uses a system, not a category. The base migration no longer enforces `NOT NULL`.
ALTER TABLE tickets ADD COLUMN IF NOT EXISTS category_id bigint;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'tickets' AND column_name = 'request_type') THEN
        -- On an existing database, Development rows keep their null category until
        -- the systems section below links them; the old constraint forbids changing it here.
        UPDATE tickets
        SET category_id = (SELECT id FROM ticket_categories WHERE normalized = 'general')
        WHERE category_id IS NULL AND request_type = 'incident';
    ELSE
        UPDATE tickets
        SET category_id = (SELECT id FROM ticket_categories WHERE normalized = 'general')
        WHERE category_id IS NULL;
    END IF;
END $$;

-- The foreign key, with the name PostgreSQL gives it and looked up first: there is no
-- `ADD CONSTRAINT IF NOT EXISTS`, so without this check the file could not be applied
-- twice. `ON DELETE RESTRICT` because a category in use cannot be deleted: it is retired.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'tickets_category_id_fkey') THEN
        ALTER TABLE tickets
            ADD CONSTRAINT tickets_category_id_fkey
            FOREIGN KEY (category_id) REFERENCES ticket_categories (id) ON DELETE RESTRICT;
    END IF;
END $$;

COMMENT ON COLUMN tickets.category_id IS
    'La categoría del ticket: obligatoria, una sola, con clave ajena al catálogo. No se puede quedar sin ella.';

-- The category index: it is how the list is filtered by its chip.
CREATE INDEX IF NOT EXISTS tickets_category_id_idx ON tickets (category_id);

-- **Tags are kept and are still created on the fly** (decision 72): they are created, renamed —and the
-- change applies to **all** tickets that carry it— and retired —by removing them from those tickets—.
-- For a tag to be able to exist **without any ticket carrying it**, the catalog becomes its
-- own table and `ticket_tags` stops storing the text: it stores a foreign key to it. **A single
-- source of truth**: the name lives in the catalog and `ticket_tags` says which ticket carries it. With that,
-- renaming is changing one row and retiring is deleting the rows that use it.
CREATE TABLE IF NOT EXISTS ticket_tag_names (
    id            bigserial   PRIMARY KEY,
    -- The name exactly as it reads. A tag's normalization already leaves it lowercase and with
    -- hyphens, so today it matches `normalized`: the column exists so that comparison is
    -- always in the same shape, as in categories.
    tag           text        NOT NULL,
    -- Lowercase and without accents: **unique**, and it is what prevents `red-wifi` and `Red-Wifi` at once.
    normalized    text        NOT NULL UNIQUE,
    -- **It can stay null**: a tag created by typing it on a ticket is created by that person, but
    -- a tag must be able to exist with nobody behind it —the migration leaves it when bringing an old
    -- database up to date, or the development seeder—.
    created_by_id bigint      REFERENCES users (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE ticket_tag_names IS
    'El catálogo de etiquetas: pueden existir sin que ningún ticket las lleve. Una sola fuente de verdad: `ticket_tags` apunta aquí.';

COMMENT ON COLUMN ticket_tag_names.normalized IS
    'El nombre en minúsculas y sin acentos. Único: es lo que impide `red-wifi` y `Red-Wifi` en el catálogo.';

COMMENT ON COLUMN ticket_tag_names.created_by_id IS
    'Quién la creó. Nulo en una etiqueta que no nació de nadie: puede existir sin que ningún ticket la lleve.';

-- The bridge table is born with the foreign key when the database is new. On a database that already existed,
-- `CREATE TABLE IF NOT EXISTS` touches nothing and the block below brings it up to date.
CREATE TABLE IF NOT EXISTS ticket_tags (
    id            bigserial   PRIMARY KEY,
    -- With cascade delete: a ticket that disappears leaves no orphan tags.
    ticket_id     bigint      NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    -- The foreign key to the catalog. Its cascade delete is what makes **retiring a tag
    -- remove it from all its tickets** in a single move (decision 72).
    tag_id        bigint      NOT NULL,
    created_by_id bigint      NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at    timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE ticket_tags IS
    'Qué ticket lleva qué etiqueta: muchas por ticket y únicas por ticket. El nombre vive en `ticket_tag_names` y aquí sólo su clave ajena.';

-- Catch-up: from `ticket_tags(ticket_id, tag)` to `ticket_tags(ticket_id, tag_id)`.
--
-- A database that already existed has the text column with rows in it. Order matters: **first all
-- distinct tags that already exist are inserted into the catalog**, then `tag_id` is filled
-- from them and **only then is `tag` removed**; the other way around would lose them.
--
-- Everything runs inside a `DO` that only executes if the `tag` column is still there: that is what makes applying
-- the file twice in a row not fail, because the second time there is nothing to convert.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name = 'ticket_tags'
          AND column_name = 'tag'
    ) THEN
        -- 1. The tags that already existed, into the catalog. They are compared by their normalized form —which is
        --    how they were stored— and `ON CONFLICT` leaves out any that was already there. **No author**: those
        --    that already existed may keep a null `created_by_id` (section 2.3.2).
        INSERT INTO ticket_tag_names (tag, normalized)
        SELECT DISTINCT ON (lower(tag)) tag, lower(tag)
        FROM ticket_tags
        ON CONFLICT (normalized) DO NOTHING;

        -- 2. The new column is born **nullable** so it can be filled before being required: the other way around, a
        --    database that already had rows could not apply the migration.
        ALTER TABLE ticket_tags ADD COLUMN IF NOT EXISTS tag_id bigint;

        -- 3. And it is filled from the catalog.
        UPDATE ticket_tags tt
        SET tag_id = n.id
        FROM ticket_tag_names n
        WHERE n.normalized = lower(tt.tag)
          AND tt.tag_id IS NULL;

        -- 4. If two different texts on the same ticket ended up pointing to the same tag —two
        --    ways of writing the same thing—, one is redundant: the same tag twice on a ticket is one.
        DELETE FROM ticket_tags a
        USING ticket_tags b
        WHERE a.ticket_id = b.ticket_id
          AND a.tag_id = b.tag_id
          AND a.id > b.id;

        -- 5. With every row filled, it can now be required.
        ALTER TABLE ticket_tags ALTER COLUMN tag_id SET NOT NULL;

        -- 6. And now the text and its index go: the name lives in the catalog.
        ALTER TABLE ticket_tags DROP CONSTRAINT IF EXISTS ticket_tags_ticket_tag_key;
        DROP INDEX IF EXISTS ticket_tags_tag_idx;
        ALTER TABLE ticket_tags DROP COLUMN IF EXISTS tag;
    END IF;
END $$;

-- The foreign key to the catalog, with the name PostgreSQL gives it and looked up first: there is no
-- `ADD CONSTRAINT IF NOT EXISTS`, so without this check the file could not be applied
-- twice. **`ON DELETE CASCADE`**: retiring a tag removes it from all its tickets.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'ticket_tags_tag_id_fkey') THEN
        ALTER TABLE ticket_tags
            ADD CONSTRAINT ticket_tags_tag_id_fkey
            FOREIGN KEY (tag_id) REFERENCES ticket_tag_names (id) ON DELETE CASCADE;
    END IF;
END $$;

-- The same tag twice on a ticket is the same tag: the database does not allow repeating it.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'ticket_tags_ticket_tag_key') THEN
        ALTER TABLE ticket_tags
            ADD CONSTRAINT ticket_tags_ticket_tag_key UNIQUE (ticket_id, tag_id);
    END IF;
END $$;

-- The index on `tag_id`: it is how tickets carrying a tag are counted and how they are filtered.
CREATE INDEX IF NOT EXISTS ticket_tags_tag_id_idx ON ticket_tags (tag_id);


-- ============================================================================
-- Consolidated section
-- ============================================================================
-- account email created from a ticket
--
-- Template number 14 notifies the person whose account was just created from AD when a
-- ticket is opened for them. It carries no password or token: they sign in with their organization account.
--
-- The rows are idempotent.
-- docs/modules/mail.md, section 19; docs/modules/users.md, section 18.
-- ============================================================================

INSERT INTO mail_templates (key, language, subject, body, default_subject, default_body) VALUES
('auth.accountCreated', 'es',
 'Tu cuenta en la mesa de ayuda',
 '<p>Hola {{name}}:</p><p>Se ha creado tu cuenta en la mesa de ayuda. Ya puedes entrar con tu cuenta de la organización.</p><p><a href="{{link}}">Entrar en la mesa de ayuda</a></p>',
 'Tu cuenta en la mesa de ayuda',
 '<p>Hola {{name}}:</p><p>Se ha creado tu cuenta en la mesa de ayuda. Ya puedes entrar con tu cuenta de la organización.</p><p><a href="{{link}}">Entrar en la mesa de ayuda</a></p>'),

('auth.accountCreated', 'en',
 'Your help desk account',
 '<p>Hi {{name}},</p><p>Your help desk account has been created. You can now sign in with your organization account.</p><p><a href="{{link}}">Open the help desk</a></p>',
 'Your help desk account',
 '<p>Hi {{name}},</p><p>Your help desk account has been created. You can now sign in with your organization account.</p><p><a href="{{link}}">Open the help desk</a></p>')
ON CONFLICT (key, language) DO NOTHING;


-- ============================================================================
-- Consolidated section
-- ============================================================================
-- subcategories
--
-- A category may have subcategories or not. **The subcategory is optional in the
-- catalog**: a category without any active subcategory is still valid. On the ticket,
-- however, **it is required when the chosen category has at least one active one**, and that
-- rule is checked by the service when creating and when changing the classification.
--
-- It is stored in its own table and not as a category with a parent on purpose: this way the schema
-- prevents more than one level by construction, and the composite foreign key in `tickets` guarantees that
-- **the subcategory belongs to the ticket's category**.
--
-- The file is idempotent.
-- docs/modules/tickets.md, section 2.3.3.
-- ============================================================================

CREATE TABLE IF NOT EXISTS ticket_subcategories (
    id             bigserial   PRIMARY KEY,
    -- The category it hangs from. A category with subcategories is not deleted: it is retired.
    category_id    bigint      NOT NULL REFERENCES ticket_categories (id) ON DELETE RESTRICT,
    -- The name exactly as it reads on screen.
    name           text        NOT NULL,
    -- The name in lowercase and without accents. Unique **within its category**: two different
    -- categories can each have their own «Web».
    normalized     text        NOT NULL,
    -- Retired means no longer offered; tickets that have it still display it.
    active         boolean     NOT NULL DEFAULT true,
    -- Null when nobody created it (the sample data, for example).
    created_by_id  bigint      REFERENCES users (id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    -- When it was retired. Reactivating it clears this.
    deactivated_at timestamptz,
    CONSTRAINT ticket_subcategories_normalized_key UNIQUE (category_id, normalized),
    -- The unique pair needed for the composite foreign key in `tickets`.
    CONSTRAINT ticket_subcategories_id_category_key UNIQUE (id, category_id)
);

COMMENT ON TABLE ticket_subcategories IS
    'El catálogo de subcategorías: cuelgan de una categoría y son opcionales. Retirar es desactivar, y no se borra ninguna fila.';

COMMENT ON COLUMN ticket_subcategories.normalized IS
    'El nombre en minúsculas y sin acentos. Único dentro de su categoría.';

COMMENT ON COLUMN ticket_subcategories.category_id IS
    'La categoría a la que pertenece. Una categoría con subcategorías activas obliga a elegir una al crear el ticket.';

-- The ticket column is born null: tickets that already existed have no subcategory and remain
-- valid. The requirement is enforced when creating and when changing the classification.
ALTER TABLE tickets ADD COLUMN IF NOT EXISTS subcategory_id bigint;

COMMENT ON COLUMN tickets.subcategory_id IS
    'La subcategoría del ticket: opcional, y obligatoria sólo cuando su categoría tiene subcategorías activas.';

-- **The composite foreign key** is what prevents a ticket from having a subcategory from another
-- category, even when writing directly to the database. With a null `subcategory_id` nothing is checked,
-- which is exactly what is needed when the category has no subcategories.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'tickets_subcategory_id_fkey') THEN
        ALTER TABLE tickets
            ADD CONSTRAINT tickets_subcategory_id_fkey
            FOREIGN KEY (subcategory_id, category_id)
            REFERENCES ticket_subcategories (id, category_id) ON DELETE RESTRICT;
    END IF;
END $$;

-- The subcategory index: it is how the list is filtered and how the number of tickets using it is counted.
CREATE INDEX IF NOT EXISTS tickets_subcategory_id_idx ON tickets (subcategory_id);
CREATE INDEX IF NOT EXISTS ticket_subcategories_category_id_idx ON ticket_subcategories (category_id);


-- ============================================================================
-- Consolidated section
-- ============================================================================
-- comment visibility leaves a history entry
--
-- Changing a comment from public to private —or the reverse— writes an entry
-- `comment_visibility_changed` in `ticket_history`. The event constraint in `v1.0.sql` did not
-- include that event, so PostgreSQL aborted the transaction with a check error and the
-- screen received a generic 500.
--
-- The full list of events is restored, with the new one at the end. The file is idempotent:
-- it can be applied twice and does not rewrite previous versions.
--
-- docs/modules/tickets.md, sections 23 and 30.
-- ============================================================================

ALTER TABLE ticket_history DROP CONSTRAINT IF EXISTS ticket_history_event_check;
ALTER TABLE ticket_history
    ADD CONSTRAINT ticket_history_event_check CHECK (
        event IN (
            'created',
            'edited',
            'assigned',
            'state',
            'escalated',
            'resolved',
            'closed',
            'reopened',
            'observer',
            'observer_added',
            'priority',
            'comment_visibility_changed'
        )
    );

COMMENT ON COLUMN ticket_history.event IS
    'El hecho que ocurrió. Incluye comment_visibility_changed desde la 1.0.3 para auditar el paso entre público y privado.';


-- ============================================================================
-- Consolidated section
-- ============================================================================
-- the internal ticket ends as resolved and closure is shared
--
-- The internal ticket no longer has its own closure: its states are new, in_progress, waiting
-- and resolved. Closing the main ticket sets `internal_tickets.closed_at` and the API presents the
-- internal ticket as closed, but in the table it remains `resolved`.
--
-- The internal ticket's resolution distinguishes its outcome:
--   work            — Development resolved it.
--   returned        — «This is not a code change»: it goes back to Support.
--   main_closure    — It was resolved when the main ticket was resolved.
--
-- Internal tickets that were already `closed` are converted to `resolved`. If the main ticket was already
-- closed they keep/receive `closed_at`; if not, they remain as open resolved tickets.
--
-- docs/modules/tickets.md, sections 3.1 and 3.2.
-- ============================================================================

ALTER TABLE internal_tickets ADD COLUMN IF NOT EXISTS resolution_kind text;

UPDATE internal_tickets i
SET state = 'resolved',
    resolution_kind = COALESCE(
        i.resolution_kind,
        CASE WHEN i.resolved_at IS NOT NULL THEN 'work' ELSE 'returned' END
    ),
    closed_at = CASE
        WHEN EXISTS (
            SELECT 1 FROM tickets t WHERE t.id = i.ticket_id AND t.state = 'closed'
        ) THEN COALESCE(i.closed_at, i.updated_at)
        ELSE NULL
    END
WHERE i.state = 'closed';

UPDATE internal_tickets
SET resolution_kind = 'work'
WHERE state = 'resolved' AND resolution_kind IS NULL;

ALTER TABLE internal_tickets DROP CONSTRAINT IF EXISTS internal_tickets_state_check;
ALTER TABLE internal_tickets
    ADD CONSTRAINT internal_tickets_state_check CHECK (
        state IN ('new', 'in_progress', 'waiting', 'resolved')
    );

ALTER TABLE internal_tickets DROP CONSTRAINT IF EXISTS internal_tickets_resolution_kind_check;
ALTER TABLE internal_tickets
    ADD CONSTRAINT internal_tickets_resolution_kind_check CHECK (
        resolution_kind IS NULL
        OR resolution_kind IN ('work', 'returned', 'main_closure')
    );

COMMENT ON COLUMN internal_tickets.state IS
    'El estado de trabajo del interno. El cierre no es un estado propio: lo marca closed_at.';
COMMENT ON COLUMN internal_tickets.resolution_kind IS
    'Resultado de la resolución: trabajo, devuelto a Soporte o cierre provocado por el principal.';
COMMENT ON COLUMN internal_tickets.closed_at IS
    'Cierre compartido: lo pone el cierre del principal y se limpia si el principal se reabre.';

CREATE INDEX IF NOT EXISTS internal_tickets_closed_at_idx ON internal_tickets (closed_at);

ALTER TABLE ticket_history DROP CONSTRAINT IF EXISTS ticket_history_event_check;
ALTER TABLE ticket_history
    ADD CONSTRAINT ticket_history_event_check CHECK (
        event IN (
            'created',
            'edited',
            'assigned',
            'state',
            'escalated',
            'resolved',
            'closed',
            'reopened',
            'observer',
            'observer_added',
            'priority',
            'comment_visibility_changed',
            'returned'
        )
    );


-- ============================================================================
-- Consolidated section
-- ============================================================================
-- two request types and reclassification with a new number
--
-- `request_type` separates Incident and Development. Numbering is independent per type and year.
-- Development does not use an internal ticket: it is a main ticket with its own state policy.
-- Reclassifying a ticket creates another row linked through previous_ticket_id; the old ticket
-- keeps its number and is closed as reclassified.
--
-- docs/incident-flow.md, docs/development-flow.md and docs/modules/tickets.md.
-- ============================================================================

CREATE TABLE IF NOT EXISTS ticket_types (
    code       text        PRIMARY KEY,
    prefix     text        NOT NULL UNIQUE,
    active     boolean     NOT NULL DEFAULT true,
    is_default boolean     NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ticket_types_code_check CHECK (code IN ('incident', 'development')),
    CONSTRAINT ticket_types_prefix_check CHECK (prefix ~ '^[A-Z0-9]{2,8}$' AND prefix <> 'INT')
);

INSERT INTO ticket_types (code, prefix, active, is_default)
SELECT 'incident', COALESCE((SELECT number_prefix FROM ticket_settings WHERE id = 1), 'IN'), true, true
ON CONFLICT (code) DO NOTHING;

INSERT INTO ticket_types (code, prefix, active, is_default)
VALUES ('development', 'DEV', true, false)
ON CONFLICT (code) DO NOTHING;

-- There cannot be two default types.
CREATE UNIQUE INDEX IF NOT EXISTS ticket_types_one_default_idx
    ON ticket_types (is_default) WHERE is_default;

ALTER TABLE tickets ADD COLUMN IF NOT EXISTS request_type text NOT NULL DEFAULT 'incident';
ALTER TABLE tickets ADD COLUMN IF NOT EXISTS previous_ticket_id bigint;
UPDATE tickets SET request_type = 'incident' WHERE request_type IS NULL OR request_type = '';

ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_request_type_fkey;
ALTER TABLE tickets
    ADD CONSTRAINT tickets_request_type_fkey FOREIGN KEY (request_type)
    REFERENCES ticket_types (code) ON DELETE RESTRICT;

ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_previous_ticket_id_fkey;
ALTER TABLE tickets
    ADD CONSTRAINT tickets_previous_ticket_id_fkey FOREIGN KEY (previous_ticket_id)
    REFERENCES tickets (id) ON DELETE SET NULL;

-- A previous ticket can have only one replacement.
CREATE UNIQUE INDEX IF NOT EXISTS tickets_previous_ticket_id_idx
    ON tickets (previous_ticket_id) WHERE previous_ticket_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS tickets_request_type_idx ON tickets (request_type);

-- Numbering used to be global per year; now it is independent per type and year.
ALTER TABLE ticket_number_counters ADD COLUMN IF NOT EXISTS ticket_type text NOT NULL DEFAULT 'incident';
ALTER TABLE ticket_number_counters DROP CONSTRAINT IF EXISTS ticket_number_counters_pkey;
ALTER TABLE ticket_number_counters
    ADD CONSTRAINT ticket_number_counters_pkey PRIMARY KEY (ticket_type, year);
ALTER TABLE ticket_number_counters DROP CONSTRAINT IF EXISTS ticket_number_counters_type_fkey;
ALTER TABLE ticket_number_counters
    ADD CONSTRAINT ticket_number_counters_type_fkey FOREIGN KEY (ticket_type)
    REFERENCES ticket_types (code) ON DELETE RESTRICT;

-- `IN-2026-0001` and `DEV-2026-0001` share year and sequence, but not type.
ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_number_year_number_seq_key;
ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_request_type_year_seq_key;
ALTER TABLE tickets
    ADD CONSTRAINT tickets_request_type_year_seq_key UNIQUE (request_type, number_year, number_seq);

-- Outcome of the internal ticket closed because the main ticket is reclassified.
ALTER TABLE internal_tickets DROP CONSTRAINT IF EXISTS internal_tickets_resolution_kind_check;
ALTER TABLE internal_tickets
    ADD CONSTRAINT internal_tickets_resolution_kind_check CHECK (
        resolution_kind IS NULL
        OR resolution_kind IN ('work', 'returned', 'main_closure', 'reclassified')
    );

ALTER TABLE ticket_history DROP CONSTRAINT IF EXISTS ticket_history_event_check;
ALTER TABLE ticket_history
    ADD CONSTRAINT ticket_history_event_check CHECK (
        event IN (
            'created',
            'edited',
            'assigned',
            'state',
            'escalated',
            'resolved',
            'closed',
            'reopened',
            'observer',
            'observer_added',
            'priority',
            'comment_visibility_changed',
            'returned',
            'reclassified',
            'reclasificado_desde'
        )
    );

COMMENT ON TABLE ticket_types IS
    'Tipos de solicitud configurables: prefijo, estado activo y predeterminado del alta.';
COMMENT ON COLUMN tickets.request_type IS
    'Tipo de solicitud: incidente o desarrollo. El Desarrollo no tiene ticket interno.';
COMMENT ON COLUMN tickets.previous_ticket_id IS
    'Ticket del que éste nace al reclasificar. El número anterior no se reutiliza.';
COMMENT ON COLUMN ticket_number_counters.ticket_type IS
    'Secuencia anual independiente por tipo de solicitud.';

-- ============================================================================
-- Systems: Development catalog and their own tags
-- ============================================================================

CREATE TABLE IF NOT EXISTS systems (
    id            bigserial   PRIMARY KEY,
    name          text        NOT NULL,
    normalized    text        NOT NULL UNIQUE,
    active        boolean     NOT NULL DEFAULT true,
    created_by_id bigint      REFERENCES users (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE systems IS
    'Sistemas sobre los que se hace Desarrollo. Cada uno tiene sus propias etiquetas.';

INSERT INTO systems (name, normalized, active)
VALUES ('General', 'general', true)
ON CONFLICT (normalized) DO NOTHING;

ALTER TABLE tickets ADD COLUMN IF NOT EXISTS system_id bigint;
ALTER TABLE tickets ALTER COLUMN category_id DROP NOT NULL;
ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_system_id_fkey;
ALTER TABLE tickets
    ADD CONSTRAINT tickets_system_id_fkey FOREIGN KEY (system_id)
    REFERENCES systems (id) ON DELETE RESTRICT;
CREATE INDEX IF NOT EXISTS tickets_system_id_idx ON tickets (system_id);

-- Before changing the constraint, existing Development tickets keep their classification
-- as a system. If a category was used in Development, a system with that name is created.
INSERT INTO systems (name, normalized, active)
SELECT c.name, c.normalized, true
FROM ticket_categories c
WHERE EXISTS (
    SELECT 1 FROM tickets t WHERE t.request_type = 'development' AND t.category_id = c.id
)
ON CONFLICT (normalized) DO NOTHING;

UPDATE tickets t
SET system_id = s.id
FROM systems s
JOIN ticket_categories c ON c.normalized = s.normalized
WHERE t.request_type = 'development' AND t.category_id = c.id AND t.system_id IS NULL;

UPDATE tickets
SET system_id = (SELECT id FROM systems WHERE normalized = 'general')
WHERE request_type = 'development' AND system_id IS NULL;

ALTER TABLE ticket_tag_names ADD COLUMN IF NOT EXISTS system_id bigint;
ALTER TABLE ticket_tag_names DROP CONSTRAINT IF EXISTS ticket_tag_names_normalized_key;
ALTER TABLE ticket_tag_names DROP CONSTRAINT IF EXISTS ticket_tag_names_system_id_fkey;
ALTER TABLE ticket_tag_names
    ADD CONSTRAINT ticket_tag_names_system_id_fkey FOREIGN KEY (system_id)
    REFERENCES systems (id) ON DELETE RESTRICT;

CREATE UNIQUE INDEX IF NOT EXISTS ticket_tag_names_support_unique
    ON ticket_tag_names (normalized) WHERE system_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ticket_tag_names_system_unique
    ON ticket_tag_names (system_id, normalized) WHERE system_id IS NOT NULL;

-- Tags that Development tickets already carried become tags of their system.
-- The scope column is born here so that an already seeded database can reapply the base schema without
-- colliding with the constraint added below.
ALTER TABLE ticket_tag_names ADD COLUMN IF NOT EXISTS scope text;
-- The category trigger is recreated after the final category migration; during the legacy
-- conversion these rows still carry only their system.
DROP TRIGGER IF EXISTS ticket_tag_names_category ON ticket_tag_names;
INSERT INTO ticket_tag_names (tag, normalized, system_id, scope, created_by_id, created_at)
SELECT DISTINCT n.tag, n.normalized, t.system_id, 'development', n.created_by_id, n.created_at
FROM ticket_tags tt
JOIN ticket_tag_names n ON n.id = tt.tag_id
JOIN tickets t ON t.id = tt.ticket_id
WHERE t.request_type = 'development' AND t.system_id IS NOT NULL
  AND NOT EXISTS (
      SELECT 1 FROM information_schema.columns
      WHERE table_schema = current_schema()
        AND table_name = 'ticket_tag_names'
        AND column_name = 'category_id'
  )
ON CONFLICT DO NOTHING;

UPDATE ticket_tags tt
SET tag_id = clone.id
FROM tickets t, ticket_tag_names original, ticket_tag_names clone
WHERE tt.ticket_id = t.id
  AND original.id = tt.tag_id
  AND t.request_type = 'development'
  AND clone.system_id = t.system_id
  AND clone.normalized = original.normalized;

-- ============================================================================
-- Development global tags
-- ============================================================================

-- `scope` separates Support tags from Development tags. Development global tags have
-- a null `system_id`; system tags carry it. Support tags remain global only.
ALTER TABLE ticket_tag_names ADD COLUMN IF NOT EXISTS scope text;
UPDATE ticket_tag_names SET scope = 'support' WHERE scope IS NULL;
UPDATE ticket_tag_names SET scope = 'development' WHERE system_id IS NOT NULL;
ALTER TABLE ticket_tag_names ALTER COLUMN scope SET DEFAULT 'support';
ALTER TABLE ticket_tag_names ALTER COLUMN scope SET NOT NULL;

ALTER TABLE ticket_tag_names DROP CONSTRAINT IF EXISTS ticket_tag_names_scope_check;
ALTER TABLE ticket_tag_names
    ADD CONSTRAINT ticket_tag_names_scope_check CHECK (
        (system_id IS NULL AND scope IN ('support', 'development'))
        OR (system_id IS NOT NULL AND scope = 'development')
    );

DROP INDEX IF EXISTS ticket_tag_names_support_unique;
DROP INDEX IF EXISTS ticket_tag_names_system_unique;
CREATE UNIQUE INDEX IF NOT EXISTS ticket_tag_names_global_unique
    ON ticket_tag_names (scope, normalized) WHERE system_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ticket_tag_names_system_unique
    ON ticket_tag_names (system_id, normalized) WHERE system_id IS NOT NULL;


-- ============================================================================
-- SLA and advance expiry notices
-- ============================================================================

ALTER TABLE ticket_settings
    ADD COLUMN IF NOT EXISTS sla_notice1_critical_hours integer NOT NULL DEFAULT 2 CHECK (sla_notice1_critical_hours > 0),
    ADD COLUMN IF NOT EXISTS sla_notice1_high_hours     integer NOT NULL DEFAULT 8 CHECK (sla_notice1_high_hours > 0),
    ADD COLUMN IF NOT EXISTS sla_notice1_medium_hours   integer NOT NULL DEFAULT 36 CHECK (sla_notice1_medium_hours > 0),
    ADD COLUMN IF NOT EXISTS sla_notice1_low_hours      integer NOT NULL DEFAULT 72 CHECK (sla_notice1_low_hours > 0),
    ADD COLUMN IF NOT EXISTS sla_notice2_critical_hours integer NOT NULL DEFAULT 1 CHECK (sla_notice2_critical_hours > 0),
    ADD COLUMN IF NOT EXISTS sla_notice2_high_hours     integer NOT NULL DEFAULT 2 CHECK (sla_notice2_high_hours > 0),
    ADD COLUMN IF NOT EXISTS sla_notice2_medium_hours   integer NOT NULL DEFAULT 18 CHECK (sla_notice2_medium_hours > 0),
    ADD COLUMN IF NOT EXISTS sla_notice2_low_hours      integer NOT NULL DEFAULT 24 CHECK (sla_notice2_low_hours > 0);

ALTER TABLE ticket_settings ALTER COLUMN report_overdue_low_hours SET DEFAULT 168;
UPDATE ticket_settings SET report_overdue_low_hours = 168 WHERE report_overdue_low_hours = 120;

CREATE TABLE IF NOT EXISTS ticket_sla_notifications (
    id          bigserial   PRIMARY KEY,
    ticket_id   bigint      NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    notice      smallint    NOT NULL CHECK (notice IN (1, 2, 3)),
    status      text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'skipped')),
    recipients  text        NOT NULL DEFAULT '',
    sent_at     timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ticket_sla_notifications_ticket_notice_key UNIQUE (ticket_id, notice)
);

CREATE INDEX IF NOT EXISTS ticket_sla_notifications_pending_idx
    ON ticket_sla_notifications (ticket_id, status);

-- ============================================================================
-- SLA reporting snapshots
-- ============================================================================
-- One row per Incident main ticket. The first-resolution and closure milestones
-- keep their own SLA target, active time and overtime so later settings changes
-- cannot rewrite historical compliance.
CREATE TABLE IF NOT EXISTS ticket_sla_metrics (
    ticket_id                         bigint      PRIMARY KEY REFERENCES tickets (id) ON DELETE CASCADE,
    first_resolved_at                 timestamptz,
    first_resolution_wall_seconds     bigint      CHECK (first_resolution_wall_seconds IS NULL OR first_resolution_wall_seconds >= 0),
    first_resolution_active_seconds   bigint      CHECK (first_resolution_active_seconds IS NULL OR first_resolution_active_seconds >= 0),
    first_resolution_sla_seconds      bigint      CHECK (first_resolution_sla_seconds IS NULL OR first_resolution_sla_seconds > 0),
    first_resolution_overtime_seconds bigint      CHECK (first_resolution_overtime_seconds IS NULL OR first_resolution_overtime_seconds >= 0),
    first_resolution_met              boolean,
    closed_at                         timestamptz,
    closure_wall_seconds              bigint      CHECK (closure_wall_seconds IS NULL OR closure_wall_seconds >= 0),
    closure_active_seconds            bigint      CHECK (closure_active_seconds IS NULL OR closure_active_seconds >= 0),
    closure_sla_seconds               bigint      CHECK (closure_sla_seconds IS NULL OR closure_sla_seconds > 0),
    closure_overtime_seconds          bigint      CHECK (closure_overtime_seconds IS NULL OR closure_overtime_seconds >= 0),
    closure_met                       boolean,
    created_at                        timestamptz NOT NULL DEFAULT now(),
    updated_at                        timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS ticket_sla_metrics_first_resolved_idx
    ON ticket_sla_metrics (first_resolved_at);
CREATE INDEX IF NOT EXISTS ticket_sla_metrics_closed_idx
    ON ticket_sla_metrics (closed_at);

-- An already created database keeps the old constraint: it is replaced to allow the
-- expiry notice, which is number 3.
ALTER TABLE ticket_sla_notifications
    DROP CONSTRAINT IF EXISTS ticket_sla_notifications_notice_check;
ALTER TABLE ticket_sla_notifications
    ADD CONSTRAINT ticket_sla_notifications_notice_check CHECK (notice IN (1, 2, 3));

-- ============================================================================
-- SLA notice templates
-- ============================================================================

INSERT INTO mail_templates (key, language, subject, body, default_subject, default_body) VALUES
('ticket.slaNotice1', 'es',
 'El SLA de {{number}} está por vencer',
 '<p>El ticket <strong>{{number}}</strong> ({{subject}}) tiene prioridad {{priority}} y le quedan aproximadamente {{remaining}} de SLA.</p><p><a href="{{link}}">Abrir el ticket</a></p>',
 'El SLA de {{number}} está por vencer',
 '<p>El ticket <strong>{{number}}</strong> ({{subject}}) tiene prioridad {{priority}} y le quedan aproximadamente {{remaining}} de SLA.</p><p><a href="{{link}}">Abrir el ticket</a></p>'),
('ticket.slaNotice1', 'en',
 'The SLA for {{number}} is approaching',
 '<p>Ticket <strong>{{number}}</strong> ({{subject}}) has {{priority}} priority and approximately {{remaining}} of SLA remaining.</p><p><a href="{{link}}">Open the ticket</a></p>',
 'The SLA for {{number}} is approaching',
 '<p>Ticket <strong>{{number}}</strong> ({{subject}}) has {{priority}} priority and approximately {{remaining}} of SLA remaining.</p><p><a href="{{link}}">Open the ticket</a></p>'),
('ticket.slaNotice2', 'es',
 'El SLA de {{number}} está a punto de caducar',
 '<p>El ticket <strong>{{number}}</strong> ({{subject}}) tiene prioridad {{priority}} y le quedan aproximadamente {{remaining}} de SLA.</p><p><a href="{{link}}">Abrir el ticket</a></p>',
 'El SLA de {{number}} está a punto de caducar',
 '<p>El ticket <strong>{{number}}</strong> ({{subject}}) tiene prioridad {{priority}} y le quedan aproximadamente {{remaining}} de SLA.</p><p><a href="{{link}}">Abrir el ticket</a></p>'),
('ticket.slaNotice2', 'en',
 'The SLA for {{number}} is about to expire',
 '<p>Ticket <strong>{{number}}</strong> ({{subject}}) has {{priority}} priority and approximately {{remaining}} of SLA remaining.</p><p><a href="{{link}}">Open the ticket</a></p>',
 'The SLA for {{number}} is about to expire',
 '<p>Ticket <strong>{{number}}</strong> ({{subject}}) has {{priority}} priority and approximately {{remaining}} of SLA remaining.</p><p><a href="{{link}}">Open the ticket</a></p>'),
('ticket.slaExpired', 'es',
 'El SLA de {{number}} ha caducado',
 '<p>El ticket <strong>{{number}}</strong> ({{subject}}) ha superado su SLA y sigue abierto.</p><p><a href="{{link}}">Abrir el ticket</a></p>',
 'El SLA de {{number}} ha caducado',
 '<p>El ticket <strong>{{number}}</strong> ({{subject}}) ha superado su SLA y sigue abierto.</p><p><a href="{{link}}">Abrir el ticket</a></p>'),
('ticket.slaExpired', 'en',
 'The SLA for {{number}} has expired',
 '<p>Ticket <strong>{{number}}</strong> ({{subject}}) has exceeded its SLA and is still open.</p><p><a href="{{link}}">Open the ticket</a></p>',
 'The SLA for {{number}} has expired',
 '<p>Ticket <strong>{{number}}</strong> ({{subject}}) has exceeded its SLA and is still open.</p><p><a href="{{link}}">Open the ticket</a></p>')
ON CONFLICT (key, language) DO NOTHING;

-- ============================================================================
-- Systems become the category the requester chooses
-- ============================================================================
-- Drop the old exclusivity rule before moving Development tickets to their
-- system's category. It is added again, with the new shape, at the end.
ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_classification_check;

-- A system owns one category. The category remains the single classification
-- dimension used by creation, filters and reports; the system is the technical
-- scope used by Development tags. `system_id` is unique when present: two
-- categories cannot represent the same system, and a linked category is never
-- maintained as an independent catalog row.

ALTER TABLE ticket_categories ADD COLUMN IF NOT EXISTS system_id bigint;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'ticket_categories_system_id_fkey') THEN
        ALTER TABLE ticket_categories
            ADD CONSTRAINT ticket_categories_system_id_fkey
            FOREIGN KEY (system_id) REFERENCES systems (id) ON DELETE RESTRICT;
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS ticket_categories_system_id_key
    ON ticket_categories (system_id)
    WHERE system_id IS NOT NULL;

COMMENT ON COLUMN ticket_categories.system_id IS
    'Sistema vinculado. NULL para una categoría normal; único cuando existe.';

-- Create or adopt the category for every existing system. The transaction is the
-- migration itself: a collision rolls the whole file back.
DO $$
DECLARE
    sistema RECORD;
    categoria RECORD;
    nueva_id bigint;
BEGIN
    FOR sistema IN SELECT id, name, normalized, active, created_by_id FROM systems ORDER BY id LOOP
        SELECT * INTO categoria
        FROM ticket_categories
        WHERE normalized = sistema.normalized
        LIMIT 1;

        IF categoria.id IS NULL THEN
            INSERT INTO ticket_categories (name, normalized, active, created_by_id)
            VALUES (sistema.name, sistema.normalized, sistema.active, sistema.created_by_id)
            RETURNING id INTO nueva_id;

            UPDATE ticket_categories SET system_id = sistema.id WHERE id = nueva_id;
        ELSE
            IF categoria.system_id IS NOT NULL AND categoria.system_id <> sistema.id THEN
                RAISE EXCEPTION 'system % shares normalized name with category % already linked to system %',
                    sistema.id, categoria.id, categoria.system_id;
            END IF;

            UPDATE ticket_categories
            SET system_id = sistema.id,
                name = sistema.name,
                normalized = sistema.normalized,
                active = sistema.active,
                deactivated_at = CASE WHEN sistema.active THEN NULL ELSE COALESCE(deactivated_at, now()) END
            WHERE id = categoria.id;
        END IF;
    END LOOP;
END $$;

-- Development tickets now carry the category of their system. Incidents keep
-- their existing category: their system_id stays NULL.
UPDATE tickets t
SET category_id = c.id
FROM systems s
JOIN ticket_categories c ON c.system_id = s.id
WHERE t.request_type = 'development'
  AND t.system_id = s.id
  AND (t.category_id IS NULL OR t.category_id <> c.id);

-- Normalize rows written under the old exclusivity rule before changing it.
UPDATE tickets SET system_id = NULL WHERE request_type = 'incident' AND system_id IS NOT NULL;
UPDATE tickets
SET category_id = (SELECT id FROM ticket_categories WHERE normalized = 'general')
WHERE category_id IS NULL;

UPDATE tickets t
SET system_id = c.system_id
FROM ticket_categories c
WHERE t.request_type = 'development'
  AND t.category_id = c.id
  AND c.system_id IS NOT NULL
  AND t.system_id IS NULL;

UPDATE tickets
SET system_id = (SELECT id FROM systems WHERE normalized = 'general')
WHERE request_type = 'development' AND system_id IS NULL;

UPDATE tickets
SET category_id = (SELECT c.id FROM ticket_categories c WHERE c.system_id = tickets.system_id)
WHERE request_type = 'development'
  AND category_id IS NULL;

-- Last safety net for rows that did not match a system category.
UPDATE tickets
SET category_id = (SELECT id FROM ticket_categories WHERE normalized = 'general')
WHERE request_type = 'development' AND category_id IS NULL;
UPDATE tickets
SET system_id = (SELECT id FROM systems WHERE normalized = 'general')
WHERE request_type = 'development' AND system_id IS NULL;

-- Development tickets keep the category of their system. The old constraint
-- required category_id to be NULL for Development; that rule is superseded.
ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_classification_check;
ALTER TABLE tickets
    ADD CONSTRAINT tickets_classification_check CHECK (
        (request_type = 'incident' AND category_id IS NOT NULL AND system_id IS NULL)
        OR (request_type = 'development' AND category_id IS NOT NULL AND system_id IS NOT NULL)
    );

-- A sealed installation has one language: keep only its mail template version.
DELETE FROM mail_templates mt
WHERE EXISTS (
    SELECT 1 FROM installation_settings i
    WHERE i.installed_at IS NOT NULL AND mt.language <> i.language
);

-- ============================================================================
-- 1.0: one classification catalog with a development mark
--
-- Systems stop being a table: a category carries `development_only`. Tags are
-- global or belong to a category, and they also may be development-only. The
-- mark hides them from the creation of a main Incident ticket; Development
-- tickets and internal work may use them.
--
-- Production has no classification data. The development seeds are rewritten.
-- Everything below is idempotent while the version is open.
-- ============================================================================

ALTER TABLE ticket_categories ADD COLUMN IF NOT EXISTS development_only boolean NOT NULL DEFAULT false;

-- The factory «General» is removed: nobody created it. It only goes away when no
-- ticket or subcategory uses it.
DO $$
DECLARE
    general_category bigint;
BEGIN
    SELECT id INTO general_category FROM ticket_categories
     WHERE normalized = 'general' AND created_by_id IS NULL;

    IF general_category IS NOT NULL
       AND NOT EXISTS (SELECT 1 FROM tickets WHERE category_id = general_category)
       AND NOT EXISTS (SELECT 1 FROM ticket_subcategories WHERE category_id = general_category)
    THEN
        DELETE FROM ticket_categories WHERE id = general_category;
    END IF;
END $$;

-- Tags: global (no category) or of a category, and development-only.
ALTER TABLE ticket_tag_names ADD COLUMN IF NOT EXISTS category_id bigint;
ALTER TABLE ticket_tag_names ADD COLUMN IF NOT EXISTS development_only boolean NOT NULL DEFAULT false;

ALTER TABLE ticket_tag_names DROP CONSTRAINT IF EXISTS ticket_tag_names_scope_check;
ALTER TABLE ticket_tag_names DROP CONSTRAINT IF EXISTS ticket_tag_names_system_id_fkey;
ALTER TABLE ticket_tag_names DROP CONSTRAINT IF EXISTS ticket_tag_names_normalized_key;
DROP INDEX IF EXISTS ticket_tag_names_global_unique;
DROP INDEX IF EXISTS ticket_tag_names_system_unique;
DROP INDEX IF EXISTS ticket_tag_names_support_unique;
ALTER TABLE ticket_tag_names DROP COLUMN IF EXISTS scope;
ALTER TABLE ticket_tag_names DROP COLUMN IF EXISTS system_id;

-- System tags from the old model become tags of the category that owns their system.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name = 'ticket_tag_names'
          AND column_name = 'system_id'
    ) THEN
        UPDATE ticket_tag_names n
        SET category_id = c.id
        FROM ticket_categories c
        WHERE n.system_id IS NOT NULL
          AND n.category_id IS NULL
          AND c.system_id = n.system_id;
    END IF;
END $$;

-- Old tags become global: they may repeat the same normalized name across scopes.
DELETE FROM ticket_tags
WHERE tag_id IN (
    SELECT n.id FROM ticket_tag_names n
    WHERE n.category_id IS NULL
      AND n.id <> (SELECT min(k.id) FROM ticket_tag_names k
                    WHERE k.normalized = n.normalized AND k.category_id IS NULL)
);
DELETE FROM ticket_tag_names n
WHERE n.category_id IS NULL
  AND n.id <> (SELECT min(k.id) FROM ticket_tag_names k
                WHERE k.normalized = n.normalized AND k.category_id IS NULL);

ALTER TABLE ticket_tag_names DROP CONSTRAINT IF EXISTS ticket_tag_names_category_id_fkey;
ALTER TABLE ticket_tag_names
    ADD CONSTRAINT ticket_tag_names_category_id_fkey
    FOREIGN KEY (category_id) REFERENCES ticket_categories (id) ON DELETE RESTRICT;

CREATE UNIQUE INDEX IF NOT EXISTS ticket_tag_names_global_unique
    ON ticket_tag_names (normalized) WHERE category_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ticket_tag_names_category_unique
    ON ticket_tag_names (category_id, normalized) WHERE category_id IS NOT NULL;

-- Drop the old ticket and category columns.
ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_classification_check;
ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_system_id_fkey;
DROP INDEX IF EXISTS tickets_system_id_idx;
ALTER TABLE tickets DROP COLUMN IF EXISTS system_id;

ALTER TABLE ticket_categories DROP CONSTRAINT IF EXISTS ticket_categories_system_id_fkey;
DROP INDEX IF EXISTS ticket_categories_system_id_key;
ALTER TABLE ticket_categories DROP COLUMN IF EXISTS system_id;

DROP TABLE IF EXISTS systems;

-- Classification of every ticket is its category; Development requires one with
-- the development mark.
ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_classification_check;
ALTER TABLE tickets
    ADD CONSTRAINT tickets_classification_check CHECK (category_id IS NOT NULL);

CREATE OR REPLACE FUNCTION tickets_development_category_check() RETURNS trigger AS $$
BEGIN
    IF NEW.request_type = 'development' AND NEW.category_id IS NOT NULL THEN
        IF NOT EXISTS (SELECT 1 FROM ticket_categories WHERE id = NEW.category_id AND development_only) THEN
            RAISE EXCEPTION 'a development ticket requires a development category';
        END IF;
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS tickets_development_category ON tickets;
CREATE TRIGGER tickets_development_category
    BEFORE INSERT OR UPDATE OF request_type, category_id ON tickets
    FOR EACH ROW EXECUTE FUNCTION tickets_development_category_check();

-- A category tag only points at a category with the development mark.
CREATE OR REPLACE FUNCTION ticket_tag_names_category_check() RETURNS trigger AS $$
BEGIN
    IF NEW.category_id IS NOT NULL THEN
        IF NOT EXISTS (SELECT 1 FROM ticket_categories WHERE id = NEW.category_id AND development_only) THEN
            RAISE EXCEPTION 'a category tag requires a development category';
        END IF;
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS ticket_tag_names_category ON ticket_tag_names;
CREATE TRIGGER ticket_tag_names_category
    BEFORE INSERT OR UPDATE OF category_id ON ticket_tag_names
    FOR EACH ROW EXECUTE FUNCTION ticket_tag_names_category_check();

-- A category with tickets or category tags cannot lose the development mark.
CREATE OR REPLACE FUNCTION ticket_categories_development_toggle_check() RETURNS trigger AS $$
BEGIN
    IF OLD.development_only AND NOT NEW.development_only THEN
        IF EXISTS (SELECT 1 FROM tickets WHERE category_id = OLD.id)
           OR EXISTS (SELECT 1 FROM ticket_tag_names WHERE category_id = OLD.id)
        THEN
            RAISE EXCEPTION 'a category in use cannot lose the development mark';
        END IF;
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS ticket_categories_development_toggle ON ticket_categories;
CREATE TRIGGER ticket_categories_development_toggle
    BEFORE UPDATE OF development_only ON ticket_categories
    FOR EACH ROW EXECUTE FUNCTION ticket_categories_development_toggle_check();

COMMENT ON COLUMN ticket_categories.development_only IS
    'Una categoría marcada como desarrollo no se ofrece en el alta del ticket principal de Incidente.';
COMMENT ON COLUMN ticket_tag_names.category_id IS
    'Nulo en una etiqueta global; con valor, la etiqueta solo se usa si el ticket tiene esa categoría.';
COMMENT ON COLUMN ticket_tag_names.development_only IS
    'Solo se ofrece en tickets de Desarrollo y en el trabajo interno; el principal de Incidente la ignora.';

-- ============================================================================
-- Tags belong only to categories marked as system
-- ============================================================================

-- Global tags and tags on ordinary categories disappear. The bridge rows go first so the
-- deletion is explicit even when the foreign key already cascades.
DELETE FROM ticket_tags
WHERE tag_id IN (
    SELECT n.id
    FROM ticket_tag_names n
    LEFT JOIN ticket_categories c ON c.id = n.category_id
    WHERE n.category_id IS NULL OR c.development_only IS NOT TRUE
);

DELETE FROM ticket_tag_names n
USING ticket_categories c
WHERE n.category_id IS NULL
   OR (n.category_id = c.id AND c.development_only IS NOT TRUE);

ALTER TABLE ticket_tag_names ALTER COLUMN category_id SET NOT NULL;
ALTER TABLE ticket_tag_names DROP COLUMN IF EXISTS development_only;
DROP INDEX IF EXISTS ticket_tag_names_global_unique;

CREATE OR REPLACE FUNCTION ticket_tag_names_category_check() RETURNS trigger AS $$
BEGIN
    IF NEW.category_id IS NULL THEN
        RAISE EXCEPTION 'a tag requires a category';
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM ticket_categories
        WHERE id = NEW.category_id AND development_only
    ) THEN
        RAISE EXCEPTION 'a tag requires a development category';
    END IF;

    RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS ticket_tag_names_category ON ticket_tag_names;
CREATE TRIGGER ticket_tag_names_category
    BEFORE INSERT OR UPDATE OF category_id ON ticket_tag_names
    FOR EACH ROW EXECUTE FUNCTION ticket_tag_names_category_check();

COMMENT ON COLUMN ticket_tag_names.category_id IS
    'The system category that owns the tag. Every tag has one; there are no global tags.';

-- The institutional color is no longer configurable: themes carry their own fixed accent.
ALTER TABLE installation_settings DROP COLUMN IF EXISTS primary_color;
