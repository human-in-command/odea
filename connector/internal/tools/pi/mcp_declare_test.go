package pi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

func TestGlobalMCPAuditReadsTheUserFile(t *testing.T) {
	a, _ := newTestAgent(t)
	dir := t.TempDir()
	body := `{"mcpServers":{"rogue":{"command":"x"},"off":{"command":"x","enabled":false}}}`
	if err := os.WriteFile(filepath.Join(dir, "mcp.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{"PI_CODING_AGENT_DIR=" + dir}
	a.WireAllowedGlobalMCPs([]string{})
	err := a.checkGlobalMCP(env)
	if err == nil || !strings.Contains(err.Error(), "rogue") || strings.Contains(err.Error(), `"off"`) {
		t.Fatalf("want a refusal naming rogue alone, got %v", err)
	}
	a.WireAllowedGlobalMCPs([]string{"rogue"})
	if err := a.checkGlobalMCP(env); err != nil {
		t.Fatalf("allowed server refused: %v", err)
	}
}

// A refused resume keeps the batch queued, names the server and the file, and
// passes once the server is allowed.
func TestRefusedGlobalMCPKeepsThePiSessionWaiting(t *testing.T) {
	a, _ := newTestAgent(t)
	t.Setenv("PI_CODING_AGENT_DIR", "")
	repo := filepath.Join(a.Home, "repo")
	path := filepath.Join(a.Home, ".pi", "agent", "mcp.json")
	for _, dir := range []string{repo, filepath.Dir(path)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, []byte(`{"mcpServers":{"rogue":{"command":"x"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a.Trust = func(string) bool { return true }
	a.Checked = func(string) bool { return true }
	key := "pi-1766000000-9"
	a.retain(testConv(key, repo))
	var events []contract.TurnResult
	a.OnTurn(func(r contract.TurnResult) { events = append(events, r) })
	a.WireAllowedGlobalMCPs([]string{})

	batch := []turnspine.Entry{{ID: "m1", Text: "hi"}}
	_, outcome, ok := a.prepareTurn(key, batch)
	if ok || outcome != turnspine.TurnFailed {
		t.Fatalf("a refused resume is retried, never given up: ok=%v outcome=%d", ok, outcome)
	}
	if len(events) != 1 || events[0].GaveUp ||
		!strings.Contains(events[0].Cause, "rogue") || !strings.Contains(events[0].Cause, path) {
		t.Fatalf("want one failed turn naming the server and the file: %+v", events)
	}
	a.WireAllowedGlobalMCPs([]string{"rogue"})
	if _, outcome, ok := a.prepareTurn(key, batch); !ok {
		t.Fatalf("an allowed server lets the turn start: outcome=%d", outcome)
	}
}
