package postgres

import (
	"context"
	"fmt"

	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

var _ sessionports.SessionPulseRepository = (*SessionRepo)(nil)
var _ sessionports.SessionPulseOpenThreadRepository = (*SessionRepo)(nil)

// ListPulseAgents returns non-retired agents visible to the actor ordered by handle.
// A positive threadID keeps the agents that participate in that thread.
func (r *SessionRepo) ListPulseAgents(ctx context.Context, platformAdmin bool, userID, threadID int64) ([]sessionports.PulseAgentRow, error) {
	q := QuerierFromContext(ctx, r.pool)
	query, args := pulseAgentsQuery(), []any{platformAdmin, userID}
	if threadID > 0 {
		query += pulseAgentsOfThreadClause
		args = append(args, threadID)
	}
	rows, err := q.Query(ctx, query+pulseAgentsOrder, args...)
	if err != nil {
		return nil, fmt.Errorf("list pulse agents: %w", err)
	}
	defer rows.Close()

	var out []sessionports.PulseAgentRow
	for rows.Next() {
		var row sessionports.PulseAgentRow
		if err := rows.Scan(
			&row.ID, &row.MachineID, &row.OwnerUserID, &row.OwnerName, &row.Name, &row.Machine,
			&row.MachineKind, &row.AgentType, &row.Repo, &row.CreatedAt, &row.LastSeenAt, &row.Handle,
		); err != nil {
			return nil, fmt.Errorf("scan pulse agent: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pulse agents: %w", err)
	}
	return out, nil
}

// ListPulseAgentThreadPairs returns distinct (agent_id, thread_id) pairs visible
// to the actor for the given agentIDs.
func (r *SessionRepo) ListPulseAgentThreadPairs(ctx context.Context, agentIDs []int64, platformAdmin bool, userID int64) ([]sessionports.PulseAgentThreadPair, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT DISTINCT tp.agent_id, tp.thread_id
		FROM thread_participants tp
		JOIN threads t ON t.id = tp.thread_id
		WHERE tp.agent_id = ANY($1::bigint[])
		  AND (
		    $2::boolean
		    OR t.owner_user_id = $3
		    OR EXISTS (
		      SELECT 1
		      FROM team_members tm
		      JOIN teams team ON team.id = tm.team_id
		      LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
		      WHERE tm.team_id = t.team_id
		        AND tm.user_id = $3
		        AND COALESCE(mb.role, 'member') <> 'guest'
		    )
		  )
	`, agentIDs, platformAdmin, userID)
	if err != nil {
		return nil, fmt.Errorf("list pulse agent thread pairs: %w", err)
	}
	defer rows.Close()

	var out []sessionports.PulseAgentThreadPair
	for rows.Next() {
		var pair sessionports.PulseAgentThreadPair
		if err := rows.Scan(&pair.AgentID, &pair.ThreadID); err != nil {
			return nil, fmt.Errorf("scan pulse agent thread pair: %w", err)
		}
		out = append(out, pair)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pulse agent thread pairs: %w", err)
	}
	return out, nil
}

// ListPulseEndedSessionPairs returns ended (agent_id, session_id) pairs owned
// by the actor (or all if platformAdmin) for the given agentIDs.
func (r *SessionRepo) ListPulseEndedSessionPairs(ctx context.Context, agentIDs []int64, platformAdmin bool, userID int64) ([]sessionports.PulseAgentSessionPair, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT s.agent_id, s.id
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE s.agent_id = ANY($1::bigint[])
		  AND s.ended_at IS NOT NULL
		  AND NOT EXISTS (SELECT 1 FROM handoffs h WHERE h.session_id = s.id AND h.state IN ('hibernated', 'launch'))
		  AND ($2::boolean OR m.owner_user_id = $3)
	`, agentIDs, platformAdmin, userID)
	if err != nil {
		return nil, fmt.Errorf("list pulse ended session pairs: %w", err)
	}
	defer rows.Close()

	var out []sessionports.PulseAgentSessionPair
	for rows.Next() {
		var pair sessionports.PulseAgentSessionPair
		if err := rows.Scan(&pair.AgentID, &pair.SessionID); err != nil {
			return nil, fmt.Errorf("scan pulse ended session pair: %w", err)
		}
		out = append(out, pair)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pulse ended session pairs: %w", err)
	}
	return out, nil
}

// ListPulseOpenSessions returns open sessions with deliverer, metric, and
// spawn-action fields visible to the actor for the given agentIDs. A positive
// threadID keeps the sessions of that thread's participants.
func (r *SessionRepo) ListPulseOpenSessions(ctx context.Context, agentIDs []int64, platformAdmin bool, userID, threadID int64) ([]sessionports.PulseOpenSessionRow, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	query, args := pulseOpenSessionsQuery(), []any{agentIDs, platformAdmin, userID}
	if threadID > 0 {
		query += pulseSessionsOfThreadClause
		args = append(args, threadID)
	}
	rows, err := q.Query(ctx, query+pulseOpenSessionsOrder, args...)
	if err != nil {
		return nil, fmt.Errorf("list pulse open sessions: %w", err)
	}
	defer rows.Close()

	var out []sessionports.PulseOpenSessionRow
	for rows.Next() {
		var row sessionports.PulseOpenSessionRow
		if err := rows.Scan(
			&row.AgentID, &row.SessionID, &row.Code, &row.Role, &row.Adapter, &row.SessionKey,
			&row.StartedAt, &row.LastSeenAt,
			&row.WakeMode, &row.Deliverer, &row.HeartbeatAt,
			&row.PID, &row.CWD, &row.DeliveryBlocked, &row.DeliveryBlockedAt, &row.Model,
			&row.ToolAccountID, &row.AccountProvider, &row.AccountLabel,
			&row.ContextUsed, &row.ContextMax, &row.MetricNature, &row.MetricState,
			&row.MetricReason, &row.MetricMeasuredAt, &row.MetricMeasuredFor,
			&row.Hibernated, &row.HandoffState,
			&row.RelaunchOf, &row.SpawnActionID,
			&row.LaunchRequesterKind, &row.LaunchRequesterSessID, &row.LaunchRequesterHandle,
			&row.LaunchThreadID,
		); err != nil {
			return nil, fmt.Errorf("scan pulse open session: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pulse open sessions: %w", err)
	}
	return out, nil
}

// ListPulseSessionAncestors returns the recursive relaunch_of lineage and
// launch metadata for sessionIDs, restricted to sessions visible to the actor.
func (r *SessionRepo) ListPulseSessionAncestors(ctx context.Context, sessionIDs []int64, platformAdmin bool, userID int64) ([]sessionports.PulseSessionAncestorRow, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, pulseSessionAncestorsQuery(), sessionIDs, platformAdmin, userID)
	if err != nil {
		return nil, fmt.Errorf("list pulse session ancestors: %w", err)
	}
	defer rows.Close()

	var out []sessionports.PulseSessionAncestorRow
	for rows.Next() {
		var row sessionports.PulseSessionAncestorRow
		if err := rows.Scan(
			&row.SessionID, &row.Code, &row.AgentID, &row.AgentName, &row.AgentType, &row.Handle,
			&row.OwnerUserID, &row.OwnerName, &row.RelaunchOf, &row.Ended,
			&row.LaunchRequesterKind, &row.LaunchRequesterSessID, &row.LaunchRequesterHandle,
			&row.LaunchThreadID,
		); err != nil {
			return nil, fmt.Errorf("scan pulse session ancestor: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pulse session ancestors: %w", err)
	}
	return out, nil
}

// ListPulseLaunchThreads returns thread id, subject, and goal for pre-filtered threadIDs.
func (r *SessionRepo) ListPulseLaunchThreads(ctx context.Context, threadIDs []int64) ([]sessionports.PulseLaunchThreadRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT id, subject, goal
		FROM threads
		WHERE id = ANY($1::bigint[])
		ORDER BY id ASC
	`, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("list pulse launch threads: %w", err)
	}
	defer rows.Close()

	var out []sessionports.PulseLaunchThreadRow
	for rows.Next() {
		var row sessionports.PulseLaunchThreadRow
		if err := rows.Scan(&row.ThreadID, &row.Subject, &row.Goal); err != nil {
			return nil, fmt.Errorf("scan pulse launch thread: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pulse launch threads: %w", err)
	}
	return out, nil
}

func (r *SessionRepo) ListPulseCallerOpenThreadSessionIDs(ctx context.Context, userID, agentID, sessionID int64, openSessionIDs []int64) ([]int64, error) {
	if len(openSessionIDs) == 0 || userID <= 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	var (
		query string
		args  []any
	)
	if sessionID > 0 {
		query = `
			SELECT DISTINCT s.id
			FROM sessions s
			JOIN thread_participants tp
			  ON tp.agent_id = s.agent_id
			 AND (tp.session_id IS NULL OR tp.session_id = s.id)
			JOIN threads t ON t.id = tp.thread_id
			JOIN thread_participants caller_tp ON caller_tp.thread_id = t.id
			WHERE s.id = ANY($1::bigint[])
			  AND t.state = 'open'
			  AND (
			    caller_tp.session_id = $2
			    OR ($3::bigint > 0 AND caller_tp.session_id IS NULL AND caller_tp.agent_id = $3)
			  )
		`
		args = []any{openSessionIDs, sessionID, agentID}
	} else {
		query = `
			SELECT DISTINCT s.id
			FROM sessions s
			JOIN thread_participants tp
			  ON tp.agent_id = s.agent_id
			 AND (tp.session_id IS NULL OR tp.session_id = s.id)
			JOIN threads t ON t.id = tp.thread_id
			JOIN thread_participants caller_tp ON caller_tp.thread_id = t.id
			JOIN agents ca ON ca.id = caller_tp.agent_id
			JOIN machines cm ON cm.id = ca.machine_id
			WHERE s.id = ANY($1::bigint[])
			  AND t.state = 'open'
			  AND cm.owner_user_id = $2
			  AND ca.agent_type = 'human'
		`
		args = []any{openSessionIDs, userID}
	}
	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list pulse caller open thread sessions: %w", err)
	}
	defer rows.Close()

	var out []int64
	for rows.Next() {
		var sid int64
		if err := rows.Scan(&sid); err != nil {
			return nil, fmt.Errorf("scan pulse caller open thread session: %w", err)
		}
		out = append(out, sid)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pulse caller open thread sessions: %w", err)
	}
	return out, nil
}

const pulseHandoffStatesSQL = `'handoff_note', 'launch', 'hibernated'`

// pulseOpenSessionsQuery builds the query text of ListPulseOpenSessions. What
// exists is listed: a sleeping session keeps its place (#1020).
func pulseOpenSessionsQuery() string {
	return `
		SELECT s.agent_id, s.id, s.code, COALESCE(s.role, ''), COALESCE(s.adapter, ''), COALESCE(s.session_key, ''),
		       s.started_at, s.last_seen_at,
		       s.wake_mode, COALESCE(sd.deliverer, s.deliverer), COALESCE(sd.heartbeat_at, s.deliverer_at),
		       s.pid, s.cwd, s.delivery_blocked, s.delivery_blocked_at, s.model,
		       s.tool_account_id, COALESCE(ta.provider, ''), COALESCE(ta.label, ''),
		       sm.context_used, sm.context_max, sm.nature, sm.metric_state, sm.metric_reason, sm.measured_at, sm.measured_for,
		       hh.state IS NOT NULL AS hibernated, COALESCE(hn.state, '') AS handoff_state,
		       s.relaunch_of, s.spawn_action_id,
		       COALESCE(sa.requester_kind, ''), sa.requester_session_id, COALESCE(sa.requester_handle, ''),
		       COALESCE(
		           CASE WHEN (sa.parameters->>'` + apiv3.ParamThreadID + `') ~ '^[0-9]+$' THEN (sa.parameters->>'` + apiv3.ParamThreadID + `')::bigint END,
		           CASE WHEN (sa.result->>'thread_id') ~ '^[0-9]+$' THEN (sa.result->>'thread_id')::bigint END,
		           sa.origin_thread_id
		       ) AS launch_thread_id
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN tool_accounts ta ON ta.id = s.tool_account_id
		LEFT JOIN session_deliverers sd ON sd.session_id = s.id
		LEFT JOIN session_metrics sm ON sm.session_id = s.id
		LEFT JOIN actions sa ON sa.id = s.spawn_action_id
		LEFT JOIN LATERAL (
			SELECT h.state
			FROM handoffs h
			WHERE h.session_id = s.id
			  AND h.state IN ('hibernated', 'launch')
			ORDER BY h.id DESC
			LIMIT 1
		) hh ON TRUE
		LEFT JOIN LATERAL (
			SELECT h.state
			FROM handoffs h
			WHERE h.session_id = s.id
			  AND h.state IN (` + pulseHandoffStatesSQL + `)
			ORDER BY h.id DESC
			LIMIT 1
		) hn ON TRUE
		WHERE s.agent_id = ANY($1::bigint[])
		  AND (s.ended_at IS NULL OR hh.state IS NOT NULL)
		  AND (
		    $2::boolean
		    OR m.owner_user_id = $3
		    OR EXISTS (
		      SELECT 1
		      FROM thread_participants tp
		      JOIN threads t ON t.id = tp.thread_id
		      WHERE tp.session_id = s.id
		        AND t.state = 'open'
		        AND (
		          t.owner_user_id = $3
		          OR EXISTS (
		            SELECT 1
		            FROM team_members tm
		            JOIN teams team ON team.id = tm.team_id
		            LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
		            WHERE tm.team_id = t.team_id
		              AND tm.user_id = $3
		              AND COALESCE(mb.role, 'member') <> 'guest'
		          )
		        )
		    )
		  )
	`
}

const pulseOpenSessionsOrder = `
		ORDER BY s.agent_id ASC, s.id ASC
	`

func pulseSessionAncestorsQuery() string {
	return `
		WITH RECURSIVE anc(sid, depth) AS (
			SELECT id, 0 FROM sessions WHERE id = ANY($1::bigint[])
			UNION
			SELECT s.relaunch_of, a.depth + 1
			FROM anc a
			JOIN sessions s ON s.id = a.sid
			WHERE s.relaunch_of IS NOT NULL AND a.depth < 20
		)
		SELECT DISTINCT s.id, s.code, s.agent_id, ag.name, ag.agent_type,
		       CASE WHEN ag.agent_type = 'human' THEN ag.name || '@odea' ELSE ag.name || '@' || m.name END AS handle,
		       COALESCE(m.owner_user_id, 0),
		       COALESCE(NULLIF(ou.display_name, ''), ou.login, ''),
		       s.relaunch_of,
		       (s.ended_at IS NOT NULL) AS ended,
		       COALESCE(sa.requester_kind, ''),
		       sa.requester_session_id,
		       COALESCE(sa.requester_handle, ''),
		       COALESCE(
		           CASE WHEN (sa.parameters->>'` + apiv3.ParamThreadID + `') ~ '^[0-9]+$' THEN (sa.parameters->>'` + apiv3.ParamThreadID + `')::bigint END,
		           CASE WHEN (sa.result->>'thread_id') ~ '^[0-9]+$' THEN (sa.result->>'thread_id')::bigint END,
		           sa.origin_thread_id
		       ) AS launch_thread_id
		FROM anc
		JOIN sessions s ON s.id = anc.sid
		JOIN agents ag ON ag.id = s.agent_id
		JOIN machines m ON m.id = ag.machine_id
		LEFT JOIN users ou ON ou.id = m.owner_user_id
		LEFT JOIN actions sa ON sa.id = s.spawn_action_id
		WHERE m.retired_at IS NULL
		  AND (
		    $2::boolean
		    OR m.owner_user_id = $3
		    OR EXISTS (
		      SELECT 1
		      FROM thread_participants tp
		      JOIN threads t ON t.id = tp.thread_id
		      WHERE tp.session_id = s.id
		        AND (
		          t.owner_user_id = $3
		          OR EXISTS (
		            SELECT 1
		            FROM team_members tm
		            JOIN teams team ON team.id = tm.team_id
		            LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
		            WHERE tm.team_id = t.team_id
		              AND tm.user_id = $3
		              AND COALESCE(mb.role, 'member') <> 'guest'
		          )
		        )
		    )
		  )
		ORDER BY s.id ASC
	`
}

// pulseAgentsQuery builds the query text of ListPulseAgents, without its order.
func pulseAgentsQuery() string {
	return `
		SELECT a.id, m.id, COALESCE(m.owner_user_id, 0),
		       COALESCE(NULLIF(ou.display_name, ''), ou.login, ''),
		       a.name, m.name, m.kind, a.agent_type,
		       COALESCE(NULLIF(a.repo, ''), 'aucun'), a.created_at, a.last_seen_at,
		       CASE WHEN a.agent_type = 'human' THEN a.name || '@odea' ELSE a.name || '@' || m.name END AS handle
		FROM agents a
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN users ou ON ou.id = m.owner_user_id
		WHERE m.retired_at IS NULL
		  AND (
		    $1::boolean
		    OR m.owner_user_id = $2
		    OR EXISTS (
		      SELECT 1
		      FROM sessions s
		      JOIN thread_participants tp ON tp.session_id = s.id
		      JOIN threads t ON t.id = tp.thread_id
		      WHERE s.agent_id = a.id
		        AND (s.ended_at IS NULL OR EXISTS (SELECT 1 FROM handoffs h WHERE h.session_id = s.id AND h.state IN ('hibernated', 'launch')))
		        AND t.state = 'open'
		        AND (
		          t.owner_user_id = $2
		          OR EXISTS (
		            SELECT 1
		            FROM team_members tm
		            JOIN teams team ON team.id = tm.team_id
		            LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
		            WHERE tm.team_id = t.team_id
		              AND tm.user_id = $2
		              AND COALESCE(mb.role, 'member') <> 'guest'
		          )
		        )
		    )
		  )
`
}

const (
	pulseAgentsOrder = `
		ORDER BY handle ASC
	`
	pulseAgentsOfThreadClause = `
		  AND a.id IN (SELECT agent_id FROM thread_participants WHERE thread_id = $3)
	`
	// The sessions of the thread: the participating ones, and every session of an
	// agent that participates without naming one.
	pulseSessionsOfThreadClause = `
		  AND EXISTS (
		      SELECT 1 FROM thread_participants p
		      WHERE p.thread_id = $4
		        AND p.agent_id = s.agent_id
		        AND (p.session_id IS NULL OR p.session_id = s.id)
		  )
	`
)
