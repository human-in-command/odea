package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var formerNames = map[string]string{
	"zcode demarrer":         "zcode start",
	"zcode invite":           "zcode prompt",
	"cursor-ide demarrer":    "cursor-ide start",
	"cursor-ide invite":      "cursor-ide prompt",
	"cursor-ide apres-outil": "cursor-ide after-tool",
}

// The command forms written by the connector, as they are in the history:
// `cale` (the first verb, still an alias of `shim`) and `shim`, on Unix, on
// Windows through cmd (ZCode) and through PowerShell (Cursor).
func TestRenamedCommandForms(t *testing.T) {
	for _, c := range []struct {
		name, cmd, want string
		renamed         bool
	}{
		{"unix cale", "'/home/l l/.odea/bin/odea' cale zcode demarrer", "'/home/l l/.odea/bin/odea' cale zcode start", true},
		{"unix shim", "/home/u/.odea/bin/odea shim zcode invite", "/home/u/.odea/bin/odea shim zcode prompt", true},
		{"cmd quoted", `"C:\Users\clara\.odea\bin\odea.exe" shim zcode demarrer`, `"C:\Users\clara\.odea\bin\odea.exe" shim zcode start`, true},
		{"powershell", `& 'C:\Users\clara\.odea\bin\odea.exe' shim cursor-ide apres-outil`, `& 'C:\Users\clara\.odea\bin\odea.exe' shim cursor-ide after-tool`, true},
		{"already current", "'/home/u/.odea/bin/odea' shim cursor-ide start", "", false},
		// The old agora binary knows only the French names: left as it is.
		{"agora binary", "'/home/l l/.agora/bin/agora' cale zcode demarrer", "", false},
		{"agora powershell", `& 'C:\Users\clara\.agora\bin\agora.exe' cale cursor-ide demarrer`, "", false},
		{"not ours", "/usr/local/bin/my-hook demarrer", "", false},
		{"unknown event", "'/home/u/.odea/bin/odea' shim zcode stop", "", false},
	} {
		got, ok := renamedCommand(c.cmd, formerNames)
		if ok != c.renamed {
			t.Errorf("%s: renamed = %v, want %v", c.name, ok, c.renamed)
		}
		if c.renamed && got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
		if !c.renamed && got != c.cmd {
			t.Errorf("%s: changed without a rename: %q", c.name, got)
		}
	}
}

// Cursor shape: a former hook of ours, a current one, and a hook of the user
// that must survive byte for byte.
const cursorShape = `{"version":1,"hooks":{"postToolUse":[{"command":"'/home/u/.odea/bin/odea' shim cursor-ide apres-outil"},{"command":"/usr/local/bin/my-hook --x"}],"sessionStart":[{"command":"'/home/u/.odea/bin/odea' shim cursor-ide start"}]}}`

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

	n, err := f.RenameFormer(formerNames, filepath.Join(dir, "backups"))
	if err != nil || n != 1 {
		t.Fatalf("RenameFormer = %d, %v; want 1, nil", n, err)
	}
	b, _ := os.ReadFile(path)
	got := string(b)
	if strings.Contains(got, "apres-outil") || !strings.Contains(got, "shim cursor-ide after-tool") {
		t.Fatalf("former hook not rewritten: %s", got)
	}
	if after := userEntry(t, b); after != before {
		t.Fatalf("user hook changed: %s, want %s", after, before)
	}
	// Nothing left to rename: a second run writes nothing.
	if n, err := f.RenameFormer(formerNames, filepath.Join(dir, "backups")); err != nil || n != 0 {
		t.Fatalf("second RenameFormer = %d, %v; want 0, nil", n, err)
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
	n, err := ToolFile{Path: path}.RenameFormer(formerNames, backups)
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

func TestRenameFormerBackupFailureLeavesFile(t *testing.T) {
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
	if _, err := (ToolFile{Path: path}).RenameFormer(formerNames, filepath.Join(blocker, "backups")); err == nil {
		t.Fatal("want an error when the backup cannot be made")
	}
	if b, _ := os.ReadFile(path); string(b) != cursorShape {
		t.Fatalf("file changed despite the error: %s", b)
	}
}

func TestRenameFormerMissingFileIsNone(t *testing.T) {
	f := ToolFile{Path: filepath.Join(t.TempDir(), "absent.json")}
	if n, err := f.RenameFormer(formerNames, t.TempDir()); err != nil || n != 0 {
		t.Fatalf("RenameFormer = %d, %v; want 0, nil", n, err)
	}
}
