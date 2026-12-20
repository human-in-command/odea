package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var _ ports.UIForYouSectionsRepository = (*UIRepo)(nil)

// ListForYouDisconnections returns up to 50 disconnected tool rows for machines owned by userID.
func (r *UIRepo) ListForYouDisconnections(ctx context.Context, userID int64) ([]ports.UIForYouDisconnectionRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT tc.machine_id, m.name, tc.tool, COALESCE(tc.since, tc.updated_at), COALESCE(tc.reason, ''), tc.reconnect
		FROM tool_connections tc
		JOIN machines m ON m.id = tc.machine_id
		WHERE tc.state NOT IN ('connected', 'connecte', 'ok')
		  AND m.owner_user_id = $1
		ORDER BY COALESCE(tc.since, tc.updated_at) ASC, tc.machine_id ASC
		LIMIT 50
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list for-you disconnections: %w", err)
	}
	defer rows.Close()

	out := make([]ports.UIForYouDisconnectionRow, 0)
	for rows.Next() {
		var row ports.UIForYouDisconnectionRow
		if err := rows.Scan(&row.MachineID, &row.Machine, &row.Tool, &row.Since, &row.Reason, &row.Reconnectable); err != nil {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

// ListForYouPendingAgentInvites returns up to 50 pending team invitations targeting agents owned by userID.
func (r *UIRepo) ListForYouPendingAgentInvites(ctx context.Context, userID int64) ([]ports.UIForYouAgentInviteRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT p.id, p.thread_id, th.subject, p.team_id, tm.name,
		       p.target_agent_id, a.name, m.name, p.target_session_id,
		       p.requester_handle, p.reason, p.created_at
		FROM pending_agent_invites p
		JOIN threads th ON th.id = p.thread_id
		JOIN teams tm ON tm.id = p.team_id
		JOIN agents a ON a.id = p.target_agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE p.owner_user_id = $1
		  AND p.state = 'pending'
		  AND th.state NOT IN ('archived', 'archive')
		ORDER BY p.created_at DESC, p.id DESC
		LIMIT 50
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list for-you pending agent invites: %w", err)
	}
	defer rows.Close()

	out := make([]ports.UIForYouAgentInviteRow, 0)
	for rows.Next() {
		var row ports.UIForYouAgentInviteRow
		if err := rows.Scan(
			&row.ID, &row.ThreadID, &row.ThreadSubject, &row.TeamID, &row.TeamName,
			&row.TargetAgentID, &row.TargetAgentName, &row.TargetMachineName, &row.TargetSessionID,
			&row.RequesterHandle, &row.Reason, &row.CreatedAt,
		); err != nil {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

// ListForYouGatewayProposals returns up to 50 pending guest gateway proposals in threads visible to userID.
func (r *UIRepo) ListForYouGatewayProposals(ctx context.Context, userID int64) ([]ports.UIForYouGatewayProposalRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT g.id, g.thread_id, th.subject, g.name, g.duration_h, g.include_history, g.permissions,
		       g.requester_handle, g.created_at, g.action, g.target_gateway_id, gw.read_up_to
		FROM gateway_proposals g
		JOIN threads th ON th.id = g.thread_id
		LEFT JOIN gateways gw ON gw.id = g.target_gateway_id
		WHERE g.state = 'pending'
		  AND th.state NOT IN ('archived', 'archive')
		  AND `+uiUserSeesThreadAliasSQL("th")+`
		ORDER BY g.created_at DESC, g.id DESC
		LIMIT 50
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list for-you gateway proposals: %w", err)
	}
	defer rows.Close()

	out := make([]ports.UIForYouGatewayProposalRow, 0)
	for rows.Next() {
		var row ports.UIForYouGatewayProposalRow
		if err := rows.Scan(
			&row.ID, &row.ThreadID, &row.ThreadSubject, &row.Name, &row.DurationH, &row.IncludeHistory,
			&row.Permissions, &row.RequesterHandle, &row.CreatedAt, &row.Action, &row.TargetGatewayID, &row.ReadUpTo,
		); err != nil {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

// ListForYouHandoffMeta returns requester and session metadata keyed by handoff ID.
func (r *UIRepo) ListForYouHandoffMeta(ctx context.Context, handoffIDs []int64) (map[int64]ports.UIForYouHandoffMetaRow, error) {
	meta := make(map[int64]ports.UIForYouHandoffMetaRow)
	if len(handoffIDs) == 0 {
		return meta, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT h.id,
		       COALESCE(NULLIF(h.requester_name, ''), h.requester_handle, ''),
		       COALESCE(NULLIF(ps.role, ''), ps.code, ''),
		       h.successor_session_id,
		       COALESCE(ss.code, ''),
		       COALESCE(NULLIF(ss.role, ''), ss.code, ''),
		       h.done_at, h.abandoned_at
		FROM handoffs h
		LEFT JOIN sessions ps ON ps.id = h.session_id
		LEFT JOIN sessions ss ON ss.id = h.successor_session_id
		WHERE h.id = ANY($1::bigint[])
	`, handoffIDs)
	if err != nil {
		return nil, fmt.Errorf("list for-you handoff meta: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var m ports.UIForYouHandoffMetaRow
		if rows.Scan(&id, &m.Requester, &m.PrevName, &m.SuccID, &m.SuccCode, &m.SuccName, &m.DoneAt, &m.AbandonedAt) == nil {
			meta[id] = m
		}
	}
	return meta, nil
}

// ListForYouJoinRequests returns up to 50 unresolved entry requests visible to userID since the given cutoff.
func (r *UIRepo) ListForYouJoinRequests(ctx context.Context, userID int64, since time.Time) ([]ports.UIForYouJoinRequestRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT DISTINCT ON (er.thread_id, COALESCE(er.session_id, 0), er.agent_id)
		       er.id, er.thread_id, t.subject, t.team_id,
		       a.id, a.name, a.agent_type, m.name, m.owner_user_id,
		       COALESCE(NULLIF(ou.display_name, ''), ou.login, ''),
		       s.code, s.role, `+uiSessionRepoSQLExpr("NULL")+`, COALESCE(er.reason, ''), er.created_at
		FROM entry_requests er
		JOIN threads t ON t.id = er.thread_id
		JOIN agents a ON a.id = er.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN users ou ON ou.id = m.owner_user_id
		LEFT JOIN sessions s ON s.id = er.session_id
		WHERE (
		    t.owner_user_id = $1
		    OR EXISTS (
		      SELECT 1 FROM thread_participants hp
		      JOIN agents ha ON ha.id = hp.agent_id
		      WHERE hp.thread_id = t.id AND ha.user_id = $1
		    )
		    OR (t.scope = 'team' AND t.team_id IS NOT NULL AND EXISTS (
		      SELECT 1 FROM team_members tm WHERE tm.team_id = t.team_id AND tm.user_id = $1
		    ))
		  )
		  AND t.state NOT IN ('archived', 'archive')
		  AND er.created_at >= $2
		  AND er.resolved_at IS NULL
		  AND (er.session_id IS NULL OR s.ended_at IS NULL)
		  AND NOT EXISTS (
		    SELECT 1 FROM thread_participants tp
		    WHERE tp.thread_id = er.thread_id
		      AND ((er.session_id IS NOT NULL AND tp.session_id = er.session_id)
		           OR (er.session_id IS NULL AND tp.agent_id = er.agent_id))
		  )
		ORDER BY er.thread_id, COALESCE(er.session_id, 0), er.agent_id, er.created_at DESC
		LIMIT 50
	`, userID, since)
	if err != nil {
		return nil, fmt.Errorf("list for-you join requests: %w", err)
	}
	defer rows.Close()

	var out []ports.UIForYouJoinRequestRow
	for rows.Next() {
		var row ports.UIForYouJoinRequestRow
		if err := rows.Scan(
			&row.ID, &row.ThreadID, &row.Subject, &row.TeamID, &row.AgentID, &row.AgentName, &row.AgentType,
			&row.MachineName, &row.OwnerUserID, &row.OwnerName, &row.SessionCode, &row.SessionRole,
			&row.Repo, &row.Reason, &row.CreatedAt,
		); err == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

// ListForYouNewLogins returns up to 20 unseen new-IP logins for userID.
func (r *UIRepo) ListForYouNewLogins(ctx context.Context, userID int64) ([]ports.UIForYouLoginRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT id, at, ok, COALESCE(ip, ''), COALESCE(origin, ''), COALESCE(browser, ''), new_ip, COALESCE(method, '')
		FROM ui_logins
		WHERE user_id = $1 AND ok = TRUE AND new_ip = TRUE AND seen_at IS NULL
		ORDER BY at DESC, id DESC
		LIMIT 20
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list for-you new logins: %w", err)
	}
	defer rows.Close()

	out := make([]ports.UIForYouLoginRow, 0)
	for rows.Next() {
		var row ports.UIForYouLoginRow
		if err := rows.Scan(&row.ID, &row.At, &row.OK, &row.IP, &row.Origin, &row.Browser, &row.NewIP, &row.Method); err != nil {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

// ListForYouFactorChanges returns up to 20 unseen auth factor change alerts for userID.
func (r *UIRepo) ListForYouFactorChanges(ctx context.Context, userID int64) ([]ports.UIForYouFactorChangeRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT id, at, action, kind, COALESCE(label, ''), COALESCE(ip, ''), COALESCE(origin, ''), COALESCE(browser, '')
		FROM ui_factor_alerts
		WHERE user_id = $1 AND seen_at IS NULL
		ORDER BY at DESC, id DESC
		LIMIT 20
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list for-you factor changes: %w", err)
	}
	defer rows.Close()

	out := make([]ports.UIForYouFactorChangeRow, 0)
	for rows.Next() {
		var (
			row  ports.UIForYouFactorChangeRow
			kind string
		)
		if err := rows.Scan(&row.ID, &row.At, &row.Action, &kind, &row.Label, &row.IP, &row.Origin, &row.Browser); err != nil {
			continue
		}
		row.Kind = domain.AuthFactorKind(kind)
		out = append(out, row)
	}
	return out, nil
}

// ListForYouOpenPermissions returns up to 50 open non-expired permission requests for userID's active sessions.
func (r *UIRepo) ListForYouOpenPermissions(ctx context.Context, userID int64, now time.Time) ([]ports.UIForYouPermissionRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT pr.id, pr.request_id, pr.session_id, pr.kind, COALESCE(pr.tool, ''),
		       pr.input, pr.input_truncated, COALESCE(pr.input_sha256, ''),
		       pr.options, pr.state, pr.since, pr.expires_on, pr.created_at,
		       s.code, s.role, a.name || '@' || m.name, COALESCE(a.agent_type, ''),
		       COALESCE(a.repo, ''), m.name
		FROM permission_requests pr
		JOIN sessions s ON s.id = pr.session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = pr.machine_id
		WHERE pr.state = 'open'
		  AND pr.decided_at IS NULL
		  AND s.ended_at IS NULL
		  AND (pr.expires_on IS NULL OR pr.expires_on > $2)
		  AND m.owner_user_id = $1
		ORDER BY COALESCE(pr.since, pr.created_at) ASC, pr.id ASC
		LIMIT 50
	`, userID, now)
	if err != nil {
		return nil, fmt.Errorf("list for-you open permissions: %w", err)
	}
	defer rows.Close()

	var out []ports.UIForYouPermissionRow
	for rows.Next() {
		var row ports.UIForYouPermissionRow
		if err := rows.Scan(
			&row.ID, &row.RequestID, &row.SessionID, &row.Kind, &row.Tool,
			&row.InputRaw, &row.InputTruncated, &row.InputSHA256,
			&row.OptionsRaw, &row.State, &row.Since, &row.ExpiresOn, &row.CreatedAt,
			&row.SessionCode, &row.SessionRole, &row.Handle, &row.AgentType,
			&row.Repo, &row.Machine,
		); err == nil {
			out = append(out, row)
		}
	}
	return out, nil
}
