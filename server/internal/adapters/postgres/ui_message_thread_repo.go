package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIMessageThreadRepository = (*UIRepo)(nil)

func uiUserSeesThreadSQLParam(userParam string) string {
	return strings.ReplaceAll(uiUserSeesThreadSQL, "$1", userParam)
}

func (r *UIRepo) ResolveVisibleMessageThread(ctx context.Context, messageID, viewerUserID int64) (int64, error) {
	var threadID int64
	err := r.q(ctx).QueryRow(ctx, `
		SELECT m.thread_id
		FROM messages m
		JOIN threads t ON t.id = m.thread_id
		WHERE m.id = $1
		  AND `+uiUserSeesThreadSQLParam("$2")+`
	`, messageID, viewerUserID).Scan(&threadID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, domain.ErrNotFound
		}
		return 0, fmt.Errorf("resolve message %d thread: %w", messageID, err)
	}
	return threadID, nil
}

// deckThreadCandidateOrderSQL orders candidate deck_threads rows by:
// 1) open threads first,
// 2) threads where userParam actively participates as a human,
// 3) the origin thread,
// 4) earliest attachment (with thread_id as deterministic tie-breaker).
func deckThreadCandidateOrderSQL(userParam string) string {
	return `(t.state = 'open') DESC, EXISTS (
		SELECT 1 FROM thread_participants tp
		JOIN agents pa ON pa.id = tp.agent_id
		WHERE tp.thread_id = t.id
		  AND pa.agent_type IN ('human', 'humain')
		  AND pa.user_id = ` + userParam + `
	) DESC, dt.is_origin DESC, dt.attached_at ASC, dt.thread_id ASC`
}

func (r *UIRepo) ResolveVisibleDeckThread(ctx context.Context, deckID, viewerUserID int64) (int64, error) {
	var threadID int64
	err := r.q(ctx).QueryRow(ctx, `
		SELECT dt.thread_id
		FROM deck_threads dt
		JOIN threads t ON t.id = dt.thread_id
		WHERE dt.deck_id = $1
		  AND `+uiUserSeesThreadSQLParam("$2")+`
		ORDER BY `+deckThreadCandidateOrderSQL("$2")+`
		LIMIT 1
	`, deckID, viewerUserID).Scan(&threadID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, domain.ErrNotFound
		}
		return 0, fmt.Errorf("resolve deck %d thread: %w", deckID, err)
	}
	return threadID, nil
}
