package grok

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/tools/turnspine"
)

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGlobalMCPAuditReadsGrokAndTheFilesItImports(t *testing.T) {
	home := t.TempDir()
	grok := filepath.Join(home, ".grok")
	a := newTestAgent()
	a.Home = home
	env := []string{"GROK_HOME=" + grok}
	put(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"fromclaude":{"env":{"K":"FAKE-SECRET"}}}}`)
	put(t, filepath.Join(home, ".cursor", "mcp.json"), `{"mcpServers":{"fromcursor":{}}}`)

	a.WireAllowedGlobalMCPs([]string{})
	err := a.checkGlobalMCP(env)
	if err == nil || !strings.Contains(err.Error(), ".claude.json") || strings.Contains(err.Error(), "FAKE-SECRET") {
		t.Fatalf("want a refusal naming Claude's file, got %v", err)
	}
	a.WireAllowedGlobalMCPs([]string{"fromclaude"})
	if err := a.checkGlobalMCP(env); err == nil || !strings.Contains(err.Error(), filepath.Join(".cursor", "mcp.json")) {
		t.Fatalf("want a refusal naming Cursor's file, got %v", err)
	}
	// Compatibility turned off, by the file for Claude and by the environment for Cursor.
	a.WireAllowedGlobalMCPs([]string{})
	put(t, filepath.Join(grok, "config.toml"), "[compat.claude]\nmcps=false\n")
	if err := a.checkGlobalMCP(append(env, "GROK_CURSOR_MCPS_ENABLED=false")); err != nil {
		t.Fatalf("imports off: %v", err)
	}
	// A server switched off by name, in any source.
	put(t, filepath.Join(grok, "config.toml"),
		"disabled_mcp_servers=['fromclaude','fromcursor','own']\n[mcp_servers.own]\ncommand='x'\n")
	if err := a.checkGlobalMCP(env); err != nil {
		t.Fatalf("switched off by name: %v", err)
	}
}

func TestRefusedGlobalMCPKeepsTheGrokSessionWaiting(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	bin := filepath.Join(home, "grok")
	put(t, bin, "stub")
	// The privacy settings alone: compatibility stays on.
	imports, _, _ := strings.Cut(hardenedConfigTOML, "[compat.claude]")
	put(t, filepath.Join(home, ".grok", "config.toml"), imports)
	put(t, filepath.Join(home, ".cursor", "mcp.json"), `{"mcpServers":{"rogue":{}}}`)
	t.Setenv("GROK_HOME", "")
	a := newTestAgent()
	a.Home = home
	a.FileState = filepath.Join(home, "grok.json")
	a.Candidates = func() []string { return []string{bin} }
	a.GitRoot = func(string) string { return repo }
	a.WorkRoot = a.GitRoot
	a.Trust = func(string) bool { return true }
	a.Checked = a.Trust
	a.Retain(&conversation{
		Record:       turnspine.Record{Key: "grok-1-1", Job: "grok-1-1", Folder: repo},
		Conversation: testUUID,
	})
	a.WireAllowedGlobalMCPs([]string{})
	_, outcome, ok := a.prepareTurn("grok-1-1", []turnspine.Entry{{ID: "m1", Text: "hi"}})
	if ok || outcome != turnspine.TurnFailed {
		t.Fatalf("a refused resume is retried, never given up: ok=%v outcome=%d", ok, outcome)
	}
}
