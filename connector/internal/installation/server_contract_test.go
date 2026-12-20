package installation

import (
	"testing"

	"odea/connector/internal/v3fake"
)

// The choices sent to the server, held against its rules (v3fake).
func TestChoicesFollowServerContract(t *testing.T) {
	body := map[string]map[string]string{"tools": {"claude-code": "confirmed"},
		"roots": {"/a": "excluded"}, "tool_accounts": {}, "repositories": {"/a/b": "confirmed"}, "trusted_roots": {}}
	sent := map[string]any{}
	for kind, states := range body {
		m := map[string]any{}
		for k, v := range states {
			m[k] = v
		}
		sent[kind] = m
	}
	e, err := v3fake.Back("PUT", "/api/v3/connector/choices", sent)
	if err != nil {
		t.Fatal(err)
	}
	old, _ := e.Body.(map[string]any)
	tools, _ := old["outils"].(map[string]any)
	roots, _ := old["racines"].(map[string]any)
	if tools["claude-code"] != "confirme" || roots["/a"] != "exclu" {
		t.Errorf("translated back: %v", old)
	}
}
