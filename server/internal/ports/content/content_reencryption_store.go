package content

import (
	"context"

	"odea/server/internal/domain"
)

type ContentReencryptionStore interface {
	ReencryptTableBatch(
		ctx context.Context,
		table string,
		target domain.ContentReencryptTarget,
		ring domain.SecretKeyRing,
		cursor ContentBatchCursor,
		limit int,
		actionableOnly bool,
	) (ContentBatchResult, error)
	ListAttachmentsForReencrypt(
		ctx context.Context,
		target domain.ContentReencryptTarget,
		ring domain.SecretKeyRing,
		afterID int64,
		limit int,
		actionableOnly bool,
	) ([]domain.Attachment, error)
	SwapAttachmentEncryption(
		ctx context.Context,
		attID int64,
		expectedObjectKey string,
		expectedKeyID *string,
		nextName string,
		nextObjectKey string,
		nextKeyID *string,
	) (bool, error)
}
