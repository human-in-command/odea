-- Provenance columns for context_max on session_metrics: when a tool does not
-- declare the context window, the server fills it from the model catalog and
-- stores where the value came from. Additive migration: idempotent and
-- single-transaction safe; closed lists match the domain's ContextWindow
-- sources and catalog reliabilities.

ALTER TABLE session_metrics
    ADD COLUMN IF NOT EXISTS context_max_source TEXT;

ALTER TABLE session_metrics
    ADD COLUMN IF NOT EXISTS context_max_reliability TEXT;

ALTER TABLE session_metrics
    ADD COLUMN IF NOT EXISTS context_max_note TEXT;

ALTER TABLE session_metrics
    DROP CONSTRAINT IF EXISTS session_metrics_context_max_source_check;

ALTER TABLE session_metrics
    ADD CONSTRAINT session_metrics_context_max_source_check
    CHECK (context_max_source IS NULL OR context_max_source IN ('adapter', 'connector', 'modele', 'catalogue', 'family'));

ALTER TABLE session_metrics
    DROP CONSTRAINT IF EXISTS session_metrics_context_max_reliability_check;

ALTER TABLE session_metrics
    ADD CONSTRAINT session_metrics_context_max_reliability_check
    CHECK (context_max_reliability IS NULL OR context_max_reliability IN ('official', 'observed', 'assumed'));
