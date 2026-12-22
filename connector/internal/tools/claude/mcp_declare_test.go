package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/config"
)

func TestGlobalMCPAuditReadsTheFileOfTheLaunchEnvironment(t *testing.T) {
	dir := t.TempDir()
	body := `{"mcpServers":{"rogue":{"command":"x","disabled":true}}}`
	if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{"CLAUDE_CONFIG_DIR=" + dir}
	c := &Claude{conf: &config.ToolConfig{}}
	if err := c.checkGlobalMCP(env); err != nil {
		t.Fatalf("no list: audit off, got %v", err)
	}
	c.WireAllowedGlobalMCPs([]string{})
	if err := c.checkGlobalMCP(env); err == nil || !strings.Contains(err.Error(), "rogue") {
		t.Fatalf("want a refusal naming rogue, got %v", err)
	}
	c.WireAllowedGlobalMCPs([]string{"rogue"})
	if err := c.checkGlobalMCP(env); err != nil {
		t.Fatalf("allowed server refused: %v", err)
	}
}

func TestGlobalMCPRefusalBacksOffTheWakeUp(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(`{"mcpServers":{"rogue":{}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &Claude{conf: &config.ToolConfig{}}
	c.WireAllowedGlobalMCPs([]string{})
	r := &launchedConversation{Env: map[string]string{"CLAUDE_CONFIG_DIR": dir}}
	before := time.Now()
	if !c.globalMCPBlocksWake("key", r) {
		t.Fatal("the wake-up must be blocked")
	}
	if r.nextTry.Before(before.Add(failurePauseMin)) {
		t.Fatalf("next try not postponed: %v", r.nextTry)
	}
}
