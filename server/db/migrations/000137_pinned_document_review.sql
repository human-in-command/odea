-- Freshness of pinned documents (#3226): when a pin of a thread was last
-- confirmed still valid. Edits are read from blocks.updated_at, not copied here.
-- Existing pins start from their latest block update or their pin time.
-- Additive migration: single-transaction safe and idempotent.
-- To go back: ALTER TABLE deck_threads DROP COLUMN reviewed_at;

ALTER TABLE deck_threads ADD COLUMN IF NOT EXISTS reviewed_at TIMESTAMPTZ;

UPDATE deck_threads dt
SET reviewed_at = GREATEST(
    dt.pinned_at,
    (SELECT MAX(b.updated_at) FROM blocks b WHERE b.deck_id = dt.deck_id)
)
WHERE dt.pinned_at IS NOT NULL
  AND dt.reviewed_at IS NULL;
