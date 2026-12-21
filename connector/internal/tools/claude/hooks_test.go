package claude

import (
	"strings"
	"testing"

	"odea/connector/internal/hooks"
)

const bin = "/home/alice/.odea/bin/odea"

func load(t *testing.T, s string) *hooks.Object {
	t.Helper()
	o, err := hooks.ParseObject([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// A settings.json with other hooks (another startup hook, another matcher) and
// other settings, and an old hook shim hook to set again (moved from
// `installation`).
const settingsSentinel = `{
  "cleanupPeriodDays": 7,
  "hooks": {
    "SessionStart": [
      {"hooks": [{"type": "command", "command": "/home/alice/.odea/bin/odea cale claude demarrer", "async": true}]},
      {"hooks": [{"type": "command", "command": "/home/alice/demo-ops/services/host-mcp/hook-demarrage"}]}
    ],
    "PreCompact": [
      {"hooks": [{"type": "command", "command": "/home/alice/.odea/bin/odea shim claude pause"}]}
    ],
    "PreToolUse": [
      {"matcher": "Edit", "hooks": [{"type": "command", "command": "autre-outil"}]}
    ]
  },
  "model": "opus"
}`

func TestClaudeMergeRoundTrip(t *testing.T) {
	r := load(t, settingsSentinel)
	f := ClaudeFile("/x")
	ev, _ := f.Events(r, true)
	if err := hooks.Merge(ev, ClaudeHooks(bin), claudeEntry); err != nil {
		t.Fatal(err)
	}
	ssNode, _ := ev.Get("SessionStart")
	ss, _ := ssNode.AsArray()
	firstHooksNode, _ := ss[0].AsObject().Get("hooks")
	firstHooks, _ := firstHooksNode.AsArray()
	first := firstHooks[0].AsObject()
	cmdNode, _ := first.Get("command")
	cmd, _ := cmdNode.AsString()
	asyncNode, _ := first.Get("async")
	async, _ := asyncNode.AsBool()
	if cmd != bin+" shim claude start" || !async || len(ss) != 2 {
		t.Fatalf("SessionStart : la cale à sa place, ses réglages et l'autre hook gardés : %s", ssNode.Dumps(-1))
	}
	ptuNode, _ := ev.Get("PreToolUse")
	ptu, _ := ptuNode.AsArray()
	ptu1 := ptu[1].AsObject()
	mNode, _ := ptu1.Get("matcher")
	mVal, _ := mNode.AsString()
	hHooksNode, _ := ptu1.Get("hooks")
	hHooks, _ := hHooksNode.AsArray()
	h := hHooks[0].AsObject()
	hCmdNode, _ := h.Get("command")
	hCmd, _ := hCmdNode.AsString()
	hTimeoutNode, _ := h.Get("timeout")
	if mVal != "Bash" || hCmd != bin+" shim claude pre-tool" || hTimeoutNode.Dumps(-1) != "10" {
		t.Fatalf("PreToolUse : %s", ptuNode.Dumps(-1))
	}
	modelNode, _ := r.Get("model")
	model, _ := modelNode.AsString()
	if r.Keys()[0] != "cleanupPeriodDays" || model != "opus" || len(ptu) != 2 {
		t.Fatal("les autres réglages doivent rester tels quels")
	}
	// The former PreCompact hook goes away.
	if _, has := ev.Get("PreCompact"); has {
		t.Fatalf("PreCompact : %s", ev.Dumps(-1))
	}
	// Idempotent: a second pass changes nothing.
	after := r.Dumps(2)
	if err := hooks.Merge(ev, ClaudeHooks(bin), claudeEntry); err != nil || r.Dumps(2) != after {
		t.Fatal("seconde passe : rien ne doit changer")
	}
	// Removal: only our hooks go, the others stay.
	if err := hooks.Merge(ev, nil, claudeEntry); err != nil {
		t.Fatal(err)
	}
	if d := r.Dumps(2); strings.Contains(d, "cale claude") || !strings.Contains(d, "hook-demarrage") || !strings.Contains(d, "autre-outil") {
		t.Fatalf("retrait : %s", d)
	}
}
