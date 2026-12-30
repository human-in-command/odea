-- Browser sessions (#1829): a public number, the browser and address of the
-- sign-in, and the day of the last use, so that a person can see their open
-- browsers and sign the others out. Sessions opened before keep an empty
-- browser and address, and no day of use: nothing to derive them from.
-- Additive migration: single-transaction safe and idempotent.
-- To go back: ALTER TABLE ui_sessions DROP COLUMN id, DROP COLUMN browser,
-- DROP COLUMN ip, DROP COLUMN last_used_on;

ALTER TABLE ui_sessions
    ADD COLUMN IF NOT EXISTS id BIGINT GENERATED ALWAYS AS IDENTITY,
    ADD COLUMN IF NOT EXISTS browser TEXT NOT NULL DEFAULT ''
        CHECK (length(browser) <= 200),
    ADD COLUMN IF NOT EXISTS ip TEXT NOT NULL DEFAULT ''
        CHECK (length(ip) <= 64),
    ADD COLUMN IF NOT EXISTS last_used_on DATE;

CREATE UNIQUE INDEX IF NOT EXISTS ux_ui_sessions_id ON ui_sessions (id);
