package apiv3

import (
	"slices"
	"testing"
)

func TestMachineActionTypesAreTheClaimedOnes(t *testing.T) {
	want := []string{"odea/host.session.spawn", "odea/session.terminate", "odea/session.effort.set", "odea/host.fs.browse", "odea/host.consent.give"}
	if got := MachineActionTypes(); !slices.Equal(got, want) {
		t.Errorf("machine action types = %v, want %v", got, want)
	}
}

// A wrongly typed value loses that parameter only.
func TestDecodeActionParametersIgnoresAWrongValueAlone(t *testing.T) {
	for _, wrong := range []string{`"12"`, `12.5`, `null`, `{"a":1}`} {
		raw := `{"machine_id":` + wrong + `,"tool":"claude-code","role":"Builder"}`
		if wrong == `{"a":1}` {
			raw = `{"machine_id":3,"tool":"claude-code","role":` + wrong + `}`
		}
		got, values := DecodeActionParameters[SpawnParameters]([]byte(raw))
		if got.Tool != "claude-code" || values == nil {
			t.Errorf("%s: tool = %q", wrong, got.Tool)
		}
		if wrong == `{"a":1}` {
			if got.Role != nil || got.MachineID == nil || *got.MachineID != 3 {
				t.Errorf("%s: role = %v, machine = %v", wrong, got.Role, got.MachineID)
			}
		} else if got.MachineID != nil || got.Role == nil || *got.Role != "Builder" {
			t.Errorf("%s: machine = %v, role = %v", wrong, got.MachineID, got.Role)
		}
	}
}

func TestDecodeActionParametersKeepsEmptyApartFromAbsent(t *testing.T) {
	got, _ := DecodeActionParameters[SpawnParameters]([]byte(`{"brief":"","machine_id":0}`))
	if got.Brief == nil || got.MachineID == nil || got.CWD != nil || got.Rank != nil {
		t.Errorf("brief = %v, machine = %v, cwd = %v, rank = %v", got.Brief, got.MachineID, got.CWD, got.Rank)
	}
}

func TestDecodeActionParametersOfNoObject(t *testing.T) {
	for _, raw := range []string{"", "null", "[1]", "nonsense"} {
		got, values := DecodeActionParameters[SpawnParameters]([]byte(raw))
		if values != nil || got.Tool != "" {
			t.Errorf("%q: values = %v", raw, values)
		}
	}
}
