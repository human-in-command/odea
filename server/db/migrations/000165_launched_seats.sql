-- A session launched by the holder of a seat, without a planned seat of its own, is kept
-- with the crew and the seat it counts for (#1855, ADR 0006).
-- Additive, idempotent, single transaction. No existing row is read or changed.

ALTER TABLE seat_holds
    ADD COLUMN IF NOT EXISTS counts_for_key TEXT
        CHECK (counts_for_key IS NULL OR length(counts_for_key) BETWEEN 1 AND 40);

ALTER TABLE seat_holds
    ALTER COLUMN seat_key DROP NOT NULL;

ALTER TABLE seat_holds
    DROP CONSTRAINT IF EXISTS seat_holds_seat_or_counts_for_check;

ALTER TABLE seat_holds
    ADD CONSTRAINT seat_holds_seat_or_counts_for_check
        CHECK (num_nonnulls(seat_key, counts_for_key) = 1);
