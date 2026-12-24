package domain

import (
	"slices"
	"time"
)

// DeckRoundRemarks returns the remarks that belong to the next feedback of a deck:
// the ones written after its last feedback gesture, in their order. Without a
// gesture, every remark belongs to the round.
func DeckRoundRemarks(remarks []BlockRemark, lastFeedbackAt *time.Time) []BlockRemark {
	out := make([]BlockRemark, 0, len(remarks))
	for _, rm := range remarks {
		if lastFeedbackAt == nil || rm.At.After(*lastFeedbackAt) {
			out = append(out, rm)
		}
	}
	return out
}

// DeckExit returns what filing a deck has to tell its authors: the remarks it carries,
// those of the round, and whether there is anything to tell at all. Once the delivered
// version was answered, there is nothing without a new remark or a choice the human
// changed since.
func DeckExit(deck Deck, open []BlockRemark, humanAgentIDs []int64, lastFeedbackAt *time.Time) ([]BlockRemark, bool) {
	remarks := DeckRoundRemarks(open, lastFeedbackAt)
	if lastFeedbackAt == nil || len(remarks) > 0 || (deck.ReadyAt != nil && deck.ReadyAt.After(*lastFeedbackAt)) {
		return remarks, true
	}
	changed := slices.ContainsFunc(deck.Blocks, func(b Block) bool {
		return b.ArchivedAt == nil && b.Status != nil && b.UpdatedAt.After(*lastFeedbackAt) &&
			slices.Contains(humanAgentIDs, b.UpdatedBy)
	})
	return remarks, changed
}
