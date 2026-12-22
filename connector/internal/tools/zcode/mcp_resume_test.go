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
	// A fixed text, not err.Error(): that one carries the random temporary path.
	plain := errors.New(`global MCP server "unlisted" in /home/dev/.agents/mcp.json is not allowed`)
	if !resumePossible(plain) {
		t.Fatal("the same words as a plain error keep the usual handling")
	}
}

// 401 and 403 refuse the resume as status codes, not as digits of a path, of a
// name or of a longer number.
func TestResumePossibleReadsStatusCodesAsWholeNumbers(t *testing.T) {
	for _, text := range []string{
		"cannot read /tmp/401/001/mcp.json",
		"cannot read /tmp/run/403",
		"cannot read /tmp/.401/mcp.json",
		"cannot read /tmp/403.d/mcp.json",
		"cannot read /tmp/TestResume401/001",
		"cannot read /tmp/TestResume2403981/001",
		"cannot read /tmp/run-401-b/mcp.json",
		"cannot read /tmp/run_403/mcp.json",
		`cannot read C:\Users\dev\401\mcp.json`,
		"cannot read mcp.403.json",
	} {
		if !resumePossible(errors.New(text)) {
			t.Errorf("a code inside a path is not a refusal: %s", text)
		}
	}
	for _, text := range []string{
		"401",
		"session/send: 401 Unauthorized",
		`{"status":401}`,
		"request failed with status code 403: x",
		"the provider answered (403).",
		"the provider answered 401.",
		"cannot read /tmp/401/mcp.json: HTTP 401",
	} {
		if resumePossible(errors.New(text)) {
			t.Errorf("a status code is a refusal: %s", text)
		}
	}
}
