package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type RemarkResolutionTarget struct {
	Remark       domain.BlockRemark
	DeckArchived *time.Time
	DeckOwner    int64
	BlockOwner   *int64
	Deck         LockedBlockDeck
}

type RemarkResolveRepository interface {
	GetRemarkForResolution(ctx context.Context, threadID, remarkID int64) (RemarkResolutionTarget, error)
	ResolveBlockRemark(ctx context.Context, remarkID int64, resolvedBy string, now time.Time) error
	ReopenBlockRemark(ctx context.Context, remarkID int64) error
}
