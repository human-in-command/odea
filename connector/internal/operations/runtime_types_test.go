package operations

import (
	"encoding/json"
	"testing"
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
		var resp machinesResponse
		if err := json.Unmarshal([]byte(raw), &resp); err != nil {
			t.Fatalf("unmarshal failed: %v", err)
		}
		if len(resp.Machines) != 1 {
			t.Fatalf("got %d machines, want 1", len(resp.Machines))
		}
		m := resp.Machines[0]
		if m.Machine.String() != "host" {
			t.Fatalf("machine = %q, want host", m.Machine.String())
		}
		if m.System == nil || !m.System.absent {
			t.Fatalf("expected absent system for wrong-typed value")
		}
		if m.Connector == nil || m.Connector.absent || bool(m.Connector.Alive) {
			t.Fatalf("expected connector with non-bool alive=false")
		}
		if len(m.Installations) != 1 || m.Installations[0].Tool.String() != "gemini" {
			t.Fatalf("unexpected installations: %+v", m.Installations)
		}
	})

	t.Run("orderedMap preserves wire key order", func(t *testing.T) {
		var om orderedMap[*capabilityEntry]
		raw := `{"z": {"state": "yes"}, "a": "bad", "m": {"state": "no", "reason": "off"}}`
		if err := json.Unmarshal([]byte(raw), &om); err != nil {
			t.Fatal(err)
		}
		if len(om.entries) != 3 || om.entries[0].Key != "z" || !om.entries[1].Val.absent || om.entries[2].Key != "m" {
			t.Fatalf("unexpected ordered entries: %+v", om.entries)
		}
	})
}
