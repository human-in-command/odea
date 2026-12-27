package postgres

import (
	"context"
	"fmt"
	"time"

	sessionports "odea/server/internal/ports/session"
)

var _ sessionports.SessionPulseActivityRepository = (*SessionRepo)(nil)

// ListPulseSessionActivity returns per-session activity and topology counts
// scoped strictly to threads visible to userID (no platformAdmin bypass).
func (r *SessionRepo) ListPulseSessionActivity(
	ctx context.Context,
	userID int64,
	openSessionIDs []int64,
	windowStart time.Time,
) ([]sessionports.PulseSessionActivityRow, error) {
	if len(openSessionIDs) == 0 || userID <= 0 {
		return nil, nil
	}
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, pulseSessionActivityQuery(), openSessionIDs, userID, windowStart.UTC())
	if err != nil {
		return nil, fmt.Errorf("list pulse session activity: %w", err)
	}
	defer rows.Close()

	var out []sessionports.PulseSessionActivityRow
	for rows.Next() {
		var row sessionports.PulseSessionActivityRow
		if err := rows.Scan(
			&row.SessionID,
			&row.OpenThreads,
			&row.ActiveOpenThreads,
			&row.Interlocutors,
			&row.MessagesSent,
			&row.MessagesReceived,
			&row.WindowMessagesSent,
			&row.WindowMessagesReceived,
		); err != nil {
			return nil, fmt.Errorf("scan pulse session activity: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pulse session activity: %w", err)
	}
	return out, nil
}

func pulseSessionActivityQuery() string {
	return `
	WITH target_sessions AS (
		SELECT s.id AS session_id, s.agent_id, s.started_at
		FROM sessions s
		WHERE s.id = ANY($1::bigint[])
	),
	visible_threads AS (
		SELECT t.id AS thread_id, t.state
		FROM threads t
		WHERE ` + uiUserSeesThreadSQLParam("$2") + `
	),
` + pulseSessionActivityBodySQL
}

const pulseSessionActivityBodySQL = `	session_threads AS (
		SELECT DISTINCT ts.session_id, ts.agent_id, ts.started_at, tp.thread_id, vt.state
		FROM target_sessions ts
		JOIN thread_participants tp
		  ON tp.agent_id = ts.agent_id
		 AND (tp.session_id IS NULL OR tp.session_id = ts.session_id)
		JOIN visible_threads vt ON vt.thread_id = tp.thread_id
	),
	open_thread_counts AS (
		SELECT st.session_id, COUNT(DISTINCT st.thread_id)::int AS open_threads
		FROM session_threads st
		WHERE st.state = 'open'
		GROUP BY st.session_id
	),
	sent_msgs AS (
		SELECT ts.session_id,
		       ts.agent_id,
		       m.id AS message_id,
		       m.thread_id,
		       vt.state AS thread_state,
		       m.for_agent,
		       m.created_at
		FROM target_sessions ts
		JOIN messages m ON m.author_session = ts.session_id
		JOIN visible_threads vt ON vt.thread_id = m.thread_id
		WHERE m.deleted_at IS NULL
		  AND m.archived_at IS NULL
		  AND m.kind IN ('message', 'request')
	),
	recv_msgs AS (
		SELECT ts.session_id,
		       ts.agent_id,
		       m.id AS message_id,
		       m.thread_id,
		       vt.state AS thread_state,
		       m.author_agent,
		       m.created_at
		FROM target_sessions ts
		JOIN messages m
		  ON m.created_at >= ts.started_at
		 AND m.author_session IS DISTINCT FROM ts.session_id
		JOIN visible_threads vt ON vt.thread_id = m.thread_id
		WHERE m.deleted_at IS NULL
		  AND m.archived_at IS NULL
		  AND m.kind IN ('message', 'request')
		  AND (
			m.for_session = ts.session_id
			OR (
				m.for_session IS NULL
				AND (m.for_agent IS NULL OR m.for_agent = ts.agent_id)
				AND EXISTS (
					SELECT 1
					FROM session_threads st
					WHERE st.session_id = ts.session_id
					  AND st.thread_id = m.thread_id
				)
			)
		  )
	),
	active_open_thread_counts AS (
		SELECT session_id, COUNT(DISTINCT thread_id)::int AS active_open_threads
		FROM (
			SELECT session_id, thread_id FROM sent_msgs WHERE thread_state = 'open'
			UNION
			SELECT session_id, thread_id FROM recv_msgs WHERE thread_state = 'open'
		) active_threads
		GROUP BY session_id
	),
	interlocutor_counts AS (
		SELECT session_id, COUNT(DISTINCT other_agent_id)::int AS interlocutors
		FROM (
			SELECT rm.session_id, rm.author_agent AS other_agent_id
			FROM recv_msgs rm
			WHERE rm.author_agent IS NOT NULL
			  AND rm.author_agent <> rm.agent_id
			UNION
			SELECT sm.session_id, sm.for_agent AS other_agent_id
			FROM sent_msgs sm
			WHERE sm.for_agent IS NOT NULL
			  AND sm.for_agent <> sm.agent_id
			UNION
			SELECT sm.session_id, tp.agent_id AS other_agent_id
			FROM sent_msgs sm
			JOIN thread_participants tp ON tp.thread_id = sm.thread_id
			WHERE sm.for_agent IS NULL
			  AND tp.agent_id <> sm.agent_id
		) peers
		GROUP BY session_id
	),
	sent_agg AS (
		SELECT session_id,
		       COUNT(*)::int AS messages_sent,
		       COUNT(*) FILTER (WHERE created_at >= $3)::int AS window_messages_sent
		FROM sent_msgs
		GROUP BY session_id
	),
	recv_agg AS (
		SELECT session_id,
		       COUNT(*)::int AS messages_received,
		       COUNT(*) FILTER (WHERE created_at >= $3)::int AS window_messages_received
		FROM recv_msgs
		GROUP BY session_id
	)
	SELECT ts.session_id,
	       COALESCE(otc.open_threads, 0),
	       COALESCE(aotc.active_open_threads, 0),
	       COALESCE(ic.interlocutors, 0),
	       COALESCE(sa.messages_sent, 0),
	       COALESCE(ra.messages_received, 0),
	       COALESCE(sa.window_messages_sent, 0),
	       COALESCE(ra.window_messages_received, 0)
	FROM target_sessions ts
	LEFT JOIN open_thread_counts otc ON otc.session_id = ts.session_id
	LEFT JOIN active_open_thread_counts aotc ON aotc.session_id = ts.session_id
	LEFT JOIN interlocutor_counts ic ON ic.session_id = ts.session_id
	LEFT JOIN sent_agg sa ON sa.session_id = ts.session_id
	LEFT JOIN recv_agg ra ON ra.session_id = ts.session_id
	ORDER BY ts.session_id ASC
`
