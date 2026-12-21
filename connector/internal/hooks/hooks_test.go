package hooks

import (
	"strings"
	"testing"
)

const bin = "/home/alice/.odea/bin/odea"

func load(t *testing.T, s string) *orderedObj {
	t.Helper()
	o, err := parseOrderedObj([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func testEntry(h Hook) *orderedObj {
	o := newOrderedObj()
	o.set("type", stringNode("command"))
	o.set("command", stringNode(h.Command))
	if h.Timeout > 0 {
		o.set("timeout", intNode(h.Timeout))
	}
	return o
}

// A settings.json with other hooks (another startup hook, another matcher)
// and other settings, and an old hook of the hook shim to be put back (it
// tests the generic mechanics of Merge, independent of the tool).
const testSettings = `{
  "cleanupPeriodDays": 7,
  "hooks": {
    "SessionStart": [
      {"hooks": [{"type": "command", "command": "/home/alice/.odea/bin/odea cale claude demarrer", "async": true}]},
      {"hooks": [{"type": "command", "command": "/home/alice/demo-ops/services/host-mcp/hook-demarrage"}]}
    ],
    "PreToolUse": [
      {"matcher": "Edit", "hooks": [{"type": "command", "command": "autre-outil"}]}
    ]
  },
  "model": "opus"
}`

func TestMergeRoundTrip(t *testing.T) {
	r := load(t, testSettings)
	f := toolFileTyped{Name: "essai", Path: "/x", Factory: testEntry,
		Events: func(r *orderedObj, create bool) (*orderedObj, error) {
			return subObjectTyped(r, "hooks", create, nil)
		}}
	ev, _ := f.Events(r, true)
	wanted := []Hook{
		{Event: "SessionStart", Command: bin + " cale claude demarrer"},
		{Event: "PreToolUse", Matcher: "Bash", Command: bin + " cale claude avant-outil", Timeout: 10},
	}
	if err := mergeMatchingTyped(ev, wanted, testEntry, IsOurs); err != nil {
		t.Fatal(err)
	}
	ssNode, _ := ev.get("SessionStart")
	ss, _ := ssNode.asArray()
	firstHooksNode, _ := ss[0].asObj().get("hooks")
	firstHooks, _ := firstHooksNode.asArray()
	first := firstHooks[0].asObj()
	cmdNode, _ := first.get("command")
	cmd, _ := cmdNode.asString()
	asyncNode, _ := first.get("async")
	async, _ := asyncNode.asBool()
	if cmd != bin+" cale claude demarrer" || !async || len(ss) != 2 {
		t.Fatalf("SessionStart : la cale à sa place, ses réglages et l'autre hook gardés : %s", ssNode.dumps(-1))
	}
	ptuNode, _ := ev.get("PreToolUse")
	ptu, _ := ptuNode.asArray()
	hHooksNode, _ := ptu[1].asObj().get("hooks")
	hHooks, _ := hHooksNode.asArray()
	h := hHooks[0].asObj()
	hCmdNode, _ := h.get("command")
	hCmd, _ := hCmdNode.asString()
	hTimeoutNode, _ := h.get("timeout")
	if matcherOf(ptu[1].asObj()) != "Bash" || hCmd != bin+" cale claude avant-outil" || hTimeoutNode.dumps(-1) != "10" {
		t.Fatalf("PreToolUse : %s", ptuNode.dumps(-1))
	}
	modelNode, _ := r.get("model")
	model, _ := modelNode.asString()
	if r.keys()[0] != "cleanupPeriodDays" || model != "opus" || len(ptu) != 2 {
		t.Fatal("les autres réglages doivent rester tels quels")
	}
	// Idempotent: a second pass changes nothing.
	after := r.dumps(2)
	if err := mergeMatchingTyped(ev, wanted, testEntry, IsOurs); err != nil || r.dumps(2) != after {
		t.Fatal("seconde passe : rien ne doit changer")
	}
	// Removal: only our hooks leave, the others stay.
	if err := mergeMatchingTyped(ev, nil, testEntry, IsOurs); err != nil {
		t.Fatal(err)
	}
	if d := r.dumps(2); strings.Contains(d, "cale claude") || !strings.Contains(d, "hook-demarrage") || !strings.Contains(d, "autre-outil") {
		t.Fatalf("retrait : %s", d)
	}
}

func TestQuoteAndRecognize(t *testing.T) {
	if Quote("/a b/.odea/bin/odea") != "'/a b/.odea/bin/odea'" || Quote(bin) != bin {
		t.Fatal("citation")
	}
	for _, c := range []string{bin + " cale claude pause", "'/a b/.odea/bin/odea' cale zcode invite"} {
		if !IsOurs(c) {
			t.Fatalf("non reconnu : %s", c)
		}
	}
	if IsOurs("/usr/bin/odea cale claude pause") {
		t.Fatal("reconnaissance")
	}
}
