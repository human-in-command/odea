package messaging

import (
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"testing"
	"time"
)

func TestCLIContractWakeupPresentationAndFields(t *testing.T) {
	now := time.Date(2026, 12, 7, 14, 0, 0, 0, time.UTC)
	first := now.Add(20 * time.Minute)
	ends := now.Add(2 * time.Hour)
	next := now.Add(40 * time.Minute)
	interval := 1200

	wk := domain.Wakeup{
		ID:              10,
		ThreadID:        99,
		Number:          3,
		Body:            "Check deployment status",
		FirstFireAt:     first,
		IntervalSeconds: &interval,
		EndsAt:          &ends,
		NextFireAt:      &next,
		FireCount:       1,
		SetByName:       "worker",
		SetByMachine:    "host-a",
		SetAt:           now,
		State:           "active",
	}

	got := wakeupToJSON(wk, now, nil)
	if got.NextLabel == nil || *got.NextLabel == "" {
		t.Fatalf("expected non-empty next_label, got %v", got.NextLabel)
	}
	if got.Cadence == "" {
		t.Fatalf("expected non-empty cadence, got %v", got.Cadence)
	}
	if got.Times != 1 || got.FireCount != 1 {
		t.Fatalf("expected times=1 and fire_count=1, got times=%v fire_count=%v", got.Times, got.FireCount)
	}
	if got.MaxTimes != 6 || got.MaxFires != 6 {
		t.Fatalf("expected max_times=6 and max_fires=6, got max_times=%v max_fires=%v", got.MaxTimes, got.MaxFires)
	}
	if got.SetBy == nil || *got.SetBy != "worker@host-a" {
		t.Fatalf("set_by=%v, want worker@host-a", got.SetBy)
	}

	oneShot := domain.Wakeup{
		ID:          11,
		ThreadID:    99,
		Number:      4,
		Body:        "Single check",
		FirstFireAt: first,
		EndsAt:      &first,
		NextFireAt:  &first,
		FireCount:   0,
		SetAt:       now,
		State:       "active",
	}
	oneGot := wakeupToJSON(oneShot, now, nil)
	if oneGot.MaxTimes != 1 {
		t.Fatalf("one-shot max_times=%v, want 1", oneGot.MaxTimes)
	}
	if oneGot.Cadence == "" {
		t.Fatalf("one-shot cadence should not be empty")
	}
}

func TestCLIContractReactionChangeBool(t *testing.T) {
	added := reactionResultToJSON(messagingapp.ReactionResult{
		ThreadID:  5,
		MessageID: 12,
		Emoji:     "✅",
		Set:       true,
		Changed:   true,
	})
	if !added.Change {
		t.Fatalf("expected bool change=true, got %T (%v)", added.Change, added.Change)
	}
	if added.Label != "Approved" {
		t.Fatalf("label=%v, want Approved", added.Label)
	}
	if added.Action != "added" {
		t.Fatalf("action=%v, want added", added.Action)
	}

	unchanged := reactionResultToJSON(messagingapp.ReactionResult{
		ThreadID:  5,
		MessageID: 12,
		Emoji:     "👀",
		Set:       true,
		Changed:   false,
	})
	if unchanged.Change {
		t.Fatalf("expected bool change=false, got %T (%v)", unchanged.Change, unchanged.Change)
	}
	if unchanged.Action != "unchanged" {
		t.Fatalf("action=%v, want unchanged", unchanged.Action)
	}
}
