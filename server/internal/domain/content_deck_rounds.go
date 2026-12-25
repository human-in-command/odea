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

func ServeCurrentVersions(recorded, current []Block, edited map[int64]bool) {
	now := make(map[int64]Block, len(current))
	for _, b := range current {
		now[b.ID] = b
	}
	revised := make(map[int64]bool, len(recorded))
	kept := make(map[int64]bool, len(recorded))
	for _, b := range recorded {
		kept[b.ID] = true
		revised[b.ID] = revised[b.ID] || edited[b.ID]
		if b.PanelID != nil && (edited[b.ID] || now[b.ID].ArchivedAt != nil) {
			revised[*b.PanelID] = true
		}
	}
	for _, b := range current {
		if b.PanelID != nil && b.ArchivedAt == nil && !kept[b.ID] {
			revised[*b.PanelID] = true
		}
	}
	for i := range recorded {
		b := &recorded[i]
		if b.Revised = revised[b.ID]; !b.Revised {
			b.Version = now[b.ID].Version
		}
	}
}

func (b Block) ReadAsRecorded(named int) bool {
	if b.RecordedAt == 0 {
		return named == b.Version
	}
	return named >= b.RecordedAt && (b.FirstEdit == 0 || named < b.FirstEdit)
}
