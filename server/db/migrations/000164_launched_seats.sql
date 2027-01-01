-- A session launched by the holder of a seat, without a planned seat of its own, is kept
-- with the crew and the seat that launched it (#1855, ADR 0006).
-- Additive, idempotent, single transaction. No existing row is read or changed.

ALTER TABLE seat_holds
    ADD COLUMN IF NOT EXISTS launched_by_key TEXT
        CHECK (launched_by_key IS NULL OR length(launched_by_key) BETWEEN 1 AND 40);

ALTER TABLE seat_holds
    ALTER COLUMN seat_key DROP NOT NULL;

ALTER TABLE seat_holds
    DROP CONSTRAINT IF EXISTS seat_holds_seat_or_launcher_check;

ALTER TABLE seat_holds
    ADD CONSTRAINT seat_holds_seat_or_launcher_check
        CHECK (seat_key IS NOT NULL OR launched_by_key IS NOT NULL);
