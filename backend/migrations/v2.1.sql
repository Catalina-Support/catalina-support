-- Version 2.1 adds quick actions to the Kanban board.
--
-- No table, column, index, constraint or data change is required: the quick actions delegate to
-- the tickets service that already exists. This file records the application and schema version;
-- the project keeps one migration file per FEATURE.PATCH version.
SELECT 1;
