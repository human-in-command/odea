package domain

import (
	"slices"
	"time"
)

// DeckRoundRemarks returns the remarks the next feedback of version `upTo` carries, in
// their order: those written on it or before it that no send has taken yet.
func DeckRoundRemarks(remarks []BlockRemark, sends []DeckSend, upTo int) []BlockRemark {
	out := make([]BlockRemark, 0, len(remarks))
	for _, rm := range remarks {
		if rm.Round <= upTo && DeckAnswerUnsent(rm.Round, rm.At, sends) {
			out = append(out, rm)
		}
	}
	return out
}

// LastSendAt is the time of the latest send, nil without one.
func LastSendAt(sends []DeckSend) *time.Time {
	var last *time.Time
	for i := range sends {
		if last == nil || sends[i].At.After(*last) {
			last = &sends[i].At
		}
	}
	return last
}

// DeckExit returns what filing a deck has to tell its authors: the remarks it carries,
// those of the round, and whether there is anything to tell at all. Once the delivered
// version was answered, there is nothing without a new remark or a choice the human
// changed since.
func DeckExit(deck Deck, open []BlockRemark, humanAgentIDs []int64, sends []DeckSend, upTo int) ([]BlockRemark, bool) {
	remarks := DeckRoundRemarks(open, sends, upTo)
	lastFeedbackAt := LastSendAt(sends)
	if lastFeedbackAt == nil || len(remarks) > 0 || (deck.ReadyAt != nil && deck.ReadyAt.After(*lastFeedbackAt)) {
		return remarks, true
	}
	changed := slices.ContainsFunc(deck.Blocks, func(b Block) bool {
		return b.ArchivedAt == nil && b.Status != nil && b.UpdatedAt.After(*lastFeedbackAt) &&
			slices.Contains(humanAgentIDs, b.UpdatedBy)
	})
	return remarks, changed
}
