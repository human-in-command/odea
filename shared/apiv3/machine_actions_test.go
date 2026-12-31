package apiv3

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestMachineActionTypesAreTheClaimedOnes(t *testing.T) {
	want := []string{"odea/host.session.spawn", "odea/session.terminate", "odea/session.effort.set", "odea/host.fs.browse", "odea/host.consent.give", "odea/host.tool.update", "odea/account.credential.probe", "odea/account.credential.entrust"}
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

// Parameters as a server of 1.1.0 stores them: the connector reads the same
// values from them.
func TestDecodeActionParametersOfAPreviousServer(t *testing.T) {
	effort, _ := DecodeActionParameters[EffortParameters]([]byte(`{"machine_id":10,"reasoning":"low","session_id":601,"session_key":"k","tool":"claude-code"}`))
	if effort != (EffortParameters{MachineID: 10, Reasoning: "low", SessionID: 601, SessionKey: "k", Tool: "claude-code"}) {
		t.Errorf("effort = %+v", effort)
	}
	browse, _ := DecodeActionParameters[BrowseParameters]([]byte(`{"machine":"devbox","path":null,"reread":true,"tool":"claude-code"}`))
	if browse != (BrowseParameters{Machine: "devbox", Reread: true, Tool: "claude-code"}) {
		t.Errorf("browse = %+v", browse)
	}
	consent, _ := DecodeActionParameters[ConsentParameters]([]byte(`{"machine_id":4,"tool":"claude-code"}`))
	if consent != (ConsentParameters{MachineID: 4, Tool: "claude-code"}) {
		t.Errorf("consent = %+v", consent)
	}
}

// Every name a query reads is a JSON name of the struct that writes it.
func TestParameterNamesAreJSONNames(t *testing.T) {
	written := map[string]bool{}
	for _, record := range []any{SpawnParameters{}, TerminateParameters{}} {
		typ := reflect.TypeOf(record)
		for i := range typ.NumField() {
			name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
			written[name] = true
		}
	}
	for _, name := range []string{ParamBrief, ParamBriefMessageID, ParamChoice, ParamCreditSwitch, ParamHandoffID,
		ParamLevel, ParamLevelFallback, ParamMachineID, ParamModel, ParamRank, ParamReasoning, ParamRole, ParamSessionID,
		ParamSessionKey, ParamTeamThread, ParamThreadID, ParamTool, ParamUnavailableCause} {
		if !written[name] {
			t.Errorf("%q is not a JSON name of an action's parameters", name)
		}
	}
}
