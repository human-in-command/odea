package connector

import (
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

type mcpWatchTool struct {
	contract.Tool
	name  string
	files []contract.GlobalMCPFile
}

func (m *mcpWatchTool) Name() string { return m.name }
func (m *mcpWatchTool) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPInjected, apiv3.GlobalMCPAuditable
}
func (m *mcpWatchTool) GlobalMCPFiles() []contract.GlobalMCPFile { return m.files }

func TestGlobalMCPChangesAreWatched(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp.json")
	write := func(doc string) func() {
		return func() {
			if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	remove := func() {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	noop := func() {}
	tool := &mcpWatchTool{name: "tool", files: []contract.GlobalMCPFile{{Path: path, KeyPath: []string{"mcpServers"}}}}
	conn := &Connector{Tools: []contract.Tool{tool}, states: map[string]string{"tool": "confirmed"},
		installations: map[string]*contract.Installation{"tool": {Binary: "/nowhere/tool"}}}
	declare := func() {
		conn.noteDeclaredMCP(&DeclarationBodyPayload{Installations: []DeclarationInstallation{{Tool: "tool", MCP: installationMCP(tool)}}})
	}

	write(`{"mcpServers":{"a":{}}}`)()
	if conn.mcpChanged() {
		t.Fatal("changed before any declaration")
	}
	declare()
	steps := []struct {
		name    string
		mutate  func()
		changed bool
	}{
		{"nothing changed", noop, false},
		{"server added", write(`{"mcpServers":{"a":{},"b":{}}}`), true},
		{"server removed", write(`{"mcpServers":{"b":{}}}`), true},
		{"last server removed", write(`{"mcpServers":{}}`), true},
		{"server added back", write(`{"mcpServers":{"a":{}}}`), true},
		{"file deleted", remove, true},
		{"file unreadable", write(`{"mcpServers":{"a":`), true},
		{"still unreadable", noop, false},
		{"file readable again", write(`{"mcpServers":{"a":{}}}`), true},
		{"nothing changed again", noop, false},
	}
	for _, st := range steps {
		st.mutate()
		got := conn.mcpChanged()
		if got != st.changed {
			t.Fatalf("%s: changed = %v, want %v", st.name, got, st.changed)
		}
		if got {
			declare()
		}
	}
}

func TestGlobalMCPNotWatchedBeforeDeclaration(t *testing.T) {
	c := &Connector{}
	if c.mcpChanged() {
		t.Fatal("no declaration yet, nothing to compare with")
	}
}
