package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *ContentRepo) GatewayFileInReadableMessage(ctx context.Context, threadID, attID int64, sinceMsgID *int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM message_files mf
			JOIN messages msg ON msg.id = mf.message_id
			JOIN attachments att ON att.id = mf.attachment_id AND att.thread_id = msg.thread_id
			WHERE mf.attachment_id = $1
			  AND msg.thread_id = $2
			  AND msg.kind IN ($4, $5)
			  AND msg.deleted_at IS NULL
			  AND msg.archived_at IS NULL
			  AND att.archived_at IS NULL
			  AND ($3::bigint IS NULL OR msg.id > $3)
		)
	`, attID, threadID, sinceMsgID, domain.MessageKindMessage, domain.MessageKindRequest).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check gateway file %d in thread %d: %w", attID, threadID, err)
	}
	return exists, nil
}

func (r *ContentRepo) ListGatewayFileDeckIDs(ctx context.Context, threadID, attID int64) ([]int64, error) {
	q := QuerierFromContext(ctx, r.pool)
	rows, err := q.Query(ctx, `
		SELECT DISTINCT dk.id
		FROM blocks b
		JOIN decks dk ON dk.id = b.deck_id
		WHERE b.attachment_id = $1
		  AND b.archived_at IS NULL
		  AND (
			dk.thread_id = $2
			OR EXISTS (SELECT 1 FROM deck_threads dt WHERE dt.deck_id = dk.id AND dt.thread_id = $2)
		  )
		ORDER BY dk.id
	`, attID, threadID)
	if err != nil {
		return nil, fmt.Errorf("list gateway decks of file %d in thread %d: %w", attID, threadID, err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("scan gateway decks of file %d: %w", attID, err)
	}
	return ids, nil
}
