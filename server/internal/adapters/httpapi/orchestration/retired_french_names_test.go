package orchestration

import (
	"encoding/json"
	"testing"
)

func TestConnectorPermissionToolDocumentedName(t *testing.T) {
	permissionTool := func(raw string) string {
		t.Helper()
		var session connectorActivitySessionRequest
		if err := json.Unmarshal([]byte(raw), &session); err != nil {
			t.Fatal(err)
		}
		items := connectorActivityItems([]connectorActivitySessionRequest{session})
		if len(items) != 1 || items[0].Permission == nil {
			t.Fatalf("permission not read from %s", raw)
		}
		return items[0].Permission.Tool
	}

	if got := permissionTool(`{"session_id":1,"activity":{"state":"waiting","permission":{"tool":"Edit","description":"touch f"}}}`); got != "Edit" {
		t.Fatalf("tool: got %q, want Edit", got)
	}
	if got := permissionTool(`{"session_id":1,"activity":{"state":"waiting","permission":{"outil":"Edit","description":"touch f"}}}`); got != "" {
		t.Fatalf("outil must not name the tool, got %q", got)
	}
}
