package domain

import (
	"slices"
	"time"
)

func DeckRoundRemarks(remarks []BlockRemark, sends []DeckSend, upTo int) []BlockRemark {
	out := make([]BlockRemark, 0, len(remarks))
	for _, rm := range remarks {
		if rm.Round <= upTo && DeckAnswerUnsent(rm.Round, rm.At, sends) {
			out = append(out, rm)
		}
	}
	return out
}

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
// and whether there is anything to tell at all. Once the version filed was answered,
// there is nothing without a remark or a choice that no send covering it holds.
func DeckExit(deck Deck, open []BlockRemark, humanAgentIDs []int64, sends []DeckSend, upTo int) ([]BlockRemark, bool) {
	remarks := DeckRoundRemarks(open, sends, upTo)
	covering := slices.DeleteFunc(slices.Clone(sends), func(s DeckSend) bool { return s.Round != 0 && s.Round < upTo })
	last := LastSendAt(covering)
	if last == nil || len(remarks) > 0 || (deck.Earlier != nil && len(deck.Earlier.Choices) > 0) || len(deck.Corrections) > 0 ||
		(deck.ReadyAt != nil && deck.ReadyAt.After(*last)) {
		return remarks, true
	}
	changed := slices.ContainsFunc(deck.Blocks, func(b Block) bool {
		return b.ArchivedAt == nil && b.Status != nil && DeckAnswerUnsent(upTo, b.UpdatedAt, sends) &&
			slices.Contains(humanAgentIDs, b.UpdatedBy)
	})
	set, removed := UnsentFavorites(deck.Favorites, sends, upTo)
	return remarks, changed || set+removed > 0
}

// DeckSendPosts: a send posts news, and also while the version has no recorded answer
// that this send can give (#2815).
func DeckSendPosts(news, canRecord, answered bool) bool {
	return news || (canRecord && !answered)
}
