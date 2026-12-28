-- Schema hygiene (#2917):
-- 1. Add the 5 missing foreign keys as NOT VALID and validate each one only
--    when zero orphan rows exist (never delete any orphan row).
-- 2. Drop the 7 strictly redundant or dead indexes.
-- Note: empty/dead tables and columns are intentionally kept until 2.0.

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_user_level_overrides_owner_user'
    ) THEN
        ALTER TABLE user_level_overrides
            ADD CONSTRAINT fk_user_level_overrides_owner_user
            FOREIGN KEY (owner_user_id) REFERENCES users (id) ON DELETE CASCADE NOT VALID;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_user_level_model_choices_owner_user'
    ) THEN
        ALTER TABLE user_level_model_choices
            ADD CONSTRAINT fk_user_level_model_choices_owner_user
            FOREIGN KEY (owner_user_id) REFERENCES users (id) ON DELETE CASCADE NOT VALID;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_user_hidden_newer_models_owner_user'
    ) THEN
        ALTER TABLE user_hidden_newer_models
            ADD CONSTRAINT fk_user_hidden_newer_models_owner_user
            FOREIGN KEY (owner_user_id) REFERENCES users (id) ON DELETE CASCADE NOT VALID;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_user_quota_level_model_choices_owner_user'
    ) THEN
        ALTER TABLE user_quota_level_model_choices
            ADD CONSTRAINT fk_user_quota_level_model_choices_owner_user
            FOREIGN KEY (owner_user_id) REFERENCES users (id) ON DELETE CASCADE NOT VALID;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_handoffs_note_signal_bc'
    ) THEN
        ALTER TABLE handoffs
            ADD CONSTRAINT fk_handoffs_note_signal_bc
            FOREIGN KEY (note_signal_bc_id) REFERENCES breadcrumbs (id) ON DELETE SET NULL NOT VALID;
    END IF;

    IF EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fk_user_level_overrides_owner_user' AND NOT convalidated
    ) AND NOT EXISTS (
        SELECT 1 FROM user_level_overrides t
        LEFT JOIN users u ON u.id = t.owner_user_id
        WHERE t.owner_user_id IS NOT NULL AND u.id IS NULL
    ) THEN
        ALTER TABLE user_level_overrides
            VALIDATE CONSTRAINT fk_user_level_overrides_owner_user;
    END IF;

    IF EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fk_user_level_model_choices_owner_user' AND NOT convalidated
    ) AND NOT EXISTS (
        SELECT 1 FROM user_level_model_choices t
        LEFT JOIN users u ON u.id = t.owner_user_id
        WHERE t.owner_user_id IS NOT NULL AND u.id IS NULL
    ) THEN
        ALTER TABLE user_level_model_choices
            VALIDATE CONSTRAINT fk_user_level_model_choices_owner_user;
    END IF;

    IF EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fk_user_hidden_newer_models_owner_user' AND NOT convalidated
    ) AND NOT EXISTS (
        SELECT 1 FROM user_hidden_newer_models t
        LEFT JOIN users u ON u.id = t.owner_user_id
        WHERE t.owner_user_id IS NOT NULL AND u.id IS NULL
    ) THEN
        ALTER TABLE user_hidden_newer_models
            VALIDATE CONSTRAINT fk_user_hidden_newer_models_owner_user;
    END IF;

    IF EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fk_user_quota_level_model_choices_owner_user' AND NOT convalidated
    ) AND NOT EXISTS (
        SELECT 1 FROM user_quota_level_model_choices t
        LEFT JOIN users u ON u.id = t.owner_user_id
        WHERE t.owner_user_id IS NOT NULL AND u.id IS NULL
    ) THEN
        ALTER TABLE user_quota_level_model_choices
            VALIDATE CONSTRAINT fk_user_quota_level_model_choices_owner_user;
    END IF;

    IF EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fk_handoffs_note_signal_bc' AND NOT convalidated
    ) AND NOT EXISTS (
        SELECT 1 FROM handoffs t
        LEFT JOIN breadcrumbs b ON b.id = t.note_signal_bc_id
        WHERE t.note_signal_bc_id IS NOT NULL AND b.id IS NULL
    ) THEN
        ALTER TABLE handoffs
            VALIDATE CONSTRAINT fk_handoffs_note_signal_bc;
    END IF;
END
$$;

DROP INDEX IF EXISTS ix_repository_sheet_versions_repo;
DROP INDEX IF EXISTS ix_forge_aliases_owner;
DROP INDEX IF EXISTS ix_thread_sheet_visibility_thread;
DROP INDEX IF EXISTS idx_user_level_model_choices_owner;
DROP INDEX IF EXISTS idx_user_level_overrides_owner;
DROP INDEX IF EXISTS ix_repository_sheet_versions_search;
DROP INDEX IF EXISTS ux_thread_steps_in_progress;
