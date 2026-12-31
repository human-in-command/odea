package content

import (
	"context"
	"time"
)

type AttachmentArchiveTarget struct {
	Name         string
	ContentKeyID *string
	CreatedBy    int64
	ArchivedAt   *time.Time
	ArchivedBy   *string
}

type AttachmentArchiveRepository interface {
	GetAttachmentArchiveTarget(ctx context.Context, threadID, attID int64) (AttachmentArchiveTarget, error)
	UpdateAttachmentArchiveState(ctx context.Context, threadID, attID int64, archivedAt *time.Time, archivedBy *string) error
}
