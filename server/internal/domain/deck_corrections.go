package domain

import "slices"

type Correction struct {
	BlockID     int64
	FromVersion int
	ToVersion   int
	Content     *string
	Caption     *string
	Rewritten   bool
	Excerpt     string
}

func UnsentCorrections(edits []HumanEdit, sends []DeckSend) []Correction {
	last := LastSendAt(sends)
	unsent := slices.DeleteFunc(slices.Clone(edits), func(e HumanEdit) bool { return last != nil && !e.At.After(*last) })
	var out []Correction
	for start := 0; start < len(unsent); {
		end := start + 1
		base := unsent[start]
		for ; end < len(unsent) && unsent[end].BlockID == base.BlockID; end++ {
			previous := unsent[end-1]
			if text(unsent[end].PreviousContent) != text(previous.Content) || text(unsent[end].PreviousCaption) != text(previous.Caption) {
				base = unsent[end]
			}
		}
		latest := unsent[end-1]
		start = end
		if text(base.PreviousContent) == text(latest.Content) && text(base.PreviousCaption) == text(latest.Caption) {
			continue
		}
		out = append(out, Correction{
			BlockID: latest.BlockID, FromVersion: base.Version - 1, ToVersion: latest.Version,
			Content: base.PreviousContent, Caption: base.PreviousCaption,
			Rewritten: text(latest.CurrentContent) != text(latest.Content) || text(latest.CurrentCaption) != text(latest.Caption),
			Excerpt:   blockExcerpt(Block{Content: latest.CurrentContent, Caption: latest.CurrentCaption}),
		})
	}
	return out
}
