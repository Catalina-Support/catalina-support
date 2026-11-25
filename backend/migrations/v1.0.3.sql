-- ============================================================================
-- v1.0.3 — la visibilidad de un comentario deja historial
--
-- Cambiar un comentario de público a privado —o al revés— escribe una entrada
-- `comment_visibility_changed` en `ticket_history`. La restricción de eventos de `v1.0.0.sql` no
-- incluía ese evento, así que PostgreSQL abortaba la transacción con un error de comprobación y la
-- pantalla recibía un 500 genérico.
--
-- Se vuelve a poner la lista completa de eventos, con el nuevo al final. El archivo es idempotente:
-- se puede aplicar dos veces y no reescribe las versiones anteriores.
--
-- docs/modules/tickets.md, secciones 23 y 30.
-- ============================================================================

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
            'comment_visibility_changed'
        )
    );

COMMENT ON COLUMN ticket_history.event IS
    'El hecho que ocurrió. Incluye comment_visibility_changed desde la 1.0.3 para auditar el paso entre público y privado.';
