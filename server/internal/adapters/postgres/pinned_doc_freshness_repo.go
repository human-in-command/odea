package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (repo *MessagingRepo) ListPinnedDocFreshness(ctx context.Context, threadID, agentID, sessionID int64) ([]domain.PinnedDocFreshness, error) {
	return queryPinnedDocFreshness(ctx, QuerierFromContext(ctx, repo.pool), &repo.crypto, threadID, agentID, sessionID)
}

func queryPinnedDocFreshness(ctx context.Context, querier Querier, crypto *contentCrypto, threadID, agentID, sessionID int64) ([]domain.PinnedDocFreshness, error) {
	rows, err := querier.Query(ctx, `
		SELECT d.id, d.thread_id, d.title, d.content_key_id, dt.pinned_at, dt.reviewed_at,
		       (SELECT MAX(b.updated_at) FROM blocks b WHERE b.deck_id = d.id)
		FROM deck_threads dt
		JOIN decks d ON d.id = dt.deck_id
		WHERE dt.thread_id = $1
		  AND dt.pinned_at IS NOT NULL
		  AND dt.attached_at >= COALESCE(`+itemsSinceSQL("$1::bigint", "$2::bigint", "$3::bigint")+`, '-infinity')
		  AND d.archived_at IS NULL
		ORDER BY d.id
	`, threadID, agentID, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list pinned document freshness of thread %d: %w", threadID, err)
	}
	docs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.PinnedDocFreshness, error) {
		var (
			doc      domain.PinnedDocFreshness
			originID int64
			keyID    *string
		)
		if err := row.Scan(&doc.DeckID, &originID, &doc.Title, &keyID, &doc.PinnedAt, &doc.ConfirmedAt, &doc.ContentUpdatedAt); err != nil {
			return doc, err
		}
		title, err := crypto.openText("decks", "title", originID, keyID, doc.Title)
		if err != nil {
			return doc, fmt.Errorf("decrypt pinned deck %d title: %w", doc.DeckID, err)
		}
		doc.Title = title
		return doc, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read pinned document freshness of thread %d: %w", threadID, err)
	}
	return docs, nil
}
