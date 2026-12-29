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
	rows, err := q.Query(ctx, `
		SELECT id, event_data, content_key_id, created_at
		FROM messages
		WHERE thread_id = $1
		  AND kind = 'system'
		  AND event = 'document'
		  AND deleted_at IS NULL
		  AND caused_by_agent = $2
		  AND event_data->>'document_id' = $3
		ORDER BY id DESC
		LIMIT 20
		FOR UPDATE
	`, threadID, causedByAgent, strconv.FormatInt(deckID, 10))
	if err != nil {
		return 0, nil, time.Time{}, false, fmt.Errorf("query last deck file system message: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			candID       int64
			candEvt      []byte
			contentKeyID *string
			candAt       time.Time
		)
		if err := rows.Scan(&candID, &candEvt, &contentKeyID, &candAt); err != nil {
			return 0, nil, time.Time{}, false, fmt.Errorf("scan last deck file system message: %w", err)
		}
		opened, err := r.crypto.openMessageEventData(threadID, contentKeyID, candEvt)
		if err != nil {
			return 0, nil, time.Time{}, false, err
		}
		if hasJSONObjectKey(opened, "files") {
			return candID, opened, candAt, true, nil
		}
	}
	if err := rows.Err(); err != nil {
		return 0, nil, time.Time{}, false, fmt.Errorf("iterate deck file system messages: %w", err)
	}
	return 0, nil, time.Time{}, false, nil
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
	var (
		threadID     int64
		contentKeyID *string
	)
	if err := q.QueryRow(ctx, `SELECT thread_id, content_key_id FROM messages WHERE id = $1`, messageID).Scan(&threadID, &contentKeyID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("load grouped deck system message %d: %w", messageID, err)
	}
	silent := domain.IsSilentSystemMessage(domain.MessageKindSystem, string(domain.MessageEventDocument), eventData)
	sealedContent, sealedEventData, newKeyID, err := r.crypto.sealSystemMessage(threadID, content, eventData, contentKeyID != nil)
	if err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		UPDATE messages
		SET content = $1, event_data = $2::jsonb, silent = $4, content_key_id = $5
		WHERE id = $3
	`, sealedContent, sealedEventData, messageID, silent, newKeyID); err != nil {
		return fmt.Errorf("update grouped deck system message: %w", err)
	}
	return nil
}
