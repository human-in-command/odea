package orchestration

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCapabilitiesIngestWire(t *testing.T) {
	t.Parallel()
	caps, err := buildInstallationCapsMap(
		nil,
		map[string]json.RawMessage{"odea/session.context.read": json.RawMessage(`{"via":"stop"}`)},
		map[string]json.RawMessage{"odea/session.wake.push": json.RawMessage(`"a < b & c"`)},
		map[string]string{"odea/session.wake.push": "unavailable"},
		[]json.RawMessage{json.RawMessage(`{"id":"m1"}`)},
		"pro",
		[]json.RawMessage{json.RawMessage(`"/repo"`)},
		"ask",
		[]json.RawMessage{json.RawMessage(`"old"`)},
		[]json.RawMessage{json.RawMessage(`"gap"`)},
	)
	if err != nil {
		t.Fatalf("buildInstallationCapsMap: %v", err)
	}
	former := map[string]any{
		"present":       map[string]any{"odea/session.context.read": map[string]any{"via": "stop"}},
		"missing":       map[string]any{"odea/session.wake.push": "a < b & c"},
		"missing_kinds": map[string]string{"odea/session.wake.push": "unavailable"},
		"models":        []any{map[string]any{"id": "m1"}},
		"subscription":  "pro",
		"repositories":  []any{"/repo"},
		"permission":    "ask",
		"stale":         []any{"old"},
		"gaps":          []any{"gap"},
	}
	assertSameWire(t, "install caps", former, caps)

	emptyCaps, err := buildInstallationCapsMap(nil, nil, nil, nil, nil, "", nil, "", nil, nil)
	if err != nil || emptyCaps != nil {
		t.Fatalf("empty caps = %v, %v", emptyCaps, err)
	}

	var mc machineDeclarationCaps
	mc.DeclaredAt = "2026-12-19T12:00:00Z"
	mergeMachineDeclarationCaps(&mc, map[string]json.RawMessage{
		"present":       json.RawMessage(`{"odea/host.fs.browse":{}}`),
		"missing":       json.RawMessage(`{"odea/host.models.list":"none"}`),
		"missing_kinds": json.RawMessage(`{"odea/host.models.list":"unsupported"}`),
	})
	b, err := json.Marshal(mc)
	if err != nil {
		t.Fatalf("marshal machineDeclarationCaps: %v", err)
	}
	if !strings.Contains(string(b), `"missing_kinds":{"odea/host.models.list":"unsupported"}`) {
		t.Fatalf("unexpected machineDeclarationCaps JSON: %s", b)
	}
}
