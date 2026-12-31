package cursor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

func staleAgent(home string) *Agent {
	return &Agent{
		gate:      allowCommands,
		Machine:   &fakeMachine{name: "linux"},
		Conf:      &config.ToolConfig{},
		Goos:      "linux",
		Home:      home,
		FileState: filepath.Join(home, "state.json"),
		Convs:     map[string]*conversation{},
		ByJob:     map[string]*conversation{},
	}
}

func writeStale(t *testing.T, folder, cursorRaw, projectRaw string) string {
	t.Helper()
	dir := filepath.Join(folder, ".cursor")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "mcp.json")
	if err := os.WriteFile(path, []byte(cursorRaw), 0o600); err != nil {
		t.Fatal(err)
	}
	if projectRaw != "" {
		if err := os.WriteFile(filepath.Join(folder, ".mcp.json"), []byte(projectRaw), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

const markedDoc = `{"` + mcpMarkKey + `":"` + mcpMark + `","mcpServers":{"old":{"url":"https://example.com/mcp"}}}`

func TestStaleGeneratedMCPRemovedWhenProjectFileAbsentOrEmpty(t *testing.T) {
	for name, project := range map[string]string{"absent": "", "empty": `{"mcpServers":{}}`} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			path := writeStale(t, folder, markedDoc, project)
			if _, err := staleAgent(t.TempDir()).prepareMCP(folder); err != nil {
				t.Fatal(err)
			}
			if exists(path) {
				t.Fatal("a marked generated file must be removed")
			}
		})
	}
}

func TestStaleMCPKeptWhenNotOurs(t *testing.T) {
	folder := t.TempDir()
	raw := `{"mcpServers":{"mine":{"url":"https://example.com/mcp"}}}`
	path := writeStale(t, folder, raw, "")
	if _, err := staleAgent(t.TempDir()).prepareMCP(folder); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != raw {
		t.Fatalf("an unmarked file must stay untouched: %v %q", err, got)
	}
}

func TestMarkedMCPKeptWhenProjectFileHasServers(t *testing.T) {
	folder := t.TempDir()
	path := writeStale(t, folder, markedDoc, string(docTaskBoard()))
	if _, err := staleAgent(t.TempDir()).prepareMCP(folder); err != nil {
		t.Fatal(err)
	}
	if !exists(path) {
		t.Fatal("a present .mcp.json with servers must keep the generated file")
	}
}

// A refused resume keeps the batch queued, names the server and the file, and
// passes once the server is allowed.
func TestRefusedGlobalMCPKeepsTheCursorSessionWaiting(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	bin := filepath.Join(home, "cursor-agent")
	path := filepath.Join(home, ".cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"mcpServers":{"unlisted":{"url":"https://example.com/mcp"}}}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	a := NewAgent(&fakeMachine{name: "linux"}, nil, nil)
	a.cursorFolder = filepath.Dir(path)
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
	var events []contract.TurnResult
	a.OnTurn(func(r contract.TurnResult) { events = append(events, r) })
	a.WireAllowedGlobalMCPs([]string{})

	batch := []turnspine.Entry{{ID: "m1", Text: "hi"}}
	_, outcome, ok := a.prepareTurn("cursor-1-1", batch)
	if ok || outcome != turnspine.TurnFailed {
		t.Fatalf("a refused resume is retried, never given up: ok=%v outcome=%d", ok, outcome)
	}
	if len(events) != 1 || events[0].GaveUp ||
		!strings.Contains(events[0].Cause, "unlisted") || !strings.Contains(events[0].Cause, path) {
		t.Fatalf("want one failed turn naming the server and the file: %+v", events)
	}
	a.WireAllowedGlobalMCPs([]string{"unlisted"})
	if _, outcome, ok := a.prepareTurn("cursor-1-1", batch); !ok {
		t.Fatalf("an allowed server lets the turn start: outcome=%d", outcome)
	}
}
