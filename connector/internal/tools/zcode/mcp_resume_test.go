package zcode

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
)

func zcodeWithGlobal(t *testing.T) *ZCode {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"mcpServers":{"unlisted":{"url":"https://example.com/mcp"}}}`
	if err := os.WriteFile(filepath.Join(home, ".agents", "mcp.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	z := &ZCode{home: home, conf: &config.ToolConfig{}}
	z.WireAllowedGlobalMCPs([]string{})
	return z
}

// A resume runs the same global MCP check as a launch, before any engine.
func TestResumeRunsTheLaunchGlobalMCPCheck(t *testing.T) {
	z := zcodeWithGlobal(t)
	if err := z.checkGlobalMCP(); err == nil {
		t.Fatal("the launch check must refuse the unlisted global server")
	}
	_, orElse, err := z.startHold(&launchedConversation{Key: "session-1", Folder: t.TempDir()})
	if err == nil || orElse != "mcp" {
		t.Fatalf("resume: orElse=%q err=%v, want the MCP check refusal", orElse, err)
	}
	if !contract.IsDeterministic(err) {
		t.Fatalf("the refusal must be certain by type: %v", err)
	}
}

// A certain refusal is not resumed; any other failure keeps its handling,
// even with the same words in its text.
func TestResumePossibleByTypeForMCPRefusal(t *testing.T) {
	z := zcodeWithGlobal(t)
	err := z.checkGlobalMCP()
	if resumePossible(err) {
		t.Fatalf("a certain MCP refusal must not be resumed: %v", err)
	}
	if !resumePossible(errors.New(err.Error())) {
		t.Fatal("the same text as a plain error keeps the usual handling")
	}
}
