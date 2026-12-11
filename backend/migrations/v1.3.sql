-- Version 1.3 adds the configuration of Development tickets: whether they are assigned
-- automatically and who receives the creation notice. The values preserve the previous
-- behaviour (round-robin assignment and the whole Development team).
ALTER TABLE ticket_settings
    ADD COLUMN IF NOT EXISTS development_assignment text NOT NULL DEFAULT 'round_robin';
ALTER TABLE ticket_settings
    ADD COLUMN IF NOT EXISTS development_notification text NOT NULL DEFAULT 'whole_team';

ALTER TABLE ticket_settings DROP CONSTRAINT IF EXISTS ticket_settings_assignment_check;
ALTER TABLE ticket_settings
    ADD CONSTRAINT ticket_settings_assignment_check CHECK (
        main_assignment IN ('none', 'round_robin')
        AND internal_assignment IN ('none', 'round_robin')
        AND development_assignment IN ('none', 'round_robin')
    );

ALTER TABLE ticket_settings DROP CONSTRAINT IF EXISTS ticket_settings_notification_check;
ALTER TABLE ticket_settings
    ADD CONSTRAINT ticket_settings_notification_check CHECK (
        main_notification IN ('nobody', 'whole_team', 'assignee')
        AND internal_notification IN ('nobody', 'whole_team', 'assignee')
        AND development_notification IN ('nobody', 'whole_team', 'assignee')
    );

ALTER TABLE ticket_settings DROP CONSTRAINT IF EXISTS ticket_settings_notification_needs_assignment;
ALTER TABLE ticket_settings
    ADD CONSTRAINT ticket_settings_notification_needs_assignment CHECK (
        (main_assignment = 'round_robin' OR main_notification <> 'assignee')
        AND (internal_assignment = 'round_robin' OR internal_notification <> 'assignee')
        AND (development_assignment = 'round_robin' OR development_notification <> 'assignee')
    );

COMMENT ON TABLE ticket_settings IS
    'The numbering prefix and the assignment and notification settings for each ticket type.';
