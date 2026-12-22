package installation

import (
	"testing"

	"odea/connector/internal/v3fake"
)

// The choices sent to the server: a listed route, and the server's codes.
func TestChoicesFollowServerContract(t *testing.T) {
	v3fake.Route(t, "PUT", "/api/v3/connector/choices")
	d := &Detection{Items: []Item{{ID: "tool", Kind: KindTool, Key: "claude-code"},
		{ID: "root", Kind: KindRoot, Key: "/a"}}}
	body := ChoicesBody(d, Decisions{Checked: map[string]bool{"tool": true}})
	if body["tools"]["claude-code"] != "confirmed" || body["roots"]["/a"] != "excluded" {
		t.Errorf("choices: %+v", body)
	}
}
