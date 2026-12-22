-- One name for each agent type (GH #1765).
--
-- "invite" is the former name of "guest". A "humain" row never had a user
-- (CHECK (agent_type = 'human') = (user_id IS NOT NULL)): it is a session once
-- declared under that name, not a person, so it becomes a plain "agent" and is
-- never attached to anyone.
--
-- The column also holds tool names, an open list: the constraint refuses the
-- former names only. Event history is not rewritten.
--
-- Additive, idempotent, single transaction.

DO $$
DECLARE
    guests BIGINT;
    agents_without_user BIGINT;
BEGIN
    UPDATE agents SET agent_type = 'guest'
     WHERE lower(btrim(agent_type)) = 'invite';
    GET DIAGNOSTICS guests = ROW_COUNT;

    UPDATE agents SET agent_type = 'agent'
     WHERE lower(btrim(agent_type)) = 'humain';
    GET DIAGNOSTICS agents_without_user = ROW_COUNT;

    IF guests + agents_without_user > 0 THEN
        RAISE WARNING 'agent types renamed: % invite to guest, % humain without a user to agent',
            guests, agents_without_user;
    END IF;
END $$;

ALTER TABLE agents DROP CONSTRAINT IF EXISTS agents_agent_type_no_former_name;
ALTER TABLE agents ADD CONSTRAINT agents_agent_type_no_former_name
    CHECK (lower(btrim(agent_type)) NOT IN ('humain', 'invite'));
