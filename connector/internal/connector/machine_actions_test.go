package connector

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

// The literals are parameters as a server of 1.1.0 stores them, so that an
// action queued before an upgrade is still executed as asked (#1785).

func actionsConnector(t *testing.T, tool contract.Tool, root string) *Connector {
	t.Helper()
	return &Connector{Conf: &config.MachineConfig{}, Machine: machine.LocalePath(), Tools: []contract.Tool{tool},
		Journal:       func(string) {},
		states:        map[string]string{tool.Name(): "confirmed"},
		installations: map[string]*contract.Installation{tool.Name(): {Binary: "/nulle/part/tool"}},
		repos:         map[string]repos{},
		rules:         &contract.Rules{Roots: []string{root}}}
}

func TestSpawnQueuedByPreviousServer(t *testing.T) {
	root := machine.RealPath(t.TempDir())
	folder := filepath.Join(root, "ws")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	o := &launcherTool{}
	quoted, err := json.Marshal(folder)
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"account_key":"k","account_type":"subscription","approved_by":4,"brief":"do","brief_message_id":17,"choice":"odea","cwd":"x","folder":` + string(quoted) + `,"handoff_id":9,"instruction":"Resume","level":"expert","level_fallback":{"requested":"max","obtained":"expert","reason":"no credit"},"machine":"devbox","machine_id":10,"name":"dev","predecessor_id":6,"predecessor_session_id":6,"provider":" anthropic ","reasoning":"high","role":"Builder","thread_id":474,"tool":"cursor-agent","tool_account_id":7}`
	res, err := actionsConnector(t, o, root).Run(apiv3.Action{ID: 12, Type: CapLaunch, Parameters: []byte(raw)})
	if err != nil || res.Status != "done" || o.received == nil {
		t.Fatalf("launch: %+v %v", res, err)
	}
	l := *o.received
	got := []any{l.Folder, l.Name, l.Instruction, l.Role, l.Repository, l.Reasoning, l.Isolation, l.Thread, l.BriefMsg, l.Provider, l.AccountKey, l.AccountType, l.Model, l.Action}
	want := []any{folder, "dev", "Resume", "Builder", "", "high", "", int64(474), int64(17), "anthropic", "k", "subscription", "", int64(12)}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("value %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestTerminateQueuedByPreviousServer(t *testing.T) {
	o := &stubTerminateTool{}
	raw := `{"end_reason":"stop_requested","job":"bg-1","launch":77,"machine_id":3,"mode":"launch","session_id":10,"session_key":"","tool":"` + o.Name() + `"}`
	res, err := actionsConnector(t, o, t.TempDir()).Run(apiv3.Action{ID: 13, Type: CapTerminate, Parameters: []byte(raw)})
	if err != nil || res.Status != "done" {
		t.Fatalf("terminate: %+v %v", res, err)
	}
	want := contract.TerminateTarget{Job: "bg-1", StopLeftovers: true}
	if o.got != want {
		t.Errorf("target = %+v, want %+v", o.got, want)
	}
}

func TestActionAnswersOfUnknownTypeAndMissingTool(t *testing.T) {
	o := &stubTerminateTool{}
	c := actionsConnector(t, o, t.TempDir())
	for _, a := range []struct{ typ, raw, status, detail string }{
		{"odea/session.future", `{"tool":"` + o.Name() + `"}`, "unsupported", "unknown action odea/session.future for this connector"},
		{CapTerminate, `{}`, "rejected", "tool None not served by this machine"},
		{CapTerminate, `{"tool":4}`, "rejected", "tool 4 not served by this machine"},
		{CapTerminate, `{"tool":{"a":1}}`, "rejected", `tool {"a":1} not served by this machine`},
	} {
		res, err := c.Run(apiv3.Action{ID: 14, Type: a.typ, Parameters: []byte(a.raw)})
		if err != nil || res.Status != a.status || anyStr(res.Detail) != a.detail {
			t.Errorf("%s %s: %+v %v", a.typ, a.raw, res, err)
		}
	}
}
