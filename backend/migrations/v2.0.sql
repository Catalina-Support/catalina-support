-- Version 2.0 adds the Kanban board, user stories for Development tickets and their signed PDF
-- evidence. The board still reads and moves through the tickets module; the story tables are owned
-- by that module and store only the documentation and signature evidence.

CREATE INDEX IF NOT EXISTS tickets_board_scope_idx
    ON tickets (request_type, state, updated_at DESC);

CREATE INDEX IF NOT EXISTS internal_tickets_board_scope_idx
    ON internal_tickets (state, updated_at DESC);

COMMENT ON INDEX tickets_board_scope_idx IS
    'Kanban: Development main tickets by state, newest first.';
COMMENT ON INDEX internal_tickets_board_scope_idx IS
    'Kanban: internal Incident tickets by state, newest first.';


-- User stories are children of Development main tickets. They are not a second ticket editor: the
-- content is plain text, and a story becomes locked while it has any current signature.
CREATE TABLE IF NOT EXISTS ticket_stories (
    id                  bigserial   PRIMARY KEY,
    ticket_id           bigint      NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    sequence            integer     NOT NULL,
    title               text        NOT NULL,
    role                text        NOT NULL DEFAULT '',
    want                text        NOT NULL DEFAULT '',
    reason              text        NOT NULL DEFAULT '',
    acceptance_criteria text        NOT NULL DEFAULT '',
    done                boolean     NOT NULL DEFAULT false,
    -- The factory account is not in `users`; a null actor means the administrator without a row.
    created_by_id       bigint      REFERENCES users (id) ON DELETE SET NULL,
    updated_by_id       bigint      REFERENCES users (id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ticket_stories_title_not_empty CHECK (btrim(title) <> ''),
    CONSTRAINT ticket_stories_sequence_positive CHECK (sequence > 0)
);

-- The initial version of a story used a free-form `description`. Existing development databases
-- receive the structured fields and lose that old column; fresh databases already have the new
-- columns from the CREATE above.
ALTER TABLE ticket_stories ADD COLUMN IF NOT EXISTS role text NOT NULL DEFAULT '';
ALTER TABLE ticket_stories ADD COLUMN IF NOT EXISTS want text NOT NULL DEFAULT '';
ALTER TABLE ticket_stories ADD COLUMN IF NOT EXISTS reason text NOT NULL DEFAULT '';
ALTER TABLE ticket_stories DROP COLUMN IF EXISTS description;

-- Every story receives a per-ticket sequence. Existing rows are numbered in insertion order.
ALTER TABLE ticket_stories ADD COLUMN IF NOT EXISTS sequence integer;
WITH numbered_stories AS (
    SELECT id, row_number() OVER (PARTITION BY ticket_id ORDER BY id) AS next_sequence
    FROM ticket_stories
    WHERE sequence IS NULL
)
UPDATE ticket_stories s
SET sequence = n.next_sequence
FROM numbered_stories n
WHERE s.id = n.id;
ALTER TABLE ticket_stories ALTER COLUMN sequence SET NOT NULL;
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'ticket_stories_sequence_positive'
    ) THEN
        ALTER TABLE ticket_stories ADD CONSTRAINT ticket_stories_sequence_positive CHECK (sequence > 0);
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS ticket_stories_ticket_sequence_idx
    ON ticket_stories (ticket_id, sequence);
CREATE INDEX IF NOT EXISTS ticket_stories_ticket_idx
    ON ticket_stories (ticket_id, id);

-- The counter is independent of the rows: deleting an unsigned story does not reuse its code.
CREATE TABLE IF NOT EXISTS ticket_story_counters (
    ticket_id       bigint  PRIMARY KEY REFERENCES tickets (id) ON DELETE CASCADE,
    last_sequence   integer NOT NULL DEFAULT 0,
    CONSTRAINT ticket_story_counters_positive CHECK (last_sequence >= 0)
);
INSERT INTO ticket_story_counters (ticket_id, last_sequence)
SELECT ticket_id, MAX(sequence) FROM ticket_stories GROUP BY ticket_id
ON CONFLICT (ticket_id) DO UPDATE SET
    last_sequence = GREATEST(ticket_story_counters.last_sequence, EXCLUDED.last_sequence);

COMMENT ON TABLE ticket_stories IS
    'User stories for Development tickets. Content is locked while any current signature exists.';

-- One version of the generated PDF. A new version is created after a full administrative
-- revocation, so the previously signed PDFs remain as evidence.
CREATE TABLE IF NOT EXISTS ticket_story_documents (
    id                      bigserial   PRIMARY KEY,
    story_id                bigint      NOT NULL REFERENCES ticket_stories (id) ON DELETE RESTRICT,
    version                 integer     NOT NULL,
    content_snapshot        jsonb       NOT NULL,
    content_hash            char(64)    NOT NULL,
    base_pdf_stored_name    text        NOT NULL UNIQUE,
    base_pdf_hash           char(64)    NOT NULL,
    -- 1-based page that carries the two signature areas; the page count depends on the story.
    signature_page          integer     NOT NULL,
    -- Top of the signature area in fpdf millimetres from the page top; it follows the story body.
    signature_top           double precision NOT NULL DEFAULT 90.0,
    created_at              timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ticket_story_documents_version_unique UNIQUE (story_id, version),
    CONSTRAINT ticket_story_documents_version_positive CHECK (version > 0),
    CONSTRAINT ticket_story_documents_page_positive CHECK (signature_page > 0)
);

-- Documents created before the signature area followed the story body keep the old fixed position.
ALTER TABLE ticket_story_documents ADD COLUMN IF NOT EXISTS signature_top double precision NOT NULL DEFAULT 90.0;

CREATE INDEX IF NOT EXISTS ticket_story_documents_story_idx
    ON ticket_story_documents (story_id, version DESC);

COMMENT ON TABLE ticket_story_documents IS
    'PDF document versions generated for a user story, with the content snapshot that was signed.';

-- Each signature stores the cumulative PDF as of that signature. The second signature embeds the
-- first one and is applied incrementally. The QR is part of the signature appearance.
CREATE TABLE IF NOT EXISTS ticket_story_signatures (
    id                      bigserial   PRIMARY KEY,
    document_id             bigint      NOT NULL REFERENCES ticket_story_documents (id) ON DELETE RESTRICT,
    signer_id               bigint      NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    signer_role             text        NOT NULL,
    certificate_subject     text        NOT NULL,
    certificate_issuer      text        NOT NULL,
    certificate_serial      text        NOT NULL,
    certificate_thumbprint  text        NOT NULL,
    certificate_valid_from  timestamptz NOT NULL,
    certificate_valid_to    timestamptz NOT NULL,
    signed_pdf_stored_name  text        NOT NULL UNIQUE,
    signed_pdf_hash         char(64)    NOT NULL,
    signed_at               timestamptz NOT NULL,
    revoked_at              timestamptz,
    revoked_by_id           bigint      REFERENCES users (id) ON DELETE SET NULL,
    revocation_comment      text,
    CONSTRAINT ticket_story_signatures_role_check CHECK (signer_role IN ('requester', 'developer')),
    CONSTRAINT ticket_story_signatures_revocation_check CHECK (
        (revoked_at IS NULL AND revoked_by_id IS NULL AND revocation_comment IS NULL)
        OR (
            revoked_at IS NOT NULL
            AND revocation_comment IS NOT NULL
            AND btrim(revocation_comment) <> ''
        )
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS ticket_story_signatures_current_role_idx
    ON ticket_story_signatures (document_id, signer_role)
    WHERE revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS ticket_story_signatures_document_idx
    ON ticket_story_signatures (document_id, signed_at);

COMMENT ON TABLE ticket_story_signatures IS
    'PDF signatures for user stories. Revoked rows remain, with their comment and signed PDF.';

-- Comment notices, version 2.0. The public template is new; the private template keeps its key
-- and recipient logic, but now carries the comment text. Factory text changes are applied only
-- where the current text still matches the previous factory text, so administrator customizations
-- are preserved.
INSERT INTO mail_templates (key, language, subject, body, default_subject, default_body) VALUES
('ticket.commented', 'es',
 'Nuevo comentario en {{number}}',
 '<p>{{author}} comentó en el ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><div style="white-space: pre-line">{{comment}}</div><p><a href="{{link}}">Abrir el ticket</a></p>',
 'Nuevo comentario en {{number}}',
 '<p>{{author}} comentó en el ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><div style="white-space: pre-line">{{comment}}</div><p><a href="{{link}}">Abrir el ticket</a></p>'),
('ticket.commented', 'en',
 'New comment on {{number}}',
 '<p>{{author}} added a comment to ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><div style="white-space: pre-line">{{comment}}</div><p><a href="{{link}}">Open the ticket</a></p>',
 'New comment on {{number}}',
 '<p>{{author}} added a comment to ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><div style="white-space: pre-line">{{comment}}</div><p><a href="{{link}}">Open the ticket</a></p>')
ON CONFLICT (key, language) DO NOTHING;

UPDATE mail_templates
SET body = '<p>{{author}} añadió un comentario privado en el ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><div style="white-space: pre-line">{{comment}}</div><p><a href="{{link}}">Abrir el ticket</a></p>',
    updated_at = now()
WHERE key = 'ticket.privateComment'
  AND language = 'es'
  AND body = '<p>{{author}} añadió un comentario privado en el ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p><a href="{{link}}">Abrir el ticket</a></p>';

UPDATE mail_templates
SET body = '<p>{{author}} added a private comment to ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><div style="white-space: pre-line">{{comment}}</div><p><a href="{{link}}">Open the ticket</a></p>',
    updated_at = now()
WHERE key = 'ticket.privateComment'
  AND language = 'en'
  AND body = '<p>{{author}} added a private comment to ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><p><a href="{{link}}">Open the ticket</a></p>';

UPDATE mail_templates
SET default_body = '<p>{{author}} añadió un comentario privado en el ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><div style="white-space: pre-line">{{comment}}</div><p><a href="{{link}}">Abrir el ticket</a></p>'
WHERE key = 'ticket.privateComment' AND language = 'es';

UPDATE mail_templates
SET default_body = '<p>{{author}} added a private comment to ticket <strong>{{number}}</strong>.</p><p>{{subject}}</p><div style="white-space: pre-line">{{comment}}</div><p><a href="{{link}}">Open the ticket</a></p>'
WHERE key = 'ticket.privateComment' AND language = 'en';
