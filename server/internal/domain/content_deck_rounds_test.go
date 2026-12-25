package domain

import (
	"testing"
	"time"
)

func TestArrangeRecordedPanels(t *testing.T) {
	t.Parallel()
	opener := int64(3)
	stale := int64(99)
	blocks := []Block{
		{ID: 4, Position: 4, Type: "text", PanelID: &opener},
		{ID: 1, Position: 1, Type: "text", SectionID: &stale, HasContents: true},
		{ID: 3, Position: 3, Type: "text"},
		{ID: 2, Position: 2, Type: "section"},
	}
	ArrangeRecordedPanels(blocks)
	for i, b := range blocks {
		if b.ID != int64(i+1) {
			t.Fatalf("order: block %d at index %d", b.ID, i)
		}
	}
	if blocks[0].SectionID != nil || blocks[0].HasContents {
		t.Errorf("a panel before the section, without contents: %+v", blocks[0])
	}
	if blocks[2].SectionID == nil || *blocks[2].SectionID != 2 || !blocks[2].HasContents {
		t.Errorf("a panel under the section that holds contents: %+v", blocks[2])
	}
}

func TestRecordedPanelKeepsItsNumberOnceRevised(t *testing.T) {
	t.Parallel()
	panel := int64(1)
	gone := time.Now()
	for _, c := range []struct {
		name    string
		edited  map[int64]bool
		archive bool
		added   bool
		want    int
	}{
		{"untouched or moved", nil, false, false, 5},
		{"panel edited", map[int64]bool{1: true}, false, false, 2},
		{"content edited", map[int64]bool{2: true}, false, false, 2},
		{"content archived", nil, true, false, 2},
		{"content added", nil, false, true, 2},
	} {
		recorded := []Block{{ID: 1, Version: 2}, {ID: 2, Version: 1, PanelID: &panel}}
		current := []Block{{ID: 1, Version: 5}, {ID: 2, Version: 1, PanelID: &panel}}
		if c.archive {
			current[1].ArchivedAt = &gone
		}
		if c.added {
			current = append(current, Block{ID: 3, Version: 1, PanelID: &panel})
		}
		ServeCurrentVersions(recorded, current, c.edited)
		if recorded[0].Revised != (c.want == 2) {
			t.Errorf("%s: panel revised=%v", c.name, recorded[0].Revised)
		}
		if recorded[0].Version != c.want {
			t.Errorf("%s: panel served as v%d, want v%d", c.name, recorded[0].Version, c.want)
		}
	}
}
