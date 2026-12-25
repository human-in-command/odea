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

// lookupDeckPendingRemarks returns the IDs of the remarks the next feedback of the deck
// carries, for the operator who reads it. An agent has no round: the list is empty.
// A read creates nothing: the human agents the operator already owns are read, and an
// operator with none has no remark of a human to carry.
func (h *Handler) lookupDeckPendingRemarks(ctx context.Context, actor domain.Actor, threadID int64, deck domain.Deck) ([]int64, error) {
	ids := make([]int64, 0)
	if actor.Kind != domain.ActorOperator || h.deps.Content == nil {
		return ids, nil
	}
	humanIDs := h.LoadOperatorHumanAgentIDs(ctx, actor.UserID, 0)
	if len(humanIDs) == 0 {
		return ids, nil
	}
	remarks, err := h.deps.Content.DeckRoundRemarks(ctx, actor, deck.ID, threadID, humanIDs, closedRound(deck))
	if err != nil {
		return nil, err
	}
	for _, rm := range remarks {
		ids = append(ids, rm.ID)
	}
	return ids, nil
}
