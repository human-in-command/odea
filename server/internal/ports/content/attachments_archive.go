package content

import (
	"context"
	"time"
)

// AttachmentArchiveTarget is the stored state of an attachment acted on by an
// archive or restore request.
type AttachmentArchiveTarget struct {
	Name         string
	ContentKeyID *string
	CreatedBy    int64
	ArchivedAt   *time.Time
	ArchivedBy   *string
}

// AttachmentArchiveRepository reads and updates attachment archive markers.
type AttachmentArchiveRepository interface {
	GetAttachmentArchiveTarget(ctx context.Context, threadID, attID int64) (AttachmentArchiveTarget, error)
	UpdateAttachmentArchiveState(ctx context.Context, threadID, attID int64, archivedAt *time.Time, archivedBy *string) error
}
