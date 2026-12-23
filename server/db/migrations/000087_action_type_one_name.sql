-- One name for each machine action type (GH #1781).
--
-- actions.type held two or three names for the same action. Former names become
-- the full name. An unfinished action under a former name is cancelled first:
-- some of those names were never claimed by a connector, so renaming such a row
-- would run a launch or a stop asked long ago.
--
-- Only actions.type is touched: "launch" and "effort" are also handoff states
-- and message events.
--
-- Additive, idempotent, single transaction.
--
-- Going back: the previous version reads and writes the full names, so it runs
-- on the migrated database as it is. Cancelled actions stay cancelled. To accept
-- the former names again:
--
--   ALTER TABLE actions DROP CONSTRAINT actions_type_no_former_name;
--   DELETE FROM schema_migrations WHERE version = '000087_action_type_one_name.sql';

DO $$
DECLARE
    former TEXT[] := ARRAY[
        'launch', 'spawn', 'lancement',
        'terminate', 'terminer', 'end',
        'effort', 'browse',
        'compact', 'compacter',
        'permission'
    ];
    cancelled BIGINT;
    renamed BIGINT;
BEGIN
    UPDATE actions
       SET state = 'cancelled',
           finished_at = now(),
           result = CASE WHEN jsonb_typeof(result) = 'object' THEN result ELSE '{}'::jsonb END
               || jsonb_build_object('reason', 'former_action_type')
     WHERE type = ANY(former)
       AND state IN ('requested', 'in_progress');
    GET DIAGNOSTICS cancelled = ROW_COUNT;

    UPDATE actions
       SET type = CASE
               WHEN type IN ('launch', 'spawn', 'lancement') THEN 'odea/host.session.spawn'
               WHEN type IN ('terminate', 'terminer', 'end') THEN 'odea/session.terminate'
               WHEN type = 'effort' THEN 'odea/session.effort.set'
               WHEN type = 'browse' THEN 'odea/host.fs.browse'
               WHEN type IN ('compact', 'compacter') THEN 'odea/session.compact'
               ELSE 'odea/session.permission'
           END
     WHERE type = ANY(former);
    GET DIAGNOSTICS renamed = ROW_COUNT;

    IF renamed > 0 THEN
        RAISE WARNING 'action types renamed: %, of which unfinished and cancelled: %', renamed, cancelled;
    END IF;
END $$;

ALTER TABLE actions DROP CONSTRAINT IF EXISTS actions_type_no_former_name;
ALTER TABLE actions ADD CONSTRAINT actions_type_no_former_name
    CHECK (type NOT IN (
        'launch', 'spawn', 'lancement',
        'terminate', 'terminer', 'end',
        'effort', 'browse',
        'compact', 'compacter',
        'permission'
    ));
