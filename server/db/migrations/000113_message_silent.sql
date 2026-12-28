-- Persist whether a system message is silent so delivery reads one boolean
-- computed from domain.IsSilentSystemEvent instead of duplicating JSONB rules
-- in SQL (#2910).
-- Additive, idempotent, single-transaction safe.

ALTER TABLE messages
    ADD COLUMN IF NOT EXISTS silent BOOLEAN NOT NULL DEFAULT FALSE;

-- True when doc is a JSON object carrying at least one key in keys with a
-- non-null JSON value, matching domain.IsSilentSystemEvent's hasAny check.
CREATE OR REPLACE FUNCTION pg_temp.jsonb_has_non_null(doc JSONB, keys TEXT[]) RETURNS BOOLEAN
LANGUAGE sql IMMUTABLE AS $$
    SELECT COALESCE(jsonb_typeof(doc) = 'object', FALSE)
       AND EXISTS (
           SELECT 1
           FROM unnest(keys) AS k(key)
           WHERE doc ? k.key
             AND jsonb_typeof(doc -> k.key) <> 'null'
       )
$$;

-- Backfill historical system rows from domain.IsSilentSystemEvent.
-- waiting_turn is unconditionally silent because event is stored in clear;
-- for other events, encrypted rows (content_key_id IS NOT NULL) are never
-- guessed from ciphertext and keep silent = FALSE.
UPDATE messages m
SET silent = TRUE
WHERE m.kind = 'system'
  AND NOT m.silent
  AND (
      m.event = 'waiting_turn'
      OR (
          m.content_key_id IS NULL
          AND jsonb_typeof(m.event_data) = 'object'
          AND (
              (m.event = 'renamed' AND pg_temp.jsonb_has_non_null(m.event_data, ARRAY['session', 'access', 'acces']))
              OR (m.event = 'document' AND (
                  m.event_data -> 'action' = '"ready"'::jsonb
                  OR pg_temp.jsonb_has_non_null(m.event_data, ARRAY[
                      'files', 'fichiers', 'archive_doc', 'pin_doc',
                      'epingle_doc', 'archive_action', 'pin_action', 'version'
                  ])
              ))
              OR (m.event = 'block_status' AND pg_temp.jsonb_has_non_null(m.event_data, ARRAY['block', 'bloc', 'block_id']))
              OR (m.event = 'block_remark' AND pg_temp.jsonb_has_non_null(m.event_data, ARRAY['block', 'bloc', 'block_id']))
              OR (m.event = 'document_remark' AND pg_temp.jsonb_has_non_null(m.event_data, ARRAY['document', 'document_id']))
              OR (m.event = 'effort' AND pg_temp.jsonb_has_non_null(m.event_data, ARRAY['session']))
              OR (m.event = 'end_warned' AND pg_temp.jsonb_has_non_null(m.event_data, ARRAY['session']))
              OR (m.event = 'goal' AND (
                  m.event_data -> 'confirmed' = 'true'::jsonb
                  OR m.event_data -> 'reconfirme' = 'true'::jsonb
              ))
              OR (m.event = 'invited' AND (
                  pg_temp.jsonb_has_non_null(m.event_data, ARRAY[
                      'successor', 'handoff', 'handoff_id', 'successor_session_id',
                      'releve', 'provider', 'provider_label', 'provider_libelle',
                      'credit', 'credit_moved'
                  ])
                  OR m.event_data -> 'by' IN ('"handoff"'::jsonb, '"credit_exhausted"'::jsonb, '"credit_moved"'::jsonb)
                  OR m.event_data -> 'cause' IN ('"handoff"'::jsonb, '"credit_exhausted"'::jsonb, '"credit_moved"'::jsonb)
              ))
          )
      )
  );
