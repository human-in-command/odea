package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// AttachmentRepository manages thread attachment metadata.
type AttachmentRepository interface {
	CreateAttachment(ctx context.Context, att domain.Attachment, now time.Time) (domain.Attachment, error)
	GetAttachment(ctx context.Context, threadID, attID int64) (domain.Attachment, error)
	ListAttachments(ctx context.Context, threadID int64, includeArchived bool, limit int) ([]domain.Attachment, error)
}
