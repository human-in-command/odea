package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

func (r *ContentRepo) GetAttachmentArchiveTarget(ctx context.Context, threadID, attID int64) (contentports.AttachmentArchiveTarget, error) {
	q := QuerierFromContext(ctx, r.pool)
	var t contentports.AttachmentArchiveTarget
	err := q.QueryRow(ctx, `
		SELECT name, content_key_id, created_by, archived_at, archived_by
		FROM attachments
		WHERE id = $1 AND thread_id = $2
	`, attID, threadID).Scan(&t.Name, &t.ContentKeyID, &t.CreatedBy, &t.ArchivedAt, &t.ArchivedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, domain.ErrNotFound
	}
	if err != nil {
		return t, fmt.Errorf("load attachment %d: %w", attID, err)
	}
	return t, nil
}

func (r *ContentRepo) UpdateAttachmentArchiveState(ctx context.Context, threadID, attID int64, archivedAt *time.Time, archivedBy *string) error {
	q := QuerierFromContext(ctx, r.pool)
	if _, err := q.Exec(ctx, `
		UPDATE attachments
		SET archived_at = $1, archived_by = $2
		WHERE id = $3 AND thread_id = $4
	`, archivedAt, archivedBy, attID, threadID); err != nil {
		return fmt.Errorf("update attachment %d archive state: %w", attID, err)
	}
	return nil
}
