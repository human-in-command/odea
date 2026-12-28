package domain

import "odea/shared/apiv3"

type DeckHistoryFacts struct {
	State             string
	Round             int
	AnsweredRound     *int
	ThreadState       string
	Filed             bool
	ReadAnsweredRound *int
}

func DeckHistoryOutcomeOf(facts DeckHistoryFacts) apiv3.ForYouHistoryOutcome {
	answered := DeckAnswered(facts.State, facts.Round, facts.AnsweredRound)
	threadClosed := (facts.ThreadState == ThreadStateClosed || facts.ThreadState == "ferme") &&
		DeckState(facts.State) != DeckStateReviewed
	return DeckHistoryOutcome(answered, threadClosed, facts.Filed)
}

func DeckHistoryDecidedByMe(facts DeckHistoryFacts) bool {
	if facts.Filed {
		return true
	}
	return DeckAnswered(facts.State, facts.Round, facts.AnsweredRound) &&
		facts.ReadAnsweredRound != nil && facts.AnsweredRound != nil &&
		*facts.ReadAnsweredRound == *facts.AnsweredRound
}

func DeckHistoryCountsOf(blocks []Block) (total, decided int) {
	for _, blk := range blocks {
		if !BlockAsksDecision(blk) || blk.PanelID != nil {
			continue
		}
		total++
		if IsBlockDecided(blk.Status) {
			decided++
		}
	}
	return total, decided
}
