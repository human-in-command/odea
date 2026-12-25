package domain

import (
	"slices"
	"testing"
	"time"
)

func TestTheNextVersionShowsWhatChangedAndWhatHasNotLeft(t *testing.T) {
	t.Parallel()
	sentAt := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	yes, old, new_, gone := "yes", "old", "new", "gone"
	panel := int64(3)
	asked := func(id int64, content *string) Block {
		return Block{ID: id, Content: content, Status: &yes, UpdatedBy: 7, UpdatedAt: sentAt.Add(-time.Hour)}
	}
	section := int64(8)
	later := asked(4, &old)
	later.UpdatedAt = sentAt.Add(time.Hour)
	base := []Block{asked(1, &old), asked(2, &old), asked(3, &old), asked(4, &old), asked(5, &gone), {ID: 8, Content: &old}}
	shown := []Block{
		{ID: 8, Content: &old}, asked(1, &old), {ID: 2, Content: &new_, SectionID: &section}, asked(3, &old), later,
		{ID: 6, Content: &new_}, {ID: 7, PanelID: &panel, Content: &new_},
	}
	sends := []DeckSend{{Round: 1, At: sentAt}}
	view := NewDeckVersionView(DeckVersionViewInput{Shown: shown, Base: base, HumanAgentIDs: []int64{7}, Sends: sends, Version: 2})
	if view == nil || view.Since != 1 || !slices.Equal(view.Hidden, []int64{1}) {
		t.Fatalf("view: %+v", view)
	}
	if len(view.Removed) != 1 || view.Removed[0] != (RemovedPanel{ID: 5, Excerpt: "gone"}) {
		t.Errorf("removed: %+v", view.Removed)
	}
	if got := NewDeckVersionView(DeckVersionViewInput{Shown: shown, Base: base, Version: 2}); got != nil {
		t.Errorf("never answered, everything shows: %+v", got)
	}
}
