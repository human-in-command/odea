-- The pause and the single trial of an account's quotas, out of
-- tool_accounts.capabilities (#2914).
-- Additive, idempotent, single-transaction safe: the capabilities document keeps
-- its former keys, which the server no longer reads and drops at its next write.

CREATE TABLE IF NOT EXISTS tool_account_pauses (
    tool_account_id  BIGINT NOT NULL REFERENCES tool_accounts(id) ON DELETE CASCADE,
    -- '' stands for the whole account, whose pause stays in the capabilities.
    quota_key        TEXT NOT NULL CHECK (length(quota_key) <= 200),
    backoff_attempts INTEGER CHECK (backoff_attempts >= 0),
    backoff_until    TIMESTAMPTZ,
    backoff_reason   TEXT CHECK (length(backoff_reason) <= 120),
    backoff_stated   BOOLEAN,
    backoff_at       TIMESTAMPTZ,
    trial_until      TIMESTAMPTZ,
    PRIMARY KEY (tool_account_id, quota_key)
);

-- The account's capabilities document as the server reads it, with the typed
-- pauses in it.
CREATE OR REPLACE FUNCTION tool_account_capabilities(account_id BIGINT, document JSONB) RETURNS JSONB
LANGUAGE sql STABLE AS $$
    WITH pauses AS (
        SELECT p.quota_key,
               CASE WHEN p.trial_until IS NOT NULL THEN jsonb_build_object(
                   'until', to_char(p.trial_until AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')) END AS trial,
               CASE WHEN p.backoff_until IS NOT NULL THEN jsonb_strip_nulls(jsonb_build_object(
                   'n', p.backoff_attempts,
                   'until', to_char(p.backoff_until AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
                   'reason', NULLIF(p.backoff_reason, ''),
                   'stated', NULLIF(p.backoff_stated, FALSE),
                   'at', to_char(p.backoff_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'))) END AS backoff
        FROM tool_account_pauses p
        WHERE p.tool_account_id = account_id
    ), overlay AS (
        SELECT jsonb_strip_nulls(jsonb_build_object(
            'trial', (SELECT trial FROM pauses WHERE quota_key = ''),
            'quota_backoffs', (SELECT jsonb_object_agg(quota_key,
                    jsonb_strip_nulls(jsonb_build_object('backoff', backoff, 'trial', trial)))
                FROM pauses WHERE quota_key <> '')
        )) AS added
    )
    SELECT CASE
        WHEN document IS NULL AND added = '{}'::jsonb THEN NULL
        WHEN document IS NULL THEN added
        WHEN jsonb_typeof(document) <> 'object' THEN document
        ELSE (document - 'trial' - 'quota_backoffs') || added
    END
    FROM overlay
$$;

-- A stored time, NULL when it is not one. Cut to the microsecond, not rounded: an
-- instant is compared with the other records of the same refusal that way.
CREATE OR REPLACE FUNCTION pg_temp.pause_time(value TEXT) RETURNS TIMESTAMPTZ
LANGUAGE plpgsql AS $$
BEGIN
    IF value !~ '^\d{4}-\d{2}-\d{2}T' THEN
        RETURN NULL;
    END IF;
    RETURN regexp_replace(value, '(\.\d{6})\d+', '\1')::timestamptz;
EXCEPTION WHEN data_exception THEN
    RETURN NULL;
END
$$;

INSERT INTO tool_account_pauses (tool_account_id, quota_key, trial_until)
SELECT ta.id, '', pg_temp.pause_time(ta.capabilities->'trial'->>'until')
FROM tool_accounts ta
WHERE pg_temp.pause_time(ta.capabilities->'trial'->>'until') IS NOT NULL
ON CONFLICT (tool_account_id, quota_key) DO NOTHING;

INSERT INTO tool_account_pauses (tool_account_id, quota_key, backoff_attempts, backoff_until,
                                 backoff_reason, backoff_stated, backoff_at, trial_until)
SELECT ta.id, q.key,
       CASE WHEN b.stamp IS NOT NULL AND jsonb_typeof(q.value->'backoff'->'n') = 'number'
            THEN GREATEST((q.value->'backoff'->>'n')::numeric, 0)::integer END,
       b.stamp,
       CASE WHEN b.stamp IS NOT NULL THEN left(q.value->'backoff'->>'reason', 120) END,
       CASE WHEN b.stamp IS NOT NULL THEN COALESCE(q.value->'backoff'->'stated' = 'true'::jsonb, FALSE) END,
       CASE WHEN b.stamp IS NOT NULL THEN pg_temp.pause_time(q.value->'backoff'->>'at') END,
       t.stamp
FROM tool_accounts ta
CROSS JOIN LATERAL jsonb_each(CASE WHEN jsonb_typeof(ta.capabilities->'quota_backoffs') = 'object'
    THEN ta.capabilities->'quota_backoffs' ELSE '{}'::jsonb END) AS q
CROSS JOIN LATERAL (SELECT pg_temp.pause_time(q.value->'backoff'->>'until') AS stamp) AS b
CROSS JOIN LATERAL (SELECT pg_temp.pause_time(q.value->'trial'->>'until') AS stamp) AS t
WHERE q.key <> '' AND length(q.key) <= 200 AND (b.stamp IS NOT NULL OR t.stamp IS NOT NULL)
ON CONFLICT (tool_account_id, quota_key) DO NOTHING;
