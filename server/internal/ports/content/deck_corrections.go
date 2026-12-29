package content

import (
	"context"

	"odea/server/internal/domain"
)

type DeckCorrectionRepository interface {
	ListDeckHumanEdits(ctx context.Context, deckID int64, humanAgentIDs []int64) ([]domain.HumanEdit, error)
}
