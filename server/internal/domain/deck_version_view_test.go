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
	for i := range base {
		base[i].RecordedAt = 2
	}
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

func TestTheNextVersionKeepsWhatTheReaderStillHasInHand(t *testing.T) {
	t.Parallel()
	sentAt := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	yes, same := "yes", "same"
	panel := int64(3)
	quiet := func(id int64) Block { return Block{ID: id, Content: &same, RecordedAt: 2} }
	choicesOnly := quiet(1)
	choicesOnly.FirstEdit = 3
	changedMind := quiet(4)
	changedMind.Status, changedMind.UpdatedBy, changedMind.UpdatedAt = &yes, 7, sentAt.Add(time.Hour)
	part := quiet(5)
	part.PanelID = &panel
	now := func(id int64) Block { return Block{ID: id, Content: &same} }
	moved := now(4)
	moved.Status, moved.UpdatedBy = &yes, 99
	view := NewDeckVersionView(DeckVersionViewInput{
		Base:          []Block{choicesOnly, quiet(2), quiet(3), changedMind, part, quiet(6)},
		Shown:         []Block{now(1), now(2), now(3), moved, now(6)},
		HumanAgentIDs: []int64{7}, Sends: []DeckSend{{Round: 1, At: sentAt}}, PendingParts: []int64{2}, Version: 2,
	})
	if view == nil || !slices.Equal(view.Hidden, []int64{6}) {
		t.Fatalf("view: %+v", view)
	}
	replied := now(6)
	replied.Remarks = []BlockRemark{{At: sentAt.Add(time.Hour), Author: ActorIdentity{AgentType: "claude"}}}
	answeredSince := NewDeckVersionView(DeckVersionViewInput{
		Base: []Block{quiet(6)}, Shown: []Block{now(6)}, Sends: []DeckSend{{Round: 1, At: sentAt}}, Version: 2,
		RepliedParts: RepliedParts([]Block{replied}, []DeckSend{{Round: 1, At: sentAt}}, 2),
	})
	if len(answeredSince.Hidden) != 0 || len(VisibleBlocks([]Block{replied}, view)) != 0 {
		t.Errorf("a reply shows its panel: %+v", answeredSince)
	}
	unrecorded := NewDeckVersionView(DeckVersionViewInput{
		Base: []Block{now(1)}, Shown: []Block{now(1)}, Sends: []DeckSend{{Round: 1, At: sentAt}}, Version: 2,
	})
	if unrecorded != nil {
		t.Errorf("a version left without a record shows everything: %+v", unrecorded)
	}
}

func TestASectionShowsWhenOnlyAContentOfItsPanelLeft(t *testing.T) {
	t.Parallel()
	same := "same"
	section, panel := int64(8), int64(3)
	then := []Block{{ID: 8, Content: &same}, {ID: 3, Content: &same, SectionID: &section}, {ID: 4, Content: &same, PanelID: &panel}}
	for i := range then {
		then[i].RecordedAt = 2
	}
	view := NewDeckVersionView(DeckVersionViewInput{
		Base: then, Shown: []Block{{ID: 8, Content: &same}, {ID: 3, Content: &same, SectionID: &section}},
		Sends: []DeckSend{{Round: 1, At: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}}, Version: 2,
	})
	if view == nil || len(view.Hidden) != 0 {
		t.Fatalf("view: %+v", view)
	}
}

func TestAnEarlierVersionIsReadWithTheRemarksStillOpen(t *testing.T) {
	t.Parallel()
	got := WithRemarksOf([]Block{{ID: 1}, {ID: 2}}, []Block{{ID: 2, Remarks: []BlockRemark{{ID: 9}}}})
	if len(got[0].Remarks) != 0 || len(got[1].Remarks) != 1 {
		t.Errorf("remarks: %+v", got)
	}
}
