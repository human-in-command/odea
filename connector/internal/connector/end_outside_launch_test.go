package connector

// odea/session.terminate outside spawn, by the connector. No claude: a
// throwaway registry (temporary HOME) and, for the real operation, a `sleep`
// started by the trial, killed by it.

import (
	"encoding/json"
	"odea/connector/internal/testhome"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/pyjson"
	"odea/connector/internal/tools/claude"
	"odea/shared/apiv3"
)

func claudeConnector(t *testing.T, o contract.Tool) *Connector {
	return &Connector{Conf: &config.MachineConfig{}, Machine: machine.LocalePath(), Tools: []contract.Tool{o},
		Journal: func(string) {},
		states:  map[string]string{o.Name(): "confirmed"},
		installations: map[string]*contract.Installation{o.Name(): {Tool: o.Name(), Binary: "/nulle/part/claude",
			Version: claude.MessagingVersion}},
		repos: map[string]repos{}}
}

func endAction(par string, key, pid, cwd any) apiv3.Action {
	return servedAction(pyjson.O("id", int64(7), "type", CapTerminate, "parameters", pyjson.O("mode", ModeOutsideLaunch,
		"via", par, "tool", claude.Tool, "session_id", int64(42), "code", "abcde",
		"session_key", key, "pid", pid, "cwd", cwd)))
}

func throwawayClaude(t *testing.T) (*claude.Claude, string) {
	if !machine.ShutdownSupported() {
		t.Skip("arrêt non porté sur ce système")
	}
	d := t.TempDir()
	testhome.Set(t, d)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	root := filepath.Join(d, "cc")
	if err := os.MkdirAll(filepath.Join(root, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	return claude.New(machine.LocalePath(), &config.ToolConfig{ClaudeDir: root}, nil), root
}

// The installation declaration carries `modes` in the existing
// odea/session.terminate entry — not one more capability.
func TestDeclarationModes(t *testing.T) {
	cl, _ := throwawayClaude(t)
	c := claudeConnector(t, cl)
	states := c.InstallationCapabilities(claude.Tool)
	yes, ok := states[CapTerminate].(contract.Yes)
	if !ok || strings.Join(yes.Modes, ",") != "key,pid" {
		t.Fatalf("%#v", states[CapTerminate])
	}
	if len(states) != 13 {
		t.Errorf("%d installation capabilities, 13 expected (5 installation including host.models.list + 8 static session)", len(states))
	}
	p, _ := ToOrderedDeclaration(states)
	capTerm, ok := p.Get(CapTerminate)
	if !ok || !slices.Equal(capTerm.Modes, []string{"key", "pid"}) {
		t.Errorf("modes déclarés : %+v", capTerm)
	}
	if capLaunch, ok := p.Get("odea/host.session.spawn"); ok && len(capLaunch.Modes) > 0 {
		t.Error("modes sur une autre capacité")
	}
}

// modelessTool: terminates what it spawns, declares no mode.
type modelessTool struct{ *claude.Claude }

func (modelessTool) Modes(string, any) []string { return nil }

// Proof by the negative: without the declared mode, refusal before the tool.
func TestEndOutsideLaunchWithoutModeRefused(t *testing.T) {
	cl, _ := throwawayClaude(t)
	c := claudeConnector(t, modelessTool{cl})
	res, err := c.Run(endAction("key", "k", nil, nil))
	if err != nil || res.Status != "rejected" || !strings.Contains(anyStr(res.Detail), "sub-capability not declared") {
		t.Fatalf("%+v %v", res, err)
	}
	c = claudeConnector(t, cl)
	res, _ = c.Run(endAction("nimporte", "k", nil, nil))
	if res.Status != "rejected" {
		t.Fatalf("par inconnu : %+v", res)
	}
	// session unknown to the machine
	res, _ = c.Run(endAction("key", "44444444-dddd-4ddd-8ddd-444444444444", nil, nil))
	if res.Status != "rejected" || !strings.Contains(anyStr(res.Detail), "session unknown") {
		t.Fatalf("inconnue : %+v", res)
	}
}

type fakeOutsideEndTool struct{ *claude.Claude }

func (fakeOutsideEndTool) TerminateOutsideLaunch(f contract.EndOutsideLaunch) (*contract.ReportedEnd, error) {
	return &contract.ReportedEnd{Key: f.SessionKey, Detail: "stopped"}, nil
}

func TestEndOutsideLaunchResultDataUsesEnglishVia(t *testing.T) {
	cl, _ := throwawayClaude(t)
	c := claudeConnector(t, fakeOutsideEndTool{cl})
	res, err := c.Run(endAction("key", "44444444-dddd-4ddd-8ddd-444444444444", nil, nil))
	if err != nil || res.Status != "done" {
		t.Fatalf("%+v %v", res, err)
	}
	dataBytes, _ := json.Marshal(res.Data)
	loadedData, _ := pyjson.Load(dataBytes)
	data := pyjson.Obj(loadedData)
	if data == nil || data.Get("mode") != "outside_launch" || data.Get("via") != "key" || data.Has("par") {
		t.Fatalf("unexpected data: %s", string(dataBytes))
	}
}

func TestEndFromParametersTolerance(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want contract.EndOutsideLaunch
	}{
		{
			name: "canonical_with_extra",
			raw:  `{"via":"pid","session_key":"k-1","cwd":"/repo","code":"abcde","pid":4242,"session_id":99,"extra":1}`,
			want: contract.EndOutsideLaunch{By: "pid", SessionKey: "k-1", Cwd: "/repo", Code: "abcde", PID: 4242, SessionID: 99},
		},
		{
			name: "absent_and_null_fields",
			raw:  `{"via":null,"session_key":null,"cwd":null,"code":null,"pid":null,"session_id":null}`,
			want: contract.EndOutsideLaunch{},
		},
		{
			name: "legacy_wrong_types_and_bounds",
			raw:  `{"via":123,"session_key":456,"cwd":true,"code":false,"pid":2147483648,"session_id":42.5}`,
			want: contract.EndOutsideLaunch{},
		},
		{
			name: "pid_zero_and_negative_and_bool_session_id",
			raw:  `{"via":"key","pid":0,"session_id":true}`,
			want: contract.EndOutsideLaunch{By: "key"},
		},
		{
			name: "pid_max_int32_accepted_and_negative_session_id",
			raw:  `{"via":"pid","pid":2147483647,"session_id":-5}`,
			want: contract.EndOutsideLaunch{By: "pid", PID: 2147483647, SessionID: -5},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var params ActionParameters
			if err := json.Unmarshal([]byte(tc.raw), &params); err != nil {
				t.Fatal(err)
			}
			got := EndFromParameters(params)
			if got != tc.want {
				t.Fatalf("EndFromParameters() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
