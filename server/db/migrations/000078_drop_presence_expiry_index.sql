-- A presence write moves expires_at, so an index on it forces index work on
-- most updates and grows far past the table. The periodic sweeper now
-- deletes expired rows, which keeps the table at about one row per open
-- session, and reads go through the primary key.
-- Single-transaction safe and idempotent.

DROP INDEX IF EXISTS ix_ephemeral_session_presence_expires;
