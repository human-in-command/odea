-- Serve the two reads of the thread list over the messages of the listed
-- threads (sessions that wrote, message counts) from the index alone (#1882).
-- All columns are key columns: INCLUDE would disable B-tree deduplication, and
-- the values repeat within a thread. Not partial: the session read also needs
-- deleted and archived messages.
-- The build blocks writes to messages, not reads. Additive migration:
-- single-transaction safe, idempotent, no CONCURRENTLY.

CREATE INDEX IF NOT EXISTS ix_messages_thread_authors
    ON messages (thread_id, author_session, author_agent, kind, deleted_at, archived_at);
