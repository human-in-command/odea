package httpapi

import (
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"testing"
)

func TestLotH1EnumFixes(t *testing.T) {
	t.Parallel()

	t.Run("pendingInviteDecidedJSON.state uses PendingInviteState including approved_thread", func(t *testing.T) {
		got := pendingInviteDecidedToJSON(messagingapp.DecidePendingInviteResult{
			Invite: domain.PendingAgentInvite{
				ID:       40,
				ThreadID: 5,
				State:    domain.PendingInviteStateApprovedThread,
			},
			Action: "approve_thread",
		})
		if got.State != domain.PendingInviteStateApprovedThread {
			t.Fatalf("pendingInviteDecidedJSON.State = %q, want %q", got.State, domain.PendingInviteStateApprovedThread)
		}
		if !got.State.Valid() {
			t.Fatalf("pendingInviteDecidedJSON.State %q is not Valid()", got.State)
		}
	})
}
