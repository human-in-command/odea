package domain

import "testing"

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
