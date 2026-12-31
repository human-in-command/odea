package content

import "context"

type AttachmentShareRepository interface {
	ShareAttachment(ctx context.Context, messageID, attID int64) error
}
