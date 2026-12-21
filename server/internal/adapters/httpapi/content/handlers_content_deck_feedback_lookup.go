package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type deckFeedbackLookup = apiv3.DeckFeedbackLookup

// lookupDeckFeedback returns the last feedback round of a deck of nature
// "decide", or nil when there is none or the lookup fails.
func (h *Handler) lookupDeckFeedback(ctx context.Context, actor domain.Actor, threadID, deckID int64, nature string) *deckFeedbackLookup {
	if h.deps.Content == nil {
		return nil
	}
	fb := h.deps.Content.LookupDeckFeedback(ctx, actor, threadID, deckID, nature)
	if fb == nil {
		return nil
	}
	return &deckFeedbackLookup{At: fb.At.UTC().Format(time.RFC3339Nano), New: fb.New}
}
