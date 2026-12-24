package postgres

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

// ListSeenReplyFiles returns, for each of msgIDs that answers a file, that file
// as the reader (agent and session, 0 for the signed-in person) sees it.
// Messages whose file the reader may not see are absent.
func (r *MessagingRepo) ListSeenReplyFiles(ctx context.Context, msgIDs []int64, agentID, sessionID int64) (map[int64]domain.ReplyFile, error) {
	if len(msgIDs) == 0 {
		return nil, nil
	}
	rows, err := QuerierFromContext(ctx, r.pool).Query(ctx, `
		SELECT m.id, p.id, m.reply_to_attachment_id,
		       COALESCE((SELECT tp.reads_from FROM thread_participants tp
		                 WHERE tp.thread_id = m.thread_id AND tp.agent_id = $2
		                   AND (tp.session_id IS NULL OR tp.session_id = $3)
		                 ORDER BY (tp.session_id IS NOT NULL) DESC, tp.id ASC
		                 LIMIT 1), 0),
		       p.deleted_at IS NOT NULL, p.archived_at IS NOT NULL
		FROM messages m
		JOIN messages p ON p.id = m.reply_to AND p.thread_id = m.thread_id
		WHERE m.id = ANY($1) AND m.reply_to_attachment_id IS NOT NULL AND m.deleted_at IS NULL
	`, msgIDs, agentID, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list reply targets: %w", err)
	}
	defer rows.Close()

	var targets []domain.ReplyTarget
	var parents []int64
	for rows.Next() {
		var t domain.ReplyTarget
		if err := rows.Scan(&t.MessageID, &t.ParentID, &t.FileID, &t.ReadsFrom, &t.ParentDeleted, &t.ParentHidden); err != nil {
			return nil, fmt.Errorf("scan reply target: %w", err)
		}
		targets = append(targets, t)
		parents = append(parents, t.ParentID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list reply targets: %w", err)
	}
	if len(targets) == 0 {
		return nil, nil
	}
	rows.Close()

	files, err := r.ListMessageFiles(ctx, parents)
	if err != nil {
		return nil, err
	}
	seen := make(map[int64]domain.ReplyFile, len(targets))
	for _, t := range targets {
		if f := domain.SeenReplyFile(t, files[t.ParentID]); f != nil {
			seen[t.MessageID] = *f
		}
	}
	return seen, nil
}
