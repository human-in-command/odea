package machines

import (
	"encoding/json"
	"testing"

	"odea/shared/apiv3"
)

func TestInstallationMCPFromDecl(t *testing.T) {
	decl := map[string]json.RawMessage{
		"mcp": json.RawMessage(`{"project_mode":"native","global_scope":"unauditable","detected_global_mcps":["x"]}`),
	}
	got := installationMCPFromDecl(decl)
	if got == nil || got.ProjectMode != apiv3.ProjectMCPNative || got.DetectedGlobalMCPs != nil {
		t.Fatalf("read: %+v", got)
	}
	if installationMCPFromDecl(nil) != nil {
		t.Fatal("absent")
	}
	decl["mcp"] = json.RawMessage(`{"project_mode":"zzz","global_scope":"isolated"}`)
	if installationMCPFromDecl(decl) != nil {
		t.Fatal("unknown mode is dropped")
	}
}
