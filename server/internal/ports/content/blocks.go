package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// BlockCoreRepository manages deck blocks, verdicts, remarks, and proposals.
type BlockCoreRepository interface {
	CreateBlock(ctx context.Context, block domain.Block, now time.Time) (domain.Block, error)
	GetBlock(ctx context.Context, threadID, blockID int64) (domain.Block, error)
	// GetBlockDetail returns a block with author, enclosing section, remarks and open proposals.
	GetBlockDetail(ctx context.Context, threadID, blockID int64) (domain.Block, error)
	GetRemarkScope(ctx context.Context, remarkID int64) (deckID, threadID int64, err error)
	UpdateBlockStatus(
		ctx context.Context,
		threadID, blockID int64,
		status *string,
		expectedVersion int,
		byAgent int64,
		bySession *int64,
		now time.Time,
	) (domain.Block, error)
	CreateBlockRemark(ctx context.Context, remark domain.BlockRemark, now time.Time) (domain.BlockRemark, error)
	CreateBlockProposal(ctx context.Context, prop domain.BlockProposal, now time.Time) (domain.BlockProposal, error)
	ListBlockProposals(ctx context.Context, threadID, blockID int64) ([]domain.BlockProposal, error)
}
