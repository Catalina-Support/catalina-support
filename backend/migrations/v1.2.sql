-- Version 1.2 adds the pure Administrator to the roles assignable from the application.
-- The role was already understood by the application, but the original table constraint
-- (written for version 1.0) only admitted user, support and development.
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users
    ADD CONSTRAINT users_role_check CHECK (role IN ('user', 'support', 'development', 'administrator'));
