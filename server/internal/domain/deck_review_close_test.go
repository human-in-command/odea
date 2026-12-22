package domain

import "testing"

// #1900: a feedback or review exit closes the round the human reads. A draft at a later
// round stays a draft; every other state is reviewed, as before the fix.
func TestDeckReviewClose(t *testing.T) {
	cases := []struct {
		state     string
		round     int
		wantRound int
		wantState string
	}{
		{"draft", 3, 2, "draft"},       // round 3 in draft: round 2 is closed, 3 stays draft
		{"draft", 2, 1, "draft"},       // round 2 in draft: round 1 is closed
		{"draft", 1, 1, "reviewed"},    // first draft: unchanged, marked reviewed
		{"draft", 0, 1, "reviewed"},    // no round recorded: unchanged, round 1
		{"ready", 3, 3, "reviewed"},    // delivered round closed: unchanged
		{"ready", 1, 1, "reviewed"},    // delivered first round: unchanged
		{"ready", 0, 1, "reviewed"},    // no round recorded: unchanged, round 1
		{"reviewed", 3, 3, "reviewed"}, // already reviewed: unchanged
		{"", 2, 2, "reviewed"},         // legacy deck without a state: unchanged
	}
	for _, c := range cases {
		gotRound, gotState := DeckReviewClose(c.state, c.round)
		if gotRound != c.wantRound || gotState != c.wantState {
			t.Errorf("DeckReviewClose(%q, %d) = (%d, %q), want (%d, %q)",
				c.state, c.round, gotRound, gotState, c.wantRound, c.wantState)
		}
	}
}
