package content

import (
	"context"

	contentports "odea/server/internal/ports/content"
)

type roundOpenerStub struct {
	contentports.DeckLifecycleRepository
	opened []int64
}

func (r *roundOpenerStub) OpenNextRoundIfReviewed(_ context.Context, deckID int64) (bool, error) {
	r.opened = append(r.opened, deckID)
	return false, nil
}
