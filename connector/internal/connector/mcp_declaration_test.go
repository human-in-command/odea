package connector

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

type mcpFakeTool struct {
	contract.Tool
	scope apiv3.GlobalMCPScope
	files []contract.GlobalMCPFile
}

func (m mcpFakeTool) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPInjected, m.scope
}
func (m mcpFakeTool) GlobalMCPFiles() []contract.GlobalMCPFile { return m.files }

func TestInstallationMCPReadsNamesOnlyWhenAuditable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mcp.json")
	doc := `{"mcpServers":{"zeta":{"url":"https://secret.example/x","headers":{"Authorization":"tok"}},
	"alpha":{"command":"run","env":{"K":"v"}},"off":{"disabled":true,"command":"x"}}}`
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	files := []contract.GlobalMCPFile{{Path: path, KeyPath: []string{"mcpServers"}}, {Path: filepath.Join(dir, "missing.json"), KeyPath: []string{"mcpServers"}}}

	got := installationMCP(mcpFakeTool{scope: apiv3.GlobalMCPAuditable, files: files})
	if got == nil || strings.Join(got.DetectedGlobalMCPs, ",") != "alpha,zeta" {
		t.Fatalf("names: %+v", got)
	}
	b, _ := json.Marshal(got)
	for _, leak := range []string{"secret", "Authorization", "tok", "run", "env"} {
		if strings.Contains(string(b), leak) {
			t.Fatalf("%q leaks in %s", leak, b)
		}
	}

	got = installationMCP(mcpFakeTool{scope: apiv3.GlobalMCPUnauditable, files: files})
	if got == nil || got.DetectedGlobalMCPs != nil {
		t.Fatalf("no names read for a tool that is not auditable: %+v", got)
	}
	if installationMCP(nil) != nil {
		t.Fatal("a tool without declaration carries no mcp field")
	}
}

func TestInstallationMCPSaysWhenAFileCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	good, bad := filepath.Join(dir, "good.json"), filepath.Join(dir, "bad.json")
	for path, doc := range map[string]string{good: `{"mcpServers":{"a":{}}}`, bad: `{"mcpServers":{"b":"FAKE-SECRET`} {
		if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files := []contract.GlobalMCPFile{{Path: good, KeyPath: []string{"mcpServers"}}, {Path: bad, KeyPath: []string{"mcpServers"}}}
	got := installationMCP(mcpFakeTool{scope: apiv3.GlobalMCPAuditable, files: files})
	b, _ := json.Marshal(got.Normalized())
	if !got.Normalized().GlobalUnreadable || strings.Contains(string(b), "FAKE-SECRET") {
		t.Fatalf("declaration = %s", b)
	}
}
