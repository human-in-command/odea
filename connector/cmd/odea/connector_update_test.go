package main

import (
	"testing"

	"odea/connector/internal/operations"
	"odea/connector/internal/pyjson"
)

func TestStopPurposeEdgeCases(t *testing.T) {
	payload := stopPayload("0.3.0")
	if payload["for"] != "0.3.0" || payload["pour"] != "0.3.0" || len(payload) != 2 {
		t.Fatalf("stopPayload = %v", payload)
	}
	for _, tc := range []struct {
		name string
		sig  any
		want string
	}{
		{"nil", nil, ""},
		{"non-object string", "0.2.0", ""},
		{"non-object slice", []string{"0.2.0"}, ""},
		{"for only", map[string]any{"for": "0.2.0"}, "0.2.0"},
		{"pour only (older sender)", map[string]any{"pour": "0.1.0"}, "0.1.0"},
		{"for wins over pour", map[string]any{"for": "0.2.0", "pour": "0.1.0"}, "0.2.0"},
		{"non-string for falls back to pour", map[string]any{"for": 123, "pour": "0.1.0"}, "0.1.0"},
		{"unknown keys ignored", map[string]any{"for": "0.2.0", "extra": true}, "0.2.0"},
		{"unknown key only", map[string]any{"autre": "0.2.0"}, ""},
		{"pyjson object", pyjson.O("for", "0.4.0", "pour", "0.1.0"), "0.4.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := stopPurpose(tc.sig); got != tc.want {
				t.Fatalf("stopPurpose(%v) = %q, want %q", tc.sig, got, tc.want)
			}
		})
	}
}

func TestDrainSignalAndCallingSession(t *testing.T) {
	if ver, hints := drainSignal(nil); ver != "" || hints != nil {
		t.Fatalf("nil drainSignal = (%q, %v)", ver, hints)
	}
	if ver, hints := drainSignal(map[string]any{}); ver != "" || hints != nil {
		t.Fatalf("empty map drainSignal = (%q, %v)", ver, hints)
	}
	ver, hints := drainSignal(map[string]any{
		"update": " 0.2.0 ",
		"hints": map[string]any{
			"ODEA_SESSION_ID": " 42 ",
			"EMPTY":           "   ",
		},
		"unknown_future_field": []int{1, 2},
	})
	if ver != "0.2.0" || len(hints) != 1 || hints["ODEA_SESSION_ID"] != "42" {
		t.Fatalf("drainSignal map = (%q, %v)", ver, hints)
	}
	pyVer, pyHints := drainSignal(pyjson.O(
		"update", "0.2.1",
		"hints", pyjson.O("ODEA_SESSION_CODE", "abcde"),
	))
	if pyVer != "0.2.1" || len(pyHints) != 1 || pyHints["ODEA_SESSION_CODE"] != "abcde" {
		t.Fatalf("drainSignal pyjson = (%q, %v)", pyVer, pyHints)
	}
	partialVer, partialHints := drainSignal(map[string]any{
		"update": 999,
		"hints":  map[string]any{"ODEA_SESSION_ID": "42", "BAD": 1},
	})
	if partialVer != "" || partialHints["ODEA_SESSION_ID"] != "42" {
		t.Fatalf("drainSignal partial non-string = (%q, %v)", partialVer, partialHints)
	}

	sv := &operations.Service{
		API: func(method, path string, _ any, _ int64) (any, error) {
			if method != "GET" || path != "/api/v3/connector/sessions" {
				t.Fatalf("unexpected API %s %s", method, path)
			}
			return pyjson.O("sessions", []any{
				pyjson.O("session_id", int64(41), "session_key", "key-41", "tool", "claude-code", "extra", "ignored"),
				pyjson.O("session_id", int64(42), "session_key", "key-42", "tool", "gemini", "unknown_nested", pyjson.O("a", 1)),
			}), nil
		},
	}
	if got := callingSession(sv, 0, false, map[string]string{"ODEA_SESSION_ID": "42"}); got != "key-42" {
		t.Fatalf("callingSession(42) = %q, want %q", got, "key-42")
	}
	if got := callingSession(sv, 0, false, map[string]string{"ODEA_SESSION_ID": "999"}); got != "" {
		t.Fatalf("callingSession(999) = %q, want empty", got)
	}
	if got := callingSession(sv, 0, false, nil); got != "" {
		t.Fatalf("callingSession(nil) = %q, want empty", got)
	}
}
