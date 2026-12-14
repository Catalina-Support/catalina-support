-- Version 2.0 adds the Kanban board. It does not add tables or columns: the board reads and moves
-- through the tickets module. These indexes support its per-family, per-state and recent-closed
-- queries.

CREATE INDEX IF NOT EXISTS tickets_board_scope_idx
    ON tickets (request_type, state, updated_at DESC);

CREATE INDEX IF NOT EXISTS internal_tickets_board_scope_idx
    ON internal_tickets (state, updated_at DESC);

COMMENT ON INDEX tickets_board_scope_idx IS
    'Kanban: Development main tickets by state, newest first.';
COMMENT ON INDEX internal_tickets_board_scope_idx IS
    'Kanban: internal Incident tickets by state, newest first.';
