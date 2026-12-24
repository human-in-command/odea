package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIForYouThreadsRepository = (*UIRepo)(nil)

// ListForYouCompactions returns up to 50 open compaction actions for userID's active sessions.
func (r *UIRepo) ListForYouCompactions(ctx context.Context, userID int64) ([]uiports.UIForYouCompactionRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT act.id, act.type, act.state, act.requested_at, act.requester_handle, act.parameters,
		       s.id, s.code, s.role, a.name || '@' || m.name,
		       m.id, a.agent_type, s.model, s.last_seen_at,
		       sm.context_used, sm.context_max, sm.nature, sm.metric_state, sm.metric_reason, sm.measured_at, sm.measured_for
		FROM actions act
		JOIN sessions s ON s.id = act.target_session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN session_metrics sm ON sm.session_id = s.id
		WHERE act.type = $2
		  AND act.finished_at IS NULL
		  AND s.ended_at IS NULL
		  AND m.owner_user_id = $1
		ORDER BY act.requested_at ASC, act.id ASC
		LIMIT 50
	`, userID, domain.ActionTypeSessionCompact)
	if err != nil {
		return nil, fmt.Errorf("list for-you compactions: %w", err)
	}
	defer rows.Close()

	var list []uiports.UIForYouCompactionRow
	for rows.Next() {
		var (
			row      uiports.UIForYouCompactionRow
			actState string
		)
		if err := rows.Scan(
			&row.ActionID, &row.ActionType, &actState, &row.RequestedAt, &row.RequesterHandle, &row.ParametersRaw,
			&row.SessionID, &row.SessionCode, &row.SessionRole, &row.Handle,
			&row.Measure.MachineID, &row.Measure.AgentType, &row.Measure.Model, &row.Measure.LastSeenAt,
			&row.Measure.ContextUsed, &row.Measure.ContextMax, &row.Measure.Nature, &row.Measure.MetricState,
			&row.Measure.Reason, &row.Measure.MeasuredAt, &row.Measure.MeasuredFor,
		); err == nil {
			row.ActionState = domain.ActionState(actState)
			list = append(list, row)
		}
	}
	return list, nil
}

// ListForYouContextSessions returns up to 200 active sessions with measured context usage for userID.
func (r *UIRepo) ListForYouContextSessions(ctx context.Context, userID int64) ([]uiports.UIForYouContextSessionRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT s.id, s.code, s.role, a.name || '@' || m.name, a.agent_type, `+uiSessionRepoSQLExpr("''")+`,
		       m.id, s.model, s.last_seen_at,
		       sm.context_used, sm.context_max, sm.nature, sm.metric_state, sm.metric_reason, sm.measured_at, sm.measured_for
		FROM session_metrics sm
		JOIN sessions s ON s.id = sm.session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE s.ended_at IS NULL
		  AND sm.context_used IS NOT NULL
		  AND m.owner_user_id = $1
		LIMIT 200
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list for-you context sessions: %w", err)
	}
	defer rows.Close()

	var list []uiports.UIForYouContextSessionRow
	for rows.Next() {
		var row uiports.UIForYouContextSessionRow
		if err := rows.Scan(
			&row.SessionID, &row.SessionCode, &row.SessionRole, &row.Handle, &row.Measure.AgentType, &row.Repo,
			&row.Measure.MachineID, &row.Measure.Model, &row.Measure.LastSeenAt,
			&row.ContextUsed, &row.Measure.ContextMax, &row.Measure.Nature, &row.Measure.MetricState,
			&row.Measure.Reason, &row.Measure.MeasuredAt, &row.Measure.MeasuredFor,
		); err == nil {
			list = append(list, row)
		}
	}
	return list, nil
}

// ListForYouNextWakeups returns the next active wakeup keyed by thread ID.
func (r *UIRepo) ListForYouNextWakeups(ctx context.Context, threadIDs []int64) (map[int64]uiports.UIForYouNextWakeupRow, error) {
	out := make(map[int64]uiports.UIForYouNextWakeupRow)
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
		return nil, fmt.Errorf("list for-you next wakeups: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var tid int64
		var w uiports.UIForYouNextWakeupRow
		if rows.Scan(&tid, &w.At, &w.Body, &w.Recurring) == nil {
			out[tid] = w
		}
	}
	return out, nil
}

// ListForYouLastVisibleMessages returns the latest visible message row for each thread ID.
func (r *UIRepo) ListForYouLastVisibleMessages(ctx context.Context, threadIDs []int64) ([]uiports.UIForYouLastVisibleRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT t.tid, m.id, m.kind,
		       CASE
		         WHEN a.id IS NULL THEN NULL
		         WHEN a.agent_type = 'human' THEN a.name || '@odea'
		         ELSE a.name || '@' || mach.name
		       END,
		       COALESCE(a.id, 0),
		       COALESCE(a.name, ''),
		       COALESCE(a.agent_type, ''),
		       COALESCE(a.user_id, mach.owner_user_id, 0)
		FROM unnest($1::bigint[]) AS t(tid)
		JOIN LATERAL (
		    SELECT id, kind, author_agent
		    FROM messages
		    WHERE thread_id = t.tid
		      AND deleted_at IS NULL
		      AND archived_at IS NULL
		      AND NOT (
		          kind = 'system'
		          AND event = 'goal'
		          AND (event_data->>'confirmed' = 'true' OR event_data->>'reconfirme' = 'true')
		      )
		    ORDER BY id DESC
		    LIMIT 1
		) m ON true
		LEFT JOIN agents a ON a.id = m.author_agent
		LEFT JOIN machines mach ON mach.id = a.machine_id
	`, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("list for-you last visible messages: %w", err)
	}
	defer rows.Close()

	var list []uiports.UIForYouLastVisibleRow
	for rows.Next() {
		var (
			row  uiports.UIForYouLastVisibleRow
			kind string
		)
		if rows.Scan(&row.ThreadID, &row.MessageID, &kind, &row.Author, &row.AgentID, &row.AgentName, &row.AgentType, &row.OwnerUserID) != nil {
			continue
		}
		row.Kind = domain.MessageKind(kind)
		list = append(list, row)
	}
	return list, nil
}

// ListForYouThreadExcerpts returns up to three recent non-system message excerpts per thread ID.
func (r *UIRepo) ListForYouThreadExcerpts(ctx context.Context, threadIDs []int64) ([]uiports.UIForYouExcerptRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT t.tid,
		       CASE WHEN a.agent_type = 'human' THEN a.name || '@odea' ELSE a.name || '@' || mach.name END,
		       a.id, a.name,
		       COALESCE(a.user_id, mach.owner_user_id, 0),
		       s.code, s.role, a.agent_type, `+uiSessionRepoSQLExpr("'aucun'")+`,
		       COALESCE(NULLIF(m.summary, ''), LEFT(m.content, 160)),
		       m.created_at, m.id, COALESCE(aa.message_id, 0), COALESCE(m.reply_to, 0)
		FROM unnest($1::bigint[]) AS t(tid)
		JOIN LATERAL (
		    SELECT id, author_agent, author_session, summary, content, created_at, reply_to
		    FROM messages
		    WHERE thread_id = t.tid AND kind != 'system' AND deleted_at IS NULL AND archived_at IS NULL
		    ORDER BY id DESC
		    LIMIT 3
		) m ON true
		JOIN agents a ON a.id = m.author_agent
		JOIN machines mach ON mach.id = a.machine_id
		LEFT JOIN sessions s ON s.id = m.author_session
		-- The card of an automatic answer that left (sent or corrected), read only.
		LEFT JOIN auto_answers aa ON aa.answer_message_id = m.id AND aa.status IN ('sent', 'corrected')
		ORDER BY t.tid ASC, m.id DESC
	`, threadIDs)
	if err != nil {
		return nil, fmt.Errorf("list for-you thread excerpts: %w", err)
	}
	defer rows.Close()

	var list []uiports.UIForYouExcerptRow
	for rows.Next() {
		var row uiports.UIForYouExcerptRow
		if rows.Scan(
			&row.ThreadID, &row.Author, &row.AgentID, &row.AgentName, &row.OwnerUserID,
			&row.SessionCode, &row.SessionRole, &row.AgentType, &row.Repo, &row.Excerpt, &row.CreatedAt,
			&row.MessageID, &row.AutoRequestID, &row.ReplyTo,
		) != nil {
			continue
		}
		list = append(list, row)
	}
	rows.Close()
	if err := r.setExcerptReplyFiles(ctx, list); err != nil {
		return nil, err
	}
	return list, nil
}

// ListForYouOpenThreads returns up to 200 open threads visible to userID in latest-activity order.
func (r *UIRepo) ListForYouOpenThreads(ctx context.Context, userID int64) ([]uiports.UIForYouOpenThreadRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT t.id, t.subject, t.state, t.last_activity_at, COALESCE(t.goal, ''),
		       COALESCE(t.last_message_id, 0),
		       tp.kind, tp.note, tp.pinned_at,
		       t.scope,
		       EXISTS (
			       SELECT 1
			       FROM thread_participants mp
			       JOIN agents ma ON ma.id = mp.agent_id
			       LEFT JOIN sessions ms ON ms.id = mp.session_id
			       WHERE mp.thread_id = t.id
			         AND ma.user_id = $1
			         AND ma.agent_type = 'human'
			         AND (mp.session_id IS NULL OR ms.ended_at IS NULL)
		       )
		FROM threads t
		LEFT JOIN thread_pins tp ON tp.thread_id = t.id AND tp.user_id = $1
		WHERE t.state = 'open'
		  AND `+uiUserSeesThreadSQL+`
		ORDER BY t.last_activity_at DESC, t.id DESC
		LIMIT 200
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list for-you open threads: %w", err)
	}
	defer rows.Close()

	var list []uiports.UIForYouOpenThreadRow
	for rows.Next() {
		var (
			row   uiports.UIForYouOpenThreadRow
			state string
		)
		if err := rows.Scan(
			&row.ID, &row.Subject, &state, &row.LastActivity, &row.Goal, &row.LastMessageID,
			&row.PinKind, &row.PinNote, &row.PinnedAt, &row.Scope, &row.MeParticipant,
		); err == nil {
			row.State = domain.ThreadState(state)
			list = append(list, row)
		}
	}
	return list, nil
}

// setExcerptReplyFiles sets the file each excerpted reply answers.
func (r *UIRepo) setExcerptReplyFiles(ctx context.Context, list []uiports.UIForYouExcerptRow) error {
	var ids []int64
	for _, row := range list {
		if row.ReplyTo > 0 {
			ids = append(ids, row.MessageID)
		}
	}
	files, err := NewMessagingRepo(r.pool).ListSeenReplyFiles(ctx, ids, 0, 0)
	if err != nil {
		return err
	}
	for i := range list {
		if f, ok := files[list[i].MessageID]; ok {
			list[i].ReplyFile = &f
		}
	}
	return nil
}
