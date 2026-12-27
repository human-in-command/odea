package domain

// DeckTurnInput is what decides whose move a deck waits for. Filed is true when the
// human filed the deck: it asks nothing more of anyone.
type DeckTurnInput struct {
	State    DeckState
	Round    int
	Audience string
	Archived bool
	Filed    bool
	// AsksDecision: a live panel offers choices to the human.
	AsksDecision bool
	// FollowUp: the last feedback asks the author to come back (an open human remark, or
	// a choice that sends the panel back).
	FollowUp   bool
	Unanswered bool
}

// DeckTurnOf says whose move a deck waits for, the one rule screens and API read:
//   - human: a deck delivered to the human asks at least one decision, and the human
//     has not answered its current round;
//   - agent: the last feedback asks for a follow-up and no newer round is ready;
//   - none: otherwise (read-only deck, agents-only deck, filed, archived, no follow-up).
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

// DeckShownInForYou reports whether a decision deck belongs in For You (#2753).
func DeckShownInForYou(state DeckState, turn DeckTurn, hasOpenChoices, unreadVersion bool) bool {
	if turn == DeckTurnHuman {
		return true
	}
	if state != DeckStateReady {
		return false
	}
	return hasOpenChoices || unreadVersion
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

// DeckTurnNeedsBlocks reports whether the turn of a deck in this state can be other
// than none, so that a list loads the blocks of those decks only.
func DeckTurnNeedsBlocks(state DeckState, round int, audience string, archived bool) bool {
	if archived || audience == "agents" {
		return false
	}
	return state != DeckStateDraft || round > 1
}

// DeckAsksFollowUp reports whether the human's last feedback asks the author for
// something: a remark still open, or a live panel whose verdict sends it back.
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
