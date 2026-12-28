package postgres

const sharedThreadRuleFromSQL = `
	FROM thread_participants tp
	JOIN threads t ON t.id = tp.thread_id
	WHERE tp.agent_id = $1
	  AND (tp.session_id IS NULL OR tp.session_id = $2)
	  AND t.state = 'open'
	  AND t.archived_at IS NULL
	  AND (
	      t.scope = 'team'
	      OR t.team_id IS NOT NULL
	      OR ($3::bigint > 0 AND t.owner_user_id IS NOT NULL AND t.owner_user_id <> $3)
	      OR EXISTS (
	          SELECT 1 FROM gateways gw
	          WHERE gw.thread_id = t.id
	            AND gw.revoked_at IS NULL
	            AND gw.expires_at > $4
	      )
	      OR EXISTS (
	          SELECT 1
	          FROM thread_participants tp2
	          JOIN agents a2 ON a2.id = tp2.agent_id
	          JOIN machines m2 ON m2.id = a2.machine_id
	          WHERE tp2.thread_id = t.id
	            AND (
	                a2.agent_type = 'guest'
	                OR ($3::bigint > 0 AND COALESCE(a2.user_id, m2.owner_user_id) IS NOT NULL
	                    AND COALESCE(a2.user_id, m2.owner_user_id) <> $3)
	            )
	      )
	  )`
