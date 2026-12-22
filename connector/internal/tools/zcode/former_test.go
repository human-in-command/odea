package zcode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each former name maps to a name ZCode's hooks emit today.
func TestFormerNamesMapToCurrentHooks(t *testing.T) {
	current := map[string]bool{}
	for _, h := range ZCodeHooks("/home/u/.odea/bin/odea") {
		current[h.Command[strings.LastIndex(h.Command, " shim "):]] = true
	}
	for former, cur := range FormerNames {
		if !current[" shim "+cur] {
			t.Errorf("former %q maps to %q, which the ZCode hooks do not emit", former, cur)
		}
	}
}

// ZCode's config: a former hook of ours is rewritten, the user's hook and the
// other settings stay as they are.
func TestZCodeFileFormerRoundTrip(t *testing.T) {
	dir := t.TempDir()
	body := `{"model":"m","hooks":{"enabled":true,"events":{"SessionStart":[{"matcher":"","hooks":[` +
		`{"type":"command","command":"'/home/u/.odea/bin/odea' shim zcode demarrer","enabled":true}]}],` +
		`"UserPromptSubmit":[{"matcher":"","hooks":[{"type":"command","command":"/usr/local/bin/mine"}]}]}}}`
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	f := ZCodeFile(dir)
	if n, err := f.RenameFormer(FormerNames, isZCodeHook, filepath.Join(dir, "backups")); err != nil || n != 1 {
		t.Fatalf("RenameFormer = %d, %v; want 1", n, err)
	}
	b, _ := os.ReadFile(path)
	got := string(b)
	if strings.Contains(got, "shim zcode demarrer") || !strings.Contains(got, "shim zcode start") {
		t.Fatalf("former hook not rewritten: %s", got)
	}
	if !strings.Contains(got, `"/usr/local/bin/mine"`) || !strings.Contains(got, `"model"`) {
		t.Fatalf("user hook or setting lost: %s", got)
	}
}
