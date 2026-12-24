package domain

import (
	"cmp"
	"slices"
)

func ArrangeRecordedPanels(blocks []Block) {
	slices.SortStableFunc(blocks, func(a, b Block) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
	})
	holds := make(map[int64]bool, len(blocks))
	for _, b := range blocks {
		if b.PanelID != nil {
			holds[*b.PanelID] = true
		}
	}
	var section *int64
	for i := range blocks {
		b := &blocks[i]
		b.HasContents = holds[b.ID]
		b.SectionID = nil
		if b.Type == "section" {
			id := b.ID
			section = &id
		} else if section != nil {
			id := *section
			b.SectionID = &id
		}
	}
}
