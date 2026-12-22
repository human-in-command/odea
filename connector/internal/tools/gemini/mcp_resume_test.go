package gemini

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
)

func geminiWithGlobal(t *testing.T) *Agent {
	t.Helper()
	a := trialAgent(t)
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
	if err == nil || !contract.IsDeterministic(err) {
		t.Fatalf("resume must refuse by a certain error: %v", err)
	}
}

// The batch of a certain refusal is dropped; any other start failure is retried.
func TestACPStartFailedByType(t *testing.T) {
	a := geminiWithGlobal(t)
	var events []contract.TurnResult
	a.OnTurn(func(r contract.TurnResult) { events = append(events, r) })
	c := &conversation{Key: "kmcp", Job: "kmcp", Folder: t.TempDir()}
	a.retain(c)
	ld := &agentDelivery{tool: a, key: c.Key}

	certain := a.checkGlobalMCP()
	if got := ld.acpStartFailed(c, certain); got != turnAbandon {
		t.Fatalf("certain refusal: res = %d, want turnAbandon", got)
	}
	if len(events) != 1 || !events[0].GaveUp {
		t.Fatalf("events = %+v, want one gave-up event", events)
	}
	events = nil
	if got := ld.acpStartFailed(c, errors.New(certain.Error())); got != turnFailed {
		t.Fatalf("same text, plain error: res = %d, want turnFailed (retried)", got)
	}
	if len(events) != 1 || events[0].GaveUp {
		t.Fatalf("events = %+v, want one failed event, not given up", events)
	}
}
