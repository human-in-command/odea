package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIForYouSectionsRepository = (*UIRepo)(nil)

func forYouSimpleSectionsQuery() string {
	return `
		SELECT section, ord, id, ref1, ref2, ref3, opt1, int_val, ts, b1, b2, s1, s2, s3, s4, s5, s6
		FROM (
			SELECT 'disconnect'::text AS section,
			       row_number() OVER (ORDER BY COALESCE(tc.since, tc.updated_at) ASC, tc.machine_id ASC) AS ord,
			       tc.machine_id AS id,
			       0::bigint AS ref1, 0::bigint AS ref2, 0::bigint AS ref3,
			       NULL::bigint AS opt1, 0 AS int_val,
			       COALESCE(tc.since, tc.updated_at) AS ts,
			       tc.reconnect AS b1, FALSE AS b2,
			       m.name AS s1, tc.tool AS s2, COALESCE(tc.reason, '') AS s3,
			       '' AS s4, '' AS s5, '' AS s6
			FROM tool_connections tc
			JOIN machines m ON m.id = tc.machine_id
			WHERE tc.state NOT IN ('connected', 'connecte', 'ok')
			  AND m.owner_user_id = $1
			ORDER BY COALESCE(tc.since, tc.updated_at) ASC, tc.machine_id ASC
			LIMIT 50
		) AS disconn
		UNION ALL
		SELECT section, ord, id, ref1, ref2, ref3, opt1, int_val, ts, b1, b2, s1, s2, s3, s4, s5, s6
		FROM (
			SELECT 'invite'::text AS section,
			       row_number() OVER (ORDER BY p.created_at DESC, p.id DESC) AS ord,
			       p.id, p.thread_id AS ref1, p.team_id AS ref2, p.target_agent_id AS ref3,
			       p.target_session_id AS opt1, 0 AS int_val,
			       p.created_at AS ts,
			       FALSE AS b1, FALSE AS b2,
			       th.subject AS s1, tm.name AS s2, p.reason AS s3,
			       a.name AS s4, m.name AS s5, p.requester_handle AS s6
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
		) AS invites
		UNION ALL
		SELECT section, ord, id, ref1, ref2, ref3, opt1, int_val, ts, b1, b2, s1, s2, s3, s4, s5, s6
		FROM (
			SELECT 'gateway'::text AS section,
			       row_number() OVER (ORDER BY g.created_at DESC, g.id DESC) AS ord,
			       g.id, g.thread_id AS ref1, COALESCE(g.target_gateway_id, 0) AS ref2, 0::bigint AS ref3,
			       gw.read_up_to AS opt1, g.duration_h AS int_val,
			       g.created_at AS ts,
			       g.include_history AS b1, (g.target_gateway_id IS NOT NULL) AS b2,
			       th.subject AS s1, g.name AS s2, g.permissions AS s3,
			       g.requester_handle AS s4, g.action AS s5, '' AS s6
			FROM gateway_proposals g
			JOIN threads th ON th.id = g.thread_id
			LEFT JOIN gateways gw ON gw.id = g.target_gateway_id
			WHERE g.state = 'pending'
			  AND th.state NOT IN ('archived', 'archive')
			  AND ` + uiUserSeesThreadAliasSQL("th") + `
			ORDER BY g.created_at DESC, g.id DESC
			LIMIT 50
		) AS gateways
		UNION ALL
		SELECT section, ord, id, ref1, ref2, ref3, opt1, int_val, ts, b1, b2, s1, s2, s3, s4, s5, s6
		FROM (
			SELECT 'login'::text AS section,
			       row_number() OVER (ORDER BY at DESC, id DESC) AS ord,
			       id, 0::bigint AS ref1, 0::bigint AS ref2, 0::bigint AS ref3,
			       NULL::bigint AS opt1, 0 AS int_val,
			       at AS ts,
			       ok AS b1, new_ip AS b2,
			       COALESCE(ip, '') AS s1, COALESCE(origin, '') AS s2, COALESCE(browser, '') AS s3,
			       COALESCE(method, '') AS s4, '' AS s5, '' AS s6
			FROM ui_logins
			WHERE user_id = $1 AND ok = TRUE AND new_ip = TRUE AND seen_at IS NULL
			ORDER BY at DESC, id DESC
			LIMIT 20
		) AS logins
		UNION ALL
		SELECT section, ord, id, ref1, ref2, ref3, opt1, int_val, ts, b1, b2, s1, s2, s3, s4, s5, s6
		FROM (
			SELECT 'factor'::text AS section,
			       row_number() OVER (ORDER BY at DESC, id DESC) AS ord,
			       id, 0::bigint AS ref1, 0::bigint AS ref2, 0::bigint AS ref3,
			       NULL::bigint AS opt1, 0 AS int_val,
			       at AS ts,
			       FALSE AS b1, FALSE AS b2,
			       COALESCE(ip, '') AS s1, COALESCE(origin, '') AS s2, COALESCE(browser, '') AS s3,
			       action AS s4, kind AS s5, COALESCE(label, '') AS s6
			FROM ui_factor_alerts
			WHERE user_id = $1 AND seen_at IS NULL
			ORDER BY at DESC, id DESC
			LIMIT 20
		) AS factors
		ORDER BY section ASC, ord ASC
	`
}

// ListForYouSimpleSections loads the five bounded per-user non-thread sections in one query.
func (r *UIRepo) ListForYouSimpleSections(ctx context.Context, userID int64) (uiports.UIForYouSimpleSections, error) {
	out := uiports.UIForYouSimpleSections{
		Disconnections:  make([]uiports.UIForYouDisconnectionRow, 0),
		PendingInvites:  make([]uiports.UIForYouAgentInviteRow, 0),
		GatewayProposal: make([]uiports.UIForYouGatewayProposalRow, 0),
		NewLogins:       make([]uiports.UIForYouLoginRow, 0),
		FactorChanges:   make([]uiports.UIForYouFactorChangeRow, 0),
	}
	rows, err := r.q(ctx).Query(ctx, forYouSimpleSectionsQuery(), userID)
	if err != nil {
		return out, fmt.Errorf("list for-you simple sections: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		appendForYouSimpleSectionRow(rows, &out)
	}
	return out, nil
}

func appendForYouSimpleSectionRow(rows pgx.Rows, out *uiports.UIForYouSimpleSections) {
	var (
		section                   string
		ord, id, ref1, ref2, ref3 int64
		opt1                      *int64
		intVal                    int
		ts                        *time.Time
		b1, b2                    bool
		s1, s2, s3, s4, s5, s6    string
	)
	if err := rows.Scan(
		&section, &ord, &id, &ref1, &ref2, &ref3, &opt1, &intVal, &ts, &b1, &b2,
		&s1, &s2, &s3, &s4, &s5, &s6,
	); err != nil {
		return
	}
	switch section {
	case "disconnect":
		out.Disconnections = append(out.Disconnections, uiports.UIForYouDisconnectionRow{
			MachineID: id, Machine: s1, Tool: s2, Since: ts, Reason: s3, Reconnectable: b1,
		})
	case "invite":
		out.PendingInvites = append(out.PendingInvites, uiports.UIForYouAgentInviteRow{
			ID: id, ThreadID: ref1, ThreadSubject: s1, TeamID: ref2, TeamName: s2,
			TargetAgentID: ref3, TargetAgentName: s4, TargetMachineName: s5, TargetSessionID: opt1,
			RequesterHandle: s6, Reason: s3, CreatedAt: derefTime(ts),
		})
	case "gateway":
		var targetGW *int64
		if b2 {
			v := ref2
			targetGW = &v
		}
		out.GatewayProposal = append(out.GatewayProposal, uiports.UIForYouGatewayProposalRow{
			ID: id, ThreadID: ref1, ThreadSubject: s1, Name: s2, DurationH: intVal,
			IncludeHistory: b1, Permissions: s3, RequesterHandle: s4, CreatedAt: derefTime(ts),
			Action: s5, TargetGatewayID: targetGW, ReadUpTo: opt1,
		})
	case "login":
		out.NewLogins = append(out.NewLogins, uiports.UIForYouLoginRow{
			ID: id, At: derefTime(ts), OK: b1, IP: s1, Origin: s2, Browser: s3, NewIP: b2, Method: s4,
		})
	case "factor":
		out.FactorChanges = append(out.FactorChanges, uiports.UIForYouFactorChangeRow{
			ID: id, At: derefTime(ts), Action: domain.AuthFactorAction(s4), Kind: domain.AuthFactorKind(s5),
			Label: s6, IP: s1, Origin: s2, Browser: s3,
		})
	}
}

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

// ListForYouHandoffMeta returns requester and session metadata keyed by handoff ID.
func (r *UIRepo) ListForYouHandoffMeta(ctx context.Context, handoffIDs []int64) (map[int64]uiports.UIForYouHandoffMetaRow, error) {
	meta := make(map[int64]uiports.UIForYouHandoffMetaRow)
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
		var m uiports.UIForYouHandoffMetaRow
		if rows.Scan(&id, &m.Requester, &m.PrevName, &m.SuccID, &m.SuccCode, &m.SuccName, &m.DoneAt, &m.AbandonedAt) == nil {
			meta[id] = m
		}
	}
	return meta, nil
}

// ListForYouJoinRequests returns up to 50 unresolved entry requests visible to userID since the given cutoff.
func (r *UIRepo) ListForYouJoinRequests(ctx context.Context, userID int64, since time.Time) ([]uiports.UIForYouJoinRequestRow, error) {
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

	var out []uiports.UIForYouJoinRequestRow
	for rows.Next() {
		var row uiports.UIForYouJoinRequestRow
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

// ListForYouOpenPermissions returns up to 50 open non-expired permission requests for userID's active sessions.
func (r *UIRepo) ListForYouOpenPermissions(ctx context.Context, userID int64, now time.Time) ([]uiports.UIForYouPermissionRow, error) {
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

	var out []uiports.UIForYouPermissionRow
	for rows.Next() {
		var row uiports.UIForYouPermissionRow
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
