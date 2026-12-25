package domain

import "slices"

type EarlierAnswers struct {
	Choices []EarlierChoice
	Panels  map[int]map[int64]Block
}

type EarlierChoice struct {
	Round int
	Panel Block
}

func UnsentEarlierChoices(sentPanels []Block, earlier map[int][]Block, humanAgentIDs []int64, sends []DeckSend, sent int) *EarlierAnswers {
	out := &EarlierAnswers{Panels: make(map[int]map[int64]Block, len(earlier))}
	answered := make(map[int64]string, len(sentPanels))
	for _, b := range sentPanels {
		if IsBlockDecided(b.Status) {
			answered[b.ID] = *b.Status
		}
	}
	taken := make(map[[2]int64]bool)
	for round := sent - 1; round >= 1; round-- {
		out.Panels[round] = make(map[int64]Block, len(earlier[round]))
		for _, b := range earlier[round] {
			out.Panels[round][b.ID] = b
			read := [2]int64{b.ID, int64(b.RecordedAt)}
			if taken[read] || !IsBlockDecided(b.Status) || !slices.Contains(humanAgentIDs, b.UpdatedBy) ||
				!DeckAnswerUnsent(round, b.UpdatedAt, sends) {
				continue
			}
			taken[read] = true
			if now, ok := answered[b.ID]; ok && !b.Revised && now != "" {
				continue
			}
			out.Choices = append(out.Choices, EarlierChoice{Round: round, Panel: b})
		}
	}
	slices.Reverse(out.Choices)
	return out
}

func FiledCarriesAnswer(deck Deck, remarks []BlockRemark, round int) bool {
	return slices.ContainsFunc(remarks, func(r BlockRemark) bool { return r.Round == 0 || r.Round >= round }) ||
		slices.ContainsFunc(deck.Blocks, func(b Block) bool { return b.ArchivedAt == nil && IsBlockDecided(b.Status) })
}
