package ui

import (
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestDocumentsListAndCountsWithInPreparationDrafts(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	readyAt := now.Add(-2 * time.Hour)
	openedAt := now.Add(-time.Hour)
	one := 1

	firstDraft := DeckInboxItem{
		row: DeckInboxRow{
			ID: 1, Title: "First draft", Nature: "decide", Audience: "human",
			DeckState: "draft", Round: 1, ThreadState: "open", CreatedAt: now.Add(-10 * time.Minute),
		},
		activityAt:  now.Add(-10 * time.Minute),
		preparation: &apiv3.DeckPreparation{Version: 1, WrittenPanels: 3, TotalPanels: 5, Agents: 2},
	}
	firstDraft.reader = domain.DeckReaderOf(firstDraft.readerInput(), now)

	delivered := DeckInboxItem{
		row: DeckInboxRow{
			ID: 2, Title: "Delivered decision", Nature: "decide", Audience: "human",
			DeckState: "ready", Round: 1, ReadyAt: &readyAt, ThreadState: "open", CreatedAt: readyAt,
		},
		activityAt: readyAt,
	}
	delivered.reader = scopeTestReader(delivered.readerInput(), 1)

	nextVersion := DeckInboxItem{
		row: DeckInboxRow{
			ID: 3, Title: "Next version writing", Nature: "read", Audience: "human",
			DeckState: "draft", Round: 2, ReadyAt: &readyAt, OpenedAt: &openedAt, AnsweredRound: &one, ThreadState: "open", CreatedAt: readyAt,
		},
		activityAt:  now.Add(-5 * time.Minute),
		preparation: &apiv3.DeckPreparation{Version: 2, WrittenPanels: 1, TotalPanels: 3, Agents: 2},
	}
	nextVersion.reader = domain.DeckReaderOf(nextVersion.readerInput(), now)

	agentsNote := DeckInboxItem{
		row: DeckInboxRow{
			ID: 4, Title: "Agents note", Nature: "read", Audience: "agents",
			DeckState: "ready", Round: 1, ReadyAt: &readyAt, ThreadState: "open", CreatedAt: readyAt,
		},
		activityAt: readyAt,
	}
	agentsNote.reader = domain.DeckReaderOf(agentsNote.readerInput(), now)

	all := []DeckInboxItem{firstDraft, delivered, nextVersion, agentsNote}

	counts := countDeckViews(all)
	if counts.ForMe != 1 || counts.ToDecide != 1 || counts.Notes != 1 || counts.Filed != 1 || counts.New != 1 {
		t.Fatalf("counts = %+v, want ForMe=1 ToDecide=1 Notes=1 Filed=1 New=1", counts)
	}

	if !keepDeckView(firstDraft, "for_me") || !keepDeckView(firstDraft, "all") || !keepDeckView(firstDraft, "") {
		t.Errorf("first draft must be visible in for_me/all/default")
	}
	for _, view := range []string{"to_decide", "notes", "filed", "archived"} {
		if keepDeckView(firstDraft, view) {
			t.Errorf("first draft must be excluded from view=%q", view)
		}
	}
	docsFY, decksFY := selectForYouDeckItems(all)
	for _, it := range append(docsFY, decksFY...) {
		if it.row.ID == firstDraft.row.ID || it.row.ID == agentsNote.row.ID {
			t.Errorf("unexpected item %d in For You", it.row.ID)
		}
	}

	forMe := []DeckInboxItem{firstDraft, delivered}
	sortDeckInboxItems(forMe)
	toAnswerFirst(forMe)
	if forMe[0].row.ID != delivered.row.ID || forMe[1].row.ID != firstDraft.row.ID {
		t.Fatalf("for_me order = [%d, %d], want [%d, %d]", forMe[0].row.ID, forMe[1].row.ID, delivered.row.ID, firstDraft.row.ID)
	}

	draftJSON := firstDraft.listedJSON()
	if draftJSON.Reader == nil || draftJSON.Reader.State != apiv3.DeckReaderInPreparation {
		t.Fatalf("draft wire reader = %+v, want in_preparation", draftJSON.Reader)
	}
	if draftJSON.Preparation == nil || draftJSON.Preparation.WrittenPanels != 3 || draftJSON.Preparation.TotalPanels != 5 || draftJSON.Preparation.Agents != 2 {
		t.Fatalf("draft wire preparation = %+v", draftJSON.Preparation)
	}

	nextJSON := nextVersion.listedJSON()
	if nextJSON.Reader == nil || nextJSON.Reader.State != apiv3.DeckReaderAnswered {
		t.Fatalf("next version wire reader = %+v, want answered", nextJSON.Reader)
	}
	if nextJSON.Preparation == nil || nextJSON.Preparation.Version != 2 {
		t.Fatalf("next version wire preparation = %+v, want version 2", nextJSON.Preparation)
	}

	deliveredDraft := firstDraft
	deliveredDraft.row.DeckState = "ready"
	deliveredDraft.row.ReadyAt = &now
	deliveredDraft.preparation = nil
	deliveredDraft.reader = scopeTestReader(deliveredDraft.readerInput(), 1)
	if deliveredDraft.inPreparation() || !keepDeckView(deliveredDraft, "to_decide") {
		t.Fatalf("delivered draft should leave in_preparation and enter to_decide: %+v", deliveredDraft.reader)
	}
	if c := countDeckViews([]DeckInboxItem{deliveredDraft}); c.ForMe != 1 || c.ToDecide != 1 || c.New != 1 {
		t.Fatalf("delivered draft counts = %+v, want ForMe=1 ToDecide=1 New=1", c)
	}
}
