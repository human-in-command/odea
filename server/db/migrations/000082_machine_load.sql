-- How busy each machine is, one row per machine and UTC minute, as its connector
-- measured it. The machine owns the figures; the server only stores them. A figure
-- that could not be read is NULL, never 0. Additive migration: single-transaction
-- safe and idempotent; purged after 30 days by the sweeper.

CREATE TABLE IF NOT EXISTS machine_load (
    machine_id          BIGINT NOT NULL REFERENCES machines(id) ON DELETE CASCADE,
    minute              TIMESTAMPTZ NOT NULL,
    cpu_percent         DOUBLE PRECISION
                        CHECK (cpu_percent IS NULL OR cpu_percent BETWEEN 0 AND 100),
    cpu_percent_max     DOUBLE PRECISION
                        CHECK (cpu_percent_max IS NULL OR cpu_percent_max BETWEEN 0 AND 100),
    cpu_count           INTEGER
                        CHECK (cpu_count IS NULL OR cpu_count > 0),
    memory_used_bytes   BIGINT
                        CHECK (memory_used_bytes IS NULL OR memory_used_bytes >= 0),
    memory_total_bytes  BIGINT
                        CHECK (memory_total_bytes IS NULL OR memory_total_bytes > 0),
    gpus                JSONB
                        CHECK (gpus IS NULL OR jsonb_typeof(gpus) = 'array'),
    PRIMARY KEY (machine_id, minute),
    CHECK (memory_used_bytes IS NULL OR memory_total_bytes IS NULL
           OR memory_used_bytes <= memory_total_bytes)
);

CREATE INDEX IF NOT EXISTS machine_load_minute_idx
    ON machine_load (minute);
