package hooks

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const bin = "/home/alice/.odea/bin/odea"

func load(t *testing.T, s string) *Object {
	t.Helper()
	o, err := ParseObject([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func testEntry(h Hook) *Object {
	o := NewObject()
	o.Set("type", StringNode("command"))
	o.Set("command", StringNode(h.Command))
	if h.Timeout > 0 {
		o.Set("timeout", IntNode(h.Timeout))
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
	f := ToolFile{Name: "essai", Path: "/x", Factory: testEntry,
		Events: func(r *Object, create bool) (*Object, error) {
			return SubObject(r, "hooks", create, nil)
		}}
	ev, _ := f.Events(r, true)
	wanted := []Hook{
		{Event: "SessionStart", Command: bin + " cale claude demarrer"},
		{Event: "PreToolUse", Matcher: "Bash", Command: bin + " cale claude avant-outil", Timeout: 10},
	}
	if err := MergeMatching(ev, wanted, testEntry, IsOurs); err != nil {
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
	if cmd != bin+" cale claude demarrer" || !async || len(ss) != 2 {
		t.Fatalf("SessionStart : la cale à sa place, ses réglages et l'autre hook gardés : %s", ssNode.Dumps(-1))
	}
	ptuNode, _ := ev.Get("PreToolUse")
	ptu, _ := ptuNode.AsArray()
	hHooksNode, _ := ptu[1].AsObject().Get("hooks")
	hHooks, _ := hHooksNode.AsArray()
	h := hHooks[0].AsObject()
	hCmdNode, _ := h.Get("command")
	hCmd, _ := hCmdNode.AsString()
	hTimeoutNode, _ := h.Get("timeout")
	if matcherOf(ptu[1].AsObject()) != "Bash" || hCmd != bin+" cale claude avant-outil" || hTimeoutNode.Dumps(-1) != "10" {
		t.Fatalf("PreToolUse : %s", ptuNode.Dumps(-1))
	}
	modelNode, _ := r.Get("model")
	model, _ := modelNode.AsString()
	if r.Keys()[0] != "cleanupPeriodDays" || model != "opus" || len(ptu) != 2 {
		t.Fatal("les autres réglages doivent rester tels quels")
	}
	// Idempotent: a second pass changes nothing.
	after := r.Dumps(2)
	if err := MergeMatching(ev, wanted, testEntry, IsOurs); err != nil || r.Dumps(2) != after {
		t.Fatal("seconde passe : rien ne doit changer")
	}
	// Removal: only our hooks leave, the others stay.
	if err := MergeMatching(ev, nil, testEntry, IsOurs); err != nil {
		t.Fatal(err)
	}
	if d := r.Dumps(2); strings.Contains(d, "cale claude") || !strings.Contains(d, "hook-demarrage") || !strings.Contains(d, "autre-outil") {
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

func TestMergeFlatPreservesOrderAndIdempotency(t *testing.T) {
	const raw = `{
  "version": 1,
  "hooks": {
    "stop": [
      {"command": "user-stop", "timeout": 5},
      {"type": "command", "command": "/home/alice/.odea/bin/odea shim tool stop", "timeout": 9, "async": true}
    ],
    "afterFileEdit": [
      {"command": "prettier --write"}
    ],
    "obsolete": [
      {"type": "command", "command": "/home/alice/.odea/bin/odea shim tool obsolete"}
    ]
  },
  "extra": {"keep": true}
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "hooks.json")
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	backups := filepath.Join(dir, "backups")
	f := ToolFile{
		Name:    "flat-test",
		Path:    path,
		Factory: testEntry,
		Events: func(r *Object, create bool) (*Object, error) {
			return SubObject(r, "hooks", create, nil)
		},
		Merge: func(ev *Object, wanted []Hook, build func(Hook) *Object) error {
			return MergeFlat(ev, wanted, build, IsOurs, "timeout")
		},
	}
	wanted := []Hook{
		{Event: "stop", Command: bin + " shim tool stop-v2"},
		{Event: "sessionStart", Command: bin + " shim tool start", Timeout: 12},
	}
	line, err := f.InstallHooks(wanted, backups)
	if err != nil || !strings.Contains(line, "installed") {
		t.Fatalf("InstallHooks: %q, %v", line, err)
	}

	afterBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(afterBytes), "\n") {
		t.Fatalf("expected trailing newline in %q", string(afterBytes))
	}
	root := load(t, string(afterBytes))
	if !reflect.DeepEqual(root.Keys(), []string{"version", "hooks", "extra"}) {
		t.Fatalf("root key order changed: %v", root.Keys())
	}
	evNode, _ := root.Get("hooks")
	ev := evNode.AsObject()
	if !reflect.DeepEqual(ev.Keys(), []string{"stop", "afterFileEdit", "sessionStart"}) {
		t.Fatalf("event key order unexpected: %v", ev.Keys())
	}

	stopNode, _ := ev.Get("stop")
	stopArr, _ := stopNode.AsArray()
	if len(stopArr) != 2 {
		t.Fatalf("expected foreign + ours in stop, got %s", stopNode.Dumps(-1))
	}
	foreignCmd, _ := stopArr[0].AsObject().Get("command")
	if s, _ := foreignCmd.AsString(); s != "user-stop" {
		t.Fatalf("foreign entry moved or changed: %v", s)
	}
	oursObj := stopArr[1].AsObject()
	if !reflect.DeepEqual(oursObj.Keys(), []string{"type", "command", "async"}) {
		t.Fatalf("unexpected keys on updated entry (timeout must be skipped): %v", oursObj.Keys())
	}
	if asyncNode, ok := oursObj.Get("async"); !ok {
		t.Fatal("extra key async lost")
	} else if asyncVal, _ := asyncNode.AsBool(); !asyncVal {
		t.Fatalf("extra key async changed: %v", asyncNode.Dumps(-1))
	}

	startNode, _ := ev.Get("sessionStart")
	startArr, _ := startNode.AsArray()
	startObj := startArr[0].AsObject()
	if !reflect.DeepEqual(startObj.Keys(), []string{"type", "command", "timeout"}) {
		t.Fatalf("unexpected keys on added entry: %v", startObj.Keys())
	}

	// Idempotency: second InstallHooks performs no backup and no write.
	backupFilesBefore, _ := filepath.Glob(filepath.Join(backups, "*"))
	line2, err := f.InstallHooks(wanted, backups)
	if err != nil || !strings.Contains(line2, "already in place") {
		t.Fatalf("second InstallHooks: %q, %v", line2, err)
	}
	backupFilesAfter, _ := filepath.Glob(filepath.Join(backups, "*"))
	if len(backupFilesAfter) != len(backupFilesBefore) {
		t.Fatalf("unexpected backup written on no-op: %v", backupFilesAfter)
	}
	afterBytes2, _ := os.ReadFile(path)
	if string(afterBytes2) != string(afterBytes) {
		t.Fatalf("file bytes changed on idempotent pass:\n%s\nvs\n%s", afterBytes2, afterBytes)
	}

	// Removal keeps foreign entries and root keys in order.
	if _, err := f.InstallHooks(nil, backups); err != nil {
		t.Fatal(err)
	}
	removedRoot := load(t, func() string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}())
	remEvNode, _ := removedRoot.Get("hooks")
	remEv := remEvNode.AsObject()
	if !reflect.DeepEqual(remEv.Keys(), []string{"stop", "afterFileEdit"}) {
		t.Fatalf("unexpected event keys after removal: %v", remEv.Keys())
	}

	// Non-list event shape returns error without mutating.
	bad := load(t, `{"hooks": {"stop": {"command": "x"}}}`)
	badEvNode, _ := bad.Get("hooks")
	if err := MergeFlat(badEvNode.AsObject(), wanted, testEntry, IsOurs); err == nil {
		t.Fatal("expected error when event value is not a list")
	}
}
