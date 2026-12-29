-- Add closed_without_answer terminal state columns and constraints to request_statuses (#2993).
-- Additive, idempotent, single-transaction safe.

ALTER TABLE request_statuses
    ADD COLUMN IF NOT EXISTS closed_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS closed_cause TEXT;

DO $$
BEGIN
    ALTER TABLE request_statuses
        ADD CONSTRAINT chk_request_statuses_closed_cause
        CHECK (closed_cause IS NULL OR closed_cause IN ('left_thread', 'session_ended'));
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

DO $$
BEGIN
    ALTER TABLE request_statuses
        ADD CONSTRAINT chk_request_statuses_closed_pair
        CHECK ((closed_at IS NULL) = (closed_cause IS NULL));
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

DO $$
BEGIN
    ALTER TABLE request_statuses
        ADD CONSTRAINT chk_request_statuses_done_or_closed
        CHECK (NOT (done_at IS NOT NULL AND closed_at IS NOT NULL));
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_indexes
        WHERE schemaname = 'public'
          AND tablename = 'request_statuses'
          AND indexname = 'ix_request_statuses_pending'
          AND indexdef NOT LIKE '%closed_at IS NULL%'
    ) THEN
        DROP INDEX ix_request_statuses_pending;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS ix_request_statuses_pending
    ON request_statuses (agent_id, session_id)
    WHERE done_at IS NULL AND closed_at IS NULL;
