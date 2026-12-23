package opencode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

func TestGlobalMCPAuditReadsEveryUserFile(t *testing.T) {
	a := newTestAgent()
	a.Home = t.TempDir()
	base := t.TempDir()
	folder := filepath.Join(base, "opencode")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(t.TempDir(), "extra.json")
	jsonc := "{\n // servers\n \"mcp\": {\"rogue\": {\"type\": \"local\"}, \"off\": {\"enabled\": false}},\n}"
	if err := os.WriteFile(filepath.Join(folder, "opencode.jsonc"), []byte(jsonc), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(extra, []byte(`{"mcp":{"added":{"type":"remote"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{"XDG_CONFIG_HOME=" + base, "OPENCODE_CONFIG=" + extra}
	a.WireAllowedGlobalMCPs([]string{"rogue"})
	if err := a.checkGlobalMCP(env); err == nil || !strings.Contains(err.Error(), "added") {
		t.Fatalf("want a refusal naming added, got %v", err)
	}
	a.WireAllowedGlobalMCPs([]string{"rogue", "added"})
	if err := a.checkGlobalMCP(env); err != nil {
		t.Fatalf("allowed servers refused: %v", err)
	}
}

// A refused resume keeps the batch queued, names the server and the file, and
// passes once the server is allowed.
func TestRefusedGlobalMCPKeepsTheOpenCodeSessionWaiting(t *testing.T) {
	a := newTestAgent()
	a.Home = t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("OPENCODE_CONFIG", "")
	t.Setenv("OPENCODE_CONFIG_DIR", "")
	repo := t.TempDir()
	bin := filepath.Join(a.Home, "opencode")
	path := filepath.Join(a.Home, ".opencode", "opencode.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"mcp":{"rogue":{"type":"local"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("stub"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(bin)
	if err != nil {
		t.Fatal(err)
	}
	// Seeded: the stub is never run for its version.
	a.version = versionCache{binary: bin, modTime: st.ModTime(), readOne: time.Now(), version: "1.19.6"}
	a.FileState = filepath.Join(a.Home, "state.json")
	a.Candidates = func() []string { return []string{bin} }
	a.GitRoot = func(string) string { return repo }
	a.WorkRoot = func(string) string { return repo }
	a.Trust = func(string) bool { return true }
	a.Checked = func(string) bool { return true }
	a.Convs = map[string]*conversation{"kmcp": {
		Record:       turnspine.Record{Key: "kmcp", Folder: repo, SID: 42},
		Conversation: "ses_mcpAudit0042",
	}}
	var events []contract.TurnResult
	a.OnTurn(func(r contract.TurnResult) { events = append(events, r) })
	a.WireAllowedGlobalMCPs([]string{})

	batch := []turnspine.Entry{{ID: "m1", Text: "hi"}}
	_, outcome, ok := a.prepareTurn("kmcp", batch)
	if ok || outcome != turnspine.TurnFailed {
		t.Fatalf("a refused resume is retried, never given up: ok=%v outcome=%d", ok, outcome)
	}
	if len(events) != 1 || events[0].GaveUp ||
		!strings.Contains(events[0].Cause, "rogue") || !strings.Contains(events[0].Cause, path) {
		t.Fatalf("want one failed turn naming the server and the file: %+v", events)
	}
	a.WireAllowedGlobalMCPs([]string{"rogue"})
	if _, outcome, ok := a.prepareTurn("kmcp", batch); !ok {
		t.Fatalf("an allowed server lets the turn start: outcome=%d", outcome)
	}
}
