package messaging

import (
	"encoding/json"
	"odea/server/internal/domain"
	"testing"
)

func TestSrvAnyLotH2InvitePendingWireParity(t *testing.T) {
	t.Parallel()

	assertRawParity := func(t *testing.T, name string, newVal any, oldVal any) {
		t.Helper()
		got, err := json.Marshal(newVal)
		if err != nil {
			t.Fatalf("%s: marshal new: %v", name, err)
		}
		want, err := json.Marshal(oldVal)
		if err != nil {
			t.Fatalf("%s: marshal old: %v", name, err)
		}
		if string(got) != string(want) {
			t.Fatalf("%s raw bytes mismatch:\n got: %s\nwant: %s", name, got, want)
		}
	}

	invite := invitePendingPayload{
		Pending: true, PendingInvitation: true, Status: domain.InviteStatus("legacy_status"),
		InviteID: 4, ThreadID: 5, Participant: pendingParticipantJSON{Name: "a", PublicNameSource: nil}, Message: "m",
	}
	oldInvite := struct {
		Pending           bool                   `json:"pending"`
		PendingInvitation bool                   `json:"pending_invitation"`
		Status            string                 `json:"status"`
		InviteID          int64                  `json:"invite_id"`
		ThreadID          int64                  `json:"thread_id"`
		Participant       pendingParticipantJSON `json:"participant"`
		Message           string                 `json:"message"`
	}{
		Pending: true, PendingInvitation: true, Status: "legacy_status",
		InviteID: 4, ThreadID: 5, Participant: pendingParticipantJSON{Name: "a", PublicNameSource: nil}, Message: "m",
	}
	assertRawParity(t, "invitePendingPayload", invite, oldInvite)
}
