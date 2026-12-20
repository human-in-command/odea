package ports

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// DeckRemarkRow pairs a stored deck or block remark with the enclosing block's
// current version so callers can derive anchor freshness.
type DeckRemarkRow struct {
	Remark       domain.BlockRemark
	BlockVersion *int
}

// ContentRemarkRepository handles deck-level remark queries, global remark
// creation, parent anchor lookup, and open human remark queries.
type ContentRemarkRepository interface {
	ListDeckRemarkThreadIDs(ctx context.Context, deckID int64) ([]int64, error)
	CountDeckRemarksByThreads(ctx context.Context, deckID int64, threadIDs []int64) (int, error)
	ListDeckRemarkItems(ctx context.Context, deckID int64, threadIDs []int64, afterID int64, limit int) ([]DeckRemarkRow, error)
	InsertDeckGlobalRemark(ctx context.Context, deckID, threadID int64, body string, byAgent int64, bySession *int64, at time.Time) (int64, int, error)
	GetAgentIdentity(ctx context.Context, agentID int64) (domain.ActorIdentity, error)
	GetParentBlockRemarkAnchor(ctx context.Context, remarkID, blockID int64) (int64, []byte, *int, bool, error)
	ListOpenHumanDeckRemarks(ctx context.Context, deckID, threadID int64, humanAgentIDs []int64) ([]domain.BlockRemark, error)
}
