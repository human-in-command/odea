package domain

import "slices"

// EarlierAnswers is what a send of a version takes from the versions before it.
type EarlierAnswers struct {
	Choices []EarlierChoice
	Panels  map[int]map[int64]Block
}

type EarlierChoice struct {
	Round int
	Panel Block
}

// A choice not sent yet goes with its version and the panel as it was read, unless
// the version sent holds it too, or answers the same unchanged panel (#2407).
func UnsentEarlierChoices(sentPanels []Block, earlier map[int][]Block, humanAgentIDs []int64, sends []DeckSend, sent int) *EarlierAnswers {
	out := &EarlierAnswers{Panels: make(map[int]map[int64]Block, len(earlier))}
	answered := make(map[int64]string, len(sentPanels))
	for _, b := range sentPanels {
		if IsBlockDecided(b.Status) {
			answered[b.ID] = *b.Status
		}
	}
	taken := make(map[int64]bool)
	for round := sent - 1; round >= 1; round-- {
		out.Panels[round] = make(map[int64]Block, len(earlier[round]))
		for _, b := range earlier[round] {
			out.Panels[round][b.ID] = b
			if taken[b.ID] || !IsBlockDecided(b.Status) || !slices.Contains(humanAgentIDs, b.UpdatedBy) ||
				!DeckAnswerUnsent(round, b.UpdatedAt, sends) {
				continue
			}
			taken[b.ID] = true
			if now, ok := answered[b.ID]; ok && (now == *b.Status || !b.Revised) {
				continue
			}
			out.Choices = append(out.Choices, EarlierChoice{Round: round, Panel: b})
		}
	}
	slices.Reverse(out.Choices)
	return out
}
