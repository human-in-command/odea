package content

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) ConfirmPinnedDeck(ctx context.Context, threadID int64, deck domain.Deck) error {
	if deck.PinnedAt == nil {
		return domain.Conflict(
			apiv3.CodeDocumentNotPinned,
			"Only a pinned document can be confirmed: this one is not pinned in this thread.",
			fmt.Sprintf("Pin it first with `odea doc pin %d %d`.", threadID, deck.ID),
		)
	}
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		return s.stores.DeckMetadata.SetDeckReviewedForThread(txCtx, deck.ID, threadID, s.clock.Now().UTC())
	})
}
