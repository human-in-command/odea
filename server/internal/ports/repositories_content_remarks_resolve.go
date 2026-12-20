package ports

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// RemarkResolutionTarget holds a remark together with its enclosing deck and
// block ownership metadata needed for resolution authorization.
type RemarkResolutionTarget struct {
	Remark       domain.BlockRemark
	DeckArchived *time.Time
	DeckOwner    int64
	BlockOwner   *int64
	Deck         LockedBlockDeck
}

// ContentRemarkResolveRepository reads remarks for resolution and updates their
// resolved state.
type ContentRemarkResolveRepository interface {
	GetRemarkForResolution(ctx context.Context, threadID, remarkID int64) (RemarkResolutionTarget, error)
	ResolveBlockRemark(ctx context.Context, remarkID int64, resolvedBy string, now time.Time) error
	ReopenBlockRemark(ctx context.Context, remarkID int64) error
}
