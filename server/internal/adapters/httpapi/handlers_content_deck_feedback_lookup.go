package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// deckFeedbackLookup is the last feedback round of a deck: when the human sent it,
// and the blocks an agent added or edited since. Fields follow the sorted JSON
// names, the order the former map encoder used.
type deckFeedbackLookup struct {
	At  string  `json:"at"`
	New []int64 `json:"new"`
}

// lookupDeckFeedback returns the last feedback round of a deck of nature
// "decide", or nil when there is none or the lookup fails.
func (rt *Router) lookupDeckFeedback(ctx context.Context, actor domain.Actor, threadID, deckID int64, nature string) *deckFeedbackLookup {
	if rt.deps.Content == nil {
		return nil
	}
	fb := rt.deps.Content.LookupDeckFeedback(ctx, actor, threadID, deckID, nature)
	if fb == nil {
		return nil
	}
	return &deckFeedbackLookup{At: fb.At.UTC().Format(time.RFC3339Nano), New: fb.New}
}
