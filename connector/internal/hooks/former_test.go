package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cursorShape: a Cursor hooks file with a former-named hook of ours, a current
// one, and a hook of the user that must survive byte for byte.
const cursorShape = `{"version":1,"hooks":{"postToolUse":[{"command":"'/home/u/.odea/bin/odea' shim cursor-ide apres-outil"},{"command":"/usr/local/bin/my-hook --x"}],"sessionStart":[{"command":"'/home/u/.odea/bin/odea' shim cursor-ide start"}]}}`

var formerCursor = map[string]string{"cursor-ide apres-outil": "cursor-ide after-tool"}

func ours(cmd string) bool { return IsOurs(cmd) }

func userEntry(t *testing.T, b []byte) string {
	t.Helper()
	o, err := ParseObject(b)
	if err != nil {
		t.Fatal(err)
	}
	hk, _ := o.Get("hooks")
	pt, _ := hk.AsObject().Get("postToolUse")
	items, _ := pt.AsArray()
	if len(items) != 2 {
		t.Fatalf("postToolUse : %d entries, want 2", len(items))
	}
	return items[1].Dumps(-1)
}

func TestRenameFormerKeepsUserHookByteForByte(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hooks.json")
	if err := os.WriteFile(path, []byte(cursorShape), 0o600); err != nil {
		t.Fatal(err)
	}
	before := userEntry(t, []byte(cursorShape))
	f := ToolFile{Name: "cursor", Path: path}

	n, err := f.RenameFormer(formerCursor, ours, filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatalf("RenameFormer: %v", err)
	}
	if n != 1 {
		t.Fatalf("renamed %d, want 1", n)
	}
	b, _ := os.ReadFile(path)
	got := string(b)
	if strings.Contains(got, "apres-outil") || !strings.Contains(got, "shim cursor-ide after-tool") {
		t.Fatalf("former hook not rewritten: %s", got)
	}
	if after := userEntry(t, b); after != before {
		t.Fatalf("user hook changed: %s, want %s", after, before)
	}
	if c, err := f.FormerCount(formerCursor, ours); err != nil || c != 0 {
		t.Fatalf("FormerCount after rename = %d, %v; want 0", c, err)
	}
}

func TestRenameFormerNothingToDoWritesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hooks.json")
	body := `{"version":1,"hooks":{"sessionStart":[{"command":"'/home/u/.odea/bin/odea' shim cursor-ide start"}]}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	backups := filepath.Join(dir, "backups")
	n, err := ToolFile{Path: path}.RenameFormer(formerCursor, ours, backups)
	if err != nil || n != 0 {
		t.Fatalf("RenameFormer = %d, %v; want 0, nil", n, err)
	}
	if _, err := os.Stat(backups); !os.IsNotExist(err) {
		t.Fatalf("a backup was made although nothing changed: %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != body {
		t.Fatalf("file changed: %s", b)
	}
}

func TestRenameFormerBackupFailureLeavesFileAndReports(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hooks.json")
	if err := os.WriteFile(path, []byte(cursorShape), 0o600); err != nil {
		t.Fatal(err)
	}
	// The backups folder cannot be created under a regular file: nothing is written.
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f := ToolFile{Path: path}
	if _, err := f.RenameFormer(formerCursor, ours, filepath.Join(blocker, "backups")); err == nil {
		t.Fatal("want an error when the backup cannot be made")
	}
	if b, _ := os.ReadFile(path); string(b) != cursorShape {
		t.Fatalf("file changed despite the error: %s", b)
	}
	if c, err := f.FormerCount(formerCursor, ours); err != nil || c != 1 {
		t.Fatalf("FormerCount = %d, %v; want 1 (the hook stays former)", c, err)
	}
}

func TestRenameFormerMissingFileIsNone(t *testing.T) {
	f := ToolFile{Path: filepath.Join(t.TempDir(), "absent.json")}
	if n, err := f.RenameFormer(formerCursor, ours, t.TempDir()); err != nil || n != 0 {
		t.Fatalf("RenameFormer = %d, %v; want 0, nil", n, err)
	}
	if c, err := f.FormerCount(formerCursor, ours); err != nil || c != 0 {
		t.Fatalf("FormerCount = %d, %v; want 0, nil", c, err)
	}
}
