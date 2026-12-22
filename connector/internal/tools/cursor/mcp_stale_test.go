package cursor

import (
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/config"
)

func staleAgent(home string) *Agent {
	return &Agent{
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
