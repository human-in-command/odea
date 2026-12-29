ALTER TABLE actions
    ADD COLUMN IF NOT EXISTS launched_from_thread_id BIGINT GENERATED ALWAYS AS (
        CASE WHEN jsonb_typeof(parameters->'origin_thread_id') = 'number'
             THEN (parameters->>'origin_thread_id')::bigint END
    ) STORED REFERENCES threads(id);

CREATE INDEX IF NOT EXISTS ix_actions_launched_from_thread
    ON actions (launched_from_thread_id)
    WHERE launched_from_thread_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_sessions_relaunch_of
    ON sessions (relaunch_of)
    WHERE relaunch_of IS NOT NULL;
