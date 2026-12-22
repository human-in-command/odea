package pi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
