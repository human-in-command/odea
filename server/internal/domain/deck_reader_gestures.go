package domain

import "slices"

func WithReaderGestures(recorded, current []Block, humans []int64) []Block {
	now := make(map[int64]Block, len(current))
	for _, b := range current {
		now[b.ID] = b
	}
	known := make(map[int64]bool, len(recorded))
	out := slices.DeleteFunc(slices.Clone(recorded), func(b Block) bool {
		known[b.ID] = true
		by := now[b.ID].ArchivedBy
		return by != nil && slices.Contains(humans, *by)
	})
	for _, b := range current {
		if !known[b.ID] && b.ArchivedAt == nil && slices.Contains(humans, b.CreatedBy) {
			out = append(out, b)
		}
	}
	ArrangeRecordedPanels(out)
	return out
}
