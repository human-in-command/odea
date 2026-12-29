-- Support per-person answers on multi-recipient human questions (#2961):
-- - messages.answer_mode ('any' default preserves existing behavior; 'each' waits
--   for every addressed person independently).
-- - request_statuses per-recipient answer fields and left_at marker so each person's
--   answer is kept with its author and timestamp, and leaving a thread unblocks
--   an open question cleanly.
-- Additive, idempotent, single-transaction safe.

ALTER TABLE messages
    ADD COLUMN IF NOT EXISTS answer_mode TEXT NOT NULL DEFAULT 'any';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'messages_answer_mode_check'
          AND conrelid = 'messages'::regclass
    ) THEN
        ALTER TABLE messages
            ADD CONSTRAINT messages_answer_mode_check
            CHECK (answer_mode IN ('any', 'each'));
    END IF;
END $$;

ALTER TABLE request_statuses
    ADD COLUMN IF NOT EXISTS answer_options JSONB;

ALTER TABLE request_statuses
    ADD COLUMN IF NOT EXISTS answer_text TEXT;

ALTER TABLE request_statuses
    ADD COLUMN IF NOT EXISTS answered_at TIMESTAMPTZ;

ALTER TABLE request_statuses
    ADD COLUMN IF NOT EXISTS left_at TIMESTAMPTZ;

-- Backfill already-answered single-answer questions onto the answering recipient's
-- request_statuses row. Encrypted message answer_text (content_key_id IS NOT NULL)
-- is not copied across table encryption scopes.
UPDATE request_statuses rs
SET answer_options = COALESCE(rs.answer_options, m.answer_options),
    answer_text = COALESCE(rs.answer_text, CASE WHEN m.content_key_id IS NULL THEN m.answer_text END),
    answered_at = COALESCE(rs.answered_at, m.answered_at)
FROM messages m
WHERE rs.message_id = m.id
  AND rs.agent_id = m.answered_by
  AND m.kind = 'request'
  AND m.answered_at IS NOT NULL
  AND rs.answered_at IS NULL;
