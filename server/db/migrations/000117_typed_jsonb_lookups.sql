-- Extract typed columns for hot JSONB lookups on actions and handoffs, and
-- normalize legacy French keys in messages.event_data and actions.parameters
-- while preserving all historical data (#2915).
-- Additive, idempotent, single-transaction safe.

-- 1. actions.result_session_id: typed foreign key replacing hot JSONB
--    extractions on actions.result->>'session_id'. Existing hot expression
--    indexes (000028, 000095) stay untouched for rollback and parallel lots.
ALTER TABLE actions
    ADD COLUMN IF NOT EXISTS result_session_id BIGINT REFERENCES sessions(id);

UPDATE actions a
SET result_session_id = parsed.sid
FROM (
    SELECT id,
           CASE
               WHEN jsonb_typeof(result) = 'object'
                AND btrim(COALESCE(result->>'session_id', '')) ~ '^[0-9]{1,18}$'
               THEN btrim(result->>'session_id')::bigint
           END AS sid
    FROM actions
    WHERE result_session_id IS NULL
      AND result IS NOT NULL
) parsed
JOIN sessions s ON s.id = parsed.sid
WHERE a.id = parsed.id
  AND a.result_session_id IS NULL;

CREATE INDEX IF NOT EXISTS ix_actions_result_session_id
    ON actions (result_session_id)
    WHERE result_session_id IS NOT NULL;

-- 2. handoffs.credit_switch: typed boolean replacing hot JSONB filters on
--    handoffs.parameters->>'credit_switch'.
ALTER TABLE handoffs
    ADD COLUMN IF NOT EXISTS credit_switch BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE handoffs
SET credit_switch = TRUE
WHERE NOT credit_switch
  AND jsonb_typeof(parameters) = 'object'
  AND parameters->>'credit_switch' = 'true';

CREATE INDEX IF NOT EXISTS ix_handoffs_credit_switch_requested
    ON handoffs (owner_user_id, requested_at DESC)
    WHERE credit_switch;

-- 3. Normalize legacy French keys in messages.event_data and actions.parameters
--    by copying missing canonical English keys while keeping historical keys.
UPDATE messages
SET event_data = event_data
    || CASE
           WHEN event_data ? 'document'
            AND jsonb_typeof(event_data->'document') <> 'null'
            AND (NOT (event_data ? 'document_id') OR jsonb_typeof(event_data->'document_id') = 'null')
           THEN jsonb_build_object('document_id', event_data->'document')
           ELSE '{}'::jsonb
       END
    || CASE
           WHEN event_data ? 'travail'
            AND (NOT (event_data ? 'deck') OR (event_data->>'travail' = 'true' AND COALESCE(event_data->>'deck', '') <> 'true'))
           THEN jsonb_build_object('deck', event_data->'travail')
           ELSE '{}'::jsonb
       END
    || CASE
           WHEN event_data ? 'retours'
            AND (NOT (event_data ? 'feedback') OR (event_data->>'retours' = 'true' AND COALESCE(event_data->>'feedback', '') <> 'true'))
           THEN jsonb_build_object('feedback', event_data->'retours')
           ELSE '{}'::jsonb
       END
    || CASE
           WHEN event_data ? 'fini'
            AND (NOT (event_data ? 'done') OR (event_data->>'fini' = 'true' AND COALESCE(event_data->>'done', '') <> 'true'))
           THEN jsonb_build_object('done', event_data->'fini')
           ELSE '{}'::jsonb
       END
    || CASE
           WHEN event_data ? 'fichiers'
            AND jsonb_typeof(event_data->'fichiers') <> 'null'
            AND (NOT (event_data ? 'files') OR jsonb_typeof(event_data->'files') = 'null')
           THEN jsonb_build_object('files', event_data->'fichiers')
           ELSE '{}'::jsonb
       END
    || CASE
           WHEN event_data ? 'reconfirme'
            AND (NOT (event_data ? 'confirmed') OR (event_data->>'reconfirme' = 'true' AND COALESCE(event_data->>'confirmed', '') <> 'true'))
           THEN jsonb_build_object('confirmed', event_data->'reconfirme')
           ELSE '{}'::jsonb
       END
WHERE jsonb_typeof(event_data) = 'object'
  AND (
      (event_data ? 'document' AND jsonb_typeof(event_data->'document') <> 'null'
          AND (NOT (event_data ? 'document_id') OR jsonb_typeof(event_data->'document_id') = 'null'))
      OR (event_data ? 'travail'
          AND (NOT (event_data ? 'deck') OR (event_data->>'travail' = 'true' AND COALESCE(event_data->>'deck', '') <> 'true')))
      OR (event_data ? 'retours'
          AND (NOT (event_data ? 'feedback') OR (event_data->>'retours' = 'true' AND COALESCE(event_data->>'feedback', '') <> 'true')))
      OR (event_data ? 'fini'
          AND (NOT (event_data ? 'done') OR (event_data->>'fini' = 'true' AND COALESCE(event_data->>'done', '') <> 'true')))
      OR (event_data ? 'fichiers' AND jsonb_typeof(event_data->'fichiers') <> 'null'
          AND (NOT (event_data ? 'files') OR jsonb_typeof(event_data->'files') = 'null'))
      OR (event_data ? 'reconfirme'
          AND (NOT (event_data ? 'confirmed') OR (event_data->>'reconfirme' = 'true' AND COALESCE(event_data->>'confirmed', '') <> 'true')))
  );

UPDATE actions
SET parameters = parameters || jsonb_build_object('since', parameters->'depuis')
WHERE jsonb_typeof(parameters) = 'object'
  AND parameters ? 'depuis'
  AND COALESCE(parameters->>'depuis', '') <> ''
  AND COALESCE(parameters->>'since', '') = '';
