package ui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	uiports "odea/server/internal/ports/ui"
)

// A For You question carries the card's figures only when the card has them: an absent
// figure is an absent key, never an empty one.
func TestForYouQuestionCarriesCardFiguresWhenPresent(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	q := uiports.UIPendingRequest{MessageID: 7, CreatedAt: now, Confidences: []int{62, 25}, Stakes: "access"}
	raw, err := json.Marshal(ForYouQuestionOf(q, now))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	body := string(raw)
	if !strings.Contains(body, `"confidences":[62,25]`) {
		t.Fatalf("confidences missing from %s", body)
	}
	if !strings.Contains(body, `"stakes":"access"`) {
		t.Fatalf("stakes missing from %s", body)
	}
}

func TestForYouQuestionOmitsCardFiguresWhenAbsent(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	q := uiports.UIPendingRequest{MessageID: 7, CreatedAt: now}
	raw, err := json.Marshal(ForYouQuestionOf(q, now))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	body := string(raw)
	for _, key := range []string{`"confidences"`, `"stakes"`} {
		if strings.Contains(body, key) {
			t.Fatalf("%s must be absent for a card without figures: %s", key, body)
		}
	}
}

// A stakes value outside the closed list never reaches the screen.
func TestForYouQuestionDropsStakesOutsideClosedList(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	q := uiports.UIPendingRequest{MessageID: 7, CreatedAt: now, Stakes: "unknown"}
	raw, err := json.Marshal(ForYouQuestionOf(q, now))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(raw), `"stakes"`) {
		t.Fatalf("stakes outside the closed list must be dropped: %s", raw)
	}
}
