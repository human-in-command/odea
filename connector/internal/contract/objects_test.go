package contract

import (
	"encoding/json"
	"testing"
)

func TestSignalViewRateLimits(t *testing.T) {
	omittedNil := Signal{Tool: "claude-code", Key: "k"}.View()
	if omittedNil.RateLimits != nil {
		t.Fatalf("expected rate_limits omitted when nil, got %v", omittedNil.RateLimits)
	}
	if b, err := json.Marshal(omittedNil); err != nil {
		t.Fatalf("json.Marshal(omittedNil): %v", err)
	} else {
		var dec map[string]json.RawMessage
		if err := json.Unmarshal(b, &dec); err != nil {
			t.Fatalf("json.Unmarshal: %v", err)
		}
		if _, ok := dec["rate_limits"]; ok {
			t.Fatalf("expected rate_limits key omitted in JSON, got %s", b)
		}
	}

	omittedEmpty := Signal{Tool: "claude-code", Key: "k", RateLimits: json.RawMessage{}}.View()
	if len(omittedEmpty.RateLimits) != 0 {
		t.Fatalf("expected rate_limits omitted when empty, got %v", omittedEmpty.RateLimits)
	}

	raw := json.RawMessage(`{"five_hour":{"used_percentage":12.5}}`)
	present := Signal{Tool: "claude-code", Key: "k", RateLimits: raw}.View()
	if string(present.RateLimits) != string(raw) {
		t.Fatalf("rate_limits = %s, want %s", present.RateLimits, raw)
	}
	encoded, err := json.Marshal(present)
	if err != nil {
		t.Fatalf("json.Marshal(View()): %v", err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if string(decoded["rate_limits"]) != string(raw) {
		t.Fatalf("marshaled rate_limits = %s, want %s", decoded["rate_limits"], raw)
	}
}

func TestSignalViewOptionalWireParity(t *testing.T) {
	minimal := Signal{Tool: "claude-code", Key: "k", Action: -1}.View()
	b, err := json.Marshal(minimal)
	if err != nil {
		t.Fatalf("json.Marshal(minimal): %v", err)
	}
	if string(b) != `{"tool":"claude-code","key":"k"}` {
		t.Fatalf("minimal JSON = %s", b)
	}

	withZeros := Signal{
		Tool:            "claude-code",
		Key:             "k",
		SessionID:       0,
		WithSessionID:   true,
		PID:             0,
		WithPID:         true,
		Inbox:           false,
		WithInbox:       true,
		SignalledAt:     0,
		WithSignalledAt: true,
		Action:          42,
	}.View()
	b, err = json.Marshal(withZeros)
	if err != nil {
		t.Fatalf("json.Marshal(withZeros): %v", err)
	}
	var dec map[string]json.RawMessage
	if err := json.Unmarshal(b, &dec); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	for _, key := range []string{"session_id", "pid", "mailbox", "signalled_at", "action"} {
		if _, ok := dec[key]; !ok {
			t.Fatalf("expected %q in JSON %s", key, b)
		}
	}
}

func TestPermissionRequestViewWireParity(t *testing.T) {
	v := PermissionRequest{
		Tool:      "claude-code",
		Key:       "k",
		RequestID: "r1",
		ToolName:  "Bash",
		Input:     "{}",
		Since:     "2026-01-01T00:00:00Z",
		ExpiresAt: "2026-01-01T00:05:00Z",
	}.View()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var dec map[string]json.RawMessage
	if err := json.Unmarshal(b, &dec); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if string(dec["options"]) != "[]" {
		t.Fatalf("options = %s, want []", dec["options"])
	}
	if string(dec["expires_on"]) != `"2026-01-01T00:05:00Z"` {
		t.Fatalf("expires_on = %s", dec["expires_on"])
	}
}
