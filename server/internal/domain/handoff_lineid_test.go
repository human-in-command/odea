package domain

import (
	"encoding/json"
	"testing"
)

// TestHandoffLineID verifies extraction of the handoff id from raw event data.
func TestHandoffLineID(t *testing.T) {
	cases := []struct {
		name string
		data map[string]any
		want int64
	}{
		{"empty", map[string]any{}, 0},
		{"no handoff", map[string]any{"cause": "handoff"}, 0},
		{"handoff present", map[string]any{"handoff": map[string]any{"handoff_id": 123}}, 123},
		{"float id", map[string]any{"handoff": map[string]any{"handoff_id": 3.14}}, 3},
		{"int id", map[string]any{"handoff": map[string]any{"handoff_id": 42}}, 42},
		{"string id", map[string]any{"handoff": map[string]any{"handoff_id": "99"}}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := HandoffLineID(c.data); got != c.want {
				t.Errorf("HandoffLineID(%v) = %d, want %d", c.data, got, c.want)
			}
		})
	}
}

// TestHandoffLineIDFromJSON parses raw JSON and extracts handoff_id.
func TestHandoffLineIDFromJSON(t *testing.T) {
	cases := []struct {
		name string
		json string
		want int64
	}{
		{"empty object", "{}", 0},
		{"with handoff", `{"handoff":{"handoff_id":456}}`, 456},
		{"nested cause", `{"cause":"handoff","handoff":{"handoff_id":789}}`, 789},
		{"no id", `{"handoff":{"stage":"note_deposited"}}`, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var m map[string]any
			if err := json.Unmarshal([]byte(c.json), &m); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if got := HandoffLineID(m); got != c.want {
				t.Errorf("HandoffLineID from %q = %d, want %d", c.json, got, c.want)
			}
		})
	}
}
