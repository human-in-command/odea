package gemini

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/mcpconf"
)

func geminiWithGlobal(t *testing.T) *Agent {
	t.Helper()
	a := trialAgent(t)
	a.gate = allowCommands
	a.conf = &config.ToolConfig{}
	if err := os.MkdirAll(a.configFolder, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"mcpServers":{"unlisted":{"url":"https://example.com/mcp"}}}`
	if err := os.WriteFile(filepath.Join(a.configFolder, "mcp_config.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	a.WireAllowedGlobalMCPs([]string{})
	return a
}

// A resume (no servers handed in) runs the same global MCP check as a launch.
func TestResumeServersRunTheLaunchGlobalMCPCheck(t *testing.T) {
	a := geminiWithGlobal(t)
	if err := a.checkGlobalMCP(); err == nil {
		t.Fatal("the launch check must refuse the unlisted global server")
	}
	_, err := a.acpMCPServers(t.TempDir(), nil)
	if !mcpconf.IsGlobalRefusal(err) {
		t.Fatalf("resume must refuse by the MCP check: %v", err)
	}
}

// A refused resume is retried, even when the server name reads like a withdrawn
// model, and passes once the server is allowed.
func TestRefusedGlobalMCPKeepsTheGeminiBatch(t *testing.T) {
	a := geminiWithGlobal(t)
	path := filepath.Join(a.configFolder, "mcp_config.json")
	raw := `{"mcpServers":{"unknown_model":{"url":"https://example.com/mcp"}}}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	var events []contract.TurnResult
	a.OnTurn(func(r contract.TurnResult) { events = append(events, r) })
	c := &conversation{Key: "kmcp", Job: "kmcp", Folder: t.TempDir()}
	a.retain(c)
	ld := &agentDelivery{tool: a, key: c.Key}

	for range 3 {
		_, err := a.acpMCPServers(c.Folder, nil)
		if got := ld.acpStartFailed(c, err); got != turnFailed {
			t.Fatalf("outcome = %d, want turnFailed (retried)", got)
		}
	}
	for _, e := range events {
		if e.GaveUp || e.First || !strings.Contains(e.Cause, "unknown_model") || !strings.Contains(e.Cause, path) {
			t.Fatalf("want a retried failure naming the server and the file: %+v", e)
		}
	}
	if len(events) != 3 {
		t.Fatalf("events = %d, want 3", len(events))
	}
	a.WireAllowedGlobalMCPs([]string{"unknown_model"})
	if _, err := a.acpMCPServers(c.Folder, nil); err != nil {
		t.Fatalf("an allowed server lets the resume pass: %v", err)
	}
}
