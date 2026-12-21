package contract

import (
	"encoding/json"
	"testing"
)

func TestRenamedRaw(t *testing.T) {
	if got := RenamedRaw(nil, LegacySignalKeys); got != nil {
		t.Fatalf("nil input must return nil, got %v", got)
	}

	in := map[string]json.RawMessage{
		"outil": json.RawMessage(`"claude"`),
		"cle":   json.RawMessage(`"old-key"`),
		"key":   json.RawMessage(`"new-key"`),
		"extra": json.RawMessage(`123`),
	}
	out := RenamedRaw(in, LegacySignalKeys)

	if string(out["tool"]) != `"claude"` {
		t.Fatalf("expected outil->tool, got %s", out["tool"])
	}
	if string(out["key"]) != `"new-key"` {
		t.Fatalf("existing English key must win, got %s", out["key"])
	}
	if string(out["extra"]) != `123` {
		t.Fatalf("unknown key must be preserved, got %s", out["extra"])
	}
	if _, ok := out["outil"]; ok {
		t.Fatal("legacy key outil must not remain after rename")
	}
	if _, ok := out["cle"]; ok {
		t.Fatal("legacy key cle must not remain after rename")
	}
}
