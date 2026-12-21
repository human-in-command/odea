package contract

import (
	"encoding/json"
	"testing"
)

func TestSignalViewRateLimits(t *testing.T) {
	omittedNil := Signal{Tool: "claude-code", Key: "k"}.View()
	if _, ok := omittedNil["rate_limits"]; ok {
		t.Fatalf("expected rate_limits omitted when nil, got %v", omittedNil["rate_limits"])
	}

	omittedEmpty := Signal{Tool: "claude-code", Key: "k", RateLimits: json.RawMessage{}}.View()
	if _, ok := omittedEmpty["rate_limits"]; ok {
		t.Fatalf("expected rate_limits omitted when empty, got %v", omittedEmpty["rate_limits"])
	}

	raw := json.RawMessage(`{"five_hour":{"used_percentage":12.5}}`)
	present := Signal{Tool: "claude-code", Key: "k", RateLimits: raw}.View()
	got, ok := present["rate_limits"].(json.RawMessage)
	if !ok {
		t.Fatalf("expected json.RawMessage in View(), got %T", present["rate_limits"])
	}
	if string(got) != string(raw) {
		t.Fatalf("rate_limits = %s, want %s", got, raw)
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
