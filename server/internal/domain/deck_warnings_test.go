package domain

import (
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

var testTime = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func questionPanels(n int) []Block {
	blocks := make([]Block, 0, n)
	for i := 0; i < n; i++ {
		title := "## Question " + string(rune('A'+i)) + "?"
		blocks = append(blocks, Block{
			ID:          int64(i + 1),
			Type:        "text",
			Content:     &title,
			Choices:     []DeckChoice{{Key: "kept", Label: "Keep"}, {Key: "to_redo", Label: "Redo"}},
			Recommended: recommendedAt(1),
		})
	}
	return blocks
}

func recommendedAt(v int) *int { return &v }

func strPtr(v string) *string { return &v }

func warningsOf(d Deck, code DeckWarningCode) []DeckWarning {
	var out []DeckWarning
	for _, w := range DeckWarnings(d) {
		if w.Code == code {
			out = append(out, w)
		}
	}
	return out
}

func TestDeckWarningQuestionsWithoutFileCounts(t *testing.T) {
	cases := []struct {
		name string
		deck Deck
		want int
	}{
		{"three questions and no file: no warning", Deck{Audience: "human", Blocks: questionPanels(3)}, 0},
		{"four questions and no file: the warning, with the count", Deck{Audience: "human", Blocks: questionPanels(4)}, 1},
		{"an empty audience is a person", Deck{Blocks: questionPanels(4)}, 1},
		{"four questions with one image: none", Deck{Audience: "human", Blocks: append(questionPanels(4),
			Block{ID: 9, Type: "attachment"})}, 0},
		{"an archived image does not count as a file", Deck{Audience: "human", Blocks: append(questionPanels(4),
			Block{ID: 9, Type: "attachment", ArchivedAt: &testTime})}, 1},
		{"a deck for agents never shows it", Deck{Audience: "agents", Blocks: questionPanels(5)}, 0},
		{"a document to read never shows it", Deck{Audience: "human", Nature: string(DeckNatureRead), Blocks: questionPanels(5)}, 0},
		{"an archived panel does not count", func() Deck {
			blocks := questionPanels(4)
			blocks[0].ArchivedAt = &testTime
			return Deck{Audience: "human", Blocks: blocks}
		}(), 0},
		{"a decided panel does not count", func() Deck {
			blocks := questionPanels(4)
			blocks[0].Status = strPtr("kept")
			return Deck{Audience: "human", Blocks: blocks}
		}(), 0},
		{"a content of a panel is not a panel", func() Deck {
			blocks := questionPanels(3)
			blocks = append(blocks, Block{ID: 8, Type: "text", PanelID: &blocks[0].ID, Content: strPtr("x")})
			return Deck{Audience: "human", Blocks: blocks}
		}(), 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := warningsOf(c.deck, DeckWarningQuestionsWithoutFile)
			if len(got) != c.want {
				t.Fatalf("got %d warning(s), want %d: %+v", len(got), c.want, got)
			}
		})
	}
}

func TestDeckWarningQuestionsWithoutFileNamesTheCount(t *testing.T) {
	got := warningsOf(Deck{Audience: "human", Blocks: questionPanels(5)}, DeckWarningQuestionsWithoutFile)
	if len(got) != 1 {
		t.Fatalf("want one warning, got %+v", got)
	}
	if !strings.HasPrefix(got[0].Message, "5 questions and no file:") || !strings.Contains(got[0].Message, "own card") {
		t.Fatalf("message does not name the count and the alternative: %q", got[0].Message)
	}
}

func TestDeckWarningCodeIsListed(t *testing.T) {
	if !DeckWarningQuestionsWithoutFile.Valid() {
		t.Fatal("the new code must be in the closed list")
	}
	found := false
	for _, c := range apiv3.AllDeckWarningCodes() {
		found = found || c == DeckWarningQuestionsWithoutFile
	}
	if !found {
		t.Fatal("the new code must be in AllDeckWarningCodes")
	}
}

func TestDeckWarningNextVersionInDraftCases(t *testing.T) {
	answered := &testTime
	cases := []struct {
		name string
		deck Deck
		want int
	}{
		{"a change after an answer leaves the version in draft", Deck{State: "draft", Round: 2, ReviewedAt: answered, Audience: "human"}, 1},
		{"a first draft is not answered", Deck{State: "draft", Round: 1, ReviewedAt: answered, Audience: "human"}, 0},
		{"a version opened while the reader has the last one, not yet answered", Deck{State: "draft", Round: 2, Audience: "human"}, 1},
		{"a delivered version is not in draft", Deck{State: "ready", Round: 2, ReviewedAt: answered, Audience: "human"}, 0},
		{"a reviewed version is not in draft", Deck{State: "reviewed", Round: 2, ReviewedAt: answered, Audience: "human"}, 0},
		{"a deck for agents never shows it", Deck{State: "draft", Round: 2, ReviewedAt: answered, Audience: "agents"}, 0},
		{"a document to read shows it too", Deck{State: "draft", Round: 2, ReviewedAt: answered, Audience: "human", Nature: string(DeckNatureRead)}, 1},
		{"an archived deck does not show it", Deck{State: "draft", Round: 2, ReviewedAt: answered, Audience: "human", ArchivedAt: &testTime}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := warningsOf(c.deck, DeckWarningNextVersionInDraft)
			if len(got) != c.want {
				t.Fatalf("want %d warning(s), got %d: %+v", c.want, len(got), got)
			}
			if c.want == 1 && !strings.Contains(got[0].Message, "a draft they do not see until you deliver it.") {
				t.Errorf("the message must say how to deliver it: %q", got[0].Message)
			}
		})
	}
}

func TestDeckWarningsCarryPanels(t *testing.T) {
	choices := []DeckChoice{{Key: "a", Label: "A"}, {Key: "b", Label: "B"}}
	kept := "a"
	titled := "## Keep it?"
	plain := "Body"
	sub := int64(2)
	d := Deck{
		Audience: "human",
		Blocks: []Block{
			{ID: 1, Position: 1, Type: "text", Content: &titled, Choices: choices, Recommended: recommendedAt(1)},
			{ID: 2, Position: 2, Type: "attachment", Choices: choices},
			{ID: 3, Position: 3, Type: "text", Content: &plain, Choices: choices, Status: &kept},
			{ID: 4, Position: 4, Type: "text", Content: &plain, Choices: choices},
			{ID: 5, Position: 5, Type: "text", Content: &titled, Choices: choices},
			{ID: 6, Position: 6, Type: "text", Content: &titled, Choices: choices, ArchivedAt: &testTime},
			{ID: 7, Position: 7, Type: "text", PanelID: &sub, Content: &plain},
			{ID: 8, Position: 8, Type: "text", Content: &titled, Choices: choices, Recommended: recommendedAt(1)},
		},
	}
	untitled := warningsOf(d, DeckWarningNoPanelTitle)
	if len(untitled) != 1 {
		t.Fatalf("untitled warnings = %+v", untitled)
	}
	wantUntitled := []apiv3.DeckWarningPanel{
		{Position: 2, Type: "attachment"},
		{Position: 4, Type: "text"},
	}
	if len(untitled[0].Panels) != len(wantUntitled) || untitled[0].Panels[0] != wantUntitled[0] || untitled[0].Panels[1] != wantUntitled[1] {
		t.Fatalf("untitled panels = %+v, want %+v", untitled[0].Panels, wantUntitled)
	}

	unrec := warningsOf(d, DeckWarningNoRecommendation)
	if len(unrec) != 1 {
		t.Fatalf("unrecommended warnings = %+v", unrec)
	}
	wantUnrec := []apiv3.DeckWarningPanel{
		{Position: 2, Type: "attachment"},
		{Position: 4, Type: "text"},
		{Position: 5, Type: "text"},
	}
	if len(unrec[0].Panels) != len(wantUnrec) || unrec[0].Panels[0] != wantUnrec[0] || unrec[0].Panels[1] != wantUnrec[1] || unrec[0].Panels[2] != wantUnrec[2] {
		t.Fatalf("unrecommended panels = %+v, want %+v", unrec[0].Panels, wantUnrec)
	}
}

func TestHumanSeesDeckChangeNow(t *testing.T) {
	cases := []struct {
		name        string
		deck        Deck
		threadState string
		want        bool
	}{
		{"ready human deck in open thread", Deck{State: string(DeckStateReady), Audience: "human"}, ThreadStateOpen, true},
		{"empty audience defaults to human", Deck{State: string(DeckStateReady)}, ThreadStateOpen, true},
		{"draft deck", Deck{State: string(DeckStateDraft), Audience: "human"}, ThreadStateOpen, false},
		{"reviewed deck", Deck{State: string(DeckStateReviewed), Audience: "human"}, ThreadStateOpen, false},
		{"agents deck", Deck{State: string(DeckStateReady), Audience: DeckAudienceAgents}, ThreadStateOpen, false},
		{"archived deck", Deck{State: string(DeckStateReady), Audience: "human", ArchivedAt: &testTime}, ThreadStateOpen, false},
		{"closed thread", Deck{State: string(DeckStateReady), Audience: "human"}, ThreadStateClosed, false},
		{"archived thread", Deck{State: string(DeckStateReady), Audience: "human"}, ThreadStateArchived, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := HumanSeesDeckChangeNow(c.deck, c.threadState); got != c.want {
				t.Fatalf("HumanSeesDeckChangeNow = %v, want %v", got, c.want)
			}
		})
	}
}
