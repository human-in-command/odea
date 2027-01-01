package content

import (
	"context"

	"odea/server/internal/domain"
)

type BlockVersionSnapshot struct {
	BlockID int64
	Version int
	Status  *string
	Content *string
}

type BlockReadRepository interface {
	ListBlockVersionSnapshots(ctx context.Context, blockIDs []int64) ([]BlockVersionSnapshot, error)
	ListBlockVersions(ctx context.Context, blockID int64) ([]domain.BlockVersion, error)
	GetBlockView(ctx context.Context, threadID, blockID int64) (domain.Block, error)
}
