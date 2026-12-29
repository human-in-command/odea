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
	taken := make(map[int64][]int)
	for round := sent - 1; round >= 1; round-- {
		out.Panels[round] = make(map[int64]Block, len(earlier[round]))
		for _, b := range earlier[round] {
			out.Panels[round][b.ID] = b
			asked := slices.ContainsFunc(taken[b.ID], func(later int) bool { return b.FirstEdit == 0 || b.FirstEdit > later })
			if asked || !IsBlockDecided(b.Status) || !slices.Contains(humanAgentIDs, b.UpdatedBy) ||
				!DeckAnswerUnsent(round, b.UpdatedAt, sends) {
				continue
			}
			taken[b.ID] = append(taken[b.ID], b.RecordedAt)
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
	return len(deck.Corrections) > 0 || slices.ContainsFunc(remarks, func(r BlockRemark) bool { return r.Round == 0 || r.Round >= round }) ||
		slices.ContainsFunc(deck.Blocks, func(b Block) bool { return b.ArchivedAt == nil && IsBlockDecided(b.Status) })
}

func WithRemarksOf(read, current []Block) []Block {
	remarks := make(map[int64][]BlockRemark, len(current))
	for _, b := range current {
		remarks[b.ID] = b.Remarks
	}
	out := slices.Clone(read)
	for i := range out {
		out[i].Remarks = remarks[out[i].ID]
	}
	return out
}
