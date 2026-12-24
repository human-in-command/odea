package domain

import "encoding/json"

func DeckAnswered(state string, round int, answeredRound *int) bool {
	return DeckState(state) == DeckStateReviewed && answeredRound != nil && *answeredRound == round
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
