-- The kind of an account (ADR 0004, #2585): a person, or an administration
-- account that only runs the installation. Existing accounts are persons.
-- The e-mail address stays required for a person, optional for administration.
-- Additive migration: single-transaction safe and idempotent.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS kind TEXT NOT NULL DEFAULT 'person';

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_kind_check;
ALTER TABLE users ADD CONSTRAINT users_kind_check
    CHECK (kind IN ('person', 'administration'));

ALTER TABLE users ALTER COLUMN email DROP NOT NULL;

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_person_email_check;
ALTER TABLE users ADD CONSTRAINT users_person_email_check
    CHECK (kind = 'administration' OR email IS NOT NULL);
