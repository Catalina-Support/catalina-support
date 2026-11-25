-- ============================================================================
-- v1.0.4 — el interno termina en resuelto y el cierre es compartido
--
-- El ticket interno deja de tener un cierre propio: sus estados son nuevo, en progreso, en espera
-- y resuelto. El cierre del principal marca `internal_tickets.closed_at` y la API presenta el
-- interno como cerrado, pero en la tabla sigue siendo `resuelto`.
--
-- La resolución del interno distingue su resultado:
--   trabajo         — Desarrollo lo resolvió.
--   devuelto        — «No es un cambio de código»: vuelve a Soporte.
--   cierre_principal— Se resolvió al resolver el principal.
--
-- Los internos que ya estaban en `cerrado` se convierten a `resuelto`. Si el principal ya estaba
-- cerrado conservan/reciben `closed_at`; si no, se quedan como resueltos abiertos.
--
-- docs/modules/tickets.md, secciones 3.1 y 3.2.
-- ============================================================================

ALTER TABLE internal_tickets ADD COLUMN IF NOT EXISTS resolution_kind text;

UPDATE internal_tickets i
SET state = 'resuelto',
    resolution_kind = COALESCE(
        i.resolution_kind,
        CASE WHEN i.resolved_at IS NOT NULL THEN 'trabajo' ELSE 'devuelto' END
    ),
    closed_at = CASE
        WHEN EXISTS (
            SELECT 1 FROM tickets t WHERE t.id = i.ticket_id AND t.state = 'cerrado'
        ) THEN COALESCE(i.closed_at, i.updated_at)
        ELSE NULL
    END
WHERE i.state = 'cerrado';

UPDATE internal_tickets
SET resolution_kind = 'trabajo'
WHERE state = 'resuelto' AND resolution_kind IS NULL;

ALTER TABLE internal_tickets DROP CONSTRAINT IF EXISTS internal_tickets_state_check;
ALTER TABLE internal_tickets
    ADD CONSTRAINT internal_tickets_state_check CHECK (
        state IN ('nuevo', 'en progreso', 'en espera', 'resuelto')
    );

ALTER TABLE internal_tickets DROP CONSTRAINT IF EXISTS internal_tickets_resolution_kind_check;
ALTER TABLE internal_tickets
    ADD CONSTRAINT internal_tickets_resolution_kind_check CHECK (
        resolution_kind IS NULL
        OR resolution_kind IN ('trabajo', 'devuelto', 'cierre_principal')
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
            'devuelto'
        )
    );
