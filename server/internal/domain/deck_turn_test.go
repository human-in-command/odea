package domain

import (
	"strings"
	"testing"
	"time"
)

func TestDeckTurnOf(t *testing.T) {
	cases := []struct {
		name string
		in   DeckTurnInput
		want DeckTurn
	}{
		{"new deck asking a decision", DeckTurnInput{State: DeckStateReady, Round: 1, AsksDecision: true}, DeckTurnHuman},
		{"new round ready after a follow-up", DeckTurnInput{State: DeckStateReady, Round: 2, AsksDecision: true, FollowUp: true}, DeckTurnHuman},
		{"read-only deck", DeckTurnInput{State: DeckStateReady, Round: 1}, DeckTurnNone},
		{"agents-only deck", DeckTurnInput{State: DeckStateReady, Round: 1, Audience: "agents", AsksDecision: true}, DeckTurnNone},
		{"answered without follow-up", DeckTurnInput{State: DeckStateReviewed, Round: 1, AsksDecision: true}, DeckTurnNone},
		{"answered with follow-up", DeckTurnInput{State: DeckStateReviewed, Round: 1, AsksDecision: true, FollowUp: true}, DeckTurnAgent},
		{"author writing the next round", DeckTurnInput{State: DeckStateDraft, Round: 2, FollowUp: true}, DeckTurnAgent},
		{"first draft", DeckTurnInput{State: DeckStateDraft, Round: 1, AsksDecision: true}, DeckTurnNone},
		{"filed", DeckTurnInput{State: DeckStateReady, Round: 1, AsksDecision: true, Filed: true}, DeckTurnNone},
		{"filed with follow-up", DeckTurnInput{State: DeckStateReviewed, Round: 1, FollowUp: true, Filed: true}, DeckTurnNone},
		{"archived", DeckTurnInput{State: DeckStateReady, Round: 1, AsksDecision: true, Archived: true}, DeckTurnNone},
	}
	for _, c := range cases {
		if got := DeckTurnOf(c.in); got != c.want {
			t.Errorf("%s: DeckTurnOf = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDeckShownInForYou(t *testing.T) {
	cases := []struct {
		name           string
		state          DeckState
		turn           DeckTurn
		hasOpenChoices bool
		unreadVersion  bool
		want           bool
	}{
		{"draft round 2 already answered with open choices", DeckStateDraft, DeckTurnAgent, true, false, false},
		{"draft round 2 already answered without follow-up", DeckStateDraft, DeckTurnNone, true, true, false},
		{"draft round 2 never answered", DeckStateDraft, DeckTurnHuman, true, false, true},
		{"ready round 2 waiting for human", DeckStateReady, DeckTurnHuman, false, false, true},
		{"ready round 2 with open choices", DeckStateReady, DeckTurnNone, true, false, true},
		{"ready without choices and with unread version", DeckStateReady, DeckTurnNone, false, true, true},
		{"ready without turn, choices, or unread version", DeckStateReady, DeckTurnNone, false, false, false},
		{"reviewed with open choices", DeckStateReviewed, DeckTurnAgent, true, true, false},
	}
	for _, c := range cases {
		if got := DeckShownInForYou(c.state, c.turn, c.hasOpenChoices, c.unreadVersion); got != c.want {
			t.Errorf("%s: DeckShownInForYou = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestDeckTurnNeedsBlocks(t *testing.T) {
	if DeckTurnNeedsBlocks(DeckStateDraft, 1, "human", false) {
		t.Error("a first draft never needs its blocks")
	}
	if DeckTurnNeedsBlocks(DeckStateReady, 1, "agents", false) || DeckTurnNeedsBlocks(DeckStateReady, 1, "human", true) {
		t.Error("an agents-only or archived deck never needs its blocks")
	}
	if !DeckTurnNeedsBlocks(DeckStateReady, 1, "human", false) || !DeckTurnNeedsBlocks(DeckStateDraft, 2, "human", false) {
		t.Error("a delivered deck, or a later draft, needs its blocks")
	}
}

func humanRemark(open bool) BlockRemark {
	rm := BlockRemark{Author: ActorIdentity{AgentType: "human"}}
	if !open {
		at := time.Unix(1, 0)
		rm.ResolvedAt = &at
	}
	return rm
}

func TestDeckAsksFollowUp(t *testing.T) {
	redo := "to_redo"
	kept := "kept"
	resume := []DeckChoice{{Key: "kept", Label: "Keep"}, {Key: "to_redo", Label: "Redo", Resume: true}}
	archivedAt := time.Unix(2, 0)
	cases := []struct {
		name string
		deck Deck
		want bool
	}{
		{"nothing", Deck{}, false},
		{"open global remark", Deck{GlobalRemarks: []BlockRemark{humanRemark(true)}}, true},
		{"resolved global remark", Deck{GlobalRemarks: []BlockRemark{humanRemark(false)}}, false},
		{"open panel remark", Deck{Blocks: []Block{{Remarks: []BlockRemark{humanRemark(true)}}}}, true},
		{"panel sent back", Deck{Blocks: []Block{{Status: &redo, Choices: resume}}}, true},
		{"panel kept", Deck{Blocks: []Block{{Status: &kept, Choices: resume}}}, false},
		{"archived panel sent back", Deck{Blocks: []Block{{Status: &redo, Choices: resume, ArchivedAt: &archivedAt}}}, false},
	}
	for _, c := range cases {
		if got := DeckAsksFollowUp(c.deck); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestDeckTurnInputOf(t *testing.T) {
	choices := []DeckChoice{{Key: "a", Label: "A"}, {Key: "b", Label: "B"}}
	panel := int64(1)
	d := Deck{State: "ready", Round: 1, Audience: "human", Blocks: []Block{{ID: 2, PanelID: &panel, Choices: choices}}}
	if DeckTurnInputOf(d, false).AsksDecision {
		t.Error("the content of a panel is not a decision panel")
	}
	d.Blocks = append(d.Blocks, Block{ID: 1, Choices: choices})
	in := DeckTurnInputOf(d, true)
	if !in.AsksDecision || !in.Filed || in.State != DeckStateReady {
		t.Errorf("unexpected input %+v", in)
	}
}

func TestDeckWarnings(t *testing.T) {
	choices := []DeckChoice{{Key: "a", Label: "A"}, {Key: "b", Label: "B"}}
	rec := 1
	kept := "a"
	question := "Which one?"
	titled, plain, caption := "## Keep it?\n\nBody", "Body\n## not at the head", "Keep it?"
	panels := func(n, withRec int) []Block {
		out := make([]Block, 0, n)
		for i := 0; i < n; i++ {
			b := Block{ID: int64(i + 1), Type: "text", Content: &titled, Choices: choices}
			if i < withRec {
				b.Recommended = &rec
			}
			out = append(out, b)
		}
		return out
	}
	cases := []struct {
		name string
		deck Deck
		want []DeckWarningCode
	}{
		{"empty deck", Deck{}, nil},
		{"no question, titled panels", Deck{Blocks: panels(1, 0)}, nil},
		{"question kept but not shown", Deck{Question: &question, Blocks: panels(4, 0)}, []DeckWarningCode{DeckWarningQuestionNotShown, DeckWarningQuestionsWithoutFile}},
		{"five panels none recommended", Deck{Blocks: panels(5, 0)}, []DeckWarningCode{DeckWarningNoRecommendation, DeckWarningQuestionsWithoutFile}},
		{"five panels all recommended", Deck{Blocks: panels(5, 5)}, []DeckWarningCode{DeckWarningQuestionsWithoutFile}},
		{"text without a heading at its head", Deck{Blocks: []Block{{ID: 1, Type: "text", Content: &plain, Choices: choices}}},
			[]DeckWarningCode{DeckWarningNoPanelTitle}},
		{"file with a caption", Deck{Blocks: []Block{{ID: 1, Type: "attachment", Caption: &caption, Choices: choices}}}, nil},
		{"decided panel without a title", Deck{Blocks: []Block{{ID: 1, Type: "attachment", Choices: choices, Status: &kept}}}, nil},
		{"file without a caption", Deck{Blocks: []Block{{ID: 1, Type: "attachment", Choices: choices}}},
			[]DeckWarningCode{DeckWarningNoPanelTitle}},
		{"all three", Deck{Question: &question, Blocks: append(panels(5, 2), Block{ID: 9, Type: "attachment", Choices: choices})},
			[]DeckWarningCode{DeckWarningQuestionNotShown, DeckWarningNoPanelTitle, DeckWarningNoRecommendation}},
		{"read-only deck", Deck{Blocks: []Block{{ID: 1}}}, nil},
	}
	for _, c := range cases {
		got := DeckWarnings(c.deck)
		if got == nil {
			t.Fatalf("%s: warnings must be an empty list, never nil", c.name)
		}
		if len(got) != len(c.want) {
			t.Fatalf("%s: got %v, want %v", c.name, got, c.want)
		}
		for i := range got {
			if got[i].Code != c.want[i] {
				t.Errorf("%s: warning %d = %q, want %q", c.name, i, got[i].Code, c.want[i])
			}
		}
	}
	w := warningsOf(Deck{Blocks: panels(6, 2)}, DeckWarningNoRecommendation)
	if len(w) != 1 || !strings.Contains(w[0].Message, "4 of the 6") {
		t.Errorf("the warning must say how many panels miss a recommendation: %v", w)
	}
	for _, c := range cases {
		for _, w := range DeckWarnings(c.deck) {
			if strings.Contains(w.Message, "odea ") {
				t.Errorf("%s: a warning names no command: %q", c.name, w.Message)
			}
		}
	}
}

func TestValidateDeckQuestion(t *testing.T) {
	str := func(s string) *string { return &s }
	if q, ref := ValidateDeckQuestion(nil); q != nil || ref != nil {
		t.Errorf("nil question: %v %v", q, ref)
	}
	if q, ref := ValidateDeckQuestion(str("   ")); q != nil || ref != nil {
		t.Errorf("blank question must be none: %v %v", q, ref)
	}
	if q, ref := ValidateDeckQuestion(str("  Which one?  ")); ref != nil || q == nil || *q != "Which one?" {
		t.Errorf("trimmed question: %v %v", q, ref)
	}
	if _, ref := ValidateDeckQuestion(str(strings.Repeat("é", 120))); ref != nil {
		t.Errorf("120 characters must pass: %v", ref)
	}
	for name, raw := range map[string]string{"too long": strings.Repeat("a", 121), "two lines": "a\nb"} {
		_, ref := ValidateDeckQuestion(str(raw))
		if ref == nil || ref.WhatToDo == "" {
			t.Errorf("%s: want a refusal with what_to_do, got %v", name, ref)
		}
	}
}

func TestValidateRecommended(t *testing.T) {
	three := []DeckChoice{{Key: "a"}, {Key: "b"}, {Key: "c"}}
	two, four, zero, neg := 2, 4, 0, -1
	if ValidateRecommended(nil, three) != nil || ValidateRecommended(&two, three) != nil {
		t.Error("none and 2 of 3 must pass")
	}
	for name, rec := range map[string]*int{"out of range": &four, "zero": &zero, "negative": &neg} {
		if ref := ValidateRecommended(rec, three); ref == nil || ref.Why == "" || ref.WhatToDo == "" {
			t.Errorf("%s: want a refusal with why and what_to_do, got %v", name, ref)
		}
	}
	if ValidateRecommended(&two, nil) == nil {
		t.Error("a panel without choices recommends nothing")
	}
}

func TestDeckDecisionsCountsLiveChoicePanels(t *testing.T) {
	archived := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	panel := int64(1)
	choices := []DeckChoice{{}}
	got := DeckDecisions([]Block{
		{Choices: choices},
		{Choices: choices},
		{},
		{Choices: choices, ArchivedAt: &archived},
		{Choices: choices, PanelID: &panel},
	})
	if got != 2 {
		t.Fatalf("decisions: want 2, got %d", got)
	}
}

func TestDeckWarningsNeverAskARecommendationOfADecidedPanel(t *testing.T) {
	choices := []DeckChoice{{Key: "a", Label: "A"}, {Key: "b", Label: "B"}}
	open, kept, titled := "to_review", "a", "## Keep it?"
	for _, state := range []DeckState{DeckStateDraft, DeckStateReady, DeckStateReviewed} {
		d := Deck{State: string(state)}
		for i := 0; i < DeckWarningPanelThreshold; i++ {
			status := &open
			if i < 2 {
				status = &kept
			}
			d.Blocks = append(d.Blocks, Block{ID: int64(i + 1), Type: "text", Content: &titled, Choices: choices, Status: status})
		}
		got := DeckWarnings(d)
		if len(got) != 1 || !strings.HasPrefix(got[0].Message, "3 of the 3 decision panels still to decide ") {
			t.Errorf("%s: %v", state, got)
		}
		for i := range d.Blocks {
			d.Blocks[i].Status = &kept
		}
		if got := DeckWarnings(d); len(got) != 0 {
			t.Errorf("%s, all decided: %v", state, got)
		}
	}
}

// #2305: "N of the M … have no title" counts in M the panels still to decide only.
func TestDeckWarningsCountUntitledPanelsAmongThoseStillToDecide(t *testing.T) {
	choices := []DeckChoice{{Key: "a", Label: "A"}, {Key: "b", Label: "B"}}
	kept, titled, plain := "a", "## Keep it?", "Body"
	d := Deck{Blocks: []Block{
		{ID: 1, Type: "text", Content: &plain, Choices: choices, Status: &kept},
		{ID: 2, Type: "text", Content: &plain, Choices: choices},
		{ID: 3, Type: "text", Content: &plain, Choices: choices},
		{ID: 4, Type: "text", Content: &titled, Choices: choices},
	}}
	got := DeckWarnings(d)
	if len(got) != 1 || !strings.HasPrefix(got[0].Message, "2 of the 3 decision panels still to decide have no title") {
		t.Errorf("got %v", got)
	}
}
