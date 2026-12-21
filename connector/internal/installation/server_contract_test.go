package installation

import (
	"encoding/json"
	"testing"

	"odea/connector/internal/v3fake"
)

// The choices sent to the server, held against its rules (v3fake).
func TestChoicesFollowServerContract(t *testing.T) {
	body := map[string]map[string]string{"tools": {"claude-code": "confirmed"},
		"roots": {"/a": "excluded"}, "tool_accounts": {}, "repositories": {"/a/b": "confirmed"}, "trusted_roots": {}}
	e, err := v3fake.Back("PUT", "/api/v3/connector/choices", toWirePlainJSON(body))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(e.Body)
	if err != nil {
		t.Fatal(err)
	}
	var old struct {
		Outils  map[string]string `json:"outils"`
		Racines map[string]string `json:"racines"`
	}
	if err := json.Unmarshal(raw, &old); err != nil {
		t.Fatal(err)
	}
	if old.Outils["claude-code"] != "confirme" || old.Racines["/a"] != "exclu" {
		t.Errorf("translated back: %+v", old)
	}
}
