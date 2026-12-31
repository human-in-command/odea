package cursor

import (
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

func TestUnapprovedHelperCommandsKeepTheCursorSessionWaiting(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	bin := filepath.Join(home, "cursor-agent")
	if err := os.WriteFile(bin, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"mcpServers":{"tracker":{"type":"http","url":"https://one.example/mcp","headersHelper":"print-key"}}}`
	if err := os.WriteFile(filepath.Join(repo, ".mcp.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	agent := NewAgent(&fakeMachine{name: "linux"}, nil, nil)
	agent.cursorFolder = filepath.Join(home, ".cursor")
	agent.FileState = filepath.Join(home, "state.json")
	agent.Candidates = func() []string { return []string{bin} }
	agent.GitRoot = func(string) string { return repo }
	agent.WorkRoot = func(string) string { return repo }
	agent.Trust = func(string) bool { return true }
	agent.Checked = func(string) bool { return true }
	agent.Convs = map[string]*conversation{"cursor-1-1": {
		Record:       turnspine.Record{Key: "cursor-1-1", Folder: repo, SID: 42},
		Conversation: "621d925a-aec2-4cfe-89d7-0eb286c7fa16",
	}}
	ran := 0
	agent.mcpHelper = func(string, string) (map[string]string, error) {
		ran++
		return map[string]string{"X-Key": "v"}, nil
	}
	agent.WireCommandGate(func(string, []apiv3.ProjectCommand) error {
		return contract.NewProjectCommandsRefusal("not approved")
	})

	batch := []turnspine.Entry{{ID: "m1", Text: "hi"}}
	_, outcome, ok := agent.prepareTurn("cursor-1-1", batch)
	if ok || outcome != turnspine.TurnFailed || ran != 0 {
		t.Fatalf("ok=%v outcome=%d runs=%d", ok, outcome, ran)
	}
	agent.WireCommandGate(allowCommands)
	if _, outcome, ok := agent.prepareTurn("cursor-1-1", batch); !ok || ran != 1 {
		t.Fatalf("approved commands run: outcome=%d runs=%d", outcome, ran)
	}
}
