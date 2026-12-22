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
// that review never dates the draft round; the other states and the first draft keep the
// review of ReviewOfRound.
func TestReviewOfCurrentRound(t *testing.T) {
	t0 := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	before, after := t0.Add(-time.Minute), t0.Add(time.Minute)
	cases := []struct {
		name       string
		state      string
		round      int
		reviewedAt *time.Time
		want       *time.Time
	}{
		{"draft round 1, no review", "draft", 1, nil, nil},
		{"draft round 1, review after delivery", "draft", 1, &after, &after},
		{"draft round 1, review before delivery", "draft", 1, &before, nil},
		{"draft round 3, no review", "draft", 3, nil, nil},
		{"draft round 3, review after delivery", "draft", 3, &after, nil},
		{"draft round 3, review before delivery", "draft", 3, &before, nil},
		{"ready round 1, review after delivery", "ready", 1, &after, &after},
		{"ready round 3, no review", "ready", 3, nil, nil},
		{"ready round 3, review after delivery", "ready", 3, &after, &after},
		{"ready round 3, review before delivery", "ready", 3, &before, nil},
		{"reviewed round 1, review after delivery", "reviewed", 1, &after, &after},
		{"reviewed round 3, no review", "reviewed", 3, nil, nil},
		{"reviewed round 3, review after delivery", "reviewed", 3, &after, &after},
		{"reviewed round 3, review before delivery", "reviewed", 3, &before, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ReviewOfCurrentRound(tc.state, tc.round, &t0, tc.reviewedAt)
			switch {
			case tc.want == nil && got != nil:
				t.Errorf("want no review, got %v", got)
			case tc.want != nil && (got == nil || !got.Equal(*tc.want)):
				t.Errorf("want review %v, got %v", tc.want, got)
			}
		})
	}
}
