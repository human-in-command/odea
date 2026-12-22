-- Local proof of a declared project folder (#1554): an opaque, connector-made
-- identity of the folder on its machine (device and inode, or volume serial and
-- file index), so a moved folder is recognised as the same one and a different
-- folder is never mistaken for it.
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.
-- Pre-existing rows keep NULL (unproven, never guessed or rewritten).

ALTER TABLE repository_presences
    ADD COLUMN IF NOT EXISTS local_proof TEXT;

ALTER TABLE repository_presences
    DROP CONSTRAINT IF EXISTS repository_presences_local_proof_check;

ALTER TABLE repository_presences
    ADD CONSTRAINT repository_presences_local_proof_check
    CHECK (local_proof IS NULL OR length(local_proof) BETWEEN 1 AND 200);
