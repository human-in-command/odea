package messaging

import (
	"encoding/json"
	"strings"
	"testing"
)

// The posted message keeps the exact JSON contract of the previous untyped literal.
func TestUIPostedMessageJSONContract(t *testing.T) {
	// Posted message: nulls for the author's absent session fields.
	msg := uiPostMessageResponse{
		Message: uiPostedMessage{
			ID: 5, ThreadID: 9, Kind: "message",
			Author:  uiPostedMessageAuthor{Handle: "l@odea", Name: "L", DisplayName: "L", Machine: "interface-l", AgentType: "human", Repo: "aucun"},
			Content: "hi", CreatedAt: "2026-12-15T20:00:00Z",
		},
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal post message: %v", err)
	}
	body := string(raw)
	for _, want := range []string{
		`"session_id":null`, `"session_code":null`, `"session_role":null`,
		`"reply_to":null`, `"viewing_doc":null`, `"agent_type":"human"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in %s", want, body)
		}
	}
	if strings.Contains(body, `"refs"`) {
		t.Fatalf("refs must be omitted when absent: %s", body)
	}
}
