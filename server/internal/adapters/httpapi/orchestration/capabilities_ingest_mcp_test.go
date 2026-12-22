package orchestration

import (
	"encoding/json"
	"testing"

	"odea/shared/apiv3"
)

func TestWithInstallationMCP(t *testing.T) {
	in := map[string]json.RawMessage{"permission": json.RawMessage(`"x"`)}
	mcp := &apiv3.InstallationMCP{ProjectMode: apiv3.ProjectMCPTranslated, GlobalScope: apiv3.GlobalMCPAuditable,
		DetectedGlobalMCPs: []string{"b", "a"}}
	out, err := withInstallationMCP(in, mcp)
	if err != nil {
		t.Fatal(err)
	}
	if string(out["mcp"]) != `{"project_mode":"translated","global_scope":"auditable","detected_global_mcps":["a","b"]}` {
		t.Fatalf("stored: %s", out["mcp"])
	}
	if _, ok := in["mcp"]; ok {
		t.Fatal("input map mutated")
	}
	out, err = withInstallationMCP(nil, &apiv3.InstallationMCP{ProjectMode: "bogus", GlobalScope: apiv3.GlobalMCPIsolated})
	if err != nil || out != nil {
		t.Fatalf("unknown value is dropped: %v %v", out, err)
	}
}
