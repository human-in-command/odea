package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIOverviewThreadsRepository       = (*UIRepo)(nil)
	_ uiports.UIOverviewThreadMembersRepository = (*UIRepo)(nil)
)

// ListOverviewThreads returns visible open threads plus non-archived closed threads active in the window.
func (r *UIRepo) ListOverviewThreads(ctx context.Context, userID int64, windowStart time.Time, allTime bool) ([]uiports.UIOverviewThreadRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT id, subject, state, type, last_activity_at,
		       scope, team_id, team_visibility, team_name, org_name
		FROM (
			(
				SELECT t.id, t.subject, t.state, t.type, t.last_activity_at,
				       t.scope, t.team_id, COALESCE(t.team_visibility, 'team') AS team_visibility,
				       COALESCE(tm_info.name, '') AS team_name, COALESCE(org_info.name, '') AS org_name
				FROM threads t
				LEFT JOIN teams tm_info ON tm_info.id = t.team_id
				LEFT JOIN organizations org_info ON org_info.id = tm_info.organization_id
				WHERE t.state = 'open'
				  AND `+uiUserSeesThreadSQL+`
				ORDER BY t.last_activity_at DESC, t.id DESC
				LIMIT 500
			)
			UNION ALL
			(
				SELECT t.id, t.subject, t.state, t.type, t.last_activity_at,
				       t.scope, t.team_id, COALESCE(t.team_visibility, 'team') AS team_visibility,
				       COALESCE(tm_info.name, '') AS team_name, COALESCE(org_info.name, '') AS org_name
				FROM threads t
				LEFT JOIN teams tm_info ON tm_info.id = t.team_id
				LEFT JOIN organizations org_info ON org_info.id = tm_info.organization_id
				WHERE t.state <> 'open' AND t.state <> 'archived'
				  AND ($2::boolean OR t.last_activity_at >= $3)
				  AND `+uiUserSeesThreadSQL+`
				ORDER BY t.last_activity_at DESC, t.id DESC
				LIMIT 200
			)
		) combined
		ORDER BY (state = 'open') DESC, last_activity_at DESC, id DESC
	`, userID, allTime, windowStart)
	if err != nil {
		return nil, fmt.Errorf("list overview threads: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewThreadRow
	for rows.Next() {
		var (
			row   uiports.UIOverviewThreadRow
			state string
		)
		if err := rows.Scan(
			&row.ID, &row.Subject, &state, &row.Type, &row.LastActivityAt,
			&row.Scope, &row.TeamID, &row.TeamVisibility, &row.TeamName, &row.OrgName,
		); err == nil {
			row.State = domain.ThreadState(state)
			out = append(out, row)
		}
	}
	return out, nil
}

// ListOverviewThreadTotals returns total non-system message counts keyed by thread ID.
func (r *UIRepo) ListOverviewThreadTotals(ctx context.Context, threadIDs []int64) (map[int64]int, error) {
	out := make(map[int64]int, len(threadIDs))
	if len(threadIDs) == 0 {
		return out, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT thread_id, COUNT(*)
		FROM messages
		WHERE thread_id = ANY($1::bigint[]) AND kind != 'system' AND deleted_at IS NULL AND archived_at IS NULL
		GROUP BY thread_id
	`, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("list overview thread totals: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var tid int64
		var cnt int
		if rows.Scan(&tid, &cnt) == nil {
			out[tid] = cnt
		}
	}
	return out, nil
}

// ListOverviewThreadMessages returns non-system messages in threadIDs since windowStart.
func (r *UIRepo) ListOverviewThreadMessages(ctx context.Context, threadIDs []int64, windowStart time.Time) ([]uiports.UIOverviewThreadMessageRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT m.thread_id, m.created_at, COALESCE(s.code, ''), m.author_agent,
		       COALESCE(a.agent_type, ''), COALESCE(a.name, ''), COALESCE(mach.name, ''),
		       COALESCE(a.user_id, mach.owner_user_id, 0),
		       COALESCE(NULLIF(au.display_name, ''), au.login, '')
		FROM messages m
		LEFT JOIN sessions s ON s.id = m.author_session
		LEFT JOIN agents a ON a.id = m.author_agent
		LEFT JOIN machines mach ON mach.id = a.machine_id
		LEFT JOIN users au ON au.id = COALESCE(a.user_id, mach.owner_user_id)
		WHERE m.thread_id = ANY($1::bigint[]) AND m.kind != 'system' AND m.deleted_at IS NULL AND m.archived_at IS NULL
		  AND m.created_at >= $2
		ORDER BY m.thread_id ASC, m.id ASC
	`, threadIDs, windowStart)
	if err != nil {
		return nil, fmt.Errorf("list overview thread messages: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewThreadMessageRow
	for rows.Next() {
		var row uiports.UIOverviewThreadMessageRow
		if rows.Scan(
			&row.ThreadID, &row.CreatedAt, &row.SessionCode, &row.AuthorAgentID,
			&row.AgentType, &row.AgentName, &row.MachineName,
			&row.OwnerUserID, &row.OwnerDisplayName,
		) == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

// ListOverviewThreadParticipants returns open or hibernated session participants for threadIDs.
func (r *UIRepo) ListOverviewThreadParticipants(ctx context.Context, threadIDs []int64) ([]uiports.UIOverviewThreadParticipantRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT tp.thread_id, s.code
		FROM thread_participants tp
		JOIN sessions s ON s.id = tp.session_id
		WHERE tp.thread_id = ANY($1::bigint[])
		  AND (s.ended_at IS NULL OR EXISTS (SELECT 1 FROM handoffs h WHERE h.session_id = s.id AND h.state = 'hibernated'))
		ORDER BY tp.thread_id ASC, s.id ASC
	`, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("list overview thread participants: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewThreadParticipantRow
	for rows.Next() {
		var row uiports.UIOverviewThreadParticipantRow
		if rows.Scan(&row.ThreadID, &row.SessionCode) == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

// ListOverviewThreadHumanMembers returns human participants for threadIDs.
func (r *UIRepo) ListOverviewThreadHumanMembers(ctx context.Context, threadIDs []int64) ([]uiports.UIOverviewHumanMemberRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT tp.thread_id, a.id, CASE WHEN a.agent_type IN ('human', 'humain') THEN a.name || '@odea' ELSE a.name || '@' || m.name END,
		       COALESCE(a.user_id, 0), COALESCE(NULLIF(hu.display_name, ''), hu.login, a.name)
		FROM thread_participants tp
		JOIN agents a ON a.id = tp.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN users hu ON hu.id = a.user_id
		WHERE tp.thread_id = ANY($1::bigint[]) AND a.agent_type IN ('human', 'humain')
		ORDER BY tp.thread_id ASC, a.id ASC
	`, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("list overview thread human members: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewHumanMemberRow
	for rows.Next() {
		var row uiports.UIOverviewHumanMemberRow
		if rows.Scan(&row.ThreadID, &row.AgentID, &row.Handle, &row.UserID, &row.DisplayName) == nil {
			out = append(out, row)
		}
	}
	return out, nil
}

// ListOverviewThreadWakeups returns the next active wakeup keyed by thread ID.
func (r *UIRepo) ListOverviewThreadWakeups(ctx context.Context, threadIDs []int64) (map[int64]uiports.UIOverviewThreadWakeupRow, error) {
	out := make(map[int64]uiports.UIOverviewThreadWakeupRow, len(threadIDs))
	if len(threadIDs) == 0 {
		return out, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT DISTINCT ON (thread_id) thread_id, next_fire_at, body,
		       (interval_seconds IS NOT NULL OR days IS NOT NULL) AS recurring
		FROM wakeups
		WHERE thread_id = ANY($1::bigint[]) AND state = 'active' AND next_fire_at IS NOT NULL
		ORDER BY thread_id, next_fire_at ASC, id ASC
	`, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("list overview thread wakeups: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var tid int64
		var w uiports.UIOverviewThreadWakeupRow
		if rows.Scan(&tid, &w.At, &w.Body, &w.Recurring) == nil {
			out[tid] = w
		}
	}
	return out, nil
}

// ListOverviewThreadGuestCounts returns active guest gateway counts keyed by thread ID.
func (r *UIRepo) ListOverviewThreadGuestCounts(ctx context.Context, threadIDs []int64) (map[int64]int, error) {
	out := make(map[int64]int, len(threadIDs))
	if len(threadIDs) == 0 {
		return out, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT thread_id, COUNT(*)
		FROM gateways
		WHERE thread_id = ANY($1::bigint[]) AND revoked_at IS NULL AND expires_at > now() AND activated_at IS NOT NULL
		GROUP BY thread_id
	`, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("list overview thread guest counts: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var tid int64
		var c int
		if rows.Scan(&tid, &c) == nil {
			out[tid] = c
		}
	}
	return out, nil
}

// ListOverviewThreadLast3 returns up to three latest non-system messages per thread ID.
func (r *UIRepo) ListOverviewThreadLast3(ctx context.Context, threadIDs []int64) ([]uiports.UIOverviewLast3Row, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT t.tid, m.id, s.code,
		       COALESCE(a.id, 0),
		       COALESCE(CASE WHEN a.agent_type IN ('human', 'humain') THEN COALESCE(NULLIF(u.display_name, ''), a.name) ELSE a.name END, ''),
		       COALESCE(a.user_id, mc.owner_user_id, 0),
		       COALESCE(a.agent_type, ''),
		       m.created_at,
		       COALESCE(m.summary, ''), LEFT(m.content, 160)
		FROM unnest($1::bigint[]) AS t(tid)
		JOIN LATERAL (
		    SELECT id, author_session, author_agent, created_at, summary, content
		    FROM messages
		    WHERE thread_id = t.tid AND kind != 'system' AND deleted_at IS NULL AND archived_at IS NULL
		    ORDER BY id DESC
		    LIMIT 3
		) m ON true
		LEFT JOIN sessions s ON s.id = m.author_session
		LEFT JOIN agents a ON a.id = m.author_agent
		LEFT JOIN machines mc ON mc.id = a.machine_id
		LEFT JOIN users u ON u.id = a.user_id
		ORDER BY t.tid ASC, m.id DESC
	`, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("list overview thread last3: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIOverviewLast3Row
	for rows.Next() {
		var row uiports.UIOverviewLast3Row
		if rows.Scan(
			&row.ThreadID, &row.MessageID, &row.AuthorCode, &row.AgentID,
			&row.AuthorName, &row.AuthorOwner, &row.AgentType, &row.CreatedAt,
			&row.Summary, &row.Excerpt,
		) == nil {
			out = append(out, row)
		}
	}
	return out, nil
}
