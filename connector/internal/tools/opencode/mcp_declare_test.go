package opencode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGlobalMCPAuditReadsEveryUserFile(t *testing.T) {
	a := newTestAgent()
	a.Home = t.TempDir()
	base := t.TempDir()
	folder := filepath.Join(base, "opencode")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(t.TempDir(), "extra.json")
	jsonc := "{\n // servers\n \"mcp\": {\"rogue\": {\"type\": \"local\"}, \"off\": {\"enabled\": false}},\n}"
	if err := os.WriteFile(filepath.Join(folder, "opencode.jsonc"), []byte(jsonc), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(extra, []byte(`{"mcp":{"added":{"type":"remote"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{"XDG_CONFIG_HOME=" + base, "OPENCODE_CONFIG=" + extra}
	a.WireAllowedGlobalMCPs([]string{"rogue"})
	if err := a.checkGlobalMCP(env); err == nil || !strings.Contains(err.Error(), "added") {
		t.Fatalf("want a refusal naming added, got %v", err)
	}
	a.WireAllowedGlobalMCPs([]string{"rogue", "added"})
	if err := a.checkGlobalMCP(env); err != nil {
		t.Fatalf("allowed servers refused: %v", err)
	}
}
