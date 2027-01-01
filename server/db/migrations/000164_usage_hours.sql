-- Usage of every session summed by hour, so that it can be read long after its per-minute
-- detail (#3498). One hour lives as long as its session. price_band separates prompt sizes
-- that a model prices differently, so the summed hour costs what its minutes cost.
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.

CREATE TABLE IF NOT EXISTS usage_hours (
    session_id             BIGINT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    hour                   TIMESTAMPTZ NOT NULL,
    price_band             SMALLINT NOT NULL CHECK (price_band >= 0),
    counted_prompts        BOOLEAN NOT NULL,
    reasoning              TEXT NOT NULL CHECK (length(reasoning) <= 40),
    working_seconds        INTEGER NOT NULL CHECK (working_seconds >= 0),
    input_tokens           BIGINT NOT NULL CHECK (input_tokens >= 0),
    output_tokens          BIGINT NOT NULL CHECK (output_tokens >= 0),
    cache_read_tokens      BIGINT NOT NULL CHECK (cache_read_tokens >= 0),
    cache_write_tokens     BIGINT CHECK (cache_write_tokens >= 0),
    cache_write_5m_tokens  BIGINT CHECK (cache_write_5m_tokens >= 0),
    cache_write_1h_tokens  BIGINT CHECK (cache_write_1h_tokens >= 0),
    prompt_tokens          BIGINT CHECK (prompt_tokens >= 0),
    prompt_tokens_per_call BIGINT CHECK (prompt_tokens_per_call >= 0),
    requests               BIGINT CHECK (requests >= 0),
    PRIMARY KEY (session_id, hour, price_band, counted_prompts, reasoning)
);
