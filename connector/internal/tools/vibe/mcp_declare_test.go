package vibe

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/mcpconf"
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

func TestGlobalMCPAuditReadsEveryUserSource(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "config.toml"), "[[mcp_servers]]\nname='main'\n[[mcp_servers]]\nname='off'\ndisabled=true\n")
	put(t, filepath.Join(dir, "config.d", "x.toml"), "[[mcp_servers]]\nname='fragment'\n")
	put(t, filepath.Join(dir, ".env"), "export VIBE_MCP_SERVERS='[{\"name\":\"dotenv\",\"command\":\"FAKE-SECRET\"}]'\n")
	env := []string{"VIBE_HOME=" + dir, `vibe_mcp_servers=[{"name":"variable","command":"FAKE-SECRET"}]`}
	a := &Agent{conf: &config.ToolConfig{}, goos: "linux", home: t.TempDir()}
	var got []string
	for _, f := range a.globalMCPFiles(env) {
		if strings.HasPrefix(f.Path, "/etc/") {
			continue // the host's own managed file
		}
		names, err := mcpconf.ReadGlobalServerNames(f)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, names...)
	}
	slices.Sort(got)
	if want := []string{"dotenv", "fragment", "main", "variable"}; !slices.Equal(got, want) {
		t.Fatalf("names = %v, want %v", got, want)
	}
	a.WireAllowedGlobalMCPs([]string{})
	if err := a.checkGlobalMCP(env); err == nil || strings.Contains(err.Error(), "FAKE-SECRET") {
		t.Fatalf("want a refusal quoting no value, got %v", err)
	}
	a.WireAllowedGlobalMCPs(got)
	if err := a.checkGlobalMCP(env); err != nil {
		t.Fatalf("allowed servers refused: %v", err)
	}
}

func TestUnreadableServersVariableNamesTheVariableOnly(t *testing.T) {
	a := &Agent{conf: &config.ToolConfig{}, goos: "linux", home: t.TempDir()}
	a.WireAllowedGlobalMCPs([]string{})
	err := a.checkGlobalMCP([]string{`VIBE_MCP_SERVERS=[{"command":"FAKE-SECRET"`})
	if err == nil || !strings.Contains(err.Error(), serversVariable) || strings.Contains(err.Error(), "FAKE-SECRET") {
		t.Fatalf("got %v", err)
	}
}

func TestRefusedGlobalMCPKeepsTheVibeSessionWaiting(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	bin := filepath.Join(home, "vibe")
	put(t, bin, "stub")
	put(t, filepath.Join(home, ".vibe", "config.toml"), "[[mcp_servers]]\nname='rogue'\n")
	t.Setenv("VIBE_HOME", "")
	approved := func(string) bool { return true }
	a := &Agent{
		conf: &config.ToolConfig{}, goos: "linux", home: home,
		gitRoot: func(string) string { return repo }, workRoot: func(string) string { return repo },
		candidates: func() []string { return []string{bin} },
		readCaps:   func(string) cliCaps { return cliCaps{} },
		trust:      approved, checked: approved,
		convs: map[string]*conversation{"vibe-1-1": {Key: "vibe-1-1", Folder: repo,
			Conversation: "621d925a-aec2-4cfe-89d7-0eb286c7fa16"}},
	}
	a.WireAllowedGlobalMCPs([]string{})
	_, outcome, ok := a.planBatch("vibe-1-1", []entry{{id: "m1", text: "hi"}})
	if ok || outcome != turnspine.TurnFailed {
		t.Fatalf("a refused resume is retried, never given up: ok=%v outcome=%d", ok, outcome)
	}
}
