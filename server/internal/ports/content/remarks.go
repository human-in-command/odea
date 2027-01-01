package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type DeckRemarkRow struct {
	Remark       domain.BlockRemark
	BlockVersion *int
}

type RemarkReadRepository interface {
	ListDeckRemarkThreadIDs(ctx context.Context, deckID int64) ([]int64, error)
	CountDeckRemarksByThreads(ctx context.Context, deckID int64, threadIDs []int64) (int, error)
	ListDeckRemarkItems(ctx context.Context, deckID int64, threadIDs []int64, afterID int64, limit int) ([]DeckRemarkRow, error)
	GetParentBlockRemarkAnchor(ctx context.Context, remarkID, blockID int64) (int64, []byte, *int, bool, error)
	ListOpenHumanDeckRemarks(ctx context.Context, deckID, threadID int64, humanAgentIDs []int64) ([]domain.BlockRemark, error)
}

type RemarkWriteRepository interface {
	InsertDeckGlobalRemark(ctx context.Context, deckID, threadID int64, round int, body string, byAgent int64, bySession *int64, at time.Time) (int64, int, error)
	GetAgentIdentity(ctx context.Context, agentID int64) (domain.ActorIdentity, error)
}
