package domain

import "encoding/json"

func DeckAnswered(state string, round int, answeredRound *int) bool {
	if answeredRound == nil || *answeredRound != DeckRoundForHuman(state, round, round) {
		return false
	}
	return DeckState(state) == DeckStateReviewed || (DeckState(state) == DeckStateDraft && round > 1)
}

func OpenChoices(blocks []Block) int {
	n := 0
	for _, b := range blocks {
		if b.ArchivedAt == nil && b.PanelID == nil && BlockAsksDecision(b) && !IsBlockDecided(b.Status) {
			n++
		}
	}
	return n
}

func CarriesDeckAnswer(eventData []byte) bool {
	var data struct {
		Feedback bool `json:"feedback"`
	}
	return len(eventData) > 0 && json.Unmarshal(eventData, &data) == nil && data.Feedback
}
