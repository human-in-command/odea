package ports

import (
	"context"

	"odea/server/internal/domain"
)

// BlockVersionSnapshot holds the fields of a historical block_versions row
// needed to surface a superseded verdict and previous content for inline diff.
type BlockVersionSnapshot struct {
	BlockID int64
	Version int
	Status  *string
	Content *string
}

// ContentBlockReadRepository loads block history snapshots, version logs, and
// block view summaries for read endpoints.
type ContentBlockReadRepository interface {
	ListBlockVersionSnapshots(ctx context.Context, blockIDs []int64) ([]BlockVersionSnapshot, error)
	ListBlockVersions(ctx context.Context, blockID int64) ([]domain.BlockVersion, error)
	GetBlockView(ctx context.Context, threadID, blockID int64) (domain.Block, error)
}
