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
	a := NewAgent(&fakeMachine{name: "linux"}, nil, nil)
	a.cursorFolder = filepath.Join(home, ".cursor")
	a.FileState = filepath.Join(home, "state.json")
	a.Candidates = func() []string { return []string{bin} }
	a.GitRoot = func(string) string { return repo }
	a.WorkRoot = func(string) string { return repo }
	a.Trust = func(string) bool { return true }
	a.Checked = func(string) bool { return true }
	a.Convs = map[string]*conversation{"cursor-1-1": {
		Record:       turnspine.Record{Key: "cursor-1-1", Folder: repo, SID: 42},
		Conversation: "621d925a-aec2-4cfe-89d7-0eb286c7fa16",
	}}
	ran := 0
	a.mcpHelper = func(string, string) (map[string]string, error) {
		ran++
		return map[string]string{"X-Key": "v"}, nil
	}
	a.WireCommandGate(func(string, []apiv3.ProjectCommand) error {
		return contract.NewProjectCommandsRefusal("not approved")
	})

	batch := []turnspine.Entry{{ID: "m1", Text: "hi"}}
	_, outcome, ok := a.prepareTurn("cursor-1-1", batch)
	if ok || outcome != turnspine.TurnFailed || ran != 0 {
		t.Fatalf("ok=%v outcome=%d runs=%d", ok, outcome, ran)
	}
	a.WireCommandGate(allowCommands)
	if _, outcome, ok := a.prepareTurn("cursor-1-1", batch); !ok || ran != 1 {
		t.Fatalf("approved commands run: outcome=%d runs=%d", outcome, ran)
	}
}
