-- ============================================================================
-- v1.1.0 — dos tipos de solicitud y reclasificación con número nuevo
--
-- `request_type` separa Incidente y Desarrollo. La numeración es independiente por tipo y año.
-- El Desarrollo no usa ticket interno: es un principal con su propia política de estados.
-- La reclasificación de un ticket crea otra fila enlazada con previous_ticket_id; el ticket viejo
-- conserva su número y se cierra como reclasificado.
--
-- docs/flujo_incidente.md, docs/flujo_desarrollo.md y docs/modules/tickets.md.
-- ============================================================================

CREATE TABLE IF NOT EXISTS ticket_types (
    code       text        PRIMARY KEY,
    prefix     text        NOT NULL UNIQUE,
    active     boolean     NOT NULL DEFAULT true,
    is_default boolean     NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ticket_types_code_check CHECK (code IN ('incidente', 'desarrollo')),
    CONSTRAINT ticket_types_prefix_check CHECK (prefix ~ '^[A-Z0-9]{2,8}$' AND prefix <> 'INT')
);

INSERT INTO ticket_types (code, prefix, active, is_default)
SELECT 'incidente', COALESCE((SELECT number_prefix FROM ticket_settings WHERE id = 1), 'IN'), true, true
ON CONFLICT (code) DO NOTHING;

INSERT INTO ticket_types (code, prefix, active, is_default)
VALUES ('desarrollo', 'DEV', true, false)
ON CONFLICT (code) DO NOTHING;

-- No puede haber dos tipos predeterminados.
CREATE UNIQUE INDEX IF NOT EXISTS ticket_types_one_default_idx
    ON ticket_types (is_default) WHERE is_default;

ALTER TABLE tickets ADD COLUMN IF NOT EXISTS request_type text NOT NULL DEFAULT 'incidente';
ALTER TABLE tickets ADD COLUMN IF NOT EXISTS previous_ticket_id bigint;
UPDATE tickets SET request_type = 'incidente' WHERE request_type IS NULL OR request_type = '';

ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_request_type_fkey;
ALTER TABLE tickets
    ADD CONSTRAINT tickets_request_type_fkey FOREIGN KEY (request_type)
    REFERENCES ticket_types (code) ON DELETE RESTRICT;

ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_previous_ticket_id_fkey;
ALTER TABLE tickets
    ADD CONSTRAINT tickets_previous_ticket_id_fkey FOREIGN KEY (previous_ticket_id)
    REFERENCES tickets (id) ON DELETE SET NULL;

-- Un ticket anterior sólo puede tener un reemplazo.
CREATE UNIQUE INDEX IF NOT EXISTS tickets_previous_ticket_id_idx
    ON tickets (previous_ticket_id) WHERE previous_ticket_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS tickets_request_type_idx ON tickets (request_type);

-- La numeración era global por año; ahora es independiente por tipo y año.
ALTER TABLE ticket_number_counters ADD COLUMN IF NOT EXISTS ticket_type text NOT NULL DEFAULT 'incidente';
ALTER TABLE ticket_number_counters DROP CONSTRAINT IF EXISTS ticket_number_counters_pkey;
ALTER TABLE ticket_number_counters
    ADD CONSTRAINT ticket_number_counters_pkey PRIMARY KEY (ticket_type, year);
ALTER TABLE ticket_number_counters DROP CONSTRAINT IF EXISTS ticket_number_counters_type_fkey;
ALTER TABLE ticket_number_counters
    ADD CONSTRAINT ticket_number_counters_type_fkey FOREIGN KEY (ticket_type)
    REFERENCES ticket_types (code) ON DELETE RESTRICT;

-- `IN-2026-0001` y `DEV-2026-0001` comparten año y secuencia, pero no tipo.
ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_number_year_number_seq_key;
ALTER TABLE tickets
    ADD CONSTRAINT tickets_request_type_year_seq_key UNIQUE (request_type, number_year, number_seq);

-- Resultado del interno que se cierra porque el principal se reclasifica.
ALTER TABLE internal_tickets DROP CONSTRAINT IF EXISTS internal_tickets_resolution_kind_check;
ALTER TABLE internal_tickets
    ADD CONSTRAINT internal_tickets_resolution_kind_check CHECK (
        resolution_kind IS NULL
        OR resolution_kind IN ('trabajo', 'devuelto', 'cierre_principal', 'reclasificado')
    );

ALTER TABLE ticket_history DROP CONSTRAINT IF EXISTS ticket_history_event_check;
ALTER TABLE ticket_history
    ADD CONSTRAINT ticket_history_event_check CHECK (
        event IN (
            'creado',
            'editado',
            'asignado',
            'estado',
            'escalado',
            'resuelto',
            'cerrado',
            'reabierto',
            'observador',
            'observador_anadido',
            'prioridad',
            'comment_visibility_changed',
            'devuelto',
            'reclasificado',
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
