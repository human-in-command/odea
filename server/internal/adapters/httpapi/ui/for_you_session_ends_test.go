package ui

import (
	"encoding/json"
	"testing"
	"time"

	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

func TestForYouSessionEndsJSONWire(t *testing.T) {
	requested := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	role := "builder"
	threadID := int64(42)
	cards := []uiapp.ForYouSessionEnd{{
		Row: uiports.UIForYouSessionEndRow{
			RequestID:       7,
			SessionID:       9,
			SessionCode:     "ab12",
			SessionRole:     &role,
			Machine:         "poste",
			RequesterHandle: "reviewer@poste",
			Reason:          "The work is done.",
			RequestedAt:     requested,
		},
		State:         domain.SessionEndCardStalled,
		Step:          domain.SessionEndStepFailed,
		Tool:          "claude-code",
		ThreadID:      &threadID,
		ThreadSubject: "Release",
	}}
	raw, err := json.Marshal(forYouSessionEndsJSON(cards))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got []map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("cards = %d, want 1", len(got))
	}
	want := map[string]any{
		"id":               float64(7),
		"session_id":       float64(9),
		"session_code":     "ab12",
		"role":             "builder",
		"tool":             "claude-code",
		"machine":          "poste",
		"last_activity_at": nil,
		"thread_id":        float64(42),
		"thread_subject":   "Release",
		"requester":        "reviewer@poste",
		"reason":           "The work is done.",
		"state":            "stalled",
		"connector_step":   "failed",
	}
	for key, value := range want {
		if got[0][key] != value {
			t.Fatalf("%s = %v, want %v", key, got[0][key], value)
		}
	}
	if _, ok := got[0]["requested_at"]; !ok {
		t.Fatalf("requested_at missing from %v", got[0])
	}
}

func TestForYouSessionEndsJSONEmptyIsArray(t *testing.T) {
	raw, err := json.Marshal(forYouSessionEndsJSON(nil))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(raw) != "[]" {
		t.Fatalf("empty cards = %s, want []", raw)
	}
}
