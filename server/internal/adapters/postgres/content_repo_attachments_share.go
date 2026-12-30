package postgres

import (
	"context"
	"fmt"
)

// ShareAttachment links an attachment to a message that did not upload it.
func (r *ContentRepo) ShareAttachment(ctx context.Context, messageID, attID int64) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		INSERT INTO message_files (message_id, attachment_id, position)
		VALUES ($1, $2, 1)
	`, messageID, attID); err != nil {
		return fmt.Errorf("share attachment %d on message %d: %w", attID, messageID, err)
	}
	return nil
}
