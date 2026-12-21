package operations

import (
	"encoding/json"
	"testing"

	"odea/shared/apiv3"
)

func TestRuntimeTolerantDecoding(t *testing.T) {
	t.Run("laxFloat rejects bool and string", func(t *testing.T) {
		var f laxFloat
		for _, bad := range []string{`true`, `false`, `"12.5"`, `null`, `{}`} {
			if err := json.Unmarshal([]byte(bad), &f); err != nil {
				t.Fatalf("unexpected error for %s: %v", bad, err)
			}
			if _, ok := f.Float64(); ok {
				t.Fatalf("expected !ok for %s", bad)
			}
		}
		if err := json.Unmarshal([]byte(`42.5`), &f); err != nil {
			t.Fatal(err)
		}
		if v, ok := f.Float64(); !ok || v != 42.5 {
			t.Fatalf("got (%v, %v), want (42.5, true)", v, ok)
		}
	})

	t.Run("nested objects and list entries skip wrong-typed items", func(t *testing.T) {
		raw := `{
			"machines": [
				null,
				"bad-string",
				123,
				{
					"machine": "host",
					"system": "not-an-object",
					"connector": {"version": "0.1.99", "alive": "yes"},
					"installations": [null, "bad", {"tool": "gemini", "version": "1.0", "state": "confirmed"}],
					"sessions": []
				}
			]
		}`
		var resp apiv3.MachinesOverviewResponse
		if err := decodeRuntimeJSON([]byte(raw), &resp); err != nil {
			t.Fatalf("unmarshal failed: %v", err)
		}
		if len(resp.Machines) != 1 {
			t.Fatalf("got %d machines, want 1", len(resp.Machines))
		}
		m := resp.Machines[0]
		if m.Machine != "host" {
			t.Fatalf("machine = %q, want host", m.Machine)
		}
		if sy := decodeMachineSystem(m.System); sy != nil {
			t.Fatalf("expected nil system for wrong-typed value, got %+v", sy)
		}
		if m.Connector == nil || m.Connector.Alive {
			t.Fatalf("expected connector with non-bool alive=false, got %+v", m.Connector)
		}
		if len(m.Installations) != 1 || m.Installations[0].Tool != "gemini" {
			t.Fatalf("unexpected installations: %+v", m.Installations)
		}
	})

	t.Run("orderedMap and capabilities decoding preserve wire key order", func(t *testing.T) {
		raw := `{"capabilities": {"z": {"state": "yes"}, "a": "bad", "m": {"state": "no", "reason": "off"}}}`
		var resp apiv3.SessionCapabilitiesResponse
		if err := decodeRuntimeJSON([]byte(raw), &resp); err != nil {
			t.Fatal(err)
		}
		rawCaps, _ := rawObjectField([]byte(raw), "capabilities")
		keys := orderedCapabilityKeys(resp.Capabilities, rawCaps)
		if len(keys) != 2 || keys[0] != "z" || keys[1] != "m" {
			t.Fatalf("unexpected ordered keys: %+v", keys)
		}
		var om orderedMap[json.RawMessage]
		if err := json.Unmarshal(rawCaps, &om); err != nil {
			t.Fatal(err)
		}
		if len(om.entries) != 3 || om.entries[0].Key != "z" || om.entries[1].Key != "a" || om.entries[2].Key != "m" {
			t.Fatalf("unexpected orderedMap entries: %+v", om.entries)
		}
	})
}
