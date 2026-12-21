package session

import (
	"encoding/json"
	"testing"

	"odea/server/internal/domain"
)

func TestPulseWakeupModeWire(t *testing.T) {
	t.Parallel()

	assertFrozenWire := func(t *testing.T, name string, dto any, wantJSON string) {
		t.Helper()
		got, err := json.Marshal(dto)
		if err != nil {
			t.Fatalf("%s: marshal dto: %v", name, err)
		}
		if string(got) != wantJSON {
			t.Fatalf("%s raw bytes mismatch:\n got: %s\nwant: %s", name, got, wantJSON)
		}
	}

	t.Run("pulseWakeupJSON preserves mode including on_message, empty, and unknown", func(t *testing.T) {
		assertFrozenWire(t, "on_message", pulseWakeupJSON{
			Mode:   domain.EffectiveWakeModeOnMessage,
			Source: "handoff",
			Yes:    true,
			Reason: "hibernated",
		}, `{"mode":"on_message","source":"handoff","yes":true,"reason":"hibernated"}`)

		assertFrozenWire(t, "empty", pulseWakeupJSON{},
			`{"mode":"","source":"","yes":false,"reason":""}`)

		assertFrozenWire(t, "unknown", pulseWakeupJSON{
			Mode: domain.EffectiveWakeMode("legacy_mode"),
		}, `{"mode":"legacy_mode","source":"","yes":false,"reason":""}`)
	})
}
