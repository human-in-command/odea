-- Human addresses switch from the `@agora` pseudo-machine suffix to `@odea`
-- (invited human accounts included), and `'odea'` replaces `'agora'` as the
-- reserved human interface pseudo-machine name.
--
-- Scope (PO decisions for #1329):
--   - Migrate virtual interface machines (`is_interface = TRUE AND name = 'agora'`)
--     unless the same owner already has a non-interface machine named `'odea'`
--     (existing `'odea'` machines are left untouched without failing or renaming).
--   - Migrate human `agents.repo`, structured handle columns, JSONB `event_data` /
--     action results / audit details, system lines (`messages.content WHERE
--     kind = 'system'`), and `breadcrumbs.line`.
--   - Never rewrite user- or agent-written prose (`messages.content` where
--     `kind IN ('message', 'request')`, `documents.content`, `blocks`, `decisions`).
--
-- Additive migration: single-transaction safe, idempotent, no CONCURRENTLY.

CREATE OR REPLACE FUNCTION pg_temp.rewrite_human_at_handles(val text) RETURNS text
LANGUAGE sql IMMUTABLE AS $f$
    SELECT CASE
        WHEN val IS NULL THEN NULL
        ELSE regexp_replace(
            val,
            '(^|[^A-Za-z0-9._-])([A-Za-z0-9._-]+)@agora(?=$|[^A-Za-z0-9._-])',
            '\1\2@odea',
            'gi'
        )
    END
$f$;

CREATE OR REPLACE FUNCTION pg_temp.rewrite_human_handle(val text) RETURNS text
LANGUAGE sql IMMUTABLE AS $f$
    SELECT CASE
        WHEN val IS NULL THEN NULL
        WHEN lower(val) = 'agora' THEN 'odea'
        ELSE pg_temp.rewrite_human_at_handles(val)
    END
$f$;

CREATE OR REPLACE FUNCTION pg_temp.rewrite_jsonb_handles(j jsonb, parent_key text) RETURNS jsonb
LANGUAGE plpgsql IMMUTABLE AS $f$
DECLARE
    s text;
    rewritten text;
BEGIN
    CASE jsonb_typeof(j)
    WHEN 'object' THEN
        RETURN COALESCE((
            SELECT jsonb_object_agg(
                       e.key,
                       pg_temp.rewrite_jsonb_handles(e.value, e.key)
                   )
              FROM jsonb_each(j) AS e), '{}'::jsonb);
    WHEN 'array' THEN
        RETURN COALESCE((
            SELECT jsonb_agg(pg_temp.rewrite_jsonb_handles(a.value, parent_key) ORDER BY a.ord)
              FROM jsonb_array_elements(j) WITH ORDINALITY AS a(value, ord)), '[]'::jsonb);
    WHEN 'string' THEN
        IF lower(COALESCE(parent_key, '')) IN (
            'goal', 'ancien', 'new', 'old', 'reason', 'raison', 'conclusion',
            'title', 'titre', 'note', 'handoff_note', 'description',
            'message', 'text', 'summary', 'brief', 'prompt', 'content'
        ) THEN
            RETURN j;
        END IF;
        s := j #>> '{}';
        IF lower(COALESCE(parent_key, '')) IN ('by', 'requester_handle', 'author_machine', 'revoked_by')
           AND lower(s) = 'agora' THEN
            RETURN to_jsonb('odea'::text);
        END IF;
        rewritten := pg_temp.rewrite_human_at_handles(s);
        IF rewritten IS DISTINCT FROM s THEN
            RETURN to_jsonb(rewritten);
        END IF;
        RETURN j;
    ELSE
        RETURN j;
    END CASE;
END
$f$;

-- 1. Virtual interface machine & human agent repo.
-- If an owner already enrolled a physical/non-interface machine named 'odea',
-- leave both rows untouched rather than colliding on UNIQUE (owner_user_id, name).
UPDATE machines m
   SET name = 'odea'
 WHERE m.is_interface = TRUE
   AND m.name = 'agora'
   AND NOT EXISTS (
       SELECT 1
         FROM machines clash
        WHERE clash.owner_user_id = m.owner_user_id
          AND clash.name = 'odea'
   );

UPDATE agents
   SET repo = 'odea'
 WHERE agent_type IN ('human', 'humain')
   AND repo = 'agora';

-- 2. Structured handle columns (columns that may hold bare 'agora' use rewrite_human_handle).
UPDATE actions
   SET requester_handle = pg_temp.rewrite_human_handle(requester_handle)
 WHERE lower(requester_handle) = 'agora' OR requester_handle ~* '@agora';

UPDATE handoffs
   SET requester_handle = pg_temp.rewrite_human_handle(requester_handle)
 WHERE lower(requester_handle) = 'agora' OR requester_handle ~* '@agora';

UPDATE machine_tokens
   SET revoked_by = pg_temp.rewrite_human_handle(revoked_by)
 WHERE revoked_by IS NOT NULL
   AND (lower(revoked_by) = 'agora' OR revoked_by ~* '@agora');

UPDATE repository_sheet_versions
   SET author_label   = pg_temp.rewrite_human_at_handles(author_label),
       author_machine = pg_temp.rewrite_human_handle(author_machine)
 WHERE author_label ~* '@agora'
    OR (author_machine IS NOT NULL AND (lower(author_machine) = 'agora' OR author_machine ~* '@agora'));

-- Handle-only columns (<login>@agora).
UPDATE threads
   SET goal_reviewed_by = pg_temp.rewrite_human_at_handles(goal_reviewed_by)
 WHERE goal_reviewed_by ~* '@agora';

UPDATE gateways
   SET created_by      = pg_temp.rewrite_human_at_handles(created_by),
       revoked_by_user = pg_temp.rewrite_human_at_handles(revoked_by_user)
 WHERE created_by ~* '@agora'
    OR revoked_by_user ~* '@agora';

UPDATE gateway_proposals
   SET requester_handle = pg_temp.rewrite_human_at_handles(requester_handle)
 WHERE requester_handle ~* '@agora';

UPDATE pending_invitations
   SET invited_by_label = pg_temp.rewrite_human_at_handles(invited_by_label)
 WHERE invited_by_label ~* '@agora';

UPDATE pending_agent_invites
   SET requester_handle = pg_temp.rewrite_human_at_handles(requester_handle)
 WHERE requester_handle ~* '@agora';

UPDATE messages
   SET deleted_by  = pg_temp.rewrite_human_at_handles(deleted_by),
       archived_by = pg_temp.rewrite_human_at_handles(archived_by)
 WHERE deleted_by ~* '@agora'
    OR archived_by ~* '@agora';

UPDATE attachments
   SET archived_by = pg_temp.rewrite_human_at_handles(archived_by)
 WHERE archived_by ~* '@agora';

UPDATE documents
   SET archived_by = pg_temp.rewrite_human_at_handles(archived_by)
 WHERE archived_by ~* '@agora';

UPDATE decks
   SET archived_by = pg_temp.rewrite_human_at_handles(archived_by),
       pinned_by   = pg_temp.rewrite_human_at_handles(pinned_by)
 WHERE archived_by ~* '@agora'
    OR pinned_by ~* '@agora';

UPDATE deck_threads
   SET pinned_by = pg_temp.rewrite_human_at_handles(pinned_by)
 WHERE pinned_by ~* '@agora';

UPDATE block_remarks
   SET resolved_by = pg_temp.rewrite_human_at_handles(resolved_by)
 WHERE resolved_by ~* '@agora';

UPDATE permission_requests
   SET decided_by = pg_temp.rewrite_human_at_handles(decided_by)
 WHERE decided_by ~* '@agora';

UPDATE enrollments
   SET decided_by = pg_temp.rewrite_human_at_handles(decided_by)
 WHERE decided_by ~* '@agora';

UPDATE installation_codes
   SET created_by = pg_temp.rewrite_human_at_handles(created_by)
 WHERE created_by ~* '@agora';

UPDATE ignored_repositories
   SET ignored_by = pg_temp.rewrite_human_at_handles(ignored_by)
 WHERE ignored_by ~* '@agora';

UPDATE tool_account_aliases
   SET set_by_user = pg_temp.rewrite_human_at_handles(set_by_user)
 WHERE set_by_user ~* '@agora';

UPDATE tool_account_choices
   SET decided_by = pg_temp.rewrite_human_at_handles(decided_by)
 WHERE decided_by ~* '@agora';

UPDATE inventory_choices
   SET decided_by = pg_temp.rewrite_human_at_handles(decided_by)
 WHERE decided_by ~* '@agora';

UPDATE forge_aliases
   SET created_by = pg_temp.rewrite_human_at_handles(created_by)
 WHERE created_by ~* '@agora';

UPDATE repo_colors
   SET set_by = pg_temp.rewrite_human_at_handles(set_by)
 WHERE set_by ~* '@agora';

UPDATE repositories
   SET verified_by = pg_temp.rewrite_human_at_handles(verified_by),
       mark_by     = pg_temp.rewrite_human_at_handles(mark_by),
       merged_by   = pg_temp.rewrite_human_at_handles(merged_by)
 WHERE verified_by ~* '@agora'
    OR mark_by ~* '@agora'
    OR merged_by ~* '@agora';

UPDATE repository_presences
   SET updated_by  = pg_temp.rewrite_human_at_handles(updated_by),
       measured_by = pg_temp.rewrite_human_at_handles(measured_by)
 WHERE updated_by ~* '@agora'
    OR measured_by ~* '@agora';

UPDATE repository_alerts
   SET actor_label = pg_temp.rewrite_human_at_handles(actor_label),
       resolved_by = pg_temp.rewrite_human_at_handles(resolved_by)
 WHERE actor_label ~* '@agora'
    OR resolved_by ~* '@agora';

UPDATE repository_merges
   SET merged_by   = pg_temp.rewrite_human_at_handles(merged_by),
       reverted_by = pg_temp.rewrite_human_at_handles(reverted_by)
 WHERE merged_by ~* '@agora'
    OR reverted_by ~* '@agora';

UPDATE repository_drifts
   SET resolved_by = pg_temp.rewrite_human_at_handles(resolved_by)
 WHERE resolved_by ~* '@agora';

UPDATE thread_sheet_visibility
   SET decided_by = pg_temp.rewrite_human_at_handles(decided_by)
 WHERE decided_by ~* '@agora';

UPDATE published_services
   SET created_by           = pg_temp.rewrite_human_at_handles(created_by),
       published_by         = pg_temp.rewrite_human_at_handles(published_by),
       withdrawn_by         = pg_temp.rewrite_human_at_handles(withdrawn_by),
       exposure_measured_by = pg_temp.rewrite_human_at_handles(exposure_measured_by)
 WHERE created_by ~* '@agora'
    OR published_by ~* '@agora'
    OR withdrawn_by ~* '@agora'
    OR exposure_measured_by ~* '@agora';

UPDATE repository_mandates
   SET granted_by = pg_temp.rewrite_human_at_handles(granted_by),
       revoked_by = pg_temp.rewrite_human_at_handles(revoked_by)
 WHERE granted_by ~* '@agora'
    OR revoked_by ~* '@agora';

UPDATE agent_feedback
   SET actor_handle = pg_temp.rewrite_human_at_handles(actor_handle)
 WHERE actor_handle ~* '@agora';

-- 3. Structured JSONB payloads (event_data, audit_log.details, actions.result).
UPDATE messages
   SET event_data = pg_temp.rewrite_jsonb_handles(event_data, '')
 WHERE event_data IS NOT NULL
   AND event_data::text ~* 'agora'
   AND pg_temp.rewrite_jsonb_handles(event_data, '') IS DISTINCT FROM event_data;

UPDATE audit_log
   SET details = pg_temp.rewrite_jsonb_handles(details, '')
 WHERE details IS NOT NULL
   AND details::text ~* 'agora'
   AND pg_temp.rewrite_jsonb_handles(details, '') IS DISTINCT FROM details;

UPDATE actions
   SET result = pg_temp.rewrite_jsonb_handles(result, '')
 WHERE result IS NOT NULL
   AND result::text ~* 'agora'
   AND pg_temp.rewrite_jsonb_handles(result, '') IS DISTINCT FROM result;

-- 4. System lines and breadcrumbs ONLY (never user/agent message or document prose).
UPDATE messages
   SET content = pg_temp.rewrite_human_at_handles(content)
 WHERE kind = 'system'
   AND content ~* '@agora'
   AND pg_temp.rewrite_human_at_handles(content) IS DISTINCT FROM content;

UPDATE breadcrumbs
   SET line = pg_temp.rewrite_human_at_handles(line)
 WHERE line ~* '@agora'
   AND pg_temp.rewrite_human_at_handles(line) IS DISTINCT FROM line;

DROP FUNCTION IF EXISTS pg_temp.rewrite_jsonb_handles(jsonb, text);
DROP FUNCTION IF EXISTS pg_temp.rewrite_human_handle(text);
DROP FUNCTION IF EXISTS pg_temp.rewrite_human_at_handles(text);
