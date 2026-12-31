package domain

import "testing"

// #1900: a feedback or review exit closes the round the human reads.
// A draft at a later round stays a draft; every other state is reviewed.
func TestDeckReviewClose(t *testing.T) {
	cases := []struct {
		state     string
		round     int
		wantRound int
		wantState string
	}{
		{"draft", 3, 2, "draft"},
		{"draft", 2, 1, "draft"},
		{"draft", 1, 1, "reviewed"},
		{"draft", 0, 1, "reviewed"},
		{"ready", 3, 3, "reviewed"},
		{"ready", 1, 1, "reviewed"},
		{"ready", 0, 1, "reviewed"},
		{"reviewed", 3, 3, "reviewed"},
		{"", 2, 2, "reviewed"},
	}
	for _, c := range cases {
		gotRound, gotState := DeckReviewClose(c.state, c.round)
		if gotRound != c.wantRound || gotState != c.wantState {
			t.Errorf("DeckReviewClose(%q, %d) = (%d, %q), want (%d, %q)",
				c.state, c.round, gotRound, gotState, c.wantRound, c.wantState)
		}
	}
}

func TestDeckHumanReview(t *testing.T) {
	cases := []struct {
		name        string
		state       string
		round       int
		answered    bool
		wantState   string
		wantAnswers *int
	}{
		{"draft at round 3 answered", "draft", 3, true, "draft", intPtr(2)},
		{"draft at round 2 answered", "draft", 2, true, "draft", intPtr(1)},
		{"first draft answered", "draft", 1, true, "reviewed", intPtr(1)},
		{"delivered round answered", "ready", 3, true, "reviewed", intPtr(3)},
		{"draft at round 3 not answered", "draft", 3, false, "draft", nil},
		{"delivered round not answered", "ready", 3, false, "reviewed", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gotState, gotAnswers := DeckHumanReview(c.state, c.round, c.answered)
			if gotState != c.wantState {
				t.Errorf("state = %q, want %q", gotState, c.wantState)
			}
			switch {
			case c.wantAnswers == nil && gotAnswers != nil:
				t.Errorf("answered round = %d, want none", *gotAnswers)
			case c.wantAnswers != nil && (gotAnswers == nil || *gotAnswers != *c.wantAnswers):
				t.Errorf("answered round = %v, want %d", gotAnswers, *c.wantAnswers)
			}
		})
	}
}
