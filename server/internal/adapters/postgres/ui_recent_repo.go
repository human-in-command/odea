package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIRecentRepository           = (*UIRepo)(nil)
	_ uiports.UIPresenceActivityRepository = (*UIRepo)(nil)
)

// ListSilentSessionCandidates returns open non-human session rows owned by userID in open non-archived threads.
func (r *UIRepo) ListSilentSessionCandidates(ctx context.Context, userID int64) ([]uiports.UISilentCandidateRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
			SELECT t.id, t.subject, t.content_key_id, s.id, s.code, a.name || '@' || m.name, s.role,
			       s.started_at,
			       MAX(CASE WHEN tp.session_id IS NOT NULL THEN tp.joined_at END) AS joined_at,
			       (SELECT MAX(msg.created_at)
			        FROM messages msg
			        WHERE msg.thread_id = t.id
			          AND msg.author_session = s.id
			          AND msg.kind IN ('message', 'request')
			          AND msg.deleted_at IS NULL) AS last_message_at,
			       (SELECT MAX(msg.created_at)
			        FROM messages msg
			        JOIN agents ha ON ha.id = msg.author_agent
			        WHERE msg.thread_id = t.id
			          AND ha.agent_type = 'human'
			          AND msg.kind IN ('message', 'request')
			          AND msg.deleted_at IS NULL
			          AND NOT `+automaticAnswerSQL("msg.id")+`) AS last_human_at,
			       EXISTS (
			           SELECT 1
			           FROM messages msg
			           JOIN request_statuses rs ON rs.message_id = msg.id
			           JOIN agents ha ON ha.id = rs.agent_id AND ha.agent_type = 'human'
			           WHERE msg.thread_id = t.id
			             AND msg.author_session = s.id
			             AND msg.kind = 'request'
			             AND msg.deleted_at IS NULL
			             AND msg.withdrawn_at IS NULL
			             AND `+openRequestRowSQL("msg", "rs")+`
			       ) AS waiting_human
			FROM thread_participants tp
			JOIN threads t ON t.id = tp.thread_id
			JOIN agents a ON a.id = tp.agent_id AND a.agent_type <> 'human'
			JOIN machines m ON m.id = a.machine_id
			JOIN sessions s ON s.agent_id = a.id
			  AND s.ended_at IS NULL
			  AND (s.id = tp.session_id OR (tp.session_id IS NULL AND EXISTS (
			      SELECT 1 FROM messages m2 WHERE m2.thread_id = t.id AND m2.author_session = s.id
			  )))
			WHERE t.state = 'open'
			  AND t.archived_at IS NULL
			  AND m.owner_user_id = $1
			GROUP BY t.id, t.subject, t.content_key_id, s.id, s.code, a.name, m.name, s.role, s.started_at
			ORDER BY t.id ASC, s.id ASC
			LIMIT 500
		`, userID)
	if err != nil {
		return nil, fmt.Errorf("query silent sessions: %w", err)
	}
	defer rows.Close()

	out := make([]uiports.UISilentCandidateRow, 0)
	for rows.Next() {
		var (
			row         uiports.UISilentCandidateRow
			threadKeyID *string
		)
		if err := rows.Scan(
			&row.ThreadID, &row.Subject, &threadKeyID, &row.SessionID, &row.Code, &row.Handle, &row.Role,
			&row.StartedAt, &row.JoinedAt, &row.LastMessageAt, &row.LastHumanAt, &row.WaitingHuman,
		); err != nil {
			return nil, fmt.Errorf("scan silent session: %w", err)
		}
		if row.Subject, err = r.crypto.readThreadText(row.ThreadID, "subject", threadKeyID, row.Subject); err != nil {
			return nil, fmt.Errorf("open thread %d subject: %w", row.ThreadID, err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate silent sessions: %w", err)
	}
	return out, nil
}

// GetLastVisibleMessageID returns the latest non-deleted message ID in threads visible to userID.
func (r *UIRepo) GetLastVisibleMessageID(ctx context.Context, userID int64) (int64, error) {
	var lastID int64
	if err := r.q(ctx).QueryRow(ctx, `
		SELECT COALESCE((
			SELECT m.id
			FROM messages m
			JOIN threads t ON t.id = m.thread_id
			WHERE m.deleted_at IS NULL
			  AND `+uiUserSeesThreadSQL+`
			ORDER BY m.id DESC
			LIMIT 1
		), 0)
	`, userID).Scan(&lastID); err != nil {
		return 0, fmt.Errorf("get last visible message id: %w", err)
	}
	return lastID, nil
}

// ListRecentMessages returns up to 200 visible non-deleted messages matching since or afterID.
func (r *UIRepo) ListRecentMessages(ctx context.Context, userID int64, since *time.Time, afterID *int64) ([]uiports.UIRecentMessageRow, error) {
	recentSelect := `
		SELECT msg.id, msg.thread_id, msg.kind,
		       COALESCE(a.id, 0),
		       COALESCE(a.name, ''),
		       COALESCE(m.name, ''),
		       COALESCE(a.agent_type, ''),
		       COALESCE(
		         (a.id IS NOT NULL AND COALESCE(a.user_id, m.owner_user_id) IS NOT NULL AND COALESCE(a.user_id, m.owner_user_id) <> $1)
		         OR a.agent_type = 'guest',
		         false
		       ),
		       COALESCE(s.code, ''),
		       msg.created_at, COALESCE(s.id, 0)
		FROM messages msg
		JOIN threads t ON t.id = msg.thread_id
		LEFT JOIN agents a ON a.id = msg.author_agent
		LEFT JOIN machines m ON m.id = a.machine_id
		LEFT JOIN sessions s ON s.id = msg.author_session
		WHERE msg.deleted_at IS NULL
		  AND ` + uiUserSeesThreadSQL + `
	`
	var (
		query string
		args  []any
	)
	switch {
	case since != nil:
		query = recentSelect + " AND msg.created_at >= $2 ORDER BY msg.id ASC LIMIT 200"
		args = []any{userID, *since}
	case afterID != nil:
		query = recentSelect + " AND msg.id > $2 ORDER BY msg.id ASC LIMIT 200"
		args = []any{userID, *afterID}
	default:
		return nil, nil
	}
	rows, err := r.q(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list recent messages: %w", err)
	}
	defer rows.Close()

	var list []uiports.UIRecentMessageRow
	for rows.Next() {
		var (
			row     uiports.UIRecentMessageRow
			kind    string
			machine string
		)
		if err := rows.Scan(&row.ID, &row.ThreadID, &kind, &row.AgentID, &row.AuthorName, &machine, &row.AgentType, &row.External, &row.Code, &row.CreatedAt, &row.SessionID); err != nil {
			continue
		}
		row.Author = domain.FormatAgentHandle(row.AuthorName, machine, row.AgentType == domain.AgentTypeHuman)
		row.Kind = domain.MessageKind(kind)
		list = append(list, row)
	}
	return list, nil
}

// ListRecentDeliveries returns delivery receipts since the given cutoff for userID's sessions in visible threads.
func (r *UIRepo) ListRecentDeliveries(ctx context.Context, userID int64, since time.Time) ([]uiports.UIRecentDeliveryRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT s.code, tr.thread_id, tr.received_upto, tr.received_at, s.id
		FROM thread_receipts tr
		JOIN sessions s ON s.id = tr.session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		JOIN threads t ON t.id = tr.thread_id
		WHERE tr.received_at >= $2
		  AND m.owner_user_id = $1
		  AND `+uiUserSeesThreadSQL+`
		ORDER BY tr.received_at ASC
		LIMIT 200
	`, userID, since)
	if err != nil {
		return nil, fmt.Errorf("list recent deliveries: %w", err)
	}
	defer rows.Close()

	out := make([]uiports.UIRecentDeliveryRow, 0)
	for rows.Next() {
		var d uiports.UIRecentDeliveryRow
		if err := rows.Scan(&d.SessionCode, &d.ThreadID, &d.Upto, &d.At, &d.SessionID); err == nil {
			out = append(out, d)
		}
	}
	return out, nil
}

// ListOpenNonHumanSessionIDs returns open non-human session IDs owned by userID in ascending ID order.
func (r *UIRepo) ListOpenNonHumanSessionIDs(ctx context.Context, userID int64) ([]int64, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT s.id
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE s.ended_at IS NULL
		  AND a.agent_type <> 'human'
		  AND m.owner_user_id = $1
		ORDER BY s.id ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list open non-human session ids: %w", err)
	}
	defer rows.Close()

	var openSIDs []int64
	for rows.Next() {
		var sid int64
		if err := rows.Scan(&sid); err == nil {
			openSIDs = append(openSIDs, sid)
		}
	}
	return openSIDs, nil
}

// ListPersistedUserActivity returns the latest persisted login or human message timestamp per user ID.
func (r *UIRepo) ListPersistedUserActivity(ctx context.Context, userIDs []int64) (map[int64]time.Time, error) {
	out := make(map[int64]time.Time)
	if len(userIDs) == 0 {
		return out, nil
	}
	// One round-trip for both sources (#1435); a failed read leaves the map empty.
	rows, err := r.q(ctx).Query(ctx, `
		SELECT user_id, MAX(last_at)
		FROM (
			SELECT user_id, MAX(created_at) AS last_at
			  FROM ui_sessions
			 WHERE user_id = ANY($1::bigint[])
			 GROUP BY user_id
			UNION ALL
			SELECT a.user_id, MAX(lm.created_at) AS last_at
			  FROM agents a
			  JOIN LATERAL (
			    SELECT m.created_at
			    FROM messages m
			    WHERE m.author_agent = a.id
			      AND NOT `+automaticAnswerSQL("m.id")+`
			    ORDER BY m.id DESC
			    LIMIT 1
			  ) lm ON true
			 WHERE a.agent_type = 'human' AND a.user_id = ANY($1::bigint[])
			 GROUP BY a.user_id
		) u
		GROUP BY user_id
	`, userIDs)
	if err != nil {
		return out, nil
	}
	defer rows.Close()
	for rows.Next() {
		var uid int64
		var at *time.Time
		if rows.Scan(&uid, &at) == nil && at != nil && at.After(out[uid]) {
			out[uid] = *at
		}
	}
	return out, nil
}

// ListLastHumanMessages returns the latest non-system human message timestamp per user ID,
// scoped to threadID when positive or across threads visible to viewerUserID otherwise.
func (r *UIRepo) ListLastHumanMessages(ctx context.Context, viewerUserID int64, userIDs []int64, threadID int64) (map[int64]time.Time, error) {
	out := make(map[int64]time.Time)
	if len(userIDs) == 0 {
		return out, nil
	}
	if threadID > 0 {
		rows, err := r.q(ctx).Query(ctx, `
			SELECT COALESCE(a.user_id, mach.owner_user_id), MAX(m.created_at)
			FROM messages m
			JOIN agents a ON a.id = m.author_agent
			JOIN machines mach ON mach.id = a.machine_id
			WHERE m.thread_id = $1
			  AND m.deleted_at IS NULL
			  AND m.archived_at IS NULL
			  AND m.kind <> 'system'
			  AND NOT `+automaticAnswerSQL("m.id")+`
			  AND a.agent_type = 'human'
			  AND COALESCE(a.user_id, mach.owner_user_id) = ANY($2::bigint[])
			GROUP BY 1
		`, threadID, userIDs)
		if err != nil {
			return nil, fmt.Errorf("query last human message in thread %d: %w", threadID, err)
		}
		defer rows.Close()
		for rows.Next() {
			var uid int64
			var at *time.Time
			if rows.Scan(&uid, &at) == nil && uid > 0 && at != nil {
				out[uid] = at.UTC()
			}
		}
		return out, nil
	}
	rows, err := r.q(ctx).Query(ctx, `
		SELECT COALESCE(a.user_id, mach.owner_user_id), MAX(lm.created_at)
		FROM agents a
		JOIN machines mach ON mach.id = a.machine_id
		JOIN LATERAL (
			SELECT m.created_at
			FROM messages m
			JOIN threads t ON t.id = m.thread_id
			WHERE m.author_agent = a.id
			  AND m.deleted_at IS NULL
			  AND m.archived_at IS NULL
			  AND m.kind <> 'system'
			  AND NOT `+automaticAnswerSQL("m.id")+`
			  AND (
			    t.owner_user_id = $1
			    OR EXISTS (
			      SELECT 1
			      FROM team_members tm
			      JOIN teams team ON team.id = tm.team_id
			      LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
			      WHERE tm.team_id = t.team_id
			        AND tm.user_id = $1
			        AND COALESCE(mb.role, 'member') <> 'guest'
			    )
			    OR EXISTS (
			      SELECT 1
			      FROM thread_participants tp
			      JOIN agents pa ON pa.id = tp.agent_id
			      JOIN machines pm ON pm.id = pa.machine_id
			      WHERE tp.thread_id = t.id
			        AND COALESCE(pa.user_id, pm.owner_user_id) = $1
			    )
			  )
			ORDER BY m.id DESC
			LIMIT 1
		) lm ON true
		WHERE a.agent_type = 'human'
		  AND COALESCE(a.user_id, mach.owner_user_id) = ANY($2::bigint[])
		GROUP BY 1
	`, viewerUserID, userIDs)
	if err != nil {
		return nil, fmt.Errorf("query last human message across threads: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var uid int64
		var at *time.Time
		if rows.Scan(&uid, &at) == nil && uid > 0 && at != nil {
			out[uid] = at.UTC()
		}
	}
	return out, nil
}
