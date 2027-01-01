package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func (r *StructureRepo) ReadableDocumentTitles(ctx context.Context, userID int64, documentIDs []int64) (map[int64]string, error) {
	titles := make(map[int64]string, len(documentIDs))
	if len(documentIDs) == 0 {
		return titles, nil
	}
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var documentID, originThreadID int64
		var title string
		var keyID *string
		if err := rows.Scan(&documentID, &originThreadID, &title, &keyID); err != nil {
			return err
		}
		opened, err := r.crypto.openText("decks", "title", originThreadID, keyID, title)
		if err != nil {
			return fmt.Errorf("open decks.title of document %d: %w", documentID, err)
		}
		titles[documentID] = opened
		return nil
	}, `
		SELECT d.id, d.thread_id, d.title, d.content_key_id
		FROM decks d
		WHERE d.id = ANY($2::bigint[]) AND EXISTS (
			SELECT 1 FROM deck_threads dt JOIN threads t ON t.id = dt.thread_id
			WHERE dt.deck_id = d.id AND `+visibleDeckThreadSQL+`
		)
	`, userID, documentIDs); err != nil {
		return nil, fmt.Errorf("read the titles of documents: %w", err)
	}
	return titles, nil
}

func (r *StructureRepo) ListDocumentThreads(ctx context.Context, documentIDs []int64) (map[int64][]int64, error) {
	threads := make(map[int64][]int64, len(documentIDs))
	if err := eachRow(ctx, QuerierFromContext(ctx, r.pool), func(rows pgx.Rows) error {
		var documentID, threadID int64
		if err := rows.Scan(&documentID, &threadID); err != nil {
			return err
		}
		threads[documentID] = append(threads[documentID], threadID)
		return nil
	}, `
		SELECT deck_id, thread_id FROM deck_threads WHERE deck_id = ANY($1::bigint[]) ORDER BY deck_id, thread_id
	`, documentIDs); err != nil {
		return nil, fmt.Errorf("list the threads of documents: %w", err)
	}
	return threads, nil
}
