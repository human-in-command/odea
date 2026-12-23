package postgres

import (
	"context"
	"fmt"
	"time"

	uiports "odea/server/internal/ports/ui"
)

// ListMessageHistory returns the latest limit non-system messages since since in the
// threads userID sees, newest first. It reads no content. A reader is one of userID's own
// sessions, alive when the message was written, whose thread receipt reaches it: like the
// deliveries of the recent feed, another user's receipts are never read.
func (r *UIRepo) ListMessageHistory(ctx context.Context, userID int64, since time.Time, limit int) ([]uiports.UIHistoryMessageRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT msg.id, msg.thread_id, msg.created_at, COALESCE(s.code, ''),
		       COALESCE(a.agent_type = 'human', false), COALESCE(a.agent_type = 'guest', false),
		       COALESCE(a.user_id, am.owner_user_id, 0),
		       ARRAY(
		         SELECT rs.code
		         FROM thread_receipts tr
		         JOIN sessions rs ON rs.id = tr.session_id
		         JOIN agents ra ON ra.id = rs.agent_id
		         JOIN machines rm ON rm.id = ra.machine_id
		         WHERE tr.thread_id = msg.thread_id
		           AND tr.received_upto >= msg.id
		           AND rm.owner_user_id = $1
		           AND rs.started_at <= msg.created_at
		           AND (rs.ended_at IS NULL OR rs.ended_at >= msg.created_at)
		           AND rs.id IS DISTINCT FROM msg.author_session
		         ORDER BY rs.id
		       )
		FROM messages msg
		JOIN threads t ON t.id = msg.thread_id
		LEFT JOIN agents a ON a.id = msg.author_agent
		LEFT JOIN machines am ON am.id = a.machine_id
		LEFT JOIN sessions s ON s.id = msg.author_session
		WHERE msg.kind <> 'system' AND msg.deleted_at IS NULL AND msg.archived_at IS NULL
		  AND msg.created_at >= $2
		  AND t.state <> 'archived'
		  AND `+uiUserSeesThreadSQL+`
		ORDER BY msg.created_at DESC, msg.id DESC
		LIMIT $3
	`, userID, since, limit)
	if err != nil {
		return nil, fmt.Errorf("list message history: %w", err)
	}
	defer rows.Close()

	var out []uiports.UIHistoryMessageRow
	for rows.Next() {
		var m uiports.UIHistoryMessageRow
		if err := rows.Scan(&m.ID, &m.ThreadID, &m.CreatedAt, &m.AuthorCode,
			&m.AuthorHuman, &m.AuthorGuest, &m.AuthorOwnerID, &m.ReaderCodes); err != nil {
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
// since since: open now, or closed after since.
func (r *UIRepo) ListThreadSpans(ctx context.Context, userID int64, since time.Time, limit int) ([]uiports.UIThreadSpanRow, error) {
	rows, err := r.q(ctx).Query(ctx, `
		SELECT t.id, t.created_at, t.closed_at
		FROM threads t
		WHERE t.state <> 'archived'
		  AND (t.state = 'open' OR t.closed_at >= $2)
		  AND `+uiUserSeesThreadSQL+`
		ORDER BY t.last_activity_at DESC, t.id DESC
		LIMIT $3
	`, userID, since, limit)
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
