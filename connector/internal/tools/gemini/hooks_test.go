package gemini

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"odea/connector/internal/hooks"
)

func parseHooksDoc(t *testing.T, raw []byte) *hooks.Object {
	t.Helper()
	o, err := hooks.ParseObject(raw)
	if err != nil {
		t.Fatalf("parse hooks.json: %v\n%s", err, raw)
	}
	return o
}

func TestGeminiHooksMergeMixedGroupAndFlatAndCleanup(t *testing.T) {
	a := trialAgent(t)
	bin := filepath.Join(a.home, ".odea", "bin", "odea")
	path := filepath.Join(a.configFolder, "hooks.json")
	if err := os.MkdirAll(a.configFolder, 0o755); err != nil {
		t.Fatal(err)
	}
	initial := `{
  "first": {
    "Stop": [{"type": "command", "command": "first-stop"}]
  },
  "odea": {
    "PostInvocation": [
      {"type": "command", "command": "user-post"},
      {"type": "command", "command": "` + bin + ` shim gemini after-invocation", "timeout": 99, "async": true}
    ],
    "PreToolUse": [
      {"matcher": "Edit", "hooks": [{"type": "command", "command": "user-edit"}]}
    ],
    "Stop": [
      {"type": "command", "command": "` + bin + ` shim gemini stop"}
    ]
  },
  "last": {
    "SessionStart": [{"type": "command", "command": "last-start"}]
  }
}
`
	if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}

	line, err := a.Install(bin)
	if err != nil || !strings.Contains(line, "installed") {
		t.Fatalf("Install: %q, %v", line, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(raw), "\n") {
		t.Fatalf("missing trailing newline: %q", string(raw))
	}

	root := parseHooksDoc(t, raw)
	if !reflect.DeepEqual(root.Keys(), []string{"first", "odea", "last"}) {
		t.Fatalf("root key order changed: %v", root.Keys())
	}
	odeaNode, _ := root.Get("odea")
	odeaObj := odeaNode.AsObject()
	if !reflect.DeepEqual(odeaObj.Keys(), []string{"PostInvocation", "PreToolUse", "PreInvocation"}) {
		t.Fatalf("odea event keys unexpected: %v", odeaObj.Keys())
	}

	// Flat PostInvocation: user hook kept first, ours updated in place with timeout=10 and extra async key kept.
	postNode, _ := odeaObj.Get("PostInvocation")
	postArr, _ := postNode.AsArray()
	if len(postArr) != 2 {
		t.Fatalf("PostInvocation count: %s", postNode.Dumps(-1))
	}
	postUserCmd, _ := postArr[0].AsObject().Get("command")
	if s, _ := postUserCmd.AsString(); s != "user-post" {
		t.Fatalf("foreign flat hook changed: %s", postNode.Dumps(-1))
	}
	postOurs := postArr[1].AsObject()
	if !reflect.DeepEqual(postOurs.Keys(), []string{"type", "command", "timeout", "async"}) {
		t.Fatalf("flat entry key order unexpected: %v", postOurs.Keys())
	}
	if tNode, _ := postOurs.Get("timeout"); tNode.Dumps(-1) != "10" {
		t.Fatalf("flat timeout not updated: %s", postOurs.Dumps(-1))
	}

	// Grouped PreToolUse: foreign Edit group kept, ours appended with matcher+hooks and entry keys type,command,timeout.
	preNode, _ := odeaObj.Get("PreToolUse")
	preArr, _ := preNode.AsArray()
	if len(preArr) != 2 {
		t.Fatalf("PreToolUse count: %s", preNode.Dumps(-1))
	}
	preOursGroup := preArr[1].AsObject()
	if !reflect.DeepEqual(preOursGroup.Keys(), []string{"matcher", "hooks"}) {
		t.Fatalf("group key order unexpected: %v", preOursGroup.Keys())
	}
	preHooksNode, _ := preOursGroup.Get("hooks")
	preHooksArr, _ := preHooksNode.AsArray()
	preEntry := preHooksArr[0].AsObject()
	if !reflect.DeepEqual(preEntry.Keys(), []string{"type", "command", "timeout"}) {
		t.Fatalf("grouped entry key order unexpected: %v", preEntry.Keys())
	}

	// When Timeout is 0, stale timeout is omitted on flat and grouped entries.
	f := GeminiFile(a.configFolder)
	zeroTimeout := []hooks.Hook{
		{Event: "PreToolUse", Matcher: "run_command", Command: bin + " shim gemini pre-tool"},
		{Event: "PostInvocation", Command: bin + " shim gemini after-invocation"},
	}
	if _, err := f.InstallHooks(zeroTimeout, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	zeroRaw, _ := os.ReadFile(path)
	zeroRoot := parseHooksDoc(t, zeroRaw)
	zeroOdea, _ := zeroRoot.Get("odea")
	zPostNode, _ := zeroOdea.AsObject().Get("PostInvocation")
	zPostArr, _ := zPostNode.AsArray()
	if !reflect.DeepEqual(zPostArr[1].AsObject().Keys(), []string{"type", "command", "async"}) {
		t.Fatalf("flat timeout should be omitted when 0: %v", zPostArr[1].AsObject().Keys())
	}

	// Idempotent re-install writes nothing and creates no backup.
	backups := t.TempDir()
	line2, err := f.InstallHooks(zeroTimeout, backups)
	if err != nil || !strings.Contains(line2, "already in place") {
		t.Fatalf("idempotency: %q, %v", line2, err)
	}
	if entries, _ := os.ReadDir(backups); len(entries) != 0 {
		t.Fatalf("unexpected backup on no-op: %v", entries)
	}

	// Cleanup via Remove removes empty odea batch while preserving foreign root key order.
	if _, err := a.Install(bin); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Remove(); err != nil {
		t.Fatal(err)
	}
	afterRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	afterRoot := parseHooksDoc(t, afterRaw)
	if !reflect.DeepEqual(afterRoot.Keys(), []string{"first", "odea", "last"}) {
		t.Fatalf("root key order after partial removal: %v", afterRoot.Keys())
	}

	// When odea contains only our hooks, Remove removes the "odea" key and preserves first before last.
	onlyOurs := `{
  "first": {"Stop": [{"type": "command", "command": "first-stop"}]},
  "odea": {},
  "last": {"SessionStart": [{"type": "command", "command": "last-start"}]}
}
`
	if err := os.WriteFile(path, []byte(onlyOurs), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Install(bin); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Remove(); err != nil {
		t.Fatal(err)
	}
	cleanedRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cleanedRoot := parseHooksDoc(t, cleanedRaw)
	if !reflect.DeepEqual(cleanedRoot.Keys(), []string{"first", "last"}) {
		t.Fatalf("expected odea removed and first/last order preserved: %v", cleanedRoot.Keys())
	}
}

func TestGeminiHooksPreservesForeignBatchAndExtraKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hooks.json")
	f := GeminiFile(dir)

	badShape := `{"odea": {"PreToolUse": {"matcher": "bad"}}}`
	if err := os.WriteFile(path, []byte(badShape), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.InstallHooks(GeminiHooks("/home/alice/.odea/bin/odea"), t.TempDir()); err == nil {
		t.Fatal("expected error for non-list event")
	}
	if b, _ := os.ReadFile(path); string(b) != badShape {
		t.Fatalf("file mutated on shape error: %s", b)
	}

	invalidJSON := `{not-json`
	if err := os.WriteFile(path, []byte(invalidJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.InstallHooks(GeminiHooks("/home/alice/.odea/bin/odea"), t.TempDir()); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	if b, _ := os.ReadFile(path); string(b) != invalidJSON {
		t.Fatalf("file mutated on invalid JSON: %s", b)
	}
}

func TestGeminiLegacyAgoraBatchCleanupPreservesForeignHooks(t *testing.T) {
	a := trialAgent(t)
	bin := filepath.Join(a.home, ".odea", "bin", "odea")
	path := filepath.Join(a.configFolder, "hooks.json")
	if err := os.MkdirAll(a.configFolder, 0o755); err != nil {
		t.Fatal(err)
	}

	// Case A: legacy "agora" batch has both our hook and a user hook, plus a foreign root batch.
	withUserHook := `{
  "other": {"Stop": [{"type": "command", "command": "keep-other"}]},
  "agora": {
    "PreToolUse": [
      {"matcher": "run_command", "hooks": [{"type": "command", "command": "` + bin + ` shim gemini pre-tool", "timeout": 10}]},
      {"matcher": "Write", "hooks": [{"type": "command", "command": "user-write-guard"}]}
    ],
    "PostInvocation": [
      {"type": "command", "command": "` + bin + ` shim gemini after-invocation", "timeout": 10}
    ]
  }
}
`
	if err := os.WriteFile(path, []byte(withUserHook), 0o600); err != nil {
		t.Fatal(err)
	}
	if st, err := a.Verify(); err != nil || !strings.HasPrefix(st, "incomplete") {
		t.Fatalf("expected incomplete when legacy agora hooks remain, got %q, %v", st, err)
	}
	if _, err := a.Install(bin); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	root := parseHooksDoc(t, raw)
	if !reflect.DeepEqual(root.Keys(), []string{"other", "agora", "odea"}) {
		t.Fatalf("unexpected root keys: %v", root.Keys())
	}
	agoraNode, _ := root.Get("agora")
	agoraObj := agoraNode.AsObject()
	if !reflect.DeepEqual(agoraObj.Keys(), []string{"PreToolUse"}) {
		t.Fatalf("expected user PreToolUse preserved in agora and PostInvocation removed: %v", agoraObj.Keys())
	}
	if !strings.Contains(agoraObj.Dumps(-1), "user-write-guard") {
		t.Fatalf("user hook lost from agora batch: %s", raw)
	}

	// Case B: legacy "agora" batch has only our hooks; Install deletes "agora" key and preserves "other".
	onlyLegacyOurs := `{
  "other": {"Stop": [{"type": "command", "command": "keep-other"}]},
  "agora": {
    "PostInvocation": [
      {"type": "command", "command": "` + bin + ` shim gemini after-invocation", "timeout": 10}
    ]
  }
}
`
	if err := os.WriteFile(path, []byte(onlyLegacyOurs), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Install(bin); err != nil {
		t.Fatal(err)
	}
	raw2, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	root2 := parseHooksDoc(t, raw2)
	if !reflect.DeepEqual(root2.Keys(), []string{"other", "odea"}) {
		t.Fatalf("expected empty agora batch deleted while keeping other before odea: %v", root2.Keys())
	}
}

func TestHooksInPlaceCachesStatAndInvalidatesOnInstallRemove(t *testing.T) {
	a := trialAgent(t)
	bin := filepath.Join(a.home, ".odea", "bin", "odea")
	path := filepath.Join(a.configFolder, "hooks.json")

	if a.hooksInPlace() {
		t.Fatal("hooksInPlace must be false before Install")
	}
	if _, err := a.Install(bin); err != nil {
		t.Fatal(err)
	}
	if !a.hooksInPlace() {
		t.Fatal("hooksInPlace must be true immediately after Install")
	}
	if os.Geteuid() != 0 {
		t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
		if err := os.Chmod(path, 0o000); err != nil {
			t.Fatal(err)
		}
		if !a.hooksInPlace() {
			t.Fatal("hooksInPlace must hit stat cache without re-reading hooks.json")
		}
		if err := os.Chmod(path, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.Remove(); err != nil {
		t.Fatal(err)
	}
	if a.hooksInPlace() {
		t.Fatal("hooksInPlace must invalidate immediately on Remove")
	}
}

func TestGeminiHooksUpgradeAddsPreInvocationAndUninstallsCleanly(t *testing.T) {
	a := trialAgent(t)
	bin := filepath.Join(a.home, ".odea", "bin", "odea")
	path := filepath.Join(a.configFolder, "hooks.json")
	if err := os.MkdirAll(a.configFolder, 0o755); err != nil {
		t.Fatal(err)
	}
	legacyTwoHooks := `{
  "odea": {
    "PreToolUse": [{"matcher": "run_command", "hooks": [{"type": "command", "command": "` + bin + ` shim gemini pre-tool", "timeout": 10}]}],
    "PostInvocation": [{"type": "command", "command": "` + bin + ` shim gemini after-invocation", "timeout": 10}]
  }
}
`
	if err := os.WriteFile(path, []byte(legacyTwoHooks), 0o600); err != nil {
		t.Fatal(err)
	}
	if st, err := a.Verify(); err != nil || !strings.HasPrefix(st, "incomplete") {
		t.Fatalf("expected incomplete when PreInvocation missing, got %q, %v", st, err)
	}
	if _, err := a.Install(bin); err != nil {
		t.Fatal(err)
	}
	if st, err := a.Verify(); err != nil || st != "in place" {
		t.Fatalf("expected in place after upgrade install, got %q, %v", st, err)
	}
	if _, err := a.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected hooks.json deleted on clean uninstall, stat=%v", err)
	}
}
