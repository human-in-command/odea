package ui

import (
	"encoding/json"
	"testing"
	"time"

	uiapp "odea/server/internal/app/ui"
	uiports "odea/server/internal/ports/ui"
)

func TestForYouSecretApprovalsJSONWire(t *testing.T) {
	asked := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	role := "builder"
	raw, err := json.Marshal(forYouSecretApprovalsJSON([]uiapp.ForYouSecretApproval{{
		Row: uiports.UIForYouSecretApprovalRow{
			SecretID: 7, ThreadID: 42, ThreadSubject: "Release", Label: "deploy key",
			SenderHandle: "builder@poste", SenderSessionCode: "ab12", SenderRole: &role,
			RecipientSessionID: 9, RecipientOwnerID: 3, RecipientOwner: "Bob",
			RequestedAt: asked, ExpiresAt: asked.Add(time.Hour),
		},
		RecipientTool: "claude-code",
	}}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	want := `[{"id":7,"label":"deploy key","sender":"builder@poste","sender_session_code":"ab12","sender_role":"builder",` +
		`"recipient":"","recipient_session_id":9,"recipient_tool":"claude-code","recipient_owner":"Bob","recipient_teams":[],` +
		`"thread_id":42,"thread_subject":"Release","requested_at":"2026-12-30T09:00:00Z","expires_at":"2026-12-30T10:00:00Z"}]`
	if string(raw) != want {
		t.Fatalf("cards = %s\nwant %s", raw, want)
	}
}
