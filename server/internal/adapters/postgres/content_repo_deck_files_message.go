package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func (r *ContentRepo) LockLastDeckFileMessage(ctx context.Context, threadID, causedByAgent, deckID int64) (id int64, rawEventData []byte, createdAt time.Time, found bool, err error) {
	q := QuerierFromContext(ctx, r.pool)
	err = q.QueryRow(ctx, `
		SELECT id, event_data, created_at
		FROM messages
		WHERE thread_id = $1
		  AND kind = 'system'
		  AND event = 'document'
		  AND deleted_at IS NULL
		  AND caused_by_agent = $2
		  AND (event_data ? 'fichiers' OR event_data ? 'files')
		  AND COALESCE(event_data->>'document_id', event_data->>'document') = $3
		ORDER BY id DESC
		LIMIT 1
		FOR UPDATE
	`, threadID, causedByAgent, strconv.FormatInt(deckID, 10)).Scan(&id, &rawEventData, &createdAt)
	if err == nil {
		return id, rawEventData, createdAt, id > 0, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, time.Time{}, false, nil
	}
	return 0, nil, time.Time{}, false, fmt.Errorf("query last deck file system message: %w", err)
}

func (r *ContentRepo) HasInterveningThreadMessage(ctx context.Context, threadID, afterID int64) (bool, error) {
	q := QuerierFromContext(ctx, r.pool)
	var hasIntervening bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM messages
			WHERE thread_id = $1
			  AND id > $2
			  AND kind <> 'system'
			  AND deleted_at IS NULL
		)
	`, threadID, afterID).Scan(&hasIntervening); err != nil {
		return false, fmt.Errorf("check intervening messages for deck file grouping: %w", err)
	}
	return hasIntervening, nil
}

func (r *ContentRepo) UpdateGroupedDeckFileMessage(ctx context.Context, messageID int64, content string, eventData []byte) error {
	q := QuerierFromContext(ctx, r.pool)
	silent := domain.IsSilentSystemMessage(domain.MessageKindSystem, string(domain.MessageEventDocument), eventData)
	if _, err := q.Exec(ctx, `
		UPDATE messages
		SET content = $1, event_data = $2::jsonb, silent = $4
		WHERE id = $3
	`, content, eventData, messageID, silent); err != nil {
		return fmt.Errorf("update grouped deck system message: %w", err)
	}
	return nil
}
