-- Request followup reminders (#1799): one reminder per request for the session
-- that must act (holder or successor), and one for the requester when nobody
-- holds the request any more. Each timestamp is claimed atomically by the worker.
-- Additive, idempotent, single-transaction safe.

ALTER TABLE request_statuses
    ADD COLUMN IF NOT EXISTS holder_reminded_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS requester_reminded_at TIMESTAMPTZ;
