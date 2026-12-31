-- Access links (#1823): a platform administrator gives a person access to
-- their account again with a one-time link. Only the hash of its code is kept.
-- The sign-in log also gets the creation and the use of a link, with who
-- created it.
-- Additive migration: single-transaction safe and idempotent.
-- To go back: DROP TABLE access_links; delete the ui_logins rows of
-- the two access link methods, then restore the former method, ip and origin checks.

CREATE TABLE IF NOT EXISTS access_links (
    id                 BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    token_hash         TEXT NOT NULL UNIQUE CHECK (length(token_hash) = 64),
    user_id            BIGINT NOT NULL REFERENCES users(id),
    created_by_user_id BIGINT NOT NULL REFERENCES users(id),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at         TIMESTAMPTZ NOT NULL,
    used_at            TIMESTAMPTZ,
    revoked_at         TIMESTAMPTZ,
    revoked_by_user_id BIGINT REFERENCES users(id),
    CHECK (used_at IS NULL OR revoked_at IS NULL)
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_access_links_open
    ON access_links (user_id)
    WHERE used_at IS NULL AND revoked_at IS NULL;

ALTER TABLE ui_logins ADD COLUMN IF NOT EXISTS actor_user_id BIGINT REFERENCES users(id);

ALTER TABLE ui_logins DROP CONSTRAINT IF EXISTS ui_logins_method_check;
ALTER TABLE ui_logins ADD CONSTRAINT ui_logins_method_check
    CHECK (method IN ('code', 'passkey', 'access_link', 'access_link_created'));

ALTER TABLE ui_logins DROP CONSTRAINT IF EXISTS ui_logins_ip_check;
ALTER TABLE ui_logins ADD CONSTRAINT ui_logins_ip_check
    CHECK (length(ip) <= 64 AND (ip <> '' OR method = 'access_link_created'));

ALTER TABLE ui_logins DROP CONSTRAINT IF EXISTS ui_logins_origin_check;
ALTER TABLE ui_logins ADD CONSTRAINT ui_logins_origin_check
    CHECK (origin IN ('lan', 'public') OR (origin = '' AND method = 'access_link_created'));
