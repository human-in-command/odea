package domain

import "fmt"

// DeckWarningPanelThreshold is the number of decision panels from which a deck is
// expected to recommend a choice on each of them.
const DeckWarningPanelThreshold = 5

// DeckWarnings lists what a deck still lacks, to attach to a write response. A
// warning never refuses a call. A deck says what it asks once it offers choices, and
// a deck with at least DeckWarningPanelThreshold decision panels recommends a choice
// on each: one warning, which counts the panels that miss one.
func DeckWarnings(d Deck) []DeckWarning {
	warnings := []DeckWarning{}
	panels, missing := 0, 0
	for _, b := range d.Blocks {
		if !BlockAsksDecision(b) || b.PanelID != nil {
			continue
		}
		panels++
		if b.Recommended == nil {
			missing++
		}
	}
	if panels > 0 && (d.Question == nil || *d.Question == "") {
		warnings = append(warnings, DeckWarning{
			Code:    DeckWarningNoQuestion,
			Message: "This deck asks for decisions but has no question. Add one line that says what the human is asked.",
		})
	}
	if panels >= DeckWarningPanelThreshold && missing > 0 {
		warnings = append(warnings, DeckWarning{
			Code: DeckWarningNoRecommendation,
			Message: fmt.Sprintf("%d of the %d decision panels recommend no choice. Recommend one on each panel where you have a view.",
				missing, panels),
		})
	}
	return warnings
}
