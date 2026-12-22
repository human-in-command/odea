package domain

import (
	"testing"
	"time"
)

// #136: the deck's last review dates the current round only if it follows its delivery.
func TestReviewOfRound(t *testing.T) {
	t0 := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	before, after := t0.Add(-time.Minute), t0.Add(time.Minute)
	if got := ReviewOfRound(&t0, &before); got != nil {
		t.Errorf("a review older than the delivery must not date the round, got %v", got)
	}
	if got := ReviewOfRound(&t0, &after); got == nil || !got.Equal(after) {
		t.Errorf("a review after the delivery dates the round, got %v", got)
	}
	if got := ReviewOfRound(nil, &after); got == nil {
		t.Errorf("without a delivery date, the review stands")
	}
	if got := ReviewOfRound(&t0, nil); got != nil {
		t.Errorf("no review, no date, got %v", got)
	}
}

// #1915: a draft at round 2 or more was reopened by the review of the previous round, so
// no review dates the draft round. Otherwise the deck's last review or the round's own
// review message dates the round, each only once the round is delivered.
func TestReviewOfCurrentRound(t *testing.T) {
	t0 := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	before, after := t0.Add(-time.Minute), t0.Add(time.Minute)
	cases := []struct {
		name        string
		state       string
		round       int
		roundReview *time.Time
		deckReview  *time.Time
		want        *time.Time
	}{
		{"draft round 1, no review", "draft", 1, nil, nil, nil},
		{"draft round 1, deck review after delivery", "draft", 1, nil, &after, &after},
		{"draft round 1, deck review before delivery", "draft", 1, nil, &before, nil},
		{"draft round 1, round review after delivery", "draft", 1, &after, nil, &after},
		{"draft round 3, no review", "draft", 3, nil, nil, nil},
		{"draft round 3, deck review after delivery", "draft", 3, nil, &after, nil},
		{"draft round 3, round review after delivery", "draft", 3, &after, nil, nil},
		{"draft round 3, both reviews after delivery", "draft", 3, &after, &after, nil},
		{"ready round 1, deck review after delivery", "ready", 1, nil, &after, &after},
		{"ready round 3, no review", "ready", 3, nil, nil, nil},
		{"ready round 3, deck review after delivery", "ready", 3, nil, &after, &after},
		{"ready round 3, deck review before delivery", "ready", 3, nil, &before, nil},
		{"ready round 3, round review after delivery", "ready", 3, &after, nil, &after},
		{"ready round 3, round review before delivery", "ready", 3, &before, nil, nil},
		{"ready round 3, round review before, deck review after", "ready", 3, &before, &after, &after},
		{"reviewed round 1, deck review after delivery", "reviewed", 1, nil, &after, &after},
		{"reviewed round 3, no review", "reviewed", 3, nil, nil, nil},
		{"reviewed round 3, deck review after delivery", "reviewed", 3, nil, &after, &after},
		{"reviewed round 3, deck review before delivery", "reviewed", 3, nil, &before, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ReviewOfCurrentRound(tc.state, tc.round, &t0, tc.roundReview, tc.deckReview)
			switch {
			case tc.want == nil && got != nil:
				t.Errorf("want no review, got %v", got)
			case tc.want != nil && (got == nil || !got.Equal(*tc.want)):
				t.Errorf("want review %v, got %v", tc.want, got)
			}
		})
	}
}
