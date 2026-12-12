-- Version 1.4 adds the `assigned` state: the ticket has a responsible person but work has not
-- started. It applies to the main ticket, the internal ticket and the Development ticket.
--
-- Existing `new` tickets with an assignee are backfilled: the previous code left them in `new`
-- after an automatic or manual assignment.

ALTER TABLE tickets DROP CONSTRAINT IF EXISTS tickets_state_check;
ALTER TABLE tickets
    ADD CONSTRAINT tickets_state_check CHECK (
        state IN ('new', 'assigned', 'in_progress', 'waiting', 'escalated', 'resolved', 'closed')
    );

ALTER TABLE internal_tickets DROP CONSTRAINT IF EXISTS internal_tickets_state_check;
ALTER TABLE internal_tickets
    ADD CONSTRAINT internal_tickets_state_check CHECK (
        state IN ('new', 'assigned', 'in_progress', 'waiting', 'resolved')
    );

UPDATE tickets
SET state = 'assigned'
WHERE state = 'new' AND assignee_id IS NOT NULL;

UPDATE internal_tickets
SET state = 'assigned'
WHERE state = 'new' AND assignee_id IS NOT NULL;

COMMENT ON TABLE tickets IS
    'Los tickets principales. La API se dirige por `number`, nunca por `id`.';
COMMENT ON TABLE internal_tickets IS
    'Los tickets internos, uno por principal. Su contenido es el motivo del escalado: lo demás se lee del principal.';
