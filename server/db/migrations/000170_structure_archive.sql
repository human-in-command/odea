-- The owner archives a structure and may restore it: it leaves the list and nothing
-- is erased. Both gestures are kept with the changes of the structure (#3564).
-- Additive, idempotent, single transaction. No existing row is read or changed.

ALTER TABLE structures
    ADD COLUMN IF NOT EXISTS archived_at TIMESTAMPTZ;

ALTER TABLE structure_changes
    DROP CONSTRAINT IF EXISTS structure_changes_gesture_check;
ALTER TABLE structure_changes
    ADD CONSTRAINT structure_changes_gesture_check
    CHECK (gesture IN ('install', 'edit_draft', 'validate', 'replace', 'remove', 'switch_mode', 'archive', 'restore'));
