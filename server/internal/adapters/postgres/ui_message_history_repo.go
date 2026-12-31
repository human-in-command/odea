package postgres

import (
	"context"
	"fmt"
	"time"

	uiports "odea/server/internal/ports/ui"
)

// ListMessageHistory returns the latest limit non-system messages from since to until,
// until excluded, in the
// threads userID sees, newest first. It reads no content. A reader is one of userID's own
// sessions, alive when the message was written and not joined later, whose receipt reaches it: like the
// deliveries of the recent feed, another user's receipts are never read.
func (r *UIRepo) ListMessageHistory(ctx context.Context, userID int64, since, until time.Time, limit int) ([]uiports.UIHistoryMessageRow, error) {
	// The receipts are joined once for the whole period: thread_receipts has no index on
	// thread_id, so a subquery per message would read it as many times as there are messages.
	rows, err := r.q(ctx).Query(ctx, `
		WITH period AS MATERIALIZED (
			SELECT msg.id, msg.thread_id, msg.created_at, msg.author_session, msg.author_agent
			FROM messages msg
			JOIN threads t ON t.id = msg.thread_id
			WHERE msg.kind <> 'system' AND msg.deleted_at IS NULL AND msg.archived_at IS NULL
			  AND msg.created_at >= $2 AND msg.created_at < $4
			  AND t.state <> 'archived'
			  AND `+uiUserSeesThreadSQL+`
			ORDER BY msg.created_at DESC, msg.id DESC
			LIMIT $3
		),
		readers AS (
			SELECT p.id, ARRAY_AGG(rs.code ORDER BY rs.id) AS codes, ARRAY_AGG(rs.id ORDER BY rs.id) AS ids
			FROM period p
			JOIN thread_receipts tr ON tr.thread_id = p.thread_id AND tr.received_upto >= p.id
			JOIN sessions rs ON rs.id = tr.session_id
			JOIN agents ra ON ra.id = rs.agent_id
			JOIN machines rm ON rm.id = ra.machine_id
			WHERE rm.owner_user_id = $1
			  AND rs.started_at <= p.created_at
			  AND (rs.ended_at IS NULL OR rs.ended_at >= p.created_at)
			  AND rs.id IS DISTINCT FROM p.author_session
			  AND NOT EXISTS (
				SELECT 1 FROM thread_participants tp
				WHERE tp.thread_id = p.thread_id AND tp.agent_id = rs.agent_id
				  AND tp.session_id = rs.id AND tp.joined_at > p.created_at
			  )
			GROUP BY p.id
		)
		SELECT p.id, p.thread_id, p.created_at, COALESCE(s.code, ''),
		       COALESCE(a.agent_type = 'human', false), COALESCE(a.agent_type = 'guest', false),
		       COALESCE(a.user_id, am.owner_user_id, 0),
		       COALESCE(readers.codes, '{}'), COALESCE(readers.ids, '{}'), COALESCE(s.id, 0)
		FROM period p
		LEFT JOIN readers ON readers.id = p.id
		LEFT JOIN agents a ON a.id = p.author_agent
		LEFT JOIN machines am ON am.id = a.machine_id
		LEFT JOIN sessions s ON s.id = p.author_session
		ORDER BY p.created_at DESC, p.id DESC
	`, userID, since, limit, until)
	if err != nil {
		return nil, fmt.Errorf("list message history: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIHistoryMessageRow
	for rows.Next() {
		var m uiports.UIHistoryMessageRow
		if err := rows.Scan(&m.ID, &m.ThreadID, &m.CreatedAt, &m.AuthorCode,
			&m.AuthorHuman, &m.AuthorGuest, &m.AuthorOwnerID, &m.ReaderCodes,
			&m.ReaderSessionIDs, &m.AuthorSessionID); err != nil {
			return nil, fmt.Errorf("scan message history: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate message history: %w", err)
	}
	return out, nil
}

// ListThreadSpans returns the non-archived threads userID sees that were open at any time
// from since to until: opened before until, and open now or closed after since.
func (r *UIRepo) ListThreadSpans(ctx context.Context, userID int64, since, until time.Time, limit int) ([]uiports.UIThreadSpanRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT t.id, t.created_at, t.closed_at
		FROM threads t
		WHERE t.state <> 'archived'
		  AND (t.state = 'open' OR t.closed_at >= $2)
		  AND t.created_at < $4
		  AND `+uiUserSeesThreadSQL+`
		ORDER BY t.last_activity_at DESC, t.id DESC
		LIMIT $3
	`, userID, since, limit, until)
	if err != nil {
		return nil, fmt.Errorf("list thread spans: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIThreadSpanRow
	for rows.Next() {
		var s uiports.UIThreadSpanRow
		if err := rows.Scan(&s.ThreadID, &s.OpenedAt, &s.ClosedAt); err != nil {
			return nil, fmt.Errorf("scan thread span: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate thread spans: %w", err)
	}
	return out, nil
}

// ListContextPoints returns, for each of userID's own sessions and each step of the grid
// starting at from, the last prompt size measured before until. A step without a measure
// has no row: an unknown size is never zero.
func (r *UIRepo) ListContextPoints(ctx context.Context, userID int64, from, until time.Time, step time.Duration) ([]uiports.UIContextPointRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT s.id, s.code,
		       FLOOR(EXTRACT(EPOCH FROM am.minute - $2::timestamptz) / $4::float8)::int AS slot,
		       (ARRAY_AGG(am.prompt_tokens_per_call ORDER BY am.minute DESC))[1]
		FROM activity_minutes am
		JOIN sessions s ON s.id = am.session_id
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		WHERE m.owner_user_id = $1
		  AND am.minute >= $2 AND am.minute < $3
		  AND am.prompt_tokens_per_call > 0
		GROUP BY s.id, s.code, slot
		ORDER BY s.id, slot
	`, userID, from, until, step.Seconds())
	if err != nil {
		return nil, fmt.Errorf("list context points: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIContextPointRow
	for rows.Next() {
		var p uiports.UIContextPointRow
		if err := rows.Scan(&p.SessionID, &p.SessionCode, &p.Slot, &p.Tokens); err != nil {
			return nil, fmt.Errorf("scan context point: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate context points: %w", err)
	}
	return out, nil
}
