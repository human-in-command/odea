-- Allow endless plan wake-ups (ends_at NULL) and let a wake-up target chosen seats
-- of a crew or a session lineage instead of the whole thread (#3008).
-- Additive, idempotent, single transaction. No existing row is read or changed.

ALTER TABLE wakeups
    ALTER COLUMN ends_at DROP NOT NULL;

DO $$
DECLARE
    cname TEXT;
BEGIN
    FOR cname IN
        SELECT c.conname
        FROM pg_constraint c
        WHERE c.conrelid = 'wakeups'::regclass
          AND c.contype = 'c'
          AND pg_get_constraintdef(c.oid) LIKE '%ends_at%'
          AND pg_get_constraintdef(c.oid) LIKE '%first_fire_at%'
          AND c.conname <> 'wakeups_ends_at_after_first_fire_check'
    LOOP
        EXECUTE format('ALTER TABLE wakeups DROP CONSTRAINT IF EXISTS %I', cname);
    END LOOP;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'wakeups'::regclass
          AND conname = 'wakeups_ends_at_after_first_fire_check'
    ) THEN
        ALTER TABLE wakeups
            ADD CONSTRAINT wakeups_ends_at_after_first_fire_check
            CHECK (ends_at IS NULL OR ends_at >= first_fire_at);
    END IF;
END $$;

ALTER TABLE wakeups
    ADD COLUMN IF NOT EXISTS target_crew_id    BIGINT REFERENCES crews(id),
    ADD COLUMN IF NOT EXISTS target_seats      TEXT[],
    ADD COLUMN IF NOT EXISTS target_lineage_id BIGINT REFERENCES session_lineages(id);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'wakeups'::regclass
          AND conname = 'wakeups_target_exclusive_check'
    ) THEN
        ALTER TABLE wakeups
            ADD CONSTRAINT wakeups_target_exclusive_check
            CHECK (target_seats IS NULL OR target_lineage_id IS NULL);
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'wakeups'::regclass
          AND conname = 'wakeups_target_seats_crew_check'
    ) THEN
        ALTER TABLE wakeups
            ADD CONSTRAINT wakeups_target_seats_crew_check
            CHECK (
                (target_seats IS NULL AND target_crew_id IS NULL)
                OR (target_seats IS NOT NULL AND target_crew_id IS NOT NULL AND cardinality(target_seats) > 0)
            );
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS ix_wakeups_target_crew
    ON wakeups (target_crew_id)
    WHERE target_crew_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_wakeups_target_lineage
    ON wakeups (target_lineage_id)
    WHERE target_lineage_id IS NOT NULL;
