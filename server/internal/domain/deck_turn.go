package domain

type DeckTurnInput struct {
	State        DeckState
	Round        int
	Audience     string
	Archived     bool
	Filed        bool
	AsksDecision bool
	FollowUp     bool
	Unanswered   bool
}

// The one rule that screens and the API both read.
func DeckTurnOf(in DeckTurnInput) DeckTurn {
	if in.Archived || in.Filed || in.Audience == "agents" {
		return DeckTurnNone
	}
	switch in.State {
	case DeckStateReady:
		if in.AsksDecision {
			return DeckTurnHuman
		}
	case DeckStateReviewed:
		if in.FollowUp {
			return DeckTurnAgent
		}
	case DeckStateDraft:
		if in.Round > 1 && in.Unanswered && in.AsksDecision {
			return DeckTurnHuman
		}
		// a later round the author is still writing: the earlier feedback is still theirs
		if in.Round > 1 && in.FollowUp {
			return DeckTurnAgent
		}
	}
	return DeckTurnNone
}

func DeckShownInForYou(reader DeckReaderState, state DeckState, unreadVersion bool) bool {
	return reader == DeckReaderToAnswer || (state == DeckStateReady && unreadVersion)
}

type DeckWait struct {
	Turn      DeckTurn
	Decisions int
	ToReview  *int
}

func DeckDecisions(blocks []Block) int {
	n := 0
	for _, b := range blocks {
		if BlockAsksDecision(b) && b.PanelID == nil {
			n++
		}
	}
	return n
}

func DeckTurnInputOf(d Deck, filed bool) DeckTurnInput {
	return DeckTurnInput{
		State:        DeckState(d.State),
		Round:        d.Round,
		Audience:     d.Audience,
		Archived:     d.ArchivedAt != nil,
		Filed:        filed,
		AsksDecision: DeckDecisions(d.Blocks) > 0,
		FollowUp:     DeckAsksFollowUp(d),
	}
}

// So that a list loads blocks only for the decks whose turn can be other than none.
func DeckTurnNeedsBlocks(state DeckState, round int, audience string, archived bool) bool {
	if archived || audience == "agents" {
		return false
	}
	return state != DeckStateDraft || round > 1
}

func DeckAsksFollowUp(d Deck) bool {
	for _, rm := range d.GlobalRemarks {
		if rm.ResolvedAt == nil && IsHumanAgentType(rm.Author.AgentType) {
			return true
		}
	}
	for _, b := range d.Blocks {
		if b.ArchivedAt != nil {
			continue
		}
		for _, rm := range b.Remarks {
			if rm.ResolvedAt == nil && IsHumanAgentType(rm.Author.AgentType) {
				return true
			}
		}
		if b.Status != nil && IsBlockDecided(b.Status) && ChoiceResumes(*b.Status, b.Choices) {
			return true
		}
	}
	return false
}
