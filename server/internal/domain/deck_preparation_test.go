package domain

import (
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestDeckReaderOfFirstDraftIsInPreparationWithoutAlert(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

	reader := DeckReaderOf(DeckReaderInput{
		State:    DeckStateDraft,
		Round:    1,
		Audience: "human",
		Panels:   []Block{{Choices: []DeckChoice{{Key: "a", Label: "A"}}}},
	}, now)
	if reader.State != DeckReaderInPreparation {
		t.Fatalf("first draft reader state = %q, want %q", reader.State, DeckReaderInPreparation)
	}
	if reader.Unread || reader.Answered || reader.Remaining != 0 || reader.Inbox != ForYouItemStateOpen {
		t.Fatalf("first draft reader must carry no alert: %+v", reader)
	}

	agentDraft := DeckReaderOf(DeckReaderInput{
		State:    DeckStateDraft,
		Round:    1,
		Audience: "agents",
	}, now)
	if agentDraft.State == DeckReaderInPreparation {
		t.Fatalf("agent-only draft must never be in_preparation: %+v", agentDraft)
	}

	nextDraft := DeckReaderOf(DeckReaderInput{
		State:    DeckStateDraft,
		Round:    2,
		Audience: "human",
		Panels:   []Block{{Choices: []DeckChoice{{Key: "a", Label: "A"}}}},
	}, now)
	if nextDraft.State != DeckReaderToAnswer {
		t.Fatalf("round 2 draft reader state = %q, want %q", nextDraft.State, DeckReaderToAnswer)
	}
}

func TestDeckPreparationOf(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	since := now.Add(-8 * time.Minute)
	expired := now.Add(-3 * time.Hour)
	announced := now.Add(-15 * time.Minute)
	sess1, sess2 := int64(101), int64(102)
	panelID := int64(1)
	archived := now.Add(-time.Hour)

	deck := Deck{
		ID:         7,
		State:      string(DeckStateDraft),
		Round:      1,
		Audience:   "human",
		OwnerAgent: 10,
		Owner:      ActorIdentity{AgentID: 10, AgentType: "claude-code"},
		Blocks: []Block{
			{ID: 1, Type: "text", CreatedBy: 10, UpdatedBy: 10, Author: ActorIdentity{AgentType: "claude-code"}, UpdatedByActor: ActorIdentity{AgentType: "claude-code"}},
			{ID: 2, Type: "attachment", PanelID: &panelID, CreatedBy: 20, Author: ActorIdentity{AgentType: "gemini"}},
			{ID: 3, Type: "section", CreatedBy: 10, Author: ActorIdentity{AgentType: "claude-code"}},
			{ID: 4, Type: "text", CreatedBy: 10, Claim: PanelClaim{SessionID: &sess1, Since: &since, Writer: ActorIdentity{AgentID: 30, AgentType: "codex"}}},
			{ID: 5, Type: "text", CreatedBy: 10, Claim: PanelClaim{AnnouncedAt: &announced}},
			{ID: 6, Type: "text", CreatedBy: 20, Claim: PanelClaim{SessionID: &sess2, Since: &expired, Writer: ActorIdentity{AgentID: 40, AgentType: "codex"}}},
			{ID: 7, Type: "text", ArchivedAt: &archived, CreatedBy: 50},
			{ID: 8, Type: "text", CreatedBy: 10, UpdatedBy: 99, UpdatedByActor: ActorIdentity{AgentType: "human"}},
		},
	}

	got := DeckPreparationOf(deck, now)
	if got == nil {
		t.Fatal("DeckPreparationOf returned nil for draft")
	}
	want := DeckPreparation{Version: 1, WrittenPanels: 3, TotalPanels: 5, Agents: 3}
	if *got != want {
		t.Fatalf("DeckPreparationOf = %+v, want %+v", *got, want)
	}

	deck.Round = 2
	gotV2 := DeckPreparationOf(deck, now)
	if gotV2 == nil || gotV2.Version != 2 {
		t.Fatalf("round 2 preparation = %+v, want version 2", gotV2)
	}

	for name, mutate := range map[string]func(*Deck){
		"ready":    func(d *Deck) { d.State = string(DeckStateReady) },
		"reviewed": func(d *Deck) { d.State = string(DeckStateReviewed) },
		"agents":   func(d *Deck) { d.Audience = "agents" },
		"archived": func(d *Deck) { d.ArchivedAt = &archived },
	} {
		d := deck
		mutate(&d)
		if p := DeckPreparationOf(d, now); p != nil {
			t.Errorf("%s: DeckPreparationOf = %+v, want nil", name, p)
		}
	}
}

func TestBlockChangedBeforeAnswer(t *testing.T) {
	t.Parallel()
	readyAt := time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC)
	editAt := time.Date(2026, 12, 30, 14, 32, 0, 0, time.UTC)
	seenBefore := time.Date(2026, 12, 30, 14, 15, 0, 0, time.UTC)
	seenAfter := time.Date(2026, 12, 30, 14, 40, 0, 0, time.UTC)

	deck := Deck{State: string(DeckStateReady), Audience: "human", ReadyAt: &readyAt}
	blk := Block{UpdatedAt: editAt, UpdatedByActor: ActorIdentity{AgentType: "claude-code"}}

	if got := BlockChangedBeforeAnswer(deck, blk, nil); got == nil || !got.Equal(editAt) {
		t.Fatalf("unseen edit = %v, want %v", got, editAt)
	}
	if got := BlockChangedBeforeAnswer(deck, blk, &seenBefore); got == nil || !got.Equal(editAt) {
		t.Fatalf("edit after last seen = %v, want %v", got, editAt)
	}
	if got := BlockChangedBeforeAnswer(deck, blk, &seenAfter); got != nil {
		t.Fatalf("edit already seen = %v, want nil", got)
	}
	if got := BlockChangedBeforeAnswer(deck, Block{UpdatedAt: readyAt}, nil); got != nil {
		t.Fatalf("edit at ready_at = %v, want nil", got)
	}
	if got := BlockChangedBeforeAnswer(deck, Block{UpdatedAt: editAt, UpdatedByActor: ActorIdentity{AgentType: "human"}}, nil); got != nil {
		t.Fatalf("human edit = %v, want nil", got)
	}
	for _, st := range []DeckState{DeckStateDraft, DeckStateReviewed} {
		d := deck
		d.State = string(st)
		if got := BlockChangedBeforeAnswer(d, blk, nil); got != nil {
			t.Fatalf("state %s: got %v, want nil", st, got)
		}
	}
	agentDeck := deck
	agentDeck.Audience = "agents"
	if got := BlockChangedBeforeAnswer(agentDeck, blk, nil); got != nil {
		t.Fatalf("agents deck: got %v, want nil", got)
	}
	if !apiv3.DeckReaderInPreparation.Valid() {
		t.Fatal("DeckReaderInPreparation must be valid")
	}
}

func TestDeckPreparationCountsTheSamePanelsAsTheScreen(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	announced := now.Add(-time.Minute)
	title, planned, written := "## Chapter", "## Costs", "## Scope\n\nText."
	below := false
	toWrite := Block{ID: 2, Type: "text", Content: &planned, Claim: PanelClaim{AnnouncedAt: &announced}}
	if HeadingOnly(toWrite) {
		t.Fatal("an announced panel is never a chapter title")
	}
	got := DeckPreparationOf(Deck{State: string(DeckStateDraft), Round: 1, Audience: "human", Blocks: []Block{
		{ID: 1, Type: "text", Content: &title},
		toWrite,
		{ID: 3, Type: "text", Content: &written, Beside: &below},
	}}, now)
	if got == nil || got.TotalPanels != 2 || got.WrittenPanels != 1 {
		t.Fatalf("preparation = %+v, want 1 of 2 panels written", got)
	}
}
