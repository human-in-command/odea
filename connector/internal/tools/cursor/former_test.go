package cursor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each former name maps to a name the IDE's hooks emit today: the rewrite
// lands on a name the shim takes.
func TestFormerNamesMapToCurrentHooks(t *testing.T) {
	current := map[string]bool{}
	for _, h := range CursorHooks("/home/u/.odea/bin/odea", "linux") {
		current[h.Command[strings.LastIndex(h.Command, " shim "):]] = true
	}
	for former, cur := range FormerNames {
		if !current[" shim "+cur] {
			t.Errorf("former %q maps to %q, which the IDE hooks do not emit", former, cur)
		}
		if current[" shim "+former] {
			t.Errorf("former %q is also a current name", former)
		}
	}
}

// A Cursor file with the former names of the IDE, and a hook of the user:
// the former ones are rewritten, the user's stays, and the count goes to zero.
func TestCursorFileFormerRoundTrip(t *testing.T) {
	dir := t.TempDir()
	body := `{"version":1,"hooks":{"sessionStart":[{"command":"'/home/u/.odea/bin/odea' shim cursor-ide demarrer"}],` +
		`"beforeSubmitPrompt":[{"command":"'/home/u/.odea/bin/odea' shim cursor-ide invite"}],` +
		`"postToolUse":[{"command":"'/home/u/.odea/bin/odea' shim cursor-ide apres-outil"},{"command":"/usr/local/bin/mine"}]}}`
	path := filepath.Join(dir, "hooks.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	f := CursorFile(dir)
	if n, err := f.FormerCount(FormerNames, isIDEHook); err != nil || n != 3 {
		t.Fatalf("FormerCount = %d, %v; want 3", n, err)
	}
	if n, err := f.RenameFormer(FormerNames, isIDEHook, filepath.Join(dir, "backups")); err != nil || n != 3 {
		t.Fatalf("RenameFormer = %d, %v; want 3", n, err)
	}
	b, _ := os.ReadFile(path)
	for _, former := range []string{"demarrer", "invite", "apres-outil"} {
		if strings.Contains(string(b), "shim cursor-ide "+former) {
			t.Errorf("%s still in the file", former)
		}
	}
	if !strings.Contains(string(b), `"/usr/local/bin/mine"`) {
		t.Fatalf("user hook lost: %s", b)
	}
	if n, _ := f.FormerCount(FormerNames, isIDEHook); n != 0 {
		t.Fatalf("FormerCount after = %d, want 0", n)
	}
}
